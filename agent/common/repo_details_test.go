package common

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repoDetailsManager answers GetRepository with a fixed JSON body, or with an error.
type repoDetailsManager struct {
	artifactory.EmptyArtifactoryServicesManager
	body string
	err  error
}

func (m *repoDetailsManager) GetRepository(_ string, details interface{}) error {
	if m.err != nil {
		return m.err
	}
	return json.Unmarshal([]byte(m.body), details)
}

func TestRepoClassAndMembers(t *testing.T) {
	manager := &repoDetailsManager{body: `{"rclass":"Virtual","repositories":["skills-local","skills-remote"]}`}
	class, members, err := RepoClassAndMembers(manager, "skills-virtual")
	require.NoError(t, err)
	assert.Equal(t, "virtual", class)
	assert.Equal(t, []string{"skills-local", "skills-remote"}, members)

	_, _, err = RepoClassAndMembers(&repoDetailsManager{err: errors.New("denied")}, "skills-virtual")
	assert.Error(t, err)
}

func TestDeploymentRepo(t *testing.T) {
	tests := []struct {
		name    string
		manager *repoDetailsManager
		want    string
	}{
		{name: "virtual with a default deployment repository", manager: &repoDetailsManager{body: `{"rclass":"virtual","defaultDeploymentRepo":"skills-local"}`}, want: "skills-local"},
		{name: "virtual without a default deployment repository", manager: &repoDetailsManager{body: `{"rclass":"virtual"}`}, want: "key"},
		{name: "local repository", manager: &repoDetailsManager{body: `{"rclass":"local"}`}, want: "key"},
		{name: "lookup fails", manager: &repoDetailsManager{err: errors.New("denied")}, want: "key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, DeploymentRepo(tt.manager, "key"))
		})
	}
}

func TestResolveDeploymentRepo(t *testing.T) {
	lookupErr := errors.New("denied")
	tests := []struct {
		name     string
		manager  *repoDetailsManager
		wantRepo string
		wantErr  error
	}{
		{name: "virtual with a default deployment repository", manager: &repoDetailsManager{body: `{"rclass":"virtual","defaultDeploymentRepo":"skills-local"}`}, wantRepo: "skills-local"},
		{name: "virtual without a default deployment repository", manager: &repoDetailsManager{body: `{"rclass":"virtual"}`}, wantRepo: "key", wantErr: ErrNoDeploymentRepo},
		{name: "local repository", manager: &repoDetailsManager{body: `{"rclass":"local"}`}, wantRepo: "key"},
		{name: "lookup fails", manager: &repoDetailsManager{err: lookupErr}, wantRepo: "key", wantErr: lookupErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, err := ResolveDeploymentRepo(tt.manager, "key")
			assert.Equal(t, tt.wantRepo, repo)
			if tt.wantErr == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestDeploymentFirst(t *testing.T) {
	tests := []struct {
		name       string
		members    []string
		deployment string
		want       []string
	}{
		{name: "moves the deployment repository to the front", members: []string{"a", "b", "c", "d"}, deployment: "c", want: []string{"c", "a", "b", "d"}},
		{name: "already first", members: []string{"a", "b"}, deployment: "a", want: []string{"a", "b"}},
		{name: "no deployment repository", members: []string{"a", "b"}, deployment: "", want: []string{"a", "b"}},
		{name: "deployment repository is not a member", members: []string{"a", "b"}, deployment: "x", want: []string{"a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, deploymentFirst(tt.members, tt.deployment))
		})
	}
}
