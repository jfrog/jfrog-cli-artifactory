package common

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jfrog/jfrog-cli-core/v2/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/jfrog/jfrog-client-go/artifactory/services"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// RepoClassAndMembers reads one repository. It returns the class (local, remote or virtual, in lower case)
// and, for a virtual repository, the keys of its member repositories. The default deployment repository
// comes first, because a virtual repository stores new files there.
func RepoClassAndMembers(serviceManager artifactory.ArtifactoryServicesManager, repoKey string) (class string, members []string, err error) {
	var details services.VirtualRepositoryBaseParams
	if err = serviceManager.GetRepository(repoKey, &details); err != nil {
		return "", nil, err
	}
	return strings.ToLower(details.Rclass), deploymentFirst(details.Repositories, details.DefaultDeploymentRepo), nil
}

// LookupRepoClass is RepoClassAndMembers for a server. ok is false when the settings cannot be read (for example, the
// user may not read them). The caller then does not block: the server answers the real request.
func LookupRepoClass(serverDetails *config.ServerDetails, repoKey string) (class string, members []string, ok bool) {
	if serverDetails == nil {
		return "", nil, false
	}
	serviceManager, err := utils.CreateServiceManager(serverDetails, 3, 0, false)
	if err != nil {
		log.Debug("Could not create a service manager to read the repository settings:", err.Error())
		return "", nil, false
	}
	class, members, err = RepoClassAndMembers(serviceManager, repoKey)
	if err != nil {
		log.Debug(fmt.Sprintf("Could not read the settings of repository '%s': %s", repoKey, err.Error()))
		return "", nil, false
	}
	return class, members, true
}

// deploymentFirst returns members with the deployment repository moved to the front.
func deploymentFirst(members []string, deploymentRepo string) []string {
	index := slices.Index(members, deploymentRepo)
	if deploymentRepo == "" || index <= 0 {
		return members
	}
	ordered := []string{deploymentRepo}
	ordered = append(ordered, members[:index]...)
	return append(ordered, members[index+1:]...)
}

// ErrNoDeploymentRepo means that a virtual repository shows no default deployment repository.
// The setting is hidden from users without update permission, or none is set.
var ErrNoDeploymentRepo = errors.New("the virtual repository shows no default deployment repository")

// DeploymentRepo returns the repository that stores the files of a repository. For a virtual repository it is
// the default deployment repository, because the Skills API (Xray status, delete) does not accept a virtual key.
// For any other repository, or when the lookup fails, it returns repoKey.
func DeploymentRepo(serviceManager artifactory.ArtifactoryServicesManager, repoKey string) string {
	repo, _ := ResolveDeploymentRepo(serviceManager, repoKey)
	return repo
}

// ResolveDeploymentRepo is DeploymentRepo with the reason for a fallback. On any error, repo is repoKey.
// The error is ErrNoDeploymentRepo for a virtual repository without a visible default deployment repository,
// or the error of the repository lookup.
func ResolveDeploymentRepo(serviceManager artifactory.ArtifactoryServicesManager, repoKey string) (repo string, err error) {
	var details services.VirtualRepositoryBaseParams
	if err := serviceManager.GetRepository(repoKey, &details); err != nil {
		log.Debug("could not read repository", repoKey+":", err.Error())
		return repoKey, err
	}
	if !strings.EqualFold(details.Rclass, "virtual") {
		return repoKey, nil
	}
	if details.DefaultDeploymentRepo == "" {
		return repoKey, ErrNoDeploymentRepo
	}
	return details.DefaultDeploymentRepo, nil
}
