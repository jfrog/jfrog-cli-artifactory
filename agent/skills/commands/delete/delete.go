package delete

import (
	"fmt"
	"strings"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/common"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// DeleteCommand deletes a specific skill version from a repository.
type DeleteCommand struct {
	serverDetails *config.ServerDetails
	repoKey       string
	slug          string
	version       string
	dryRun        bool
}

func NewDeleteCommand() *DeleteCommand {
	return &DeleteCommand{}
}

func (dc *DeleteCommand) SetServerDetails(details *config.ServerDetails) *DeleteCommand {
	dc.serverDetails = details
	return dc
}

func (dc *DeleteCommand) SetRepoKey(repoKey string) *DeleteCommand {
	dc.repoKey = repoKey
	return dc
}

func (dc *DeleteCommand) SetSlug(slug string) *DeleteCommand {
	dc.slug = slug
	return dc
}

func (dc *DeleteCommand) SetVersion(version string) *DeleteCommand {
	dc.version = version
	return dc
}

func (dc *DeleteCommand) SetDryRun(dryRun bool) *DeleteCommand {
	dc.dryRun = dryRun
	return dc
}

func (dc *DeleteCommand) ServerDetails() (*config.ServerDetails, error) {
	return dc.serverDetails, nil
}

func (dc *DeleteCommand) CommandName() string {
	return "skills_delete"
}

func (dc *DeleteCommand) Run() error {
	if dc.version == "" {
		return fmt.Errorf("--version is required for delete")
	}

	if err := dc.checkRepoClass(); err != nil {
		return err
	}

	deletePath := fmt.Sprintf("%s/%s/%s/", dc.repoKey, dc.slug, dc.version)

	if dc.dryRun {
		if dc.serverDetails != nil {
			exists, err := common.VersionExists(dc.serverDetails, dc.repoKey, dc.slug, dc.version)
			if err != nil {
				return fmt.Errorf("failed to verify skill existence: %w", err)
			}
			if !exists {
				// VersionExists doesn't say why. Check the skill itself with one more
				// targeted request instead of paginating ListVersions.
				skillExists, err := common.SkillExists(dc.serverDetails, dc.repoKey, dc.slug)
				if err != nil {
					return fmt.Errorf("failed to verify skill existence: %w", err)
				}
				if !skillExists {
					return fmt.Errorf("repository '%s' or skill '%s' not found", dc.repoKey, dc.slug)
				}
				return fmt.Errorf("skill '%s' v%s not found in repository '%s'", dc.slug, dc.version, dc.repoKey)
			}
		}
		log.Info(fmt.Sprintf("[DRY RUN] Would delete skill '%s' v%s from '%s' (path: %s)", dc.slug, dc.version, dc.repoKey, deletePath))
		return nil
	}

	if err := common.DeleteSkillVersion(dc.serverDetails, dc.repoKey, dc.slug, dc.version); err != nil {
		return err
	}

	log.Info(fmt.Sprintf("Skill '%s' v%s deleted from '%s'.", dc.slug, dc.version, dc.repoKey))
	return nil
}

// checkRepoClass fails early, for a real run and for a dry run, when the repository cannot hold a skill that can be
// deleted: a remote repository only caches skills from GitHub, and a virtual repository does not accept a delete.
// When the class cannot be read (for example, the user cannot read the repository settings), it does not block:
// the server answers the delete request.
func (dc *DeleteCommand) checkRepoClass() error {
	class, members, ok := agentcommon.LookupRepoClass(dc.serverDetails, dc.repoKey)
	if !ok {
		return nil
	}
	switch class {
	case "remote":
		return fmt.Errorf("cannot delete from remote repository '%s': a remote repository only caches skills from GitHub, and they cannot be deleted", dc.repoKey)
	case "virtual":
		hint := "Delete the skill from the local repository that holds it."
		if len(members) > 0 {
			hint = fmt.Sprintf("Delete the skill from the local repository that holds it (members of '%s': %s).", dc.repoKey, strings.Join(members, ", "))
		}
		return fmt.Errorf("cannot delete through virtual repository '%s'. %s", dc.repoKey, hint)
	}
	return nil
}

// RunDelete is the CLI action for `jf agent skills delete`.
func RunDelete(c *components.Context) error {
	if c.GetNumberOfArgs() < 1 {
		return fmt.Errorf("usage: jf agent skills delete <slug> --version <version> [--repo <repo>] [options]")
	}

	slug := c.GetArgumentAt(0)

	serverDetails, err := agentcommon.GetServerDetails(c)
	if err != nil {
		return err
	}

	repoKey, err := agentcommon.ResolveRepo(serverDetails, c.GetStringFlagValue("repo"), agentcommon.IsQuiet(c), common.RepoOptions())
	if err != nil {
		return err
	}

	cmd := NewDeleteCommand().
		SetServerDetails(serverDetails).
		SetRepoKey(repoKey).
		SetSlug(slug).
		SetVersion(c.GetStringFlagValue("version")).
		SetDryRun(c.GetBoolFlagValue("dry-run"))

	return cmd.Run()
}
