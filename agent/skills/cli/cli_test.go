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

func flagsOf(t *testing.T, name string) map[string]components.Flag {
	t.Helper()
	for _, cmd := range GetSubCommands() {
		if cmd.Name == name {
			flags := make(map[string]components.Flag, len(cmd.Flags))
			for _, flag := range cmd.Flags {
				flags[flag.GetName()] = flag
			}
			return flags
		}
	}
	require.Fail(t, "command not found: "+name)
	return nil
}

func TestDeleteVersionFlagIsMandatory(t *testing.T) {
	version, ok := flagsOf(t, "delete")["version"].(components.StringFlag)
	require.True(t, ok)
	assert.True(t, version.IsMandatory(), "delete requires --version, so the help must not call it optional")
}

func TestInstallAndUpdateVersionHelpNamesGitHubRefs(t *testing.T) {
	for _, name := range []string{"install", "update"} {
		help := flagsOf(t, name)["version"].GetDescription()
		assert.Contains(t, help, "tag", name)
		assert.Contains(t, help, "commit", name)
		assert.Contains(t, help, "label", name)
	}
}

func TestFlagHelpHasNoManualDefaultThatRepeatsTheAutomaticOne(t *testing.T) {
	// A bool flag prints "[Default: false]" by itself, so the description must not add a second default.
	for _, name := range []string{"install", "update", "publish"} {
		for flagName, flag := range flagsOf(t, name) {
			if _, isBool := flag.(components.BoolFlag); isBool {
				assert.NotContains(t, flag.GetDescription(), "[Default:", name+" --"+flagName)
			}
		}
	}
}
