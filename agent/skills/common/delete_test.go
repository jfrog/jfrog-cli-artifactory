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

// fakeSkillsArtifactory records requests. The slug folder holds the given remaining versions;
// once it is deleted, the storage API returns 404 for it.
func fakeSkillsArtifactory(t *testing.T, remainingVersions string) (*config.ServerDetails, *[]string) {
	var mu sync.Mutex
	var requests []string
	slugDeleted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/storage/skills-local/my-skill":
			if slugDeleted {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"repo":"skills-local","path":"/my-skill","children":[` + remainingVersions + `]}`))
		case r.Method == http.MethodDelete:
			if r.URL.Path == "/skills-local/my-skill/" {
				slugDeleted = true
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return &config.ServerDetails{ArtifactoryUrl: server.URL + "/"}, &requests
}

func TestDeleteSkillVersion_LastVersionRemovesSkillsIndexFolder(t *testing.T) {
	serverDetails, requests := fakeSkillsArtifactory(t, "")

	require.NoError(t, DeleteSkillVersion(serverDetails, "skills-local", "my-skill", "1.0.0"))
	assert.Equal(t, []string{
		"DELETE /skills-local/my-skill/1.0.0/",
		"GET /api/storage/skills-local/my-skill",
		"DELETE /skills-local/my-skill/",
		"GET /api/storage/skills-local/my-skill",
		"DELETE /skills-local/.skills/my-skill/",
	}, *requests)
}

func TestDeleteSkillVersion_OtherVersionsKeepSkillsIndexFolder(t *testing.T) {
	serverDetails, requests := fakeSkillsArtifactory(t, `{"uri":"/1.0.0","folder":true}`)

	require.NoError(t, DeleteSkillVersion(serverDetails, "skills-local", "my-skill", "1.1.0"))
	assert.NotContains(t, *requests, "DELETE /skills-local/my-skill/")
	assert.NotContains(t, *requests, "DELETE /skills-local/.skills/my-skill/")
}
