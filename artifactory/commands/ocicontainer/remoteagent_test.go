package ocicontainer

import (
	"testing"

	"github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testImageDigest = "sha256:image"
	testStaleDigest = "sha256:stale"
)

func manifestFileResult(name, digest string) *utils.ResultItem {
	return &utils.ResultItem{Repo: "docker-local", Path: "app/1", Name: name,
		Properties: []utils.Property{{Key: "docker.manifest.digest", Value: digest}}}
}

func TestIsSingleManifestImage(t *testing.T) {
	testCases := []struct {
		name         string
		results      map[string]*utils.ResultItem
		manifestSha2 string
		expected     bool
	}{
		{name: "only manifest.json", results: map[string]*utils.ResultItem{
			ManifestJsonFile: manifestFileResult(ManifestJsonFile, testImageDigest)}, manifestSha2: testImageDigest, expected: true},
		{name: "only list.manifest.json", results: map[string]*utils.ResultItem{
			FatManifestJsonFile: manifestFileResult(FatManifestJsonFile, testImageDigest)}, manifestSha2: testImageDigest, expected: false},
		{name: "both, the list is the image", results: map[string]*utils.ResultItem{
			ManifestJsonFile:    manifestFileResult(ManifestJsonFile, testStaleDigest),
			FatManifestJsonFile: manifestFileResult(FatManifestJsonFile, testImageDigest)}, manifestSha2: testImageDigest, expected: false},
		{name: "both, manifest.json is the image", results: map[string]*utils.ResultItem{
			ManifestJsonFile:    manifestFileResult(ManifestJsonFile, testImageDigest),
			FatManifestJsonFile: manifestFileResult(FatManifestJsonFile, testStaleDigest)}, manifestSha2: testImageDigest, expected: true},
		{name: "both, no image digest", results: map[string]*utils.ResultItem{
			ManifestJsonFile:    manifestFileResult(ManifestJsonFile, testStaleDigest),
			FatManifestJsonFile: manifestFileResult(FatManifestJsonFile, testImageDigest)}, manifestSha2: "", expected: true},
		// Without the property on the list, manifest.json is used as before.
		{name: "both, the list has no digest property", results: map[string]*utils.ResultItem{
			ManifestJsonFile:    manifestFileResult(ManifestJsonFile, testStaleDigest),
			FatManifestJsonFile: {Repo: "docker-local", Path: "app/1", Name: FatManifestJsonFile}}, manifestSha2: testImageDigest, expected: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			builder := &RemoteAgentBuildInfoBuilder{
				buildInfoBuilder: &buildInfoBuilder{image: NewImage("my.jfrog.io/docker-local/app:1")},
				manifestSha2:     testCase.manifestSha2,
			}
			assert.Equal(t, testCase.expected, builder.isSingleManifestImage(testCase.results))
		})
	}
}

func TestGetManifestDigestNil(t *testing.T) {
	assert.Empty(t, getManifestDigest(nil))
}

// A tag folder whose manifest isn't the image's (for example one left by an earlier push) returns an error, not a panic.
func TestCreatePushBuildPropertiesMissingFiles(t *testing.T) {
	const configDigest = "sha256:config"
	builder := &buildInfoBuilder{image: NewImage("my.jfrog.io/docker-local/app:1"), imageSha2: configDigest}
	manifestItem := &utils.ResultItem{Repo: "docker-local", Path: "app/1", Name: ManifestJsonFile}

	t.Run("manifest missing", func(t *testing.T) {
		var err error
		require.NotPanics(t, func() {
			_, _, _, err = builder.createPushBuildProperties(&manifest{}, map[string]*utils.ResultItem{})
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "couldn't find the manifest of image 'my.jfrog.io/docker-local/app:1'")
	})

	t.Run("config layer missing", func(t *testing.T) {
		var err error
		require.NotPanics(t, func() {
			_, _, _, err = builder.createPushBuildProperties(&manifest{}, map[string]*utils.ResultItem{ManifestJsonFile: manifestItem})
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), configDigest)
		assert.Contains(t, err.Error(), "my.jfrog.io/docker-local/app:1")
		assert.Contains(t, err.Error(), "app/1/"+ManifestJsonFile)
	})
}
