package delete

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/stretchr/testify/assert"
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

// The delete goes to the repository that was given, whatever its class. The answer of the server is the result.
func TestDeleteCommand_SendsToTheGivenRepository(t *testing.T) {
	for _, repoKey := range []string{"skills-virtual", "skills-github"} {
		var gotMethod, gotPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod, gotPath = r.Method, r.URL.Path
			w.WriteHeader(http.StatusNotFound)
		}))

		err := NewDeleteCommand().
			SetServerDetails(&config.ServerDetails{ArtifactoryUrl: srv.URL + "/artifactory/"}).
			SetSlug("complain").SetRepoKey(repoKey).SetVersion("1.0.0").Run()
		srv.Close()

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "HTTP 404")
		assert.Equal(t, http.MethodDelete, gotMethod)
		assert.Equal(t, "/artifactory/"+repoKey+"/complain/1.0.0/", gotPath, "no repository lookup, no other request")
	}
}
