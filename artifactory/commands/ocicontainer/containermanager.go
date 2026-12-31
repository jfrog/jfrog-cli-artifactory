package ocicontainer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/daemon"

	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-cli-core/v2/utils/coreutils"
	"github.com/jfrog/jfrog-client-go/auth"
	"github.com/jfrog/jfrog-client-go/utils"
	"github.com/jfrog/jfrog-client-go/utils/errorutils"
	"github.com/jfrog/jfrog-client-go/utils/log"
	dockerimage "github.com/moby/moby/api/types/image"
	dockerclient "github.com/moby/moby/client"
)

// Search for docker API version format pattern e.g. 1.40
var ApiVersionRegex = regexp.MustCompile(`^(\d+)\.(\d+)$`)

// Docker API version 1.31 is compatible with Docker version 17.07.0, according to https://docs.docker.com/engine/api/#api-version-matrix
const MinSupportedApiVersion string = "1.31"

// Docker login error message
const LoginFailureMessage string = "%s login failed for: %s.\n%s image must be in the form: registry-domain/path-in-repository/image-name:version."

// SkipDockerImageIdVerificationEnv is an opt-in escape hatch that, when set to
// a truthy value, skips the local docker image id lookup (which internally
// triggers `docker save` on the entire image tarball) and the subsequent
// manifest verification during a docker push. The Artifactory-side manifest's
// Config.Digest is adopted in place of the local value for build-info
// construction. The skip is intentionally ignored for pull and other flows —
// only pushes of large images hit the OOM / latency problem this addresses.
const SkipDockerImageIdVerificationEnv = "JFROG_CLI_SKIP_DOCKER_IMAGE_ID_VERIFICATION"

// shouldSkipImageIdVerification returns true iff the user opted in via the
// SkipDockerImageIdVerificationEnv env var AND the caller is on a push flow.
// Any parse error or missing value is treated as false (i.e. verify).
func shouldSkipImageIdVerification(commandType CommandType) bool {
	if commandType != Push {
		return false
	}
	skip, _ := strconv.ParseBool(os.Getenv(SkipDockerImageIdVerificationEnv))
	return skip
}

func NewManager(containerManagerType ContainerManagerType) ContainerManager {
	return &containerManager{Type: containerManagerType}
}

type ContainerManagerType int

const (
	DockerClient ContainerManagerType = iota
	Podman
)

func (cmt ContainerManagerType) String() string {
	return [...]string{"docker", "podman"}[cmt]
}

// Container image
type ContainerManager interface {
	// Image ID is basically the image's SHA256. commandType is used to gate
	// the opt-in skip (SkipDockerImageIdVerificationEnv): non-push flows
	// always perform the full verification path.
	Id(image *Image, commandType CommandType) (string, error)
	OsCompatibility(image *Image) (string, string, error)
	// The id and the layers of the local image.
	Inspect(image *Image) (*LocalImageDetails, error)
	// The manifest digests of the platform images (not the attestations) in the local image index with the given id.
	// Fails when they can't be listed.
	IndexImageManifests(imageId string) ([]string, error)
	RunNativeCmd(cmdParams []string) error
	GetContainerManagerType() ContainerManagerType
}

type containerManager struct {
	Type ContainerManagerType
}

type ContainerManagerLoginConfig struct {
	ServerDetails *config.ServerDetails
}

// Run native command of the container buildtool
func (containerManager *containerManager) RunNativeCmd(cmdParams []string) error {
	cmd := &nativeCmd{cmdParams: cmdParams, containerManager: containerManager.Type}
	return cmd.RunCmd()
}

// Get image ID
func (containerManager *containerManager) Id(image *Image, commandType CommandType) (string, error) {
	if containerManager.GetContainerManagerType() == DockerClient {
		// Optional opt-in short-circuit for pushes of large images, where the
		// daemon.Image call below triggers `docker save` over the whole image
		// tarball and has caused OOMs / long stalls. When skipped, the caller
		// falls back to the Artifactory-side manifest Config.Digest — see
		// localAgentBuildInfoBuilder.resolveAndVerifyManifest for the matching
		// consumer logic.
		if shouldSkipImageIdVerification(commandType) {
			log.Debug("Skipping local image id lookup on docker push (" + SkipDockerImageIdVerificationEnv + "=true); Artifactory manifest digest will be adopted downstream")
			return "", nil
		}
		ref, err := name.ParseReference(image.Name())
		if err != nil {
			return "", err
		}
		// WithFileBufferedOpener spools the `docker save` stream to a temp
		// file rather than buffering it entirely in memory, which avoids the
		// OOM on large images without dropping the verification step.
		localImage, err := daemon.Image(ref, daemon.WithFileBufferedOpener())
		if err != nil {
			return "", err
		}
		localManifest, err := localImage.Manifest()
		if err != nil {
			return "", err
		}
		sha256ConfigHash := localManifest.Config.Digest.String()
		return sha256ConfigHash, nil
	}
	cmd := &getImageIdCmd{image: image, containerManager: containerManager.GetContainerManagerType()}
	content, err := cmd.RunCmd()
	if err != nil {
		return "", err
	}
	return strings.Split(content, "\n")[0], nil
}

// The details of a local image, from 'image inspect'.
type LocalImageDetails struct {
	// The image id: the config digest with Docker's classic image store and Podman, and the manifest or index digest
	// with Docker's containerd image store.
	Id string `json:"Id"`
	// The diff ids of the image layers, as in its config: the digests of the uncompressed layers, in order.
	LayerDiffIds []string `json:"Layers"`
}

// Return the id and the layers of the local image.
// 'image inspect' reads the image config. It doesn't export the image, and works the same for Docker with the classic or
// the containerd image store, and for Podman.
func (containerManager *containerManager) Inspect(image *Image) (*LocalImageDetails, error) {
	cmd := &inspectImageCmd{image: image, containerManager: containerManager.Type}
	content, err := cmd.RunCmd()
	if err != nil {
		return nil, errorutils.CheckErrorf("failed to inspect image '%s': %s %s", image.name, err.Error(), strings.TrimSpace(content))
	}
	details := &LocalImageDetails{}
	if err = json.Unmarshal([]byte(strings.TrimSpace(content)), details); err != nil {
		return nil, errorutils.CheckErrorf("failed to parse the inspection of image '%s': %s", image.name, err.Error())
	}
	return details, nil
}

// Return the manifest digests of the platform images in the local image index, from the Docker daemon.
// The index is read by its id, not by its name, so a tag changed meanwhile doesn't give another image.
// Only Docker's containerd image store keeps an image as an index. The daemon lists its manifests from API version 1.48
// (Docker 28.0). Podman and older daemons fail here, so the caller can't take the index for a single platform image.
func (containerManager *containerManager) IndexImageManifests(imageId string) ([]string, error) {
	if containerManager.GetContainerManagerType() != DockerClient {
		return nil, errorutils.CheckErrorf("only Docker lists the manifests of a local image index")
	}
	clientOptions := []dockerclient.Opt{dockerclient.FromEnv}
	if host := dockerContextHost(); host != "" {
		clientOptions = append(clientOptions, dockerclient.WithHost(host))
	}
	apiClient, err := dockerclient.New(clientOptions...)
	if err != nil {
		return nil, errorutils.CheckError(err)
	}
	defer func() {
		if closeErr := apiClient.Close(); closeErr != nil {
			log.Debug("Failed to close the Docker client: " + closeErr.Error())
		}
	}()
	result, err := apiClient.ImageInspect(context.Background(), imageId, dockerclient.ImageInspectWithManifests(true))
	if err != nil {
		return nil, errorutils.CheckErrorf("failed to list the manifests of image %s: %s", imageId, err.Error())
	}
	if result.ID != imageId {
		return nil, errorutils.CheckErrorf("the Docker daemon returned image %s instead of %s", result.ID, imageId)
	}
	if len(result.Manifests) == 0 {
		return nil, errorutils.CheckErrorf("the Docker daemon didn't list the manifests of image %s. It needs Docker API version 1.48 or later", imageId)
	}
	return platformImageManifests(result.Manifests), nil
}

// Return the daemon host of the current Docker context, as the docker CLI uses it, when DOCKER_HOST isn't set.
// Docker Desktop, Rancher Desktop and Colima set a context, and the default socket may not exist with them.
// Returns an empty string when DOCKER_HOST is set or the host can't be read, so the client keeps its default.
func dockerContextHost() string {
	if os.Getenv("DOCKER_HOST") != "" {
		return ""
	}
	output, err := exec.Command("docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output()
	if err != nil {
		log.Debug("Couldn't read the host of the current Docker context: " + err.Error())
		return ""
	}
	return strings.TrimSpace(string(output))
}

// Return the digests of the image manifests, leaving out attestations and other kinds.
func platformImageManifests(manifests []dockerimage.ManifestSummary) []string {
	var digests []string
	for _, manifest := range manifests {
		if manifest.Kind == dockerimage.ManifestKindImage {
			digests = append(digests, manifest.ID)
		}
	}
	return digests
}

// Return the OS and architecture on which the image runs e.g. (linux, amd64, nil).
func (containerManager *containerManager) OsCompatibility(image *Image) (string, string, error) {
	cmd := &getImageSystemCompatibilityCmd{image: image, containerManager: containerManager.Type}
	log.Debug("Running image inspect...")
	content, err := cmd.RunCmd()
	if err != nil {
		return "", "", err
	}
	content = strings.Trim(content, "\n")
	firstSeparator := strings.Index(content, ",")
	if firstSeparator == -1 {
		return "", "", errorutils.CheckErrorf("couldn't find OS and architecture of image: %s", image.name)
	}
	return content[:firstSeparator], content[firstSeparator+1:], err
}

func (containerManager *containerManager) GetContainerManagerType() ContainerManagerType {
	return containerManager.Type
}

// Image push command
type nativeCmd struct {
	cmdParams        []string
	containerManager ContainerManagerType
}

func (nc *nativeCmd) GetCmd() *exec.Cmd {
	return exec.Command(nc.containerManager.String(), nc.cmdParams...)
}

func (nc *nativeCmd) RunCmd() error {
	command := nc.GetCmd()
	command.Stderr = os.Stderr
	command.Stdout = os.Stderr
	if nc.containerManager == DockerClient {
		command.Env = append(os.Environ(), "DOCKER_SCAN_SUGGEST=false")
	}
	return command.Run()
}

// Image get image id command
type getImageIdCmd struct {
	image            *Image
	containerManager ContainerManagerType
}

func (getImageId *getImageIdCmd) GetCmd() *exec.Cmd {
	var cmd []string
	cmd = append(cmd, "images")
	cmd = append(cmd, "--format", "{{.ID}}")
	cmd = append(cmd, "--no-trunc")
	cmd = append(cmd, getImageId.image.name)
	return exec.Command(getImageId.containerManager.String(), cmd...)
}

func (getImageId *getImageIdCmd) RunCmd() (string, error) {
	command := getImageId.GetCmd()
	buffer := bytes.NewBuffer([]byte{})
	command.Stderr = buffer
	command.Stdout = buffer
	err := command.Run()
	return buffer.String(), err
}

// Get image system compatibility details
type getImageSystemCompatibilityCmd struct {
	image            *Image
	containerManager ContainerManagerType
}

func (getImageSystemCompatibilityCmd *getImageSystemCompatibilityCmd) GetCmd() *exec.Cmd {
	var cmd []string
	cmd = append(cmd, "image")
	cmd = append(cmd, "inspect")
	cmd = append(cmd, getImageSystemCompatibilityCmd.image.name)
	cmd = append(cmd, "--format")
	cmd = append(cmd, "{{ .Os}},{{ .Architecture}}")
	return exec.Command(getImageSystemCompatibilityCmd.containerManager.String(), cmd...)
}

func (getImageSystemCompatibilityCmd *getImageSystemCompatibilityCmd) RunCmd() (string, error) {
	command := getImageSystemCompatibilityCmd.GetCmd()
	buffer := bytes.NewBuffer([]byte{})
	command.Stderr = buffer
	command.Stdout = buffer
	err := command.Run()
	return buffer.String(), err
}

// The format of 'image inspect' that LocalImageDetails parses.
const inspectImageFormat = `{"Id":{{json .Id}},"Layers":{{json .RootFS.Layers}}}`

// Inspect the image id and layers command
type inspectImageCmd struct {
	image            *Image
	containerManager ContainerManagerType
}

func (inspectImage *inspectImageCmd) GetCmd() *exec.Cmd {
	cmd := []string{"image", "inspect", inspectImage.image.name, "--format", inspectImageFormat}
	return exec.Command(inspectImage.containerManager.String(), cmd...)
}

func (inspectImage *inspectImageCmd) RunCmd() (string, error) {
	command := inspectImage.GetCmd()
	stdout, stderr := bytes.NewBuffer([]byte{}), bytes.NewBuffer([]byte{})
	command.Stdout = stdout
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		return stderr.String(), err
	}
	return stdout.String(), nil
}

// Login command
type LoginCmd struct {
	DockerRegistry   string
	Username         string
	Password         string // #nosec G117 -- public API field used by jfrog-cli
	containerManager ContainerManagerType
}

func (loginCmd *LoginCmd) GetCmd() *exec.Cmd {
	if coreutils.IsWindows() {
		return exec.Command("cmd", "/C", "echo", "%CONTAINER_MANAGER_PASS%|", "docker", "login", loginCmd.DockerRegistry, "--username", loginCmd.Username, "--password-stdin")
	}
	cmd := "echo $CONTAINER_MANAGER_PASS " + fmt.Sprintf(`| `+loginCmd.containerManager.String()+` login %s --username="%s" --password-stdin`, loginCmd.DockerRegistry, loginCmd.Username)
	return exec.Command("sh", "-c", cmd)
}

func (loginCmd *LoginCmd) RunCmd() error {
	command := loginCmd.GetCmd()
	command.Stderr = os.Stderr
	command.Stdout = os.Stderr
	command.Env = os.Environ()
	command.Env = append(command.Env, "CONTAINER_MANAGER_PASS="+loginCmd.Password)
	return command.Run()
}

// First we'll try to log in assuming a proxy-less tag (e.g. "registry-address/docker-repo/image:ver").
// If fails, we will try assuming a reverse proxy tag (e.g. "registry-address-docker-repo/image:ver").
// the variable printConsoleError is set true when we want the exact error thrown by docker daemon to console
func ContainerManagerLogin(imageRegistry string, config *ContainerManagerLoginConfig, containerManager ContainerManagerType, printConsoleError bool) error {
	username := config.ServerDetails.User
	password := config.ServerDetails.Password
	// If access-token exists, perform login with it.
	if config.ServerDetails.AccessToken != "" {
		if username == "" {
			username = auth.ExtractUsernameFromAccessToken(config.ServerDetails.AccessToken)
		}
		password = config.ServerDetails.AccessToken
	}
	// Perform login.
	cmd := &LoginCmd{DockerRegistry: imageRegistry, Username: username, Password: password, containerManager: containerManager}
	err := cmd.RunCmd()
	if exitCode := coreutils.GetExitCode(err, 0, 0, false); exitCode == coreutils.ExitCodeNoError {
		// Login succeeded
		return nil
	}
	log.Debug(containerManager.String()+" login while assuming proxy-less failed:", err)
	indexOfSlash := strings.Index(imageRegistry, "/")
	if indexOfSlash < 0 {
		if printConsoleError {
			return err
		}
		return errorutils.CheckErrorf(LoginFailureMessage, containerManager.String(), imageRegistry, containerManager.String())
	}
	cmd = &LoginCmd{DockerRegistry: imageRegistry[:indexOfSlash], Username: config.ServerDetails.User, Password: config.ServerDetails.Password}
	err = cmd.RunCmd()
	if err != nil {
		if printConsoleError {
			return err
		}
		// Login failed for both attempts
		return errorutils.CheckErrorf(LoginFailureMessage,
			containerManager.String(), fmt.Sprintf("%s, %s", imageRegistry, imageRegistry[:indexOfSlash]), containerManager.String()+" "+err.Error())
	}
	// Login succeeded
	return nil
}

// Version command
// Docker-client provides an API for interacting with the Docker daemon. This cmd should be used for docker client only.
type VersionCmd struct{}

func (versionCmd *VersionCmd) GetCmd() *exec.Cmd {
	var cmd []string
	cmd = append(cmd, "docker")
	cmd = append(cmd, "version")
	cmd = append(cmd, "--format", "{{.Client.APIVersion}}")
	return exec.Command(cmd[0], cmd[1:]...)
}

func (versionCmd *VersionCmd) RunCmd() (string, error) {
	command := versionCmd.GetCmd()
	buffer := bytes.NewBuffer([]byte{})
	command.Stderr = buffer
	command.Stdout = buffer
	err := command.Run()
	return buffer.String(), err
}

func ValidateClientApiVersion() error {
	cmd := &VersionCmd{}
	// 'docker version' may return 1 in case of errors from daemon. We should ignore this kind of error.
	content, err := cmd.RunCmd()
	content = strings.TrimSpace(content)
	if !ApiVersionRegex.Match([]byte(content)) {
		// The Api version is expected to be 'major.minor'. Anything else should return an error.
		log.Error("The Docker client Api version is expected to be 'major.minor'. The actual output is:", content)
		return errorutils.CheckError(err)
	}
	return utils.ValidateMinimumVersion(utils.DockerApi, content, MinSupportedApiVersion)
}
