package python

import (
	"path/filepath"
	"testing"

	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-cli-core/v2/utils/tests"
	"github.com/jfrog/jfrog-client-go/utils/io/fileutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddRepoToPyprojectFile(t *testing.T) {
	poetryProjectPath, cleanUp := initPoetryTest(t)
	defer cleanUp()
	pyProjectPath := filepath.Join(poetryProjectPath, "pyproject.toml")
	dummyRepoName := "test-repo-name"
	dummyRepoURL := "https://ecosysjfrog.jfrog.io/"

	err := addRepoToPyprojectFile(pyProjectPath, dummyRepoName, dummyRepoURL)
	assert.NoError(t, err)
	// Validate pyproject.toml file content
	content, err := fileutils.ReadFile(pyProjectPath)
	assert.NoError(t, err)
	assert.Contains(t, string(content), dummyRepoURL)
}

func initPoetryTest(t *testing.T) (string, func()) {
	// Create and change directory to test workspace
	testAbs, err := filepath.Abs(filepath.Join("..", "..", "..", "tests", "testdata", "poetry-project"))
	assert.NoError(t, err)
	poetryProjectPath, cleanUp := tests.CreateTestWorkspace(t, testAbs)
	return poetryProjectPath, cleanUp
}

func TestPoetryRepoUrls(t *testing.T) {
	tests := []struct {
		name              string
		repository        string
		serverURL         string
		username          string
		password          string
		accessToken       string
		expectedSourceURL string
		expectedPubURL    string
	}{
		{
			name:              "Basic credentials",
			repository:        "poetry-local",
			serverURL:         "https://my-server.jfrog.io/artifactory",
			username:          "user",
			password:          "pass",
			expectedSourceURL: "https://my-server.jfrog.io/artifactory/api/pypi/poetry-local/simple",
			expectedPubURL:    "https://my-server.jfrog.io/artifactory/api/pypi/poetry-local",
		},
		{
			name:              "Different repository name",
			repository:        "poetry-remote",
			serverURL:         "https://my-server.jfrog.io/artifactory",
			username:          "user",
			password:          "pass",
			expectedSourceURL: "https://my-server.jfrog.io/artifactory/api/pypi/poetry-remote/simple",
			expectedPubURL:    "https://my-server.jfrog.io/artifactory/api/pypi/poetry-remote",
		},
		{
			name:       "Access token",
			repository: "poetry-local",
			serverURL:  "https://my-server.jfrog.io/artifactory",
			// #nosec G101 -- This is a fake test token with no real credentials.
			accessToken:       "fake-test-token-for-unit-testing-only", //nolint:gosec
			expectedSourceURL: "https://my-server.jfrog.io/artifactory/api/pypi/poetry-local/simple",
			expectedPubURL:    "https://my-server.jfrog.io/artifactory/api/pypi/poetry-local",
		},
		{
			name:              "Server URL with trailing slash",
			repository:        "poetry-local",
			serverURL:         "https://my-server.jfrog.io/artifactory/",
			username:          "user",
			password:          "pass",
			expectedSourceURL: "https://my-server.jfrog.io/artifactory/api/pypi/poetry-local/simple",
			expectedPubURL:    "https://my-server.jfrog.io/artifactory/api/pypi/poetry-local",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serverDetails := &config.ServerDetails{
				ArtifactoryUrl: tt.serverURL,
				User:           tt.username,
				Password:       tt.password,
				AccessToken:    tt.accessToken,
			}
			rtUrl, _, _, err := GetPypiRepoUrlWithCredentials(serverDetails, tt.repository, false)
			require.NoError(t, err)

			sourceUrl, publishUrl := poetryRepoUrls(rtUrl)
			// Dependency resolution needs the PEP 503 index; without /simple Poetry finds no versions (RTECO-1772).
			assert.Equal(t, tt.expectedSourceURL, sourceUrl)
			// Publishing needs the upload endpoint, without /simple.
			assert.Equal(t, tt.expectedPubURL, publishUrl)
		})
	}
}

func TestNormalizePoetryRepoName(t *testing.T) {
	for in, expected := range map[string]string{
		"poetry-virtual":         "poetry-virtual",
		"poetry-virtual/simple":  "poetry-virtual",
		"poetry-virtual/simple/": "poetry-virtual",
		"simple":                 "simple",
		"":                       "",
	} {
		assert.Equal(t, expected, normalizePoetryRepoName(in), in)
	}
}

func TestNormalizePoetryRepoFlag(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		expectedRepo string
		expectedArgs []string
	}{
		{"short flag with /simple", []string{"-r", "poetry-local/simple"}, "poetry-local", []string{"-r", "poetry-local"}},
		{"long flag with /simple", []string{"--repository", "poetry-local/simple", "--build"}, "poetry-local", []string{"--repository", "poetry-local", "--build"}},
		{"long flag with equals", []string{"--repository=poetry-local/simple"}, "poetry-local", []string{"--repository=poetry-local"}},
		{"plain repo name", []string{"-r", "poetry-local"}, "poetry-local", []string{"-r", "poetry-local"}},
		{"no repository flag", []string{"--build"}, "", []string{"--build"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, err := normalizePoetryRepoFlag(tt.args)
			require.NoError(t, err)
			assert.Equal(t, tt.expectedRepo, repo)
			assert.Equal(t, tt.expectedArgs, tt.args)
		})
	}
}
