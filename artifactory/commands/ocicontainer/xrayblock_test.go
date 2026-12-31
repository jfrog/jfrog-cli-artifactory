package ocicontainer

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jfrog/jfrog-client-go/utils/errorutils"
	"github.com/stretchr/testify/assert"
)

// The answer of Artifactory to a download that the Xray policy "Block download of unscanned artifacts" blocks.
func newXrayBlockedError() error {
	return &errorutils.HttpResponseError{
		StatusCode: http.StatusForbidden,
		Status:     "403 Forbidden",
		Body:       []byte(`{"errors":[{"status":403,"message":"Artifact download request rejected: docker-local/app/1/manifest.json was not downloaded due to the download blocking policy configured in Xray for docker-local."}]}`),
	}
}

func TestIsXrayDownloadBlockedError(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "xray block", err: newXrayBlockedError(), expected: true},
		{name: "wrapped xray block", err: fmt.Errorf("download failed: %w", newXrayBlockedError()), expected: true},
		{name: "403 without xray", err: &errorutils.HttpResponseError{StatusCode: http.StatusForbidden, Body: []byte("permission denied")}},
		{name: "404 mentioning xray", err: &errorutils.HttpResponseError{StatusCode: http.StatusNotFound, Body: []byte("xray")}},
		{name: "not an http error", err: errors.New("403 xray")},
		{name: "nil", err: nil},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, IsXrayDownloadBlockedError(testCase.err))
		})
	}
}

func TestBuildFatManifestXrayBlocked(t *testing.T) {
	testCases := []struct {
		name        string
		blockedFile func(platformFolder string) string
	}{
		{name: "manifest list blocked", blockedFile: func(string) string { return testFatManifest }},
		{name: "platform manifest blocked", blockedFile: func(platformFolder string) string { return "docker-local/" + platformFolder + "/manifest.json" }},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			builder, manager := newFatManifestTestBuilder(t, localConfigSha, localConfigSha, sha256Prefix)
			manager.xrayBlocked = map[string]bool{testCase.blockedFile("app/" + sha256Prefix + platformHex): true}
			buildInfo, err := builder.Build("")
			assert.True(t, IsXrayDownloadBlockedError(err), "expected the Xray block error, got: %v", err)
			assert.Nil(t, buildInfo)
			assert.Empty(t, manager.taggedFiles)
		})
	}
}
