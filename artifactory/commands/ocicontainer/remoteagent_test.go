package ocicontainer

import (
	"io"
	"strings"
	"testing"

	buildinfo "github.com/jfrog/build-info-go/entities"

	artCliUtils "github.com/jfrog/jfrog-cli-artifactory/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/common/build"
	"github.com/jfrog/jfrog-client-go/artifactory/services"
	"github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/jfrog/jfrog-client-go/utils/io/content"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	staleManifestDigest = "sha256:" + strings.Repeat("1", 64)
	staleConfigDigest   = "sha256:" + strings.Repeat("2", 64)
	newManifestDigest   = "sha256:" + strings.Repeat("3", 64)
	newConfigDigest     = "sha256:" + strings.Repeat("4", 64)
)

const (
	remoteAgentTagPattern = "docker-local/app/1/*"
	remoteAgentTagFolder  = "app/1"
)

// fakeRemoteAgentManager answers folder searches by pattern and file downloads by path,
// and records the searched patterns and the files that get the build properties.
type fakeRemoteAgentManager struct {
	fakeAqlManager
	folders        map[string][]utils.ResultItem
	files          map[string]string
	searchPatterns []string
	taggedFiles    []string
}

func (f *fakeRemoteAgentManager) SearchFiles(params services.SearchParams) (*content.ContentReader, error) {
	f.searchPatterns = append(f.searchPatterns, params.Pattern)
	filePath, err := artCliUtils.WriteResultItemsToFile(f.folders[params.Pattern])
	if err != nil {
		return nil, err
	}
	return content.NewContentReader(filePath, content.DefaultKey), nil
}

func (f *fakeRemoteAgentManager) ReadRemoteFile(readPath string) (io.ReadCloser, error) {
	fileContent, ok := f.files[readPath]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	return io.NopCloser(strings.NewReader(fileContent)), nil
}

func (f *fakeRemoteAgentManager) SetProps(params services.PropsParams) (int, error) {
	for item := new(utils.ResultItem); params.Reader.NextRecord(item) == nil; item = new(utils.ResultItem) {
		f.taggedFiles = append(f.taggedFiles, item.Path+"/"+item.Name)
	}
	return len(f.taggedFiles), params.Reader.GetError()
}

// addImageFolder adds a folder holding an image manifest.json (with its digest property) and, when withConfig is
// true, the config layer the manifest points to.
func (f *fakeRemoteAgentManager) addImageFolder(pattern, folder, manifestDigest, configDigest string, withConfig bool) {
	items := []utils.ResultItem{{
		Repo: "docker-local", Path: folder, Name: ManifestJsonFile, Sha256: manifestDigest,
		Properties: []utils.Property{{Key: "docker.manifest.digest", Value: manifestDigest}},
	}}
	if withConfig {
		items = append(items, utils.ResultItem{Repo: "docker-local", Path: folder, Name: digestToLayer(configDigest), Sha256: configDigest})
		f.files["docker-local/"+folder+"/"+digestToLayer(configDigest)] = `{"history":[]}`
	}
	f.folders[pattern] = items
	f.files["docker-local/"+folder+"/"+ManifestJsonFile] = `{"config":{"digest":"` + configDigest + `"},"layers":[]}`
}

func newRemoteAgentTestBuilder(t *testing.T, manager *fakeRemoteAgentManager, requestedDigest string) *RemoteAgentBuildInfoBuilder {
	// The build properties are created from the saved build details.
	buildName, buildNumber := "rteco1727-remote-agent-test", "1"
	require.NoError(t, build.SaveBuildGeneralDetails(buildName, buildNumber, ""))
	t.Cleanup(func() { _ = build.RemoveBuildDir(buildName, buildNumber, "") }) // best-effort test cleanup
	return &RemoteAgentBuildInfoBuilder{
		buildInfoBuilder: &buildInfoBuilder{
			image:             NewImage("my.jfrog.io/docker-local/app:1"),
			repositoryDetails: RepositoryDetails{key: "docker-local", repoType: "local"},
			serviceManager:    manager,
			buildName:         buildName,
			buildNumber:       buildNumber,
			workingDirectory:  t.TempDir(),
		},
		manifestSha2: requestedDigest,
	}
}

func newFakeRemoteAgentManager() *fakeRemoteAgentManager {
	return &fakeRemoteAgentManager{folders: map[string][]utils.ResultItem{}, files: map[string]string{}}
}

// RTECO-1727: the tag was moved to a new image, but the tag folder still holds the previous manifest.json without
// its config layer. The build-info must be created from the digest folder of the requested image.
func TestRemoteAgentBuildUsesDigestFolderOnManifestMismatch(t *testing.T) {
	manager := newFakeRemoteAgentManager()
	manager.addImageFolder(remoteAgentTagPattern, remoteAgentTagFolder, staleManifestDigest, staleConfigDigest, false)
	digestFolder := "app/" + digestToLayer(newManifestDigest)
	manager.addImageFolder("docker-local/"+digestFolder+"/*", digestFolder, newManifestDigest, newConfigDigest, true)

	builder := newRemoteAgentTestBuilder(t, manager, newManifestDigest)
	buildInfo, err := builder.Build("")
	require.NoError(t, err)
	require.Len(t, buildInfo.Modules, 1)

	assert.Equal(t, newConfigDigest, moduleImageId(t, buildInfo.Modules[0]))
	assert.ElementsMatch(t, []string{ManifestJsonFile, digestToLayer(newConfigDigest)}, artifactNames(buildInfo.Modules[0]))
	assert.Contains(t, manager.searchPatterns, "docker-local/"+digestFolder+"/*")
	for _, tagged := range manager.taggedFiles {
		assert.True(t, strings.HasPrefix(tagged, digestFolder+"/"), "tagged a file outside the digest folder: %s", tagged)
	}
}

// When the requested image is in neither the tag folder nor its digest folder, Build must fail with a clear error,
// and not panic on the missing config layer.
func TestRemoteAgentBuildFailsOnManifestMismatchWithoutDigestFolder(t *testing.T) {
	manager := newFakeRemoteAgentManager()
	manager.addImageFolder(remoteAgentTagPattern, remoteAgentTagFolder, staleManifestDigest, staleConfigDigest, false)

	builder := newRemoteAgentTestBuilder(t, manager, newManifestDigest)
	var err error
	assert.NotPanics(t, func() { _, err = builder.Build("") })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "found incorrect manifest.json file")
	assert.Contains(t, err.Error(), newManifestDigest)
	assert.Contains(t, err.Error(), staleManifestDigest)
	assert.Empty(t, manager.taggedFiles)
}

// The tag folder is used as before when it holds the requested image, whether the requested digest is the manifest
// digest (build-docker-create) or the image ID, which is the config digest (docker push --validate-sha).
func TestRemoteAgentBuildUsesTagFolderWhenVerified(t *testing.T) {
	testCases := []struct {
		name            string
		requestedDigest string
	}{
		{name: "manifest digest", requestedDigest: newManifestDigest},
		{name: "image ID", requestedDigest: newConfigDigest},
		{name: "no digest", requestedDigest: ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			manager := newFakeRemoteAgentManager()
			manager.addImageFolder(remoteAgentTagPattern, remoteAgentTagFolder, newManifestDigest, newConfigDigest, true)

			builder := newRemoteAgentTestBuilder(t, manager, testCase.requestedDigest)
			buildInfo, err := builder.Build("")
			require.NoError(t, err)
			require.Len(t, buildInfo.Modules, 1)
			assert.Equal(t, newConfigDigest, moduleImageId(t, buildInfo.Modules[0]))
			for _, pattern := range manager.searchPatterns {
				assert.NotContains(t, pattern, "sha256__", "searched the digest folder although the tag folder was verified")
			}
		})
	}
}

func TestCreatePushBuildPropertiesMissingLayers(t *testing.T) {
	manifestItem := &utils.ResultItem{Repo: "docker-local", Path: remoteAgentTagFolder, Name: ManifestJsonFile}
	testCases := []struct {
		name            string
		candidateLayers map[string]*utils.ResultItem
		expectedError   string
	}{
		{name: "missing config layer", candidateLayers: map[string]*utils.ResultItem{ManifestJsonFile: manifestItem}, expectedError: "couldn't find the config layer"},
		{name: "missing manifest", candidateLayers: map[string]*utils.ResultItem{}, expectedError: "couldn't find the manifest.json file"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			builder := &buildInfoBuilder{image: NewImage("my.jfrog.io/docker-local/app:1"), imageSha2: staleConfigDigest}
			var err error
			assert.NotPanics(t, func() {
				_, _, _, err = builder.createPushBuildProperties(&manifest{}, testCase.candidateLayers)
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), testCase.expectedError)
		})
	}
}

func TestGetManifestShaPaths(t *testing.T) {
	digestFolder := digestToLayer(newManifestDigest)
	// Reverse proxy: the image path starts with the image name. Proxy-less: it starts with the repository name.
	assert.Equal(t, []string{
		"docker-local/app/" + digestFolder + "/*",
		"docker-local/" + digestFolder + "/*",
	}, getManifestShaPaths("app/1", "docker-local", newManifestDigest))
	assert.Equal(t, []string{
		"docker-local/docker-local/app/" + digestFolder + "/*",
		"docker-local/app/" + digestFolder + "/*",
	}, getManifestShaPaths("docker-local/app/1", "docker-local", newManifestDigest))
}

func moduleImageId(t *testing.T, module buildinfo.Module) string {
	properties, ok := module.Properties.(map[string]string)
	require.True(t, ok, "unexpected module properties type %T", module.Properties)
	return properties["docker.image.id"]
}
