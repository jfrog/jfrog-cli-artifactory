package common

import agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"

const (
	PackageType = "skills"
	RepoEnvVar  = "JFROG_SKILLS_REPO"
	RepoLabel   = "skills"

	// SearchNamePropertyKey is the Artifactory property key for skills name search (--prop).
	SearchNamePropertyKey = "skill.name"
)

// SearchDescriptionPropertyKeys lists description property keys tried in order after property search.
var SearchDescriptionPropertyKeys = []string{"skill.description"}

// RepoOptions resolves repositories for commands that read skills: local, remote and virtual.
func RepoOptions() agentcommon.ResolveRepoOptions {
	return agentcommon.ResolveRepoOptions{
		PackageType: PackageType,
		EnvVar:      RepoEnvVar,
		Label:       RepoLabel,
		RepoKinds:   []string{"local", "remote", "virtual"},
	}
}

// PublishRepoOptions resolves repositories for publish: remote repositories cannot receive skills.
func PublishRepoOptions() agentcommon.ResolveRepoOptions {
	opts := RepoOptions()
	opts.RepoKinds = []string{"local", "virtual"}
	return opts
}
