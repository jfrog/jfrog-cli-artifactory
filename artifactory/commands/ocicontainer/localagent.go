package ocicontainer

import (
	"fmt"
	"net/http"
	"path"
	"strings"

	buildinfo "github.com/jfrog/build-info-go/entities"
	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/jfrog/jfrog-client-go/utils/errorutils"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// Build-info builder for local agents tools such as: Docker or Podman.
type localAgentBuildInfoBuilder struct {
	buildInfoBuilder *buildInfoBuilder
	// Name of the container CLI tool e.g. docker
	containerManager ContainerManager
	commandType      CommandType
	// On push, when an Xray policy blocks reading the manifest, create the build-info from Artifactory search results.
	buildFromSearchOnXrayBlock bool
}

// Create new build info builder container CLI tool
func NewLocalAgentBuildInfoBuilder(image *Image, repository, buildName, buildNumber, project string, serviceManager artifactory.ArtifactoryServicesManager, commandType CommandType, containerManager ContainerManager, workingDirectory string) (*localAgentBuildInfoBuilder, error) {
	imageSha2, err := containerManager.Id(image, commandType)
	if err != nil {
		return nil, err
	}
	builder, err := newBuildInfoBuilder(image, repository, buildName, buildNumber, project, serviceManager, workingDirectory)
	if err != nil {
		return nil, err
	}
	builder.setImageSha2(imageSha2)
	return &localAgentBuildInfoBuilder{
		buildInfoBuilder: builder,
		containerManager: containerManager,
		commandType:      commandType,
	}, err
}

func (labib *localAgentBuildInfoBuilder) GetLayers() *[]utils.ResultItem {
	return &labib.buildInfoBuilder.imageLayers
}

func (labib *localAgentBuildInfoBuilder) SetSkipTaggingLayers(skipTaggingLayers bool) {
	labib.buildInfoBuilder.skipTaggingLayers = skipTaggingLayers
}

// SetBuildFromSearchOnXrayBlock sets whether a push creates the build-info from Artifactory search results when an Xray
// policy blocks reading the pushed manifest. When the image files can't be told for sure, the Xray block error is returned.
func (labib *localAgentBuildInfoBuilder) SetBuildFromSearchOnXrayBlock(buildFromSearch bool) {
	labib.buildFromSearchOnXrayBlock = buildFromSearch
}

// Create build-info for a docker image.
func (labib *localAgentBuildInfoBuilder) Build(module string) (*buildinfo.BuildInfo, error) {
	longImageName, err := labib.buildInfoBuilder.image.GetImageLongNameWithTag()
	if err != nil {
		return nil, err
	}
	// Check if this is a digest-based image reference (contains @sha256:)
	if digestIndex := strings.Index(longImageName, "@"); digestIndex != -1 {
		return labib.handleImageByDigest()
	}

	// Search for image build-info.
	candidateLayers, manifest, err := labib.searchImage()
	if err != nil {
		if IsXrayDownloadBlockedError(err) && labib.commandType == Push {
			// The image is in Artifactory, but Xray blocks reading its manifest.json.
			return labib.handleXrayBlockOnPush(candidateLayers, nil, module, err)
		}
		// On pull, an Xray block is a warning as any other search failure.
		log.Warn("Failed to collect build-info. No layer(s) was found for image:'" + labib.buildInfoBuilder.image.name + "'. Hint, try to delete the image from the local cache and rerun the command")
		log.Debug(err.Error())
		return nil, nil
	}
	if manifest == nil {
		// A pushed manifest list (OCI index): the tag folder holds list.manifest.json, which references the image manifests.
		return labib.buildFromFatManifest(candidateLayers, module)
	}
	log.Debug("Found manifest.json with the following layers to create build-info:", candidateLayers)
	// Create build-info from search results.
	buildInfo, err := labib.buildInfoBuilder.createBuildInfo(labib.commandType, manifest, candidateLayers, module)
	if IsXrayDownloadBlockedError(err) && labib.commandType == Push {
		// manifest.json was read, but Xray blocks reading the image config.
		return labib.handleXrayBlockOnPush(candidateLayers, manifest, module, err)
	}
	return buildInfo, err
}

// Handle an Xray policy that blocks reading the pushed single manifest image: create the build-info from the search
// results of its tag folder when enabled. manifest is the read manifest.json when only the config is blocked, else nil.
// Otherwise, or when the image files can't be told for sure, return the Xray block error, and the caller decides
// whether it fails the command.
func (labib *localAgentBuildInfoBuilder) handleXrayBlockOnPush(tagFolder map[string]*utils.ResultItem, manifest *manifest, module string, blockErr error) (*buildinfo.BuildInfo, error) {
	if !labib.buildFromSearchOnXrayBlock {
		return nil, blockErr
	}
	if manifest != nil {
		return labib.buildFromManifestFiles(tagFolder, manifest, module, blockErr)
	}
	return labib.buildFromTagFolder(tagFolder, module, blockErr)
}

// Create the build-info of a pushed manifest list (OCI index), e.g. an image built by Docker 29 with a provenance attestation.
// It holds list.manifest.json, and every manifest it references with its layers.
// As for a single manifest, a failure to find or verify the image is a warning and no build-info is created.
// An Xray policy that blocks reading the manifests is returned as an error, as for a single manifest.
func (labib *localAgentBuildInfoBuilder) buildFromFatManifest(tagFolderResults map[string]*utils.ResultItem, module string) (*buildinfo.BuildInfo, error) {
	builder := labib.buildInfoBuilder
	fatManifestResult := tagFolderResults[FatManifestJsonFile]
	fatManifest, candidateImages, reason, err := labib.searchFatManifestImages(tagFolderResults)
	if err == nil && reason == "" {
		reason, err = labib.verifyFatManifest(fatManifest, candidateImages)
	}
	if err != nil {
		if IsXrayDownloadBlockedError(err) && labib.commandType == Push && labib.buildFromSearchOnXrayBlock {
			return labib.buildFromPlatformFolder(tagFolderResults, module, err)
		}
		return nil, err
	}
	if reason != "" {
		log.Warn("Failed to collect build-info for image:'" + builder.image.name + "'. " + reason)
		return nil, nil
	}
	log.Debug("Found list.manifest.json with the following image manifests to create build-info:", candidateImages)
	return builder.createMultiPlatformBuildInfo(fatManifest, fatManifestResult, candidateImages, module)
}

// Read the manifest list and search the manifests it references.
// Returns the reason when the list can't be read, or when one of its manifests isn't in Artifactory.
// Returns an error only when an Xray policy blocks reading the list.
func (labib *localAgentBuildInfoBuilder) searchFatManifestImages(tagFolderResults map[string]*utils.ResultItem) (*FatManifest, map[string][]*utils.ResultItem, string, error) {
	builder := labib.buildInfoBuilder
	fatManifest, err := getFatManifest(tagFolderResults, builder.serviceManager, builder.repositoryDetails.key)
	if IsXrayDownloadBlockedError(err) {
		return nil, nil, "", err
	}
	if err != nil || fatManifest == nil {
		logDebugError(err)
		return nil, nil, "Couldn't read list.manifest.json from Artifactory", nil
	}
	candidateImages, err := searchFatManifestPlatformImages(tagFolderResults[FatManifestJsonFile], fatManifest, builder.serviceManager)
	if err != nil {
		logDebugError(err)
		return nil, nil, "Couldn't search the manifests of list.manifest.json in Artifactory", nil
	}
	// A missing manifest would give a module without artifacts, and promotion would copy only part of the image.
	for _, platformManifest := range fatManifest.Manifests {
		if findManifestJson(candidateImages[platformManifest.Digest]) == nil {
			return nil, nil, "Manifest " + platformManifest.Digest + " of list.manifest.json wasn't found in Artifactory", nil
		}
	}
	return fatManifest, candidateImages, "", nil
}

// Verify that the manifest list holds the local image: the manifest of the local platform must have the local image id
// as its config digest. Without a local image id, the config digest of that manifest is adopted, as for a single manifest.
// Returns the reason when the local image isn't verified, and an error only when an Xray policy blocks reading the manifest.
func (labib *localAgentBuildInfoBuilder) verifyFatManifest(fatManifest *FatManifest, candidateImages map[string][]*utils.ResultItem) (string, error) {
	builder := labib.buildInfoBuilder
	imageOs, imageArch, err := labib.containerManager.OsCompatibility(builder.image)
	if err != nil {
		logDebugError(err)
		return "Couldn't get the platform of the local image", nil
	}
	digest := searchManifestDigest(imageOs, imageArch, fatManifest.Manifests)
	if digest == "" {
		return "Platform " + imageOs + "/" + imageArch + " of the local image isn't in the pushed list.manifest.json", nil
	}
	var platformManifest *manifest
	err = downloadLayer(*findManifestJson(candidateImages[digest]), &platformManifest, builder.serviceManager, builder.repositoryDetails.key)
	if IsXrayDownloadBlockedError(err) {
		return "", err
	}
	if err != nil || platformManifest == nil {
		logDebugError(err)
		return "Couldn't download manifest " + digest + " from Artifactory", nil
	}
	if !labib.resolveAndVerifyManifest(platformManifest) {
		return "The config digest of manifest " + digest + " differs from the local image id. Hint, make sure the tag wasn't pushed again by someone else and rerun the command", nil
	}
	return "", nil
}

func findManifestJson(items []*utils.ResultItem) *utils.ResultItem {
	for _, item := range items {
		if item.Name == ManifestJsonFile {
			return item
		}
	}
	return nil
}

func logDebugError(err error) {
	if err != nil {
		log.Debug(err.Error())
	}
}

func (labib *localAgentBuildInfoBuilder) handleImageByDigest() (*buildinfo.BuildInfo, error) {
	log.Debug("Processing digest-based image pull for: " + labib.buildInfoBuilder.image.name)
	dockerImage := DockerImage{
		Image: labib.buildInfoBuilder.image.Name(),
	}
	dependencies, err := NewDockerDependenciesBuilder([]DockerImage{dockerImage}, labib.buildInfoBuilder.serviceManager).getDependencies()
	if err != nil {
		return nil, err
	}

	dockerImageTag, err := labib.buildInfoBuilder.image.GetImageShortNameWithTag()
	if err != nil {
		return nil, err
	}

	imageProperties := map[string]string{
		"docker.image.id":  labib.buildInfoBuilder.imageSha2,
		"docker.image.tag": labib.buildInfoBuilder.image.Name(),
	}

	buildInfo := &buildinfo.BuildInfo{Modules: []buildinfo.Module{{
		Id:           dockerImageTag,
		Type:         buildinfo.Docker,
		Properties:   imageProperties,
		Dependencies: dependencies,
	}}}
	return buildInfo, nil
}

// Search an image in Artifactory and validate its sha2 with local image.
// When Xray blocks reading manifest.json, returns the search results of its tag folder with the error.
func (labib *localAgentBuildInfoBuilder) searchImage() (map[string]*utils.ResultItem, *manifest, error) {
	longImageName, err := labib.buildInfoBuilder.image.GetImageLongNameWithTag()
	if err != nil {
		return nil, nil, err
	}
	imagePath := strings.Replace(longImageName, ":", "/", 1)
	manifestPathsCandidates := getManifestPaths(imagePath, labib.buildInfoBuilder.getSearchableRepo(), labib.commandType)
	log.Debug("Start searching for image manifest.json")
	for _, path := range manifestPathsCandidates {
		log.Debug(`Searching in:"` + path + `"`)
		resultMap, err := labib.search(path)
		if err != nil {
			return nil, nil, err
		}
		manifest, err := getManifest(resultMap, labib.buildInfoBuilder.serviceManager, labib.buildInfoBuilder.repositoryDetails.key)
		if err != nil {
			if IsXrayDownloadBlockedError(err) {
				// The tag folder holds manifest.json, but Xray blocks reading it. Return the folder to build from it.
				return resultMap, nil, err
			}
			return nil, nil, err
		}
		if manifest != nil && labib.resolveAndVerifyManifest(manifest) {
			return resultMap, manifest, nil
		}
		if manifest == nil && labib.commandType == Push && resultMap[FatManifestJsonFile] != nil {
			// The pushed tag is a manifest list. Its manifests are searched and verified by buildFromFatManifest.
			// It isn't verified here, so a stale list under an earlier path pattern would be used. Push writes one path only,
			// so this isn't expected.
			log.Debug("Found list.manifest.json (manifest list) for the pushed image")
			return resultMap, nil, nil
		}
	}
	return nil, nil, errorutils.CheckErrorf(imageNotFoundErrorMessage, labib.buildInfoBuilder.image.name)
}

// Search image layers in artifactory by the provided image path in artifactory.
// If fat-manifest is found, use it to find our image in Artifactory.
func (labib *localAgentBuildInfoBuilder) search(imagePathPattern string) (resultMap map[string]*utils.ResultItem, err error) {
	resultMap, err = performSearch(imagePathPattern, labib.buildInfoBuilder.serviceManager)
	if err != nil {
		log.Debug("Failed to search  marker layer. Error:", err.Error())
		return
	}
	// Validate there are no .marker layers.
	totalDownloaded, err := downloadMarkerLayersToRemoteCache(resultMap, labib.buildInfoBuilder)
	if err != nil {
		log.Debug("Failed to download marker layer. Error:", err.Error())
		return nil, err
	}
	if totalDownloaded > 0 {
		// Search again after .marker layer were downloaded.
		if resultMap, err = performSearch(imagePathPattern, labib.buildInfoBuilder.serviceManager); err != nil {
			log.Debug("Failed to research layers after download marker layers. Error:", err.Error())
			return
		}
	}
	// Check if search results contain multi-architecture images (fat-manifest).
	if searchResult, ok := resultMap["list.manifest.json"]; labib.commandType == Pull && ok {
		// In case of a fat-manifest, Artifactory will create two folders.
		// One folder named as the image tag, which contains the fat manifest.
		// The second folder, named as image's manifest digest, contains the image layers and the image's manifest.
		log.Debug("Found list.manifest.json (fat-manifest). Searching for the image manifest digest in list.manifest.json")
		var digest string
		digest, err = labib.getImageDigestFromFatManifest(*searchResult)
		if err == nil && digest != "" {
			// Remove tag from pattern, place the manifest digest instead.
			imagePathPattern = strings.Replace(imagePathPattern, "/*", "", 1)
			imagePathPattern = path.Join(imagePathPattern[:strings.LastIndex(imagePathPattern, "/")], strings.Replace(digest, ":", "__", 1), "*")
			// Retry search.
			return labib.search(imagePathPattern)
		}
		log.Debug("Couldn't find matching digest in list.manifest.json")
	}
	return resultMap, err
}

// resolveAndVerifyManifest verifies the Artifactory manifest against the
// locally-computed image id and — as a side effect — adopts the Artifactory
// manifest's Config.Digest into builder.imageSha2 when no local id is
// available (e.g. the caller opted into SkipDockerImageIdVerificationEnv on a
// push). Downstream code relies on builder.imageSha2 being populated for
// layer lookups, which is why this one function performs both the check and
// the resolution in a single pass.
//
// Returns true if the manifest should be accepted.
func (labib *localAgentBuildInfoBuilder) resolveAndVerifyManifest(imageManifest *manifest) bool {
	if labib.buildInfoBuilder.imageSha2 == "" {
		log.Debug("Local image id unavailable; adopting Artifactory manifest config digest for build-info: " + imageManifest.Config.Digest)
		labib.buildInfoBuilder.imageSha2 = imageManifest.Config.Digest
		return true
	}
	if imageManifest.Config.Digest != labib.buildInfoBuilder.imageSha2 {
		log.Debug(`Found incorrect manifest.json file. Expects digest "` + labib.buildInfoBuilder.imageSha2 + `" found "` + imageManifest.Config.Digest)
		return false
	}
	return true
}

func (labib *localAgentBuildInfoBuilder) getImageDigestFromFatManifest(fatManifest utils.ResultItem) (string, error) {
	var fatManifestContent *FatManifest
	if err := downloadLayer(fatManifest, &fatManifestContent, labib.buildInfoBuilder.serviceManager, labib.buildInfoBuilder.repositoryDetails.key); err != nil {
		log.Debug(`failed to unmarshal fat-manifest`)
		return "", err
	}
	imageOs, imageArch, err := labib.containerManager.OsCompatibility(labib.buildInfoBuilder.image)
	if err != nil {
		return "", err
	}
	return searchManifestDigest(imageOs, imageArch, fatManifestContent.Manifests), nil
}

// When a client tries to pull an image from a remote repository in Artifactory and the client has some the layers cached locally on the disk,
// then Artifactory will not download these layers into the remote repository cache. Instead, it will mark the layer artifacts with .marker suffix files in the remote cache.
// This function download all the marker layers into the remote cache repository.
func downloadMarkerLayersToRemoteCache(resultMap map[string]*utils.ResultItem, builder *buildInfoBuilder) (int, error) {
	if !builder.repositoryDetails.isRemote || len(resultMap) == 0 {
		return 0, nil
	}
	totalDownloaded := 0
	remoteRepo := builder.repositoryDetails.key
	imageName, err := builder.image.GetImageShortName()
	if err != nil {
		return 0, err
	}
	clientDetails := builder.serviceManager.GetConfig().GetServiceDetails().CreateHttpClientDetails()
	// Search for marker layers
	for _, layerData := range resultMap {
		if strings.HasSuffix(layerData.Name, markerLayerSuffix) {
			log.Debug(fmt.Sprintf("Downloading %s layer into remote repository cache...", layerData.Name))
			baseUrl := builder.serviceManager.GetConfig().GetServiceDetails().GetUrl()
			endpoint := "api/docker/" + remoteRepo + "/v2/" + imageName + "/blobs/" + toNoneMarkerLayer(layerData.Name)
			resp, body, err := builder.serviceManager.Client().SendHead(baseUrl+endpoint, &clientDetails)
			if err != nil {
				log.Debug("Failed to download marker layer. Error:", err.Error())
				return totalDownloaded, err
			}
			if err = errorutils.CheckResponseStatusWithBody(resp, body, http.StatusOK); err != nil {
				log.Debug("Failed to download marker layer. HTTP stats code:", resp.StatusCode)
				return totalDownloaded, err
			}
			totalDownloaded++
		}
	}
	return totalDownloaded, nil
}

func handleForeignLayer(layerMediaType, layerFileName string) error {
	// Allow missing layer to be of a foreign type.
	if layerMediaType == foreignLayerMediaType {
		log.Info(fmt.Sprintf("Foreign layer: %s is missing in Artifactory and therefore will not be added to the build-info.", layerFileName))
		return nil
	}
	return errorutils.CheckErrorf("Could not find layer: %s in Artifactory", layerFileName)
}
