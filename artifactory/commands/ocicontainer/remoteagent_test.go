package ocicontainer

import (
	"strings"
	"testing"

	"github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	fatManifestDigest   = "sha256:" + strings.Repeat("e", 64)
	staleManifestDigest = "sha256:" + strings.Repeat("f", 64)
	staleConfigDigest   = "sha256:" + strings.Repeat("1", 64)
)

func manifestDigestProps(digest string) []utils.Property {
	return []utils.Property{{Key: "docker.manifest.digest", Value: digest}}
}

// Creates a remote agent builder whose tag folder holds the manifest list of the image, and a manifest left by an
// earlier push of the tag, without its config layer.
func newStaleManifestTestBuilder(t *testing.T, manifestSha2 string) (*RemoteAgentBuildInfoBuilder, *fakeFatManifestManager) {
	labib, manager := newFatManifestTestBuilder(t, "", localConfigSha, sha256Prefix)
	manager.tagFolder = []utils.ResultItem{
		{Repo: "docker-local", Path: "app/1", Name: FatManifestJsonFile, Sha256: "list", Properties: manifestDigestProps(fatManifestDigest)},
		{Repo: "docker-local", Path: "app/1", Name: ManifestJsonFile, Sha256: "stale", Properties: manifestDigestProps(staleManifestDigest)},
	}
	manager.files["docker-local/app/1/"+ManifestJsonFile] = `{"config":{"digest":"` + staleConfigDigest + `"}}`
	return &RemoteAgentBuildInfoBuilder{buildInfoBuilder: labib.buildInfoBuilder, manifestSha2: manifestSha2}, manager
}

// RTECO-1727: the manifest list of the image is used, not the manifest left by an earlier push.
func TestRemoteAgentBuildPrefersFatManifestOfImage(t *testing.T) {
	rabib, _ := newStaleManifestTestBuilder(t, fatManifestDigest)

	buildInfo, err := rabib.Build("")
	require.NoError(t, err)
	require.NotNil(t, buildInfo)
	require.Len(t, buildInfo.Modules, 3)
	assert.Equal(t, "app:1", buildInfo.Modules[0].Id)
	assert.Equal(t, []string{FatManifestJsonFile}, artifactNames(buildInfo.Modules[0]))
	assert.Equal(t, "linux/arm64/app:1", buildInfo.Modules[1].Id)
	assert.Equal(t, "attestations/app:1", buildInfo.Modules[2].Id)
}

// RTECO-1727: a manifest whose config layer isn't next to it fails with an error instead of a nil pointer panic.
func TestRemoteAgentBuildMissingConfigLayer(t *testing.T) {
	rabib, _ := newStaleManifestTestBuilder(t, staleManifestDigest)

	buildInfo, err := rabib.Build("")
	assert.Nil(t, buildInfo)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "couldn't find the config layer '"+staleConfigDigest+"'")
}

func TestIsSingleManifestImage(t *testing.T) {
	manifestItem := &utils.ResultItem{Name: ManifestJsonFile, Properties: manifestDigestProps(staleManifestDigest)}
	fatManifestItem := &utils.ResultItem{Name: FatManifestJsonFile, Properties: manifestDigestProps(fatManifestDigest)}
	testCases := []struct {
		name         string
		results      map[string]*utils.ResultItem
		manifestSha2 string
		expected     bool
	}{
		{name: "manifest only", results: map[string]*utils.ResultItem{ManifestJsonFile: manifestItem}, manifestSha2: fatManifestDigest, expected: true},
		{name: "manifest list only", results: map[string]*utils.ResultItem{FatManifestJsonFile: fatManifestItem}, manifestSha2: fatManifestDigest, expected: false},
		{name: "both, image is the list", results: map[string]*utils.ResultItem{ManifestJsonFile: manifestItem, FatManifestJsonFile: fatManifestItem}, manifestSha2: fatManifestDigest, expected: false},
		{name: "both, image is the manifest", results: map[string]*utils.ResultItem{ManifestJsonFile: manifestItem, FatManifestJsonFile: fatManifestItem}, manifestSha2: staleManifestDigest, expected: true},
		{name: "both, image is neither", results: map[string]*utils.ResultItem{ManifestJsonFile: manifestItem, FatManifestJsonFile: fatManifestItem}, manifestSha2: localConfigSha, expected: true},
		{name: "both, no image digest", results: map[string]*utils.ResultItem{ManifestJsonFile: manifestItem, FatManifestJsonFile: fatManifestItem}, manifestSha2: "", expected: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			rabib := &RemoteAgentBuildInfoBuilder{buildInfoBuilder: &buildInfoBuilder{image: NewImage("my.jfrog.io/docker-local/app:1")}, manifestSha2: testCase.manifestSha2}
			assert.Equal(t, testCase.expected, rabib.isSingleManifestImage(testCase.results))
		})
	}
}
