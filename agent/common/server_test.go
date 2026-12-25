package common

import (
	"testing"

	"github.com/jfrog/jfrog-cli-artifactory/agent/common/testutil"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeArtifactoryUrl_AppendsArtifactoryPath(t *testing.T) {
	details := &config.ServerDetails{
		ArtifactoryUrl: "https://acme.jfrog.io",
	}
	NormalizeArtifactoryUrl(details)
	assert.Equal(t, "https://acme.jfrog.io/artifactory/", details.ArtifactoryUrl)
	assert.Equal(t, "https://acme.jfrog.io/", details.Url)
}

func TestNormalizeArtifactoryUrl_KeepsExistingArtifactoryPath(t *testing.T) {
	details := &config.ServerDetails{
		ArtifactoryUrl: "https://acme.jfrog.io/artifactory/",
		Url:            "https://acme.jfrog.io/",
	}
	NormalizeArtifactoryUrl(details)
	assert.Equal(t, "https://acme.jfrog.io/artifactory/", details.ArtifactoryUrl)
	assert.Equal(t, "https://acme.jfrog.io/", details.Url)
}

func TestNormalizeArtifactoryUrl_EmptyURL(t *testing.T) {
	details := &config.ServerDetails{}
	NormalizeArtifactoryUrl(details)
	assert.Empty(t, details.ArtifactoryUrl)
}

func TestHasServerConfigFlags(t *testing.T) {
	ctx := &components.Context{}
	assert.False(t, hasServerConfigFlags(ctx))

	ctx.AddStringFlag("url", "https://acme.jfrog.io")
	assert.True(t, hasServerConfigFlags(ctx))
}

func TestGetServerDetails_NoConfiguredServer(t *testing.T) {
	testutil.WithJfrogHome(t)

	ctx := &components.Context{}
	_, err := GetServerDetails(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no default server configured")
}

func saveTestServers(t *testing.T, servers ...*config.ServerDetails) {
	t.Helper()
	require.NoError(t, config.SaveServersConf(servers))
}

func TestGetServerDetails_UsesServerIDFromEnv(t *testing.T) {
	testutil.WithJfrogHome(t)
	saveTestServers(t,
		&config.ServerDetails{ServerId: "default-srv", ArtifactoryUrl: "https://default.example.com/artifactory/", IsDefault: true},
		&config.ServerDetails{ServerId: "env-srv", ArtifactoryUrl: "https://env.example.com/artifactory/"},
	)
	t.Setenv("JFROG_CLI_SERVER_ID", "env-srv")

	details, err := GetServerDetails(&components.Context{})
	require.NoError(t, err)
	assert.Equal(t, "env-srv", details.ServerId)
	assert.Equal(t, "https://env.example.com/artifactory/", details.ArtifactoryUrl)
}

func TestGetServerDetails_EnvServerIDNotConfigured(t *testing.T) {
	testutil.WithJfrogHome(t)
	saveTestServers(t, &config.ServerDetails{ServerId: "default-srv", ArtifactoryUrl: "https://default.example.com/artifactory/", IsDefault: true})
	t.Setenv("JFROG_CLI_SERVER_ID", "missing-srv")

	_, err := GetServerDetails(&components.Context{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing-srv")
	assert.Contains(t, err.Error(), "JFROG_CLI_SERVER_ID")
}

func TestGetServerDetails_DefaultServerWithoutEnv(t *testing.T) {
	testutil.WithJfrogHome(t)
	saveTestServers(t,
		&config.ServerDetails{ServerId: "default-srv", ArtifactoryUrl: "https://default.example.com/artifactory/", IsDefault: true},
		&config.ServerDetails{ServerId: "env-srv", ArtifactoryUrl: "https://env.example.com/artifactory/"},
	)
	t.Setenv("JFROG_CLI_SERVER_ID", "")

	details, err := GetServerDetails(&components.Context{})
	require.NoError(t, err)
	assert.Equal(t, "default-srv", details.ServerId)
}

func TestGetServerDetailsByID_FallsBackToEnv(t *testing.T) {
	testutil.WithJfrogHome(t)
	saveTestServers(t,
		&config.ServerDetails{ServerId: "default-srv", ArtifactoryUrl: "https://default.example.com/artifactory/", IsDefault: true},
		&config.ServerDetails{ServerId: "env-srv", ArtifactoryUrl: "https://env.example.com/artifactory/"},
	)
	t.Setenv("JFROG_CLI_SERVER_ID", "env-srv")

	fromEnv, err := GetServerDetailsByID("")
	require.NoError(t, err)
	assert.Equal(t, "env-srv", fromEnv.ServerId)

	explicit, err := GetServerDetailsByID("default-srv")
	require.NoError(t, err)
	assert.Equal(t, "default-srv", explicit.ServerId, "an explicit server id wins over the environment variable")
}

// With no server id and no default server, the message names the missing default server, not a server with an empty name.
func TestGetServerDetailsByID_NoServerIDNoDefault(t *testing.T) {
	testutil.WithJfrogHome(t)
	saveTestServers(t, &config.ServerDetails{ServerId: "other-srv", ArtifactoryUrl: "https://other.example.com/artifactory/"})
	t.Setenv("JFROG_CLI_SERVER_ID", "")

	_, err := GetServerDetailsByID("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no default server configured")
	assert.NotContains(t, err.Error(), "server ''")
}
