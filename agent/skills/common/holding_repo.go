package common

import (
	"fmt"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-core/v2/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

const maxVirtualDepth = 3

// repoLookup reads repositories. It is a struct of functions, so that tests can replace the server.
type repoLookup struct {
	// details returns the class (local, remote, virtual) and the members of a virtual repository.
	details func(repoKey string) (class string, members []string, err error)
	// hasFile reports whether the file exists in the repository.
	hasFile func(repoPath string) bool
}

// ResolveHoldingRepo returns the repository where the evidence of a local skill is stored.
// For a virtual repository, it returns the member repository that holds the skill zip. The default
// deployment repository is tried first, then the other members in their order.
// For any other repository, or when no member holds the zip, it returns repoKey.
func ResolveHoldingRepo(serverDetails *config.ServerDetails, repoKey, slug, version string) string {
	sm, err := utils.CreateServiceManager(serverDetails, 3, 0, false)
	if err != nil {
		return repoKey
	}
	lookup := repoLookup{
		details: func(key string) (string, []string, error) {
			return agentcommon.RepoClassAndMembers(sm, key)
		},
		hasFile: func(repoPath string) bool {
			_, err := sm.FileInfo(repoPath)
			return err == nil
		},
	}
	return resolveHoldingRepo(lookup, repoKey, slug, version)
}

func resolveHoldingRepo(lookup repoLookup, repoKey, slug, version string) string {
	if member := findHoldingMember(lookup, repoKey, slug, version, 0); member != "" {
		if member != repoKey {
			log.Debug(fmt.Sprintf("Virtual repository '%s': the skill is in member '%s'. Looking up evidence there.", repoKey, member))
		}
		return member
	}
	return repoKey
}

func findHoldingMember(lookup repoLookup, repoKey, slug, version string, depth int) string {
	class, members, err := lookup.details(repoKey)
	if err != nil {
		log.Debug("could not read repository", repoKey+":", err.Error())
		return ""
	}
	if class == "remote" {
		return "" // A remote repository holds GitHub skills only. Do not ask it for a local file.
	}
	if class != "virtual" {
		if lookup.hasFile(fmt.Sprintf("%s/%s/%s/%s-%s.zip", repoKey, slug, version, slug, version)) {
			return repoKey
		}
		return ""
	}
	if depth >= maxVirtualDepth {
		return ""
	}
	for _, member := range members {
		if found := findHoldingMember(lookup, member, slug, version, depth+1); found != "" {
			return found
		}
	}
	return ""
}
