package container

import (
	"fmt"
	"path"
	"strings"

	containerutils "github.com/jfrog/jfrog-cli-artifactory/artifactory/commands/ocicontainer"
	commandsutils "github.com/jfrog/jfrog-cli-core/v2/artifactory/commands/utils"
	"github.com/jfrog/jfrog-cli-core/v2/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/common/build"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	servicesutils "github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	clientutils "github.com/jfrog/jfrog-client-go/utils"
	"github.com/jfrog/jfrog-client-go/utils/errorutils"
	"github.com/jfrog/jfrog-client-go/utils/io/content"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

type PushCommand struct {
	ContainerCommand
	threads         int
	detailedSummary bool
	// When an Xray policy blocks reading the pushed image from Artifactory, warn and skip build-info collection
	// instead of failing the command.
	skipBuildInfoOnXrayBlock bool
	result                   *commandsutils.Result
}

// The flag of 'jf docker push' that sets skipBuildInfoOnXrayBlock.
const SkipBuildInfoOnXrayBlockFlag = "skip-build-info-on-xray-block"

func NewPushCommand(containerManagerType containerutils.ContainerManagerType) *PushCommand {
	return &PushCommand{
		ContainerCommand: ContainerCommand{
			containerManagerType: containerManagerType,
		},
	}
}

func (pc *PushCommand) Threads() int {
	return pc.threads
}

func (pc *PushCommand) SetThreads(threads int) *PushCommand {
	pc.threads = threads
	return pc
}

func (pc *PushCommand) SetDetailedSummary(detailedSummary bool) *PushCommand {
	pc.detailedSummary = detailedSummary
	return pc
}

func (pc *PushCommand) IsDetailedSummary() bool {
	return pc.detailedSummary
}

func (pc *PushCommand) SetValidateSha(validateSha bool) *PushCommand {
	pc.ContainerCommandBase.SetValidateSha(validateSha)
	return pc
}

func (pc *PushCommand) IsValidateSha() bool {
	return pc.ContainerCommandBase.IsValidateSha()
}

func (pc *PushCommand) SetSkipBuildInfoOnXrayBlock(skip bool) *PushCommand {
	pc.skipBuildInfoOnXrayBlock = skip
	return pc
}

func (pc *PushCommand) IsSkipBuildInfoOnXrayBlock() bool {
	return pc.skipBuildInfoOnXrayBlock
}

// Handle an error of the build-info collection after the image was pushed.
// An Xray policy can block reading the pushed image (HTTP 403), for example "Block download of unscanned artifacts" right after the push.
// With skipBuildInfoOnXrayBlock, this is a warning and the command succeeds without build-info. Without it, the error says so.
// Returns nil when the command should end successfully, and the other errors unchanged.
func (pc *PushCommand) handleBuildInfoError(err error) error {
	if !containerutils.IsXrayDownloadBlockedError(err) {
		return err
	}
	if pc.skipBuildInfoOnXrayBlock {
		log.Warn(fmt.Sprintf("The image '%s' was pushed, but an Xray policy blocks reading it from Artifactory (HTTP 403), "+
			"so its build-info can't be collected. Skipping build-info collection.", pc.ImageTag()))
		log.Debug(err.Error())
		if pc.IsDetailedSummary() && pc.result == nil {
			// The detailed summary lists no layers, as when no layers are found. The callers print the result, so it must be set.
			return pc.layersMapToFileTransferDetails("", &[]servicesutils.ResultItem{})
		}
		return nil
	}
	return errorutils.CheckError(fmt.Errorf("the image '%s' was pushed, but an Xray policy blocks reading it from Artifactory, "+
		"so its build-info can't be collected. To push without build-info in this case, add --%s. %w",
		pc.ImageTag(), SkipBuildInfoOnXrayBlockFlag, err))
}

func (pc *PushCommand) Result() *commandsutils.Result {
	return pc.result
}

func (pc *PushCommand) SetResult(result *commandsutils.Result) *PushCommand {
	pc.result = result
	return pc
}

func (pc *PushCommand) Run() error {
	if err := pc.init(); err != nil {
		return err
	}
	if pc.containerManagerType == containerutils.DockerClient {
		err := containerutils.ValidateClientApiVersion()
		if err != nil {
			return err
		}
	}
	serverDetails, err := pc.ServerDetails()
	if errorutils.CheckError(err) != nil {
		return err
	}
	// Perform login
	if err := pc.PerformLogin(serverDetails, pc.containerManagerType); err != nil {
		return err
	}
	// Perform push.
	cm := containerutils.NewManager(pc.containerManagerType)
	err = cm.RunNativeCmd(pc.cmdParams)
	if err != nil {
		return err
	}

	toCollect, err := pc.buildConfiguration.IsCollectBuildInfo()
	if err != nil {
		return err
	}
	if !toCollect && !pc.IsDetailedSummary() {
		return nil
	}
	buildName, err := pc.buildConfiguration.GetBuildName()
	if err != nil {
		return err
	}
	buildNumber, err := pc.buildConfiguration.GetBuildNumber()
	if err != nil {
		return err
	}
	serviceManager, err := utils.CreateServiceManagerWithThreads(serverDetails, false, pc.threads, -1, 0)
	if err != nil {
		return err
	}
	if !toCollect && pc.IsDetailedSummary() {
		repo, err := pc.GetRepo()
		if err != nil {
			return err
		}
		var imageSha256 string
		if pc.IsValidateSha() {
			log.Info("Performing SHA-based validation for Docker push...")
			imageSha256, err = cm.Id(pc.image, containerutils.Push)
			if err != nil {
				return err
			}
			log.Debug("Using image SHA256 for validation: " + imageSha256)
		}
		layers, err := containerutils.SearchLayersForDetailedSummary(pc.image, repo, serviceManager, imageSha256)
		if err != nil {
			return errorutils.CheckError(fmt.Errorf("failed to search layers for detailed summary: %w", err))
		}
		return pc.layersMapToFileTransferDetails(serverDetails.ArtifactoryUrl, layers)
	}

	repo, err := pc.GetRepo()
	if err != nil {
		if !toCollect && strings.Contains(err.Error(), "Artifactory response:  403") {
			return nil
		}
		return err
	}

	// If SHA validation is enabled, log it
	if pc.IsValidateSha() {
		log.Info("Performing SHA-based validation for Docker push...")
		// Get image SHA from the container manager
		imageSha256, err := cm.Id(pc.image, containerutils.Push)
		if err != nil {
			return err
		}
		log.Debug("Using image SHA256 for validation: " + imageSha256)

		// Use RemoteAgentBuildInfoBuilder for SHA-based validation
		remoteBuilder, err := containerutils.NewRemoteAgentBuildInfoBuilder(pc.image, repo, buildName, buildNumber, pc.BuildConfiguration().GetProject(), serviceManager, imageSha256, pc.workingDirectory)
		if err != nil {
			return err
		}

		if toCollect {
			if err := build.SaveBuildGeneralDetails(buildName, buildNumber, pc.buildConfiguration.GetProject()); err != nil {
				return err
			}
			buildInfoModule, err := remoteBuilder.Build(pc.BuildConfiguration().GetModule())
			if err != nil {
				return pc.handleBuildInfoError(err)
			}
			if buildInfoModule == nil {
				return errorutils.CheckError(fmt.Errorf("failed to create build info module: module is nil"))
			}
			if err = build.SaveBuildInfo(buildName, buildNumber, pc.BuildConfiguration().GetProject(), buildInfoModule); err != nil {
				return errorutils.CheckError(fmt.Errorf("failed to save build info: %w", err))
			}
		}

		if pc.IsDetailedSummary() {
			if !toCollect {
				// No build info collection triggered yet, build it now for the summary
				if _, err = remoteBuilder.Build(""); err != nil {
					if containerutils.IsXrayDownloadBlockedError(err) {
						return pc.handleBuildInfoError(err)
					}
					return errorutils.CheckError(fmt.Errorf("failed to build summary info: %w", err))
				}
			}
			return pc.layersMapToFileTransferDetails(serverDetails.ArtifactoryUrl, remoteBuilder.GetLayers())
		}
		return nil
	}

	// Standard path: use LocalAgentBuildInfoBuilder for tag-based validation
	builder, err := containerutils.NewLocalAgentBuildInfoBuilder(pc.image, repo, buildName, buildNumber, pc.BuildConfiguration().GetProject(), serviceManager, containerutils.Push, cm, pc.workingDirectory)
	if err != nil {
		return err
	}
	// When an Xray policy blocks reading the pushed manifest, and the build-info isn't skipped on an Xray block, create it
	// from Artifactory search results. When the image files can't be told for sure, handleBuildInfoError handles the block.
	builder.SetBuildFromSearchOnXrayBlock(!pc.skipBuildInfoOnXrayBlock)

	if toCollect {
		if err := build.SaveBuildGeneralDetails(buildName, buildNumber, pc.buildConfiguration.GetProject()); err != nil {
			return err
		}
		buildInfoModule, err := builder.Build(pc.BuildConfiguration().GetModule())
		if err != nil {
			return pc.handleBuildInfoError(err)
		}
		if buildInfoModule == nil {
			return nil
		}
		if err = build.SaveBuildInfo(buildName, buildNumber, pc.BuildConfiguration().GetProject(), buildInfoModule); err != nil {
			return err
		}
	}

	if pc.IsDetailedSummary() {
		if !toCollect {
			// The build-info collection hasn't been triggered at this point, and we do need it for handling the detailed summary.
			// We are therefore skipping setting image build name/number props before running build-info collection.
			builder.SetSkipTaggingLayers(true)
			_, err = builder.Build("")
			if err != nil {
				return pc.handleBuildInfoError(err)
			}
		}
		return pc.layersMapToFileTransferDetails(serverDetails.ArtifactoryUrl, builder.GetLayers())
	}

	return nil
}

// Return the layer's sha256 property, or its sha256 checksum if the layer was searched without properties.
func getLayerSha256(layer servicesutils.ResultItem) string {
	if sha256 := layer.GetProperty("sha256"); sha256 != "" {
		return sha256
	}
	return layer.Sha256
}

func (pc *PushCommand) layersMapToFileTransferDetails(artifactoryUrl string, layers *[]servicesutils.ResultItem) error {
	var details []clientutils.FileTransferDetails
	for _, layer := range *layers {
		details = append(details, clientutils.FileTransferDetails{TargetPath: path.Join(layer.Repo, layer.Path, layer.Name), RtUrl: artifactoryUrl, Sha256: getLayerSha256(layer)})
	}
	tempFile, err := clientutils.SaveFileTransferDetailsInTempFile(&details)
	if err != nil {
		return err
	}
	result := new(commandsutils.Result)
	result.SetReader(content.NewContentReader(tempFile, "files"))
	result.SetSuccessCount(len(details))
	pc.SetResult(result)
	return nil
}

func (pc *PushCommand) CommandName() string {
	return "rt_docker_push"
}

func (pc *PushCommand) ServerDetails() (*config.ServerDetails, error) {
	return pc.serverDetails, nil
}

// Backward compatibility: If --validate-sha is not set, the legacy tag-based validation path is used, ensuring no change for existing users.
