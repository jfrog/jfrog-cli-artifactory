package cli

import (
	"testing"

	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSubCommands_DescriptionsAndArguments(t *testing.T) {
	commands := GetSubCommands()
	require.Len(t, commands, 6)

	byName := make(map[string]components.Command, len(commands))
	for _, cmd := range commands {
		byName[cmd.Name] = cmd
	}

	assert.Contains(t, byName["list"].Description, "List skills from Artifactory or on the local machine")

	publish := byName["publish"]
	assert.Contains(t, publish.Description, "Publish a skill to a local repository")
	assert.Equal(t, "Path to the skill folder containing SKILL.md.", publish.Arguments[0].Description)

	installCmd := byName["install"]
	assert.Contains(t, installCmd.Description, "Install a skill from Artifactory")
	assert.Equal(t, []string{"add"}, installCmd.Aliases)
	assert.Equal(t, "Skill slug to install.", installCmd.Arguments[0].Description)

	updateCmd := byName["update"]
	assert.Contains(t, updateCmd.Description, "Update an installed skill")
	assert.Equal(t, "Skill slug to update.", updateCmd.Arguments[0].Description)

	searchCmd := byName["search"]
	assert.Contains(t, searchCmd.Description, "Search for skills in Artifactory")
	assert.Equal(t, "Skill name or search term.", searchCmd.Arguments[0].Description)

	del := byName["delete"]
	assert.Contains(t, del.Description, "Delete a specific skill version from Artifactory")
	assert.Equal(t, "Skill slug to delete.", del.Arguments[0].Description)
}
