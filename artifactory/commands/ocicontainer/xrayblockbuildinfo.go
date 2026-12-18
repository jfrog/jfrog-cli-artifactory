package ocicontainer

import (
	"fmt"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"

	buildinfo "github.com/jfrog/build-info-go/entities"
	artUtils "github.com/jfrog/jfrog-cli-artifactory/artifactory/utils"
	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// BuildInfoOnXrayBlockEnv is a temporary opt-in. When an Xray policy blocks reading the manifest of a pushed image,
// 'docker push' creates the build-info from Artifactory search results, instead of skipping the build-info or failing.
// Once the e2e tests pass with it, this becomes the default and the variable is removed.
const BuildInfoOnXrayBlockEnv = "JFROG_CLI_DOCKER_BUILD_INFO_ON_XRAY_BLOCK"

func isBuildInfoOnXrayBlockEnabled() bool {
	enabled, _ := strconv.ParseBool(os.Getenv(BuildInfoOnXrayBlockEnv))
	return enabled
}

// Building the build-info from search results.
//
// Xray blocks downloading the manifests of the image, but not searching Artifactory. The search results hold the sha1,
// md5 and sha256 of every file. Without the manifests, the files of the local image are told by facts that are the same
// for any container manager and image store: the local image config digest (builder.imageSha2), and the id and layer
// diff ids from 'image inspect'.
//
// The base image layers are the first layers of the manifest. Without it they can't be told apart, so the build-info
// holds the image files as artifacts only, without dependencies.
// When the image files can't be told for sure, blockErr is returned, so the caller handles the block as without the opt-in.

// Create the build-info of a pushed single manifest image, from the search results of its tag folder.
func (labib *localAgentBuildInfoBuilder) buildFromTagFolder(tagFolder map[string]*utils.ResultItem, module string, blockErr error) (*buildinfo.BuildInfo, error) {
	builder := labib.buildInfoBuilder
	imageFiles, reason := labib.getTagFolderImageFiles(tagFolder)
	if reason != "" {
		log.Debug("Couldn't create the build-info from the search results of the tag folder: " + reason)
		return nil, blockErr
	}
	module, err := labib.getModuleId(module)
	if err != nil {
		return nil, err
	}
	labib.warnBuildInfoFromSearch()
	builder.imageLayers = imageFiles
	if err = labib.setBuildPropertiesUnlessSkipped(); err != nil {
		return nil, err
	}
	return &buildinfo.BuildInfo{Modules: []buildinfo.Module{{
		Id:   module,
		Type: buildinfo.Docker,
		Properties: map[string]string{
			"docker.image.id":  builder.imageSha2,
			"docker.image.tag": builder.image.Name(),
		},
		Artifacts: toImageArtifacts(imageFiles),
	}}}, nil
}

// Create the build-info of a pushed manifest list (OCI index), from search results.
// The tag folder holds list.manifest.json, and the image of the local platform is in a sibling folder named after its
// manifest digest. Attestation manifests are referenced only by list.manifest.json, so they aren't in the build-info.
func (labib *localAgentBuildInfoBuilder) buildFromPlatformFolder(tagFolder map[string]*utils.ResultItem, module string, blockErr error) (*buildinfo.BuildInfo, error) {
	builder := labib.buildInfoBuilder
	listItem, imageFiles, reason := labib.getPlatformImageFiles(tagFolder)
	if reason != "" {
		log.Debug("Couldn't create the build-info from the search results of the manifest list: " + reason)
		return nil, blockErr
	}
	imageOs, imageArch, err := labib.containerManager.OsCompatibility(builder.image)
	if err != nil {
		log.Debug("Couldn't create the build-info from the search results of the manifest list: couldn't get the platform of the local image: " + err.Error())
		return nil, blockErr
	}
	module, err = labib.getModuleId(module)
	if err != nil {
		return nil, err
	}
	imageLongNameWithoutRepo, err := builder.image.GetImageLongNameWithoutRepoWithTag()
	if err != nil {
		return nil, err
	}
	labib.warnBuildInfoFromSearch()
	builder.imageLayers = append([]utils.ResultItem{*listItem}, imageFiles...)
	if err = labib.setBuildPropertiesUnlessSkipped(); err != nil {
		return nil, err
	}
	return &buildinfo.BuildInfo{Modules: []buildinfo.Module{
		{
			Id:         module,
			Type:       buildinfo.Docker,
			Properties: map[string]string{"docker.image.tag": builder.image.Name()},
			Artifacts:  []buildinfo.Artifact{getFatManifestArtifact(listItem)},
		},
		{
			Id:        getModuleIdByManifest(ManifestDetails{Platform: Platform{Os: imageOs, Architecture: imageArch}}, module),
			Type:      buildinfo.Docker,
			Artifacts: toImageArtifacts(imageFiles),
			Parent:    imageLongNameWithoutRepo,
		},
	}}, nil
}

// Return the files of the local image in its tag folder: manifest.json, the config, and the layers sorted by name.
// Artifactory keeps in a tag folder the blobs of earlier pushes of the tag, which getImageFiles detects.
// Returns the reason when they can't be told for sure.
func (labib *localAgentBuildInfoBuilder) getTagFolderImageFiles(tagFolder map[string]*utils.ResultItem) ([]utils.ResultItem, string) {
	if labib.buildInfoBuilder.imageSha2 == "" {
		return nil, "the local image id is unknown, so the image config can't be told"
	}
	localImage, err := labib.containerManager.Inspect(labib.buildInfoBuilder.image)
	if err != nil {
		return nil, err.Error()
	}
	return getImageFiles(tagFolder, labib.buildInfoBuilder.imageSha2, localImage.LayerDiffIds)
}

// Return list.manifest.json of the tag folder, and the files of the local image in its platform folder.
// Returns the reason when they can't be told for sure.
func (labib *localAgentBuildInfoBuilder) getPlatformImageFiles(tagFolder map[string]*utils.ResultItem) (*utils.ResultItem, []utils.ResultItem, string) {
	builder := labib.buildInfoBuilder
	if builder.imageSha2 == "" {
		return nil, nil, "the local image id is unknown, so the image config can't be told"
	}
	listItem := tagFolder[FatManifestJsonFile]
	if listItem == nil {
		return nil, nil, FatManifestJsonFile + " isn't in the tag folder"
	}
	localImage, err := labib.containerManager.Inspect(builder.image)
	if err != nil {
		return nil, nil, err.Error()
	}
	// Only Docker's containerd image store pushes a manifest list, and there the image id is the digest of the index.
	if sha256Prefix+listItem.Sha256 != localImage.Id {
		return nil, nil, fmt.Sprintf("%s in the tag folder (sha256:%s) isn't the local image index %s. The tag may have been pushed again by someone else", FatManifestJsonFile, listItem.Sha256, localImage.Id)
	}
	// The platform folder is named after the digest of its manifest, so it holds only the blobs of that manifest.
	folders, err := searchFoldersHoldingFile(listItem.Repo, path.Dir(listItem.Path), digestToLayer(builder.imageSha2), builder.serviceManager)
	if err != nil {
		return nil, nil, err.Error()
	}
	if len(folders) != 1 {
		return nil, nil, fmt.Sprintf("%d manifest folders hold the local image config %s, instead of 1", len(folders), builder.imageSha2)
	}
	items, err := searchArtifactoryForFilesByPath(listItem.Repo, folders, builder.serviceManager)
	if err != nil {
		return nil, nil, err.Error()
	}
	platformFolder := make(map[string]*utils.ResultItem, len(items))
	for i := range items {
		platformFolder[items[i].Name] = &items[i]
	}
	imageFiles, reason := getImageFiles(platformFolder, builder.imageSha2, localImage.LayerDiffIds)
	return listItem, imageFiles, reason
}

// Return the files of an image in a manifest folder: manifest.json, the config, and the layers sorted by name.
// The folder must hold the image config, and exactly as many blobs as the image: the config and one blob for each
// distinct layer. Every blob in it is then of the image. Returns the reason when it doesn't.
func getImageFiles(folder map[string]*utils.ResultItem, configDigest string, layerDiffIds []string) ([]utils.ResultItem, string) {
	manifestItem := folder[ManifestJsonFile]
	if manifestItem == nil {
		return nil, ManifestJsonFile + " isn't in the folder"
	}
	configName := digestToLayer(configDigest)
	configItem := folder[configName]
	if configItem == nil {
		return nil, "the local image config " + configDigest + " isn't in the folder. The tag may have been pushed again by someone else"
	}
	// The registry stores a layer that the image holds twice only once.
	distinctDiffIds := make(map[string]struct{}, len(layerDiffIds))
	for _, diffId := range layerDiffIds {
		distinctDiffIds[diffId] = struct{}{}
	}
	var layers []utils.ResultItem
	for name, item := range folder {
		if name == ManifestJsonFile || name == configName {
			continue
		}
		// A blob (config or layer) is named sha256__<hex>.
		if !strings.HasPrefix(name, sha256RemoteFormat) {
			return nil, "the folder holds an unexpected file " + name
		}
		layers = append(layers, *item)
	}
	if len(layers) != len(distinctDiffIds) {
		return nil, fmt.Sprintf("the folder holds %d layers, but the local image has %d. It may hold layers of an earlier push of the tag", len(layers), len(distinctDiffIds))
	}
	sort.Slice(layers, func(i, j int) bool { return layers[i].Name < layers[j].Name })
	return append([]utils.ResultItem{*manifestItem, *configItem}, layers...), ""
}

// Return the manifest folders under imageRoot that hold a file with the given name.
// Local repositories name them 'sha256:<hex>' and remote cache repositories 'sha256__<hex>'.
func searchFoldersHoldingFile(repo, imageRoot, name string, serviceManager artifactory.ArtifactoryServicesManager) ([]string, error) {
	query := fmt.Sprintf(`items.find({"$and":[{"repo":%s},{"name":%s},{"$or":[{"path":{"$match":%s}},{"path":{"$match":%s}}]}]}).include("repo","path","name")`,
		toAqlString(repo), toAqlString(name), toAqlString(path.Join(imageRoot, sha256Prefix+"*")), toAqlString(path.Join(imageRoot, sha256RemoteFormat+"*")))
	results, err := artUtils.ExecuteAqlQuery(serviceManager, query)
	if err != nil {
		return nil, fmt.Errorf("failed to search the manifest folders that hold %s: %w", name, err)
	}
	folders := make([]string, 0, len(results))
	for _, result := range results {
		folders = append(folders, result.Path)
	}
	return folders, nil
}

// Return the image files as artifacts. The first file is manifest.json.
func toImageArtifacts(imageFiles []utils.ResultItem) []buildinfo.Artifact {
	artifacts := []buildinfo.Artifact{getManifestArtifact(&imageFiles[0])}
	for i := 1; i < len(imageFiles); i++ {
		artifacts = append(artifacts, imageFiles[i].ToArtifact())
	}
	return artifacts
}

func (labib *localAgentBuildInfoBuilder) getModuleId(module string) (string, error) {
	if module != "" {
		return module, nil
	}
	return labib.buildInfoBuilder.image.GetImageShortNameWithTag()
}

func (labib *localAgentBuildInfoBuilder) setBuildPropertiesUnlessSkipped() error {
	builder := labib.buildInfoBuilder
	if builder.skipTaggingLayers {
		return nil
	}
	return setBuildProperties(builder.workingDirectory, builder.buildName, builder.buildNumber, builder.project, builder.imageLayers, builder.serviceManager, builder.repositoryDetails.key, &builder.repositoryDetails)
}

func (labib *localAgentBuildInfoBuilder) warnBuildInfoFromSearch() {
	log.Warn(fmt.Sprintf("An Xray policy blocks reading the manifest of the image '%s' from Artifactory. "+
		"Its build-info is created from the Artifactory search results, without dependencies.", labib.buildInfoBuilder.image.Name()))
}
