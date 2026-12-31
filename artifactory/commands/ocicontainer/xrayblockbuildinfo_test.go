package ocicontainer

import (
	"errors"
	"io"
	"path"
	"sort"
	"strings"
	"testing"

	buildinfo "github.com/jfrog/build-info-go/entities"
	"github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	dockerimage "github.com/moby/moby/api/types/image"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testManifest       = "docker-local/app/1/manifest.json"
	testListSha256     = "list-sha256"
	testPlatformFolder = "app/sha256:platform"
)

var testDiffIds = []string{"sha256:diff1", "sha256:diff2"}

type fakeInspectContainerManager struct {
	ContainerManager
	details           LocalImageDetails
	err               error
	platformManifests []string
	manifestsErr      error
	// The ids that IndexImageManifests was called with.
	indexIds []string
}

func (f *fakeInspectContainerManager) Inspect(*Image) (*LocalImageDetails, error) {
	return &f.details, f.err
}

func (f *fakeInspectContainerManager) IndexImageManifests(imageId string) ([]string, error) {
	f.indexIds = append(f.indexIds, imageId)
	return f.platformManifests, f.manifestsErr
}

func (f *fakeInspectContainerManager) OsCompatibility(*Image) (string, string, error) {
	return "linux", "amd64", nil
}

// Answers the AQL searches of a manifest list: the search of the folders that hold the local image config,
// and the search of the files of these folders.
type fakeListAqlManager struct {
	*fakeFatManifestManager
	configFolders string
	folderFiles   string
}

func (f *fakeListAqlManager) Aql(aql string) (io.ReadCloser, error) {
	f.queries = append(f.queries, aql)
	if strings.Contains(aql, `"name":"`+digestToLayer(localConfigSha)+`"`) {
		return io.NopCloser(strings.NewReader(f.configFolders)), nil
	}
	return io.NopCloser(strings.NewReader(f.folderFiles)), nil
}

// The files of the local image: its manifest, its config and its two layers, in the given folder.
func imageFolderItems(folder string) []utils.ResultItem {
	return []utils.ResultItem{
		{Repo: "docker-local", Path: folder, Name: ManifestJsonFile, Actual_Sha1: "manifest-sha1", Actual_Md5: "manifest-md5", Sha256: "manifest-sha256"},
		{Repo: "docker-local", Path: folder, Name: digestToLayer(localConfigSha), Actual_Sha1: "config-sha1", Actual_Md5: "config-md5", Sha256: "config-sha256"},
		{Repo: "docker-local", Path: folder, Name: "sha256__layer2", Actual_Sha1: "layer2-sha1", Actual_Md5: "layer2-md5", Sha256: "layer2"},
		{Repo: "docker-local", Path: folder, Name: "sha256__layer1", Actual_Sha1: "layer1-sha1", Actual_Md5: "layer1-md5", Sha256: "layer1"},
	}
}

func aqlResponse(items []utils.ResultItem) string {
	var results []string
	for _, item := range items {
		results = append(results, `{"repo":"`+item.Repo+`","path":"`+item.Path+`","name":"`+item.Name+`","actual_sha1":"`+item.Actual_Sha1+`","actual_md5":"`+item.Actual_Md5+`","sha256":"`+item.Sha256+`"}`)
	}
	return `{"results":[` + strings.Join(results, ",") + `]}`
}

// Creates a builder of a pushed single manifest image whose manifest.json Xray blocks.
// The tag folder holds the files of the local image.
func newXrayBlockedTagFolderBuilder(t *testing.T) (*localAgentBuildInfoBuilder, *fakeFatManifestManager, *fakeInspectContainerManager) {
	manager := &fakeFatManifestManager{
		xrayBlocked: map[string]bool{testManifest: true},
		tagFolder:   imageFolderItems("app/1"),
	}
	labib := newLocalAgentTestBuilder(t, manager, localConfigSha)
	containerManager := &fakeInspectContainerManager{details: LocalImageDetails{Id: localConfigSha, LayerDiffIds: testDiffIds}}
	labib.containerManager = containerManager
	labib.SetBuildFromSearchOnXrayBlock(true)
	return labib, manager, containerManager
}

// Creates a builder of a pushed manifest list whose list.manifest.json Xray blocks.
// The tag folder holds the list, and the platform folder the files of the local image.
func newXrayBlockedListBuilder(t *testing.T) (*localAgentBuildInfoBuilder, *fakeListAqlManager, *fakeInspectContainerManager) {
	fatManager := &fakeFatManifestManager{
		xrayBlocked: map[string]bool{testFatManifest: true},
		tagFolder:   []utils.ResultItem{{Repo: "docker-local", Path: "app/1", Name: FatManifestJsonFile, Actual_Sha1: "list-sha1", Actual_Md5: "list-md5", Sha256: testListSha256}},
	}
	manager := &fakeListAqlManager{
		fakeFatManifestManager: fatManager,
		configFolders:          aqlResponse([]utils.ResultItem{{Repo: "docker-local", Path: testPlatformFolder, Name: digestToLayer(localConfigSha)}}),
		folderFiles:            aqlResponse(imageFolderItems(testPlatformFolder)),
	}
	labib := newLocalAgentTestBuilder(t, fatManager, localConfigSha)
	labib.buildInfoBuilder.serviceManager = manager
	containerManager := &fakeInspectContainerManager{
		details:           LocalImageDetails{Id: sha256Prefix + testListSha256, LayerDiffIds: testDiffIds},
		platformManifests: []string{path.Base(testPlatformFolder)},
	}
	labib.containerManager = containerManager
	labib.SetBuildFromSearchOnXrayBlock(true)
	return labib, manager, containerManager
}

func assertImageModule(t *testing.T, module buildinfo.Module, expectedId string) {
	assert.Equal(t, expectedId, module.Id)
	assert.Equal(t, buildinfo.Docker, module.Type)
	// The manifest, the config and the layers sorted by name, with their checksums from the search results.
	assert.Equal(t, []string{ManifestJsonFile, digestToLayer(localConfigSha), "sha256__layer1", "sha256__layer2"}, artifactNames(module))
	assert.Equal(t, buildinfo.Checksum{Sha1: "manifest-sha1", Md5: "manifest-md5", Sha256: "manifest-sha256"}, module.Artifacts[0].Checksum)
	assert.Equal(t, "json", module.Artifacts[0].Type)
	assert.Equal(t, buildinfo.Checksum{Sha1: "config-sha1", Md5: "config-md5", Sha256: "config-sha256"}, module.Artifacts[1].Checksum)
	assert.Equal(t, buildinfo.Checksum{Sha1: "layer1-sha1", Md5: "layer1-md5", Sha256: "layer1"}, module.Artifacts[2].Checksum)
	assert.Empty(t, module.Dependencies)
}

func folderFiles(folder string) []string {
	return []string{folder + "/" + ManifestJsonFile, folder + "/" + digestToLayer(localConfigSha), folder + "/sha256__layer1", folder + "/sha256__layer2"}
}

func TestBuildFromTagFolderOnXrayBlock(t *testing.T) {
	testCases := []struct {
		name    string
		diffIds []string
	}{
		{name: "distinct layers", diffIds: testDiffIds},
		// The registry stores a layer that the image holds twice only once.
		{name: "repeated layer", diffIds: []string{"sha256:diff1", "sha256:diff2", "sha256:diff1"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			labib, manager, containerManager := newXrayBlockedTagFolderBuilder(t)
			containerManager.details.LayerDiffIds = testCase.diffIds

			buildInfo, err := labib.Build("")
			require.NoError(t, err)
			require.NotNil(t, buildInfo)
			require.Len(t, buildInfo.Modules, 1)
			assertImageModule(t, buildInfo.Modules[0], "app:1")
			assert.Equal(t, "app/1/sha256__layer1", buildInfo.Modules[0].Artifacts[2].Path)
			assert.Equal(t, map[string]string{"docker.image.id": localConfigSha, "docker.image.tag": "my.jfrog.io/docker-local/app:1"}, buildInfo.Modules[0].Properties)

			// Every file of the image gets the build properties, so promotion copies them.
			sort.Strings(manager.taggedFiles)
			assert.Equal(t, folderFiles("app/1"), manager.taggedFiles)
			assert.Len(t, *labib.GetLayers(), 4)
		})
	}
}

func TestBuildFromTagFolderOnXrayBlockSkipTaggingLayers(t *testing.T) {
	labib, manager, _ := newXrayBlockedTagFolderBuilder(t)
	labib.SetSkipTaggingLayers(true)
	buildInfo, err := labib.Build("my-module")
	require.NoError(t, err)
	require.NotNil(t, buildInfo)
	assert.Equal(t, "my-module", buildInfo.Modules[0].Id)
	assert.Empty(t, manager.taggedFiles)
	// The layers are still returned for the detailed summary.
	assert.Len(t, *labib.GetLayers(), 4)
}

// When the image files can't be told for sure, or the fallback is off, the Xray block error is returned as before.
func TestBuildFromTagFolderOnXrayBlockReturnsBlockError(t *testing.T) {
	testCases := []struct {
		name   string
		modify func(labib *localAgentBuildInfoBuilder, manager *fakeFatManifestManager, containerManager *fakeInspectContainerManager)
	}{
		{name: "fallback off", modify: func(labib *localAgentBuildInfoBuilder, _ *fakeFatManifestManager, _ *fakeInspectContainerManager) {
			labib.SetBuildFromSearchOnXrayBlock(false)
		}},
		// SkipDockerImageIdVerificationEnv leaves the local image id empty.
		{name: "no local image id", modify: func(labib *localAgentBuildInfoBuilder, _ *fakeFatManifestManager, _ *fakeInspectContainerManager) {
			labib.buildInfoBuilder.imageSha2 = ""
		}},
		{name: "config of another image", modify: func(labib *localAgentBuildInfoBuilder, _ *fakeFatManifestManager, _ *fakeInspectContainerManager) {
			labib.buildInfoBuilder.imageSha2 = "sha256:other"
		}},
		// A blob of an earlier push of the tag.
		{name: "extra blob", modify: func(_ *localAgentBuildInfoBuilder, manager *fakeFatManifestManager, _ *fakeInspectContainerManager) {
			manager.tagFolder = append(manager.tagFolder, utils.ResultItem{Repo: "docker-local", Path: "app/1", Name: "sha256__stale"})
		}},
		{name: "missing layer", modify: func(_ *localAgentBuildInfoBuilder, _ *fakeFatManifestManager, containerManager *fakeInspectContainerManager) {
			containerManager.details.LayerDiffIds = append(containerManager.details.LayerDiffIds, "sha256:diff3")
		}},
		{name: "unexpected file", modify: func(_ *localAgentBuildInfoBuilder, manager *fakeFatManifestManager, containerManager *fakeInspectContainerManager) {
			manager.tagFolder = append(manager.tagFolder, utils.ResultItem{Repo: "docker-local", Path: "app/1", Name: "layer3.marker"})
			containerManager.details.LayerDiffIds = append(containerManager.details.LayerDiffIds, "sha256:diff3")
		}},
		{name: "inspect fails", modify: func(_ *localAgentBuildInfoBuilder, _ *fakeFatManifestManager, containerManager *fakeInspectContainerManager) {
			containerManager.err = errors.New("inspect failed")
		}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			labib, manager, containerManager := newXrayBlockedTagFolderBuilder(t)
			if testCase.modify != nil {
				testCase.modify(labib, manager, containerManager)
			}
			buildInfo, err := labib.Build("")
			assert.True(t, IsXrayDownloadBlockedError(err), "expected the Xray block error, got: %v", err)
			assert.Nil(t, buildInfo)
			assert.Empty(t, manager.taggedFiles)
		})
	}
}

// manifest.json is read, but Xray blocks reading the image config, which gives the number of base image layers.
func TestBuildFromTagFolderOnXrayBlockedConfig(t *testing.T) {
	labib, manager, _ := newXrayBlockedTagFolderBuilder(t)
	manager.xrayBlocked = map[string]bool{"docker-local/app/1/" + digestToLayer(localConfigSha): true}
	manager.files = map[string]string{testManifest: `{"config":{"digest":"` + localConfigSha + `"},` +
		`"layers":[{"digest":"sha256:layer1"},{"digest":"sha256:layer2"}]}`}

	buildInfo, err := labib.Build("")
	require.NoError(t, err)
	require.NotNil(t, buildInfo)
	require.Len(t, buildInfo.Modules, 1)
	assertImageModule(t, buildInfo.Modules[0], "app:1")
	sort.Strings(manager.taggedFiles)
	assert.Equal(t, folderFiles("app/1"), manager.taggedFiles)

	// The manifest names the files, so a blob of an earlier push is left out, even when the blob count matches.
	labib, manager, _ = newXrayBlockedTagFolderBuilder(t)
	manager.xrayBlocked = map[string]bool{"docker-local/app/1/" + digestToLayer(localConfigSha): true}
	manager.tagFolder = append(manager.tagFolder, utils.ResultItem{Repo: "docker-local", Path: "app/1", Name: "sha256__stale"})
	manager.files = map[string]string{testManifest: `{"config":{"digest":"` + localConfigSha + `"},"layers":[{"digest":"sha256:layer1"}]}`}
	buildInfo, err = labib.Build("")
	require.NoError(t, err)
	require.NotNil(t, buildInfo)
	assert.Equal(t, []string{ManifestJsonFile, digestToLayer(localConfigSha), "sha256__layer1"}, artifactNames(buildInfo.Modules[0]))
	sort.Strings(manager.taggedFiles)
	assert.Equal(t, []string{"app/1/" + ManifestJsonFile, "app/1/" + digestToLayer(localConfigSha), "app/1/sha256__layer1"}, manager.taggedFiles)

	// A layer of the manifest that isn't in the folder gives the Xray block error.
	labib, manager, _ = newXrayBlockedTagFolderBuilder(t)
	manager.xrayBlocked = map[string]bool{"docker-local/app/1/" + digestToLayer(localConfigSha): true}
	manager.files = map[string]string{testManifest: `{"config":{"digest":"` + localConfigSha + `"},"layers":[{"digest":"sha256:layer1"},{"digest":"sha256:layer3"}]}`}
	buildInfo, err = labib.Build("")
	assert.True(t, IsXrayDownloadBlockedError(err), "expected the Xray block error, got: %v", err)
	assert.Nil(t, buildInfo)
	assert.Empty(t, manager.taggedFiles)

	// With the fallback off, the Xray block error is returned.
	labib, manager, _ = newXrayBlockedTagFolderBuilder(t)
	labib.SetBuildFromSearchOnXrayBlock(false)
	manager.xrayBlocked = map[string]bool{"docker-local/app/1/" + digestToLayer(localConfigSha): true}
	manager.files = map[string]string{testManifest: `{"config":{"digest":"` + localConfigSha + `"},"layers":[{"digest":"sha256:layer1"}]}`}
	buildInfo, err = labib.Build("")
	assert.True(t, IsXrayDownloadBlockedError(err), "expected the Xray block error, got: %v", err)
	assert.Nil(t, buildInfo)
	assert.Empty(t, manager.taggedFiles)
}

// On pull, an Xray block is a warning and no build-info is created, as before.
func TestPullOnXrayBlockIsWarning(t *testing.T) {
	labib, manager, _ := newXrayBlockedTagFolderBuilder(t)
	labib.commandType = Pull
	buildInfo, err := labib.Build("")
	assert.NoError(t, err)
	assert.Nil(t, buildInfo)
	assert.Empty(t, manager.taggedFiles)
}

func TestBuildFromPlatformFolderOnXrayBlock(t *testing.T) {
	labib, manager, containerManager := newXrayBlockedListBuilder(t)

	buildInfo, err := labib.Build("")
	require.NoError(t, err)
	require.NotNil(t, buildInfo)
	require.Len(t, buildInfo.Modules, 2)
	listModule := buildInfo.Modules[0]
	assert.Equal(t, "app:1", listModule.Id)
	assert.Equal(t, []string{FatManifestJsonFile}, artifactNames(listModule))
	assert.Equal(t, buildinfo.Checksum{Sha1: "list-sha1", Md5: "list-md5", Sha256: testListSha256}, listModule.Artifacts[0].Checksum)
	assert.Equal(t, map[string]string{"docker.image.tag": "my.jfrog.io/docker-local/app:1"}, listModule.Properties)
	assertImageModule(t, buildInfo.Modules[1], "linux/amd64/app:1")
	assert.Equal(t, "app:1", buildInfo.Modules[1].Parent)
	assert.Equal(t, testPlatformFolder+"/sha256__layer1", buildInfo.Modules[1].Artifacts[2].Path)

	// The folders that hold the local config are searched in both the local and the remote cache formats.
	require.Len(t, manager.queries, 2)
	assert.Contains(t, manager.queries[0], `"$match":"app/sha256:*"`)
	assert.Contains(t, manager.queries[0], `"$match":"app/sha256__*"`)
	assert.Contains(t, manager.queries[1], `"path": {"$eq": "`+testPlatformFolder+`"}`)

	expectedTagged := append([]string{"app/1/" + FatManifestJsonFile}, folderFiles(testPlatformFolder)...)
	sort.Strings(expectedTagged)
	sort.Strings(manager.taggedFiles)
	assert.Equal(t, expectedTagged, manager.taggedFiles)
	assert.Len(t, *labib.GetLayers(), 5)
	// The platform images are listed from the index that matched list.manifest.json, by its id.
	assert.Equal(t, []string{sha256Prefix + testListSha256}, containerManager.indexIds)
}

func TestBuildFromPlatformFolderOnXrayBlockReturnsBlockError(t *testing.T) {
	testCases := []struct {
		name   string
		modify func(labib *localAgentBuildInfoBuilder, manager *fakeListAqlManager, containerManager *fakeInspectContainerManager)
	}{
		{name: "fallback off", modify: func(labib *localAgentBuildInfoBuilder, _ *fakeListAqlManager, _ *fakeInspectContainerManager) {
			labib.SetBuildFromSearchOnXrayBlock(false)
		}},
		{name: "no local image id", modify: func(labib *localAgentBuildInfoBuilder, _ *fakeListAqlManager, _ *fakeInspectContainerManager) {
			labib.buildInfoBuilder.imageSha2 = ""
		}},
		// The tag was pushed again by someone else.
		{name: "list of another image", modify: func(_ *localAgentBuildInfoBuilder, _ *fakeListAqlManager, containerManager *fakeInspectContainerManager) {
			containerManager.details.Id = "sha256:other"
		}},
		{name: "no folder holds the config", modify: func(_ *localAgentBuildInfoBuilder, manager *fakeListAqlManager, _ *fakeInspectContainerManager) {
			manager.configFolders = `{"results":[]}`
		}},
		// The image was pushed with another compression, which gives another manifest.
		{name: "two folders hold the config", modify: func(_ *localAgentBuildInfoBuilder, manager *fakeListAqlManager, _ *fakeInspectContainerManager) {
			manager.configFolders = aqlResponse([]utils.ResultItem{
				{Repo: "docker-local", Path: testPlatformFolder, Name: digestToLayer(localConfigSha)},
				{Repo: "docker-local", Path: "app/sha256:other", Name: digestToLayer(localConfigSha)},
			})
		}},
		{name: "missing layer", modify: func(_ *localAgentBuildInfoBuilder, _ *fakeListAqlManager, containerManager *fakeInspectContainerManager) {
			containerManager.details.LayerDiffIds = append(containerManager.details.LayerDiffIds, "sha256:diff3")
		}},
		// The other platform manifests can't be read, so the build-info would miss them.
		{name: "index with two platform images", modify: func(_ *localAgentBuildInfoBuilder, _ *fakeListAqlManager, containerManager *fakeInspectContainerManager) {
			containerManager.platformManifests = append(containerManager.platformManifests, "sha256:arm64")
		}},
		// Podman, or a Docker daemon older than API version 1.48.
		{name: "platform images can't be listed", modify: func(_ *localAgentBuildInfoBuilder, _ *fakeListAqlManager, containerManager *fakeInspectContainerManager) {
			containerManager.platformManifests = nil
			containerManager.manifestsErr = errors.New("the Docker daemon didn't list the manifests")
		}},
		// The local tag was changed after the image id was read, so the config isn't of the inspected index.
		{name: "config in another platform folder", modify: func(_ *localAgentBuildInfoBuilder, _ *fakeListAqlManager, containerManager *fakeInspectContainerManager) {
			containerManager.platformManifests = []string{"sha256:other"}
		}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			labib, manager, containerManager := newXrayBlockedListBuilder(t)
			if testCase.modify != nil {
				testCase.modify(labib, manager, containerManager)
			}
			buildInfo, err := labib.Build("")
			assert.True(t, IsXrayDownloadBlockedError(err), "expected the Xray block error, got: %v", err)
			assert.Nil(t, buildInfo)
			assert.Empty(t, manager.taggedFiles)
		})
	}
}

func TestBuildFromPlatformFolderOnXrayBlockRemoteCacheFolder(t *testing.T) {
	labib, manager, containerManager := newXrayBlockedListBuilder(t)
	// In the remote cache format, the folder of the platform manifest is named sha256__<hex>.
	remoteFolder := "app/" + digestToLayer(path.Base(testPlatformFolder))
	manager.configFolders = aqlResponse([]utils.ResultItem{{Repo: "docker-local", Path: remoteFolder, Name: digestToLayer(localConfigSha)}})
	manager.folderFiles = aqlResponse(imageFolderItems(remoteFolder))
	containerManager.platformManifests = []string{path.Base(testPlatformFolder)}

	buildInfo, err := labib.Build("")
	require.NoError(t, err)
	require.NotNil(t, buildInfo)
	require.Len(t, buildInfo.Modules, 2)
	assert.Equal(t, remoteFolder+"/sha256__layer1", buildInfo.Modules[1].Artifacts[2].Path)
}

func TestPlatformImageManifests(t *testing.T) {
	manifests := []dockerimage.ManifestSummary{
		{ID: "sha256:amd64", Kind: dockerimage.ManifestKindImage},
		{ID: "sha256:attestation", Kind: dockerimage.ManifestKindAttestation},
		{ID: "sha256:arm64", Kind: dockerimage.ManifestKindImage},
		{ID: "sha256:unknown", Kind: dockerimage.ManifestKindUnknown},
	}
	assert.Equal(t, []string{"sha256:amd64", "sha256:arm64"}, platformImageManifests(manifests))
	assert.Empty(t, platformImageManifests(nil))
}

func TestInspectImageCmd(t *testing.T) {
	for _, containerManagerType := range []ContainerManagerType{DockerClient, Podman} {
		cmd := (&inspectImageCmd{image: NewImage("my.jfrog.io/docker-local/app:1"), containerManager: containerManagerType}).GetCmd()
		assert.Equal(t, []string{containerManagerType.String(), "image", "inspect", "my.jfrog.io/docker-local/app:1", "--format", inspectImageFormat}, cmd.Args)
	}
}
