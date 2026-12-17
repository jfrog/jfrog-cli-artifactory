package ocicontainer

import (
	"io"
	"sort"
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
	platformHex    = strings.Repeat("a", 64)
	attestationHex = strings.Repeat("b", 64)
	localConfigSha = "sha256:" + strings.Repeat("c", 64)
)

const (
	testTagPattern  = "docker-local/app/1/*"
	testFatManifest = "docker-local/app/1/list.manifest.json"
)

// fakeFatManifestManager answers the tag folder search, the platform folders AQL search and the file downloads,
// and records the files that get the build properties.
type fakeFatManifestManager struct {
	fakeAqlManager
	files          map[string]string
	xrayBlocked    map[string]bool
	tagFolder      []utils.ResultItem
	searchPatterns []string
	taggedFiles    []string
}

func (f *fakeFatManifestManager) ReadRemoteFile(readPath string) (io.ReadCloser, error) {
	if f.xrayBlocked[readPath] {
		return nil, newXrayBlockedError()
	}
	fileContent, ok := f.files[readPath]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	return io.NopCloser(strings.NewReader(fileContent)), nil
}

func (f *fakeFatManifestManager) SearchFiles(params services.SearchParams) (*content.ContentReader, error) {
	f.searchPatterns = append(f.searchPatterns, params.Pattern)
	var items []utils.ResultItem
	if params.Pattern == testTagPattern {
		items = f.tagFolder
	}
	filePath, err := artCliUtils.WriteResultItemsToFile(items)
	if err != nil {
		return nil, err
	}
	return content.NewContentReader(filePath, content.DefaultKey), nil
}

func (f *fakeFatManifestManager) SetProps(params services.PropsParams) (int, error) {
	for item := new(utils.ResultItem); params.Reader.NextRecord(item) == nil; item = new(utils.ResultItem) {
		f.taggedFiles = append(f.taggedFiles, item.Path+"/"+item.Name)
	}
	return len(f.taggedFiles), params.Reader.GetError()
}

type fakeOsContainerManager struct {
	ContainerManager
	os, arch string
}

func (f *fakeOsContainerManager) OsCompatibility(*Image) (string, string, error) {
	return f.os, f.arch, nil
}

// Creates a builder of a pushed manifest list, with a linux/arm64 manifest and an attestation manifest.
// folderPrefix is 'sha256:' for local repositories and 'sha256__' for remote cache repositories.
func newFatManifestTestBuilder(t *testing.T, imageSha2, configDigest, folderPrefix string) (*localAgentBuildInfoBuilder, *fakeFatManifestManager) {
	fatManifest := `{"manifests":[
		{"digest":"sha256:` + platformHex + `","platform":{"architecture":"arm64","os":"linux"}},
		{"digest":"sha256:` + attestationHex + `","platform":{"architecture":"unknown","os":"unknown"},
		 "annotations":{"vnd.docker.reference.digest":"sha256:` + platformHex + `","vnd.docker.reference.type":"attestation-manifest"}}]}`
	platformFolder, attestationFolder := "app/"+folderPrefix+platformHex, "app/"+folderPrefix+attestationHex
	manager := &fakeFatManifestManager{
		fakeAqlManager: fakeAqlManager{response: `{"results":[
			{"repo":"docker-local","path":"` + platformFolder + `","name":"manifest.json","sha256":"` + platformHex + `"},
			{"repo":"docker-local","path":"` + platformFolder + `","name":"sha256__layer1","sha256":"layer1"},
			{"repo":"docker-local","path":"` + attestationFolder + `","name":"manifest.json","sha256":"` + attestationHex + `"},
			{"repo":"docker-local","path":"` + attestationFolder + `","name":"sha256__provenance","sha256":"provenance"}]}`},
		files: map[string]string{
			testFatManifest: fatManifest,
			"docker-local/" + platformFolder + "/manifest.json": `{"config":{"digest":"` + configDigest + `"}}`,
		},
		tagFolder: []utils.ResultItem{{Repo: "docker-local", Path: "app/1", Name: FatManifestJsonFile, Sha256: "list"}},
	}
	return newLocalAgentTestBuilder(t, manager, imageSha2), manager
}

func newLocalAgentTestBuilder(t *testing.T, manager *fakeFatManifestManager, imageSha2 string) *localAgentBuildInfoBuilder {
	// The build properties are created from the saved build details.
	buildName, buildNumber := "rteco2745-local-agent-test", "1"
	require.NoError(t, build.SaveBuildGeneralDetails(buildName, buildNumber, ""))
	t.Cleanup(func() { _ = build.RemoveBuildDir(buildName, buildNumber, "") }) // best-effort test cleanup
	return &localAgentBuildInfoBuilder{
		buildInfoBuilder: &buildInfoBuilder{
			image:             NewImage("my.jfrog.io/docker-local/app:1"),
			repositoryDetails: RepositoryDetails{key: "docker-local", repoType: "local"},
			serviceManager:    manager,
			imageSha2:         imageSha2,
			buildName:         buildName,
			buildNumber:       buildNumber,
			workingDirectory:  t.TempDir(),
		},
		containerManager: &fakeOsContainerManager{os: "linux", arch: "arm64"},
		commandType:      Push,
	}
}

func artifactNames(module buildinfo.Module) []string {
	names := make([]string, 0, len(module.Artifacts))
	for _, artifact := range module.Artifacts {
		names = append(names, artifact.Name)
	}
	return names
}

func TestBuildFatManifest(t *testing.T) {
	testCases := []struct {
		name         string
		imageSha2    string
		folderPrefix string
	}{
		{name: "local image id matches", imageSha2: localConfigSha, folderPrefix: sha256Prefix},
		// Without a local image id (SkipDockerImageIdVerificationEnv), the config digest of the manifest is adopted.
		{name: "no local image id", imageSha2: "", folderPrefix: sha256Prefix},
		{name: "remote cache folders", imageSha2: localConfigSha, folderPrefix: sha256RemoteFormat},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			labib, manager := newFatManifestTestBuilder(t, testCase.imageSha2, localConfigSha, testCase.folderPrefix)

			buildInfo, err := labib.Build("")
			require.NoError(t, err)
			require.NotNil(t, buildInfo)

			require.Len(t, buildInfo.Modules, 3)
			assert.Equal(t, "app:1", buildInfo.Modules[0].Id)
			assert.Equal(t, []string{FatManifestJsonFile}, artifactNames(buildInfo.Modules[0]))
			assert.Equal(t, "linux/arm64/app:1", buildInfo.Modules[1].Id)
			assert.Equal(t, []string{ManifestJsonFile, "sha256__layer1"}, artifactNames(buildInfo.Modules[1]))
			assert.Equal(t, "attestations/app:1", buildInfo.Modules[2].Id)
			assert.Equal(t, []string{ManifestJsonFile, "sha256__provenance"}, artifactNames(buildInfo.Modules[2]))
			assert.Equal(t, localConfigSha, labib.buildInfoBuilder.imageSha2)

			// Both path patterns of a push are searched, and the tag folder is found by the second one.
			assert.Equal(t, []string{"docker-local/docker-local/app/1/*", testTagPattern}, manager.searchPatterns)
			// The folders of the referenced manifests are searched, in both the local and the remote cache formats.
			require.Len(t, manager.queries, 1)
			for _, hex := range []string{platformHex, attestationHex} {
				assert.Contains(t, manager.queries[0], `"app/sha256:`+hex+`"`)
				assert.Contains(t, manager.queries[0], `"app/sha256__`+hex+`"`)
			}

			// The list, both manifests and both layers get the build properties, so promotion copies them.
			platformFolder, attestationFolder := "app/"+testCase.folderPrefix+platformHex, "app/"+testCase.folderPrefix+attestationHex
			expectedTagged := []string{
				"app/1/" + FatManifestJsonFile,
				platformFolder + "/" + ManifestJsonFile, platformFolder + "/sha256__layer1",
				attestationFolder + "/" + ManifestJsonFile, attestationFolder + "/sha256__provenance",
			}
			sort.Strings(expectedTagged)
			sort.Strings(manager.taggedFiles)
			assert.Equal(t, expectedTagged, manager.taggedFiles)
			assert.Len(t, *labib.GetLayers(), 5)
		})
	}
}

func TestBuildFatManifestSkipTaggingLayers(t *testing.T) {
	labib, manager := newFatManifestTestBuilder(t, localConfigSha, localConfigSha, sha256Prefix)
	labib.SetSkipTaggingLayers(true)
	buildInfo, err := labib.Build("")
	require.NoError(t, err)
	require.NotNil(t, buildInfo)
	assert.Empty(t, manager.taggedFiles)
	// The layers are still returned for the detailed summary.
	assert.Len(t, *labib.GetLayers(), 5)
}

// Every failure to find or verify the image is a warning without build-info, as for a single manifest.
func TestBuildFatManifestNoBuildInfo(t *testing.T) {
	testCases := []struct {
		name   string
		modify func(labib *localAgentBuildInfoBuilder, manager *fakeFatManifestManager)
	}{
		{name: "local image id differs", modify: func(labib *localAgentBuildInfoBuilder, manager *fakeFatManifestManager) {
			labib.buildInfoBuilder.imageSha2 = "sha256:" + strings.Repeat("d", 64)
		}},
		{name: "local platform not in list", modify: func(labib *localAgentBuildInfoBuilder, manager *fakeFatManifestManager) {
			labib.containerManager = &fakeOsContainerManager{os: "linux", arch: "amd64"}
		}},
		{name: "no manifests in Artifactory", modify: func(labib *localAgentBuildInfoBuilder, manager *fakeFatManifestManager) {
			manager.response = `{"results":[]}`
		}},
		{name: "attestation manifest missing in Artifactory", modify: func(labib *localAgentBuildInfoBuilder, manager *fakeFatManifestManager) {
			manager.response = `{"results":[
				{"repo":"docker-local","path":"app/sha256:` + platformHex + `","name":"manifest.json","sha256":"` + platformHex + `"},
				{"repo":"docker-local","path":"app/sha256:` + platformHex + `","name":"sha256__layer1","sha256":"layer1"}]}`
		}},
		{name: "list can't be downloaded", modify: func(labib *localAgentBuildInfoBuilder, manager *fakeFatManifestManager) {
			delete(manager.files, testFatManifest)
		}},
		{name: "AQL search fails", modify: func(labib *localAgentBuildInfoBuilder, manager *fakeFatManifestManager) {
			manager.err = io.ErrUnexpectedEOF
		}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			labib, manager := newFatManifestTestBuilder(t, localConfigSha, localConfigSha, sha256Prefix)
			testCase.modify(labib, manager)
			buildInfo, err := labib.Build("")
			assert.NoError(t, err)
			assert.Nil(t, buildInfo)
			assert.Empty(t, manager.taggedFiles)
		})
	}
}

// A pushed single manifest keeps the existing flow.
func TestBuildSingleManifestPush(t *testing.T) {
	manager := &fakeFatManifestManager{
		files: map[string]string{
			"docker-local/app/1/manifest.json":                    `{"config":{"digest":"` + localConfigSha + `"},"layers":[{"digest":"sha256:layer1"}]}`,
			"docker-local/app/1/" + digestToLayer(localConfigSha): `{"history":[{"created_by":"COPY app /app"}]}`,
		},
		tagFolder: []utils.ResultItem{
			{Repo: "docker-local", Path: "app/1", Name: ManifestJsonFile, Sha256: "manifest"},
			{Repo: "docker-local", Path: "app/1", Name: digestToLayer(localConfigSha), Sha256: "config"},
			{Repo: "docker-local", Path: "app/1", Name: "sha256__layer1", Sha256: "layer1"},
		},
	}
	labib := newLocalAgentTestBuilder(t, manager, localConfigSha)

	buildInfo, err := labib.Build("")
	require.NoError(t, err)
	require.NotNil(t, buildInfo)
	require.Len(t, buildInfo.Modules, 1)
	assert.Equal(t, "app:1", buildInfo.Modules[0].Id)
	properties, ok := buildInfo.Modules[0].Properties.(map[string]string)
	require.True(t, ok)
	assert.Equal(t, localConfigSha, properties["docker.image.id"])
	assert.Equal(t, []string{ManifestJsonFile, digestToLayer(localConfigSha), "sha256__layer1"}, artifactNames(buildInfo.Modules[0]))
	// No manifest list, so there is no AQL search of platform folders.
	assert.Empty(t, manager.queries)
	assert.Len(t, manager.taggedFiles, 3)
}
