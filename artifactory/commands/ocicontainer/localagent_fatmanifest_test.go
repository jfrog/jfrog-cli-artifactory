package ocicontainer

import (
	"io"
	"strings"
	"testing"

	buildinfo "github.com/jfrog/build-info-go/entities"
	"github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	platformHex    = strings.Repeat("a", 64)
	attestationHex = strings.Repeat("b", 64)
	localConfigSha = "sha256:" + strings.Repeat("c", 64)
)

// fakeFatManifestManager answers the platform folders AQL search and the manifest downloads.
type fakeFatManifestManager struct {
	fakeAqlManager
	files map[string]string
}

func (f *fakeFatManifestManager) ReadRemoteFile(readPath string) (io.ReadCloser, error) {
	content, ok := f.files[readPath]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	return io.NopCloser(strings.NewReader(content)), nil
}

type fakeOsContainerManager struct {
	ContainerManager
	os, arch string
}

func (f *fakeOsContainerManager) OsCompatibility(*Image) (string, string, error) {
	return f.os, f.arch, nil
}

func newFatManifestTestBuilder(imageSha2, configDigest string) (*localAgentBuildInfoBuilder, map[string]*utils.ResultItem) {
	fatManifest := `{"manifests":[
		{"digest":"sha256:` + platformHex + `","platform":{"architecture":"arm64","os":"linux"}},
		{"digest":"sha256:` + attestationHex + `","platform":{"architecture":"unknown","os":"unknown"},
		 "annotations":{"vnd.docker.reference.digest":"sha256:` + platformHex + `","vnd.docker.reference.type":"attestation-manifest"}}]}`
	manager := &fakeFatManifestManager{
		fakeAqlManager: fakeAqlManager{response: `{"results":[
			{"repo":"docker-local","path":"app/sha256:` + platformHex + `","name":"manifest.json","sha256":"` + platformHex + `"},
			{"repo":"docker-local","path":"app/sha256:` + platformHex + `","name":"sha256__layer1","sha256":"layer1"},
			{"repo":"docker-local","path":"app/sha256:` + attestationHex + `","name":"manifest.json","sha256":"` + attestationHex + `"},
			{"repo":"docker-local","path":"app/sha256:` + attestationHex + `","name":"sha256__provenance","sha256":"provenance"}]}`},
		files: map[string]string{
			"docker-local/app/1/list.manifest.json":                     fatManifest,
			"docker-local/app/sha256:" + platformHex + "/manifest.json": `{"config":{"digest":"` + configDigest + `"}}`,
		},
	}
	labib := &localAgentBuildInfoBuilder{
		buildInfoBuilder: &buildInfoBuilder{
			image:             NewImage("my.jfrog.io/docker-local/app:1"),
			repositoryDetails: RepositoryDetails{key: "docker-local"},
			serviceManager:    manager,
			imageSha2:         imageSha2,
			skipTaggingLayers: true,
		},
		containerManager: &fakeOsContainerManager{os: "linux", arch: "arm64"},
		commandType:      Push,
	}
	tagFolderResults := map[string]*utils.ResultItem{
		FatManifestJsonFile: {Repo: "docker-local", Path: "app/1", Name: FatManifestJsonFile, Sha256: "list"},
	}
	return labib, tagFolderResults
}

func artifactNames(module buildinfo.Module) []string {
	names := make([]string, 0, len(module.Artifacts))
	for _, artifact := range module.Artifacts {
		names = append(names, artifact.Name)
	}
	return names
}

func TestBuildFromFatManifest(t *testing.T) {
	testCases := []struct {
		name      string
		imageSha2 string
	}{
		{name: "local image id matches", imageSha2: localConfigSha},
		// Without a local image id (SkipDockerImageIdVerificationEnv), the config digest of the manifest is adopted.
		{name: "no local image id", imageSha2: ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			labib, tagFolderResults := newFatManifestTestBuilder(testCase.imageSha2, localConfigSha)

			buildInfo, err := labib.buildFromFatManifest(tagFolderResults, "")
			require.NoError(t, err)
			require.NotNil(t, buildInfo)

			require.Len(t, buildInfo.Modules, 3)
			assert.Equal(t, "app:1", buildInfo.Modules[0].Id)
			assert.Equal(t, []string{FatManifestJsonFile}, artifactNames(buildInfo.Modules[0]))
			assert.Equal(t, "linux/arm64/app:1", buildInfo.Modules[1].Id)
			assert.Equal(t, []string{ManifestJsonFile, "sha256__layer1"}, artifactNames(buildInfo.Modules[1]))
			assert.Equal(t, "attestations/app:1", buildInfo.Modules[2].Id)
			assert.Equal(t, []string{ManifestJsonFile, "sha256__provenance"}, artifactNames(buildInfo.Modules[2]))

			// All the files are returned as layers, for the build properties and the detailed summary.
			assert.Len(t, *labib.GetLayers(), 5)
			assert.Equal(t, localConfigSha, labib.buildInfoBuilder.imageSha2)
		})
	}
}

func TestBuildFromFatManifestNotVerified(t *testing.T) {
	t.Run("local image id differs", func(t *testing.T) {
		labib, tagFolderResults := newFatManifestTestBuilder(localConfigSha, "sha256:"+strings.Repeat("d", 64))
		buildInfo, err := labib.buildFromFatManifest(tagFolderResults, "")
		assert.NoError(t, err)
		assert.Nil(t, buildInfo)
	})

	t.Run("local platform not in list", func(t *testing.T) {
		labib, tagFolderResults := newFatManifestTestBuilder(localConfigSha, localConfigSha)
		labib.containerManager = &fakeOsContainerManager{os: "linux", arch: "amd64"}
		buildInfo, err := labib.buildFromFatManifest(tagFolderResults, "")
		assert.NoError(t, err)
		assert.Nil(t, buildInfo)
	})

	t.Run("platform manifest missing in Artifactory", func(t *testing.T) {
		labib, tagFolderResults := newFatManifestTestBuilder(localConfigSha, localConfigSha)
		manager, ok := labib.buildInfoBuilder.serviceManager.(*fakeFatManifestManager)
		require.True(t, ok)
		manager.response = `{"results":[]}`
		buildInfo, err := labib.buildFromFatManifest(tagFolderResults, "")
		assert.NoError(t, err)
		assert.Nil(t, buildInfo)
	})
}
