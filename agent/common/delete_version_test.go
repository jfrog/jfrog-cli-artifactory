package common

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeArtifactory records requests and answers the storage API for the slug folder with slugFolder.
func fakeArtifactory(t *testing.T, slugFolderStatus int, slugFolder string) (*config.ServerDetails, *[]string) {
	var mu sync.Mutex
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/storage/skills-local/my-skill":
			w.WriteHeader(slugFolderStatus)
			_, _ = w.Write([]byte(slugFolder))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return &config.ServerDetails{ArtifactoryUrl: server.URL + "/"}, &requests
}

func TestDeleteVersion_DeletesEmptySlugFolder(t *testing.T) {
	serverDetails, requests := fakeArtifactory(t, http.StatusOK, `{"repo":"skills-local","path":"/my-skill","children":[]}`)

	require.NoError(t, DeleteVersion(serverDetails, "skills-local", "my-skill", "1.1.0"))
	assert.Equal(t, []string{
		"DELETE /skills-local/my-skill/1.1.0/",
		"GET /api/storage/skills-local/my-skill",
		"DELETE /skills-local/my-skill/",
	}, *requests)
}

func TestDeleteVersion_KeepsSlugFolderWithOtherVersions(t *testing.T) {
	serverDetails, requests := fakeArtifactory(t, http.StatusOK, `{"repo":"skills-local","path":"/my-skill","children":[{"uri":"/1.0.0","folder":true}]}`)

	require.NoError(t, DeleteVersion(serverDetails, "skills-local", "my-skill", "1.1.0"))
	assert.Equal(t, []string{
		"DELETE /skills-local/my-skill/1.1.0/",
		"GET /api/storage/skills-local/my-skill",
	}, *requests)
}

func TestDeleteVersion_SlugFolderCheckFailureDoesNotFailDelete(t *testing.T) {
	serverDetails, requests := fakeArtifactory(t, http.StatusInternalServerError, `{"errors":[]}`)

	require.NoError(t, DeleteVersion(serverDetails, "skills-local", "my-skill", "1.1.0"))
	assert.NotContains(t, *requests, "DELETE /skills-local/my-skill/")
}
