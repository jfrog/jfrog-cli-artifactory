package cli

import (
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/delete"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/install"
	skillslist "github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/list"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/publish"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/search"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/update"
	"github.com/jfrog/jfrog-cli-artifactory/cliutils/flagkit"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
)

// GetSubCommands returns leaf commands for `jf agent skills`.
func GetSubCommands() []components.Command {
	return []components.Command{
		{
			Name:        "list",
			Flags:       flagkit.GetCommandFlags(flagkit.SkillsList),
			Description: "List skills from Artifactory or on the local machine. With --repo (local, remote or virtual repository), shows local skills and GitHub skills already downloaded through the repository, with their source (--filter to filter). GitHub is not searched. To install a skill that is not listed, use --source owner/repo.",
			Action:      skillslist.RunList,
		},
		{
			Name:        "publish",
			Flags:       flagkit.GetCommandFlags(flagkit.SkillsPublish),
			Description: "Publish a skill to a local repository, or to a virtual repository (goes to its default deployment repository). A remote repository cannot receive skills.",
			Arguments:   getPublishArguments(),
			Action:      publish.RunPublish,
		},
		{
			Name:        "install",
			Flags:       flagkit.GetCommandFlags(flagkit.SkillsInstall),
			Aliases:     []string{"add"},
			Description: "Install a skill from Artifactory (alias: add). Local skill: --version. GitHub skill, through a remote or virtual repository: --source owner/repo, with --version as a Git tag or the full 40-character commit (default: latest commit of the default branch). The 0.0.0-<time>-<commit> label shown by list and search is not accepted as --version. Without --source, a skill that has no local version is looked up among the GitHub skills already downloaded through the repository. The command asks before it installs one. In quiet or CI mode it fails, unless --allow-github-install or JFROG_SKILLS_ALLOW_GITHUB_INSTALL=true is set.",
			Arguments:   getInstallArguments(),
			Action:      install.RunInstall,
		},
		{
			Name:        "update",
			Flags:       flagkit.GetCommandFlags(flagkit.SkillsUpdate),
			Description: "Update an installed skill. A GitHub skill is downloaded again and the commit is compared; --version selects a tag or a commit.",
			Arguments:   getUpdateArguments(),
			Action:      update.RunUpdate,
		},
		{
			Name:        "search",
			Flags:       flagkit.GetCommandFlags(flagkit.SkillsSearch),
			Description: "Search for skills in Artifactory. Covers local repositories and GitHub skills already cached in the remote repository. GitHub is not searched. To install a skill that is not listed, use --source owner/repo. Shows the source (--limit and --offset to page).",
			Arguments:   getSearchArguments(),
			Action:      search.RunSearch,
		},
		{
			Name:        "delete",
			Flags:       flagkit.GetCommandFlags(flagkit.SkillsDelete),
			Description: "Delete a specific skill version from Artifactory. Not available on a remote repository (skills from GitHub cannot be deleted).",
			Arguments:   getDeleteArguments(),
			Action:      delete.RunDelete,
		},
	}
}

func getPublishArguments() []components.Argument {
	return []components.Argument{
		{
			Name:        "path",
			Description: "Path to the skill folder containing SKILL.md.",
		},
	}
}

func getSearchArguments() []components.Argument {
	return []components.Argument{
		{
			Name:        "query",
			Description: "Skill name or search term.",
		},
	}
}

func getInstallArguments() []components.Argument {
	return []components.Argument{
		{
			Name:        "slug",
			Description: "Skill slug to install.",
		},
	}
}

func getUpdateArguments() []components.Argument {
	return []components.Argument{
		{
			Name:        "slug",
			Description: "Skill slug to update.",
		},
	}
}

func getDeleteArguments() []components.Argument {
	return []components.Argument{
		{
			Name:        "slug",
			Description: "Skill slug to delete.",
		},
	}
}
