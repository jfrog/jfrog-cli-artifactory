package delete

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeleteCommand_MissingVersion(t *testing.T) {
	cmd := NewDeleteCommand().
		SetSlug("test-skill").
		SetRepoKey("repo")
	err := cmd.Run()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "--version is required")
}

func TestDeleteCommand_DryRun(t *testing.T) {
	cmd := NewDeleteCommand().
		SetSlug("test-skill").
		SetRepoKey("repo").
		SetVersion("1.0.0").
		SetDryRun(true)
	// Dry run should succeed without actually calling any server.
	err := cmd.Run()
	assert.NoError(t, err)
}

// repoServer answers the repository settings request with settingsStatus and body, and any DELETE with deleteStatus.
// It records every request.
func repoServer(t *testing.T, settingsStatus int, settingsBody string, deleteStatus int) (*config.ServerDetails, *[]string) {
	t.Helper()
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/artifactory/api/repositories/"):
			w.WriteHeader(settingsStatus)
			writeBody(t, w, settingsBody)
		case r.Method == http.MethodDelete:
			w.WriteHeader(deleteStatus)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(srv.Close)
	return &config.ServerDetails{ArtifactoryUrl: srv.URL + "/artifactory/"}, &requests
}

func deleteCommand(details *config.ServerDetails, repoKey string, dryRun bool) *DeleteCommand {
	return NewDeleteCommand().SetServerDetails(details).SetSlug("complain").SetRepoKey(repoKey).SetVersion("1.0.0").SetDryRun(dryRun)
}

func TestDeleteCommand_VirtualRepositoryFailsBeforeAnyDelete(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		details, requests := repoServer(t, http.StatusOK, `{"rclass":"virtual","repositories":["skills-local","skills-github"]}`, http.StatusOK)

		err := deleteCommand(details, "skills-virtual", dryRun).Run()

		require.Error(t, err, "dryRun=%v", dryRun)
		assert.Contains(t, err.Error(), "cannot delete through virtual repository 'skills-virtual'")
		assert.Contains(t, err.Error(), "skills-local, skills-github")
		assert.Equal(t, []string{"GET /artifactory/api/repositories/skills-virtual"}, *requests, "no delete and no version lookup, dryRun=%v", dryRun)
	}
}

func TestDeleteCommand_RemoteRepositoryFailsBeforeAnyDelete(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		details, requests := repoServer(t, http.StatusOK, `{"rclass":"remote"}`, http.StatusOK)

		err := deleteCommand(details, "skills-github", dryRun).Run()

		require.Error(t, err, "dryRun=%v", dryRun)
		assert.Contains(t, err.Error(), "cannot delete from remote repository 'skills-github'")
		assert.Equal(t, []string{"GET /artifactory/api/repositories/skills-github"}, *requests, "dryRun=%v", dryRun)
	}
}

func TestDeleteCommand_LocalRepositoryDeletes(t *testing.T) {
	details, requests := repoServer(t, http.StatusOK, `{"rclass":"local"}`, http.StatusOK)

	require.NoError(t, deleteCommand(details, "skills-local", false).Run())

	assert.Equal(t, []string{
		"GET /artifactory/api/repositories/skills-local",
		"DELETE /artifactory/skills-local/complain/1.0.0/",
	}, *requests)
}

// A user who cannot read the repository settings is not blocked: the server answers the delete request.
func TestDeleteCommand_UnreadableSettingsDoNotBlock(t *testing.T) {
	details, requests := repoServer(t, http.StatusForbidden, `{"errors":[{"status":403}]}`, http.StatusNotFound)

	err := deleteCommand(details, "skills-virtual", false).Run()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 404")
	assert.NotContains(t, err.Error(), "HTTP 404 —", "an empty body adds no dash")
	assert.Equal(t, "DELETE /artifactory/skills-virtual/complain/1.0.0/", (*requests)[len(*requests)-1])
}

// writeBody writes text to the response. A write error fails the test.
func writeBody(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Errorf("write body: %v", err)
	}
}
