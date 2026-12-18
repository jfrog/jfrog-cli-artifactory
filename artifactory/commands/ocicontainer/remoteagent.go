package ocicontainer

import (
	"fmt"
	"path"
	"strings"

	buildinfo "github.com/jfrog/build-info-go/entities"
	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/jfrog/jfrog-client-go/utils/errorutils"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// Build-info builder for remote agents tools such as: Kaniko, OpenShift CLI (oc), or buildx.
type RemoteAgentBuildInfoBuilder struct {
	buildInfoBuilder *buildInfoBuilder
	manifestSha2     string
}

func NewRemoteAgentBuildInfoBuilder(image *Image, repository, buildName, buildNumber, project string, serviceManager artifactory.ArtifactoryServicesManager, manifestSha256 string, workingDirectory string) (*RemoteAgentBuildInfoBuilder, error) {
	builder, err := newBuildInfoBuilder(image, repository, buildName, buildNumber, project, serviceManager, workingDirectory)
	return &RemoteAgentBuildInfoBuilder{
		buildInfoBuilder: builder,
		manifestSha2:     manifestSha256,
	}, err
}

func (rabib *RemoteAgentBuildInfoBuilder) GetLayers() *[]utils.ResultItem {
	return &rabib.buildInfoBuilder.imageLayers
}

func (rabib *RemoteAgentBuildInfoBuilder) Build(module string) (*buildinfo.BuildInfo, error) {
	// Search for and image in Artifactory.
	results, err := rabib.searchImage()
	if err != nil {
		return nil, err
	}
	// The tag may point to another image than the one requested, for example a floating tag that was moved.
	// Verify the manifest found by tag, and search by the digest when it doesn't match.
	var imageManifest *manifest
	if results["manifest.json"] != nil {
		if results, imageManifest, err = rabib.verifyTagSearchResults(results); err != nil {
			return nil, err
		}
	}
	// Create build-info based on image manifest.
	if results["manifest.json"] != nil {
		searchResults, manifest, err := rabib.handleManifest(results, imageManifest)
		if err != nil {
			return nil, err
		}
		return rabib.buildInfoBuilder.createBuildInfo(Push, manifest, searchResults, module)
	}
	// Create build-info based on image fat-manifest.
	multiPlatformImages, fatManifestDetails, fatManifest, err := rabib.handleFatManifestImage(results)
	if err != nil {
		return nil, err
	}
	return rabib.buildInfoBuilder.createMultiPlatformBuildInfo(fatManifest, fatManifestDetails, multiPlatformImages, module)
}

// verifyTagSearchResults checks that the manifest.json found by tag belongs to the requested image.
// If it doesn't, it searches by the requested digest and returns those results instead. The returned manifest is
// the downloaded manifest.json when the tag results are kept, or nil when they were replaced.
func (rabib *RemoteAgentBuildInfoBuilder) verifyTagSearchResults(results map[string]*utils.ResultItem) (map[string]*utils.ResultItem, *manifest, error) {
	manifestItem := results["manifest.json"]
	imageManifest, err := getManifest(results, rabib.buildInfoBuilder.serviceManager, rabib.buildInfoBuilder.repositoryDetails.key)
	if err != nil {
		return nil, nil, err
	}
	if rabib.isVerifiedManifest(manifestItem, imageManifest) {
		return results, imageManifest, nil
	}
	foundDigest := manifestItem.GetProperty("docker.manifest.digest")
	log.Warn(fmt.Sprintf("Manifest digest mismatch detected. Expected digest: %s, digest found by tag: %s. Searching for the image by its digest...", rabib.manifestSha2, foundDigest))
	shaResults, err := rabib.searchImageBySha()
	if err != nil {
		return nil, nil, err
	}
	if shaResults == nil {
		return nil, nil, errorutils.CheckErrorf(`found incorrect manifest.json file for image "%s": expected digest "%s", found "%s". No image with digest "%s" was found in Artifactory either`,
			rabib.buildInfoBuilder.image.name, rabib.manifestSha2, foundDigest, rabib.manifestSha2)
	}
	return shaResults, nil, nil
}

// Search for image manifest and layers in Artifactory.
// imageManifest is the already downloaded manifest.json of resultMap, or nil to download it.
func (rabib *RemoteAgentBuildInfoBuilder) handleManifest(resultMap map[string]*utils.ResultItem, imageManifest *manifest) (map[string]*utils.ResultItem, *manifest, error) {
	if _, ok := resultMap["manifest.json"]; ok {
		manifest := imageManifest
		if manifest == nil {
			var err error
			if manifest, err = getManifest(resultMap, rabib.buildInfoBuilder.serviceManager, rabib.buildInfoBuilder.repositoryDetails.key); err != nil {
				return nil, nil, err
			}
		}
		if manifest == nil {
			return nil, nil, errorutils.CheckErrorf(`couldn't read image "%s" manifest from Artifactory`, rabib.buildInfoBuilder.image.name)
		}
		// Manifest may hold 'empty layers'. As a result, promotion will fail to promote the same layer more than once.
		rabib.buildInfoBuilder.imageSha2 = manifest.Config.Digest
		log.Debug("Found manifest.json. Proceeding to create build-info.")
		return resultMap, manifest, nil
	}
	return nil, nil, errorutils.CheckErrorf(`couldn't find image "%s" manifest in Artifactory`, rabib.buildInfoBuilder.image.name)
}

func (rabib *RemoteAgentBuildInfoBuilder) handleFatManifestImage(results map[string]*utils.ResultItem) (map[string][]*utils.ResultItem, *utils.ResultItem, *FatManifest, error) {
	if fatManifestResult, ok := results["list.manifest.json"]; ok {
		log.Debug("Found list.manifest.json. Proceeding to create build-info.")
		fatManifest, err := getFatManifest(results, rabib.buildInfoBuilder.serviceManager, rabib.buildInfoBuilder.repositoryDetails.key)
		if err != nil {
			return nil, nil, nil, err
		}
		multiPlatformImages, err := searchFatManifestPlatformImages(fatManifestResult, fatManifest, rabib.buildInfoBuilder.serviceManager)
		return multiPlatformImages, fatManifestResult, fatManifest, err
	}
	return nil, nil, nil, errorutils.CheckErrorf(`couldn't find image "%s" fat manifest in Artifactory`, rabib.buildInfoBuilder.image.name)
}

// Search image manifest or fat-manifest of and image.
func (rabib *RemoteAgentBuildInfoBuilder) searchImage() (resultMap map[string]*utils.ResultItem, err error) {
	longImageName, err := rabib.buildInfoBuilder.image.GetImageLongNameWithTag()
	if err != nil {
		return nil, err
	}
	imagePath := strings.Replace(longImageName, ":", "/", 1)

	// Search image's manifest.
	manifestPathsCandidates := getManifestPaths(imagePath, rabib.buildInfoBuilder.getSearchableRepo(), Push)
	log.Debug("Start searching for image manifest.json")

	// First try standard tag-based search
	for _, path := range manifestPathsCandidates {
		log.Debug(`Searching in:"` + path + `"`)
		resultMap, err = performSearch(path, rabib.buildInfoBuilder.serviceManager)
		if err != nil {
			return nil, err
		}
		if resultMap == nil {
			continue
		}
		if resultMap["list.manifest.json"] != nil || resultMap["manifest.json"] != nil {
			return resultMap, nil
		}
	}

	// If tag-based search failed and we have a SHA, try SHA-based search
	log.Debug("Tag-based search failed.")
	if resultMap, err = rabib.searchImageBySha(); err != nil || resultMap != nil {
		return resultMap, err
	}
	return nil, errorutils.CheckErrorf(imageNotFoundErrorMessage, rabib.buildInfoBuilder.image.name)
}

// searchImageBySha searches for the image in its digest folder (sha256__<digest>).
// It returns nil results, and no error, when there is no digest or no image is found there.
func (rabib *RemoteAgentBuildInfoBuilder) searchImageBySha() (map[string]*utils.ResultItem, error) {
	if rabib.manifestSha2 == "" {
		return nil, nil
	}
	longImageName, err := rabib.buildInfoBuilder.image.GetImageLongNameWithTag()
	if err != nil {
		return nil, err
	}
	imagePath := strings.Replace(longImageName, ":", "/", 1)
	for _, shaSearchPath := range getManifestShaPaths(imagePath, rabib.buildInfoBuilder.getSearchableRepo(), rabib.manifestSha2) {
		log.Debug(`Searching by SHA in:"` + shaSearchPath + `"`)
		resultMap, err := performSearch(shaSearchPath, rabib.buildInfoBuilder.serviceManager)
		if err != nil {
			return nil, err
		}
		if resultMap["list.manifest.json"] != nil || resultMap["manifest.json"] != nil {
			log.Info("Found image by SHA digest in repository")
			return resultMap, nil
		}
	}
	return nil, nil
}

// getManifestShaPaths returns the search patterns of the image's digest folder (sha256__<digest>), for the same
// repository layouts as getManifestPaths: the image folder with the tag replaced by the digest folder.
func getManifestShaPaths(imagePath, repo, digest string) []string {
	var paths []string
	for _, tagPath := range getManifestPaths(imagePath, repo, Push) {
		// tagPath is <image folder>/<tag>/*
		paths = append(paths, path.Join(path.Dir(path.Dir(tagPath)), digestToLayer(digest), "*"))
	}
	return paths
}

// isVerifiedManifest reports whether the manifest found in Artifactory belongs to the requested image.
// The requested digest is either the manifest digest (build-docker-create, oc start-build) or the image ID, which is the
// config digest (docker push --validate-sha), so both are accepted. With no requested digest there is nothing to verify.
func (rabib *RemoteAgentBuildInfoBuilder) isVerifiedManifest(manifestItem *utils.ResultItem, imageManifest *manifest) bool {
	if rabib.manifestSha2 == "" {
		return true
	}
	if manifestItem.GetProperty("docker.manifest.digest") == rabib.manifestSha2 {
		return true
	}
	return imageManifest != nil && imageManifest.Config.Digest == rabib.manifestSha2
}
