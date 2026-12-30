package common

import (
	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
)

// skillsIndexFolder is the folder where Artifactory keeps the Skills index of a repository:
// .skills/skills.json, .skills/<slug>/versions.json and .skills/<slug>/versions/<version>.json.
const skillsIndexFolder = ".skills"

// DeleteSkillVersion deletes the entire version directory for a skill. When that was the skill's
// last version, it also deletes the skill's folder and its .skills/<slug>/ index folder: Artifactory
// removes the version from the index but leaves the slug's index folder behind (RTECO-2491).
func DeleteSkillVersion(serverDetails *config.ServerDetails, repoKey, slug, version string) error {
	if err := agentcommon.DeleteVersion(serverDetails, repoKey, slug, version); err != nil {
		return err
	}
	agentcommon.DeleteFolderIfParentGone(serverDetails, repoKey, slug, skillsIndexFolder+"/"+slug)
	return nil
}
