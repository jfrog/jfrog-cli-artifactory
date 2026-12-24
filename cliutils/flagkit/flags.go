package flagkit

import (
	"strconv"

	"github.com/jfrog/jfrog-cli-artifactory/cliutils/cmddefs"
	commonCliUtils "github.com/jfrog/jfrog-cli-core/v2/common/cliutils"
	pluginsCommon "github.com/jfrog/jfrog-cli-core/v2/plugins/common"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
)

const (
	DownloadMinSplitKb    = 5120
	DownloadSplitCount    = 3
	DownloadMaxSplitCount = 15

	// Upload
	UploadMinSplitMb    = 200
	UploadSplitCount    = 5
	UploadChunkSizeMb   = 20
	UploadMaxSplitCount = 100

	// Common
	Retries                = 3
	RetryWaitMilliSecs     = 0
	ArtifactoryTokenExpiry = 3600
	ChunkSize              = "chunk-size"

	// Artifactory's Commands Keys
	Upload                 = "upload"
	Download               = "download"
	DirectDownload         = "direct-download"
	Move                   = "move"
	Copy                   = "copy"
	Delete                 = "delete"
	Properties             = "properties"
	Search                 = "search"
	BuildPublish           = "build-publish"
	BuildAppend            = "build-append"
	BuildScanLegacy        = "build-scan-legacy"
	BuildPromote           = "build-promote"
	BuildDiscard           = "build-discard"
	BuildAddDependencies   = "build-add-dependencies"
	BuildAddGit            = "build-add-git"
	BuildCollectEnv        = "build-collect-env"
	GitLfsClean            = "git-lfs-clean"
	Mvn                    = "mvn"
	MvnConfig              = "mvn-config"
	CocoapodsConfig        = "cocoapods-config"
	SwiftConfig            = "swift-config"
	Gradle                 = "gradle"
	GradleConfig           = "gradle-config"
	DockerPromote          = "docker-promote"
	Docker                 = "docker"
	DockerPush             = "docker-push"
	DockerPull             = "docker-pull"
	ContainerPull          = "container-pull"
	ContainerPush          = "container-push"
	BuildDockerCreate      = "build-docker-create"
	OcStartBuild           = "oc-start-build"
	NpmConfig              = "npm-config"
	NpmInstallCi           = "npm-install-ci"
	NpmPublish             = "npm-publish"
	PnpmConfig             = "pnpm-config"
	Pnpm                   = "pnpm"
	YarnConfig             = "yarn-config"
	Yarn                   = "yarn"
	NugetConfig            = "nuget-config"
	Nuget                  = "nuget"
	Dotnet                 = "dotnet"
	DotnetConfig           = "dotnet-config"
	Go                     = "go"
	GoConfig               = "go-config"
	GoPublish              = "go-publish"
	PipInstall             = "pip-install"
	PipConfig              = "pip-config"
	TerraformConfig        = "terraform-config"
	Terraform              = "terraform"
	Twine                  = "twine"
	PipenvConfig           = "pipenv-config"
	PipenvInstall          = "pipenv-install"
	PoetryConfig           = "poetry-config"
	Poetry                 = "poetry"
	Ping                   = "ping"
	NugetDepsTree          = "nuget-deps-tree"
	RtCurl                 = "rt-curl"
	TemplateConsumer       = "template-consumer"
	ReplicationCreate      = "replication-create"
	RepoCreate             = "repo-create"
	RepoUpdate             = "repo-update"
	RepoDelete             = "repo-delete"
	ReplicationDelete      = "replication-delete"
	PermissionTargetDelete = "permission-target-delete"
	// #nosec G101 -- False positive - no hardcoded credentials.
	ArtifactoryAccessTokenCreate = "artifactory-access-token-create"
	UserCreate                   = "user-create"
	UsersCreate                  = "users-create"
	UsersDelete                  = "users-delete"
	GroupCreate                  = "group-create"
	GroupAddUsers                = "group-add-users"
	GroupDelete                  = "group-delete"
	passphrase                   = "passphrase"
	Revision                     = "revision"
	EtagTimeout                  = "etag-timeout"
	RepoType                     = "repo-type"

	// ReleaseBundleSearch command flags
	ReleaseBundleSearch = "release-bundle-search"
	FilterBy            = "filter-by"
	OrderAsc            = "order-asc"
	OrderBy             = "order-by"
	Includes            = "includes"
	Format              = "format"
	Limit               = "limit"
	Offset              = "offset"

	// Config commands keys
	AddConfig    = "config-add"
	EditConfig   = "config-edit"
	DeleteConfig = "delete-config"

	// *** Artifactory Commands' flags ***
	// Base flags
	url         = "url"
	platformUrl = "platform-url"
	user        = "user"
	password    = "password"
	accessToken = "access-token"
	serverId    = "server-id"

	passwordStdin    = "password-stdin"
	accessTokenStdin = "access-token-stdin"

	// Ssh flags
	sshKeyPath    = "ssh-key-path"
	sshPassphrase = "ssh-passphrase"

	// Client certification flags
	ClientCertPath    = "client-cert-path"
	ClientCertKeyPath = "client-cert-key-path"
	InsecureTls       = "insecure-tls"

	// Sort & limit flags
	sortBy    = "sort-by"
	sortOrder = "sort-order"
	limit     = "limit"
	offset    = "offset"

	// Spec flags
	specFlag = "spec"
	specVars = "spec-vars"

	// Build info flags
	BuildName   = "build-name"
	BuildNumber = "build-number"
	module      = "module"

	// Generic commands flags
	exclusions              = "exclusions"
	Recursive               = "recursive"
	flat                    = "flat"
	build                   = "build"
	excludeArtifacts        = "exclude-artifacts"
	includeDeps             = "include-deps"
	regexpFlag              = "regexp"
	retries                 = "retries"
	retryWaitTime           = "retry-wait-time"
	dryRun                  = "dry-run"
	explode                 = "explode"
	bypassArchiveInspection = "bypass-archive-inspection"
	includeDirs             = "include-dirs"
	props                   = "props"
	targetProps             = "target-props"
	excludeProps            = "exclude-props"
	repoOnly                = "repo-only"
	failNoOp                = "fail-no-op"
	threads                 = "threads"
	syncDeletes             = "sync-deletes"
	quiet                   = "quiet"
	bundle                  = "bundle"
	publicGpgKey            = "gpg-key"
	archiveEntries          = "archive-entries"
	detailedSummary         = "detailed-summary"
	archive                 = "archive"
	syncDeletesQuiet        = syncDeletes + "-" + quiet
	antFlag                 = "ant"
	fromRt                  = "from-rt"
	transitive              = "transitive"
	Status                  = "status"
	MinSplit                = "min-split"
	SplitCount              = "split-count"
	chunkSize               = "chunk-size"

	// Config flags
	interactive   = "interactive"
	EncPassword   = "enc-password"
	BasicAuthOnly = "basic-auth-only"
	Overwrite     = "overwrite"

	// Unique upload flags
	uploadPrefix      = "upload-"
	uploadExclusions  = uploadPrefix + exclusions
	uploadRecursive   = uploadPrefix + Recursive
	uploadFlat        = uploadPrefix + flat
	uploadRegexp      = uploadPrefix + regexpFlag
	uploadExplode     = uploadPrefix + explode
	uploadTargetProps = uploadPrefix + targetProps
	uploadSyncDeletes = uploadPrefix + syncDeletes
	uploadArchive     = uploadPrefix + archive
	uploadMinSplit    = uploadPrefix + MinSplit
	uploadSplitCount  = uploadPrefix + SplitCount
	deb               = "deb"
	symlinks          = "symlinks"
	uploadAnt         = uploadPrefix + antFlag

	// Unique download flags
	downloadPrefix       = "download-"
	downloadRecursive    = downloadPrefix + Recursive
	downloadFlat         = downloadPrefix + flat
	downloadExplode      = downloadPrefix + explode
	downloadProps        = downloadPrefix + props
	downloadExcludeProps = downloadPrefix + excludeProps
	downloadSyncDeletes  = downloadPrefix + syncDeletes
	downloadMinSplit     = downloadPrefix + MinSplit
	downloadSplitCount   = downloadPrefix + SplitCount
	validateSymlinks     = "validate-symlinks"
	skipChecksum         = "skip-checksum"

	// Unique move flags
	movePrefix       = "move-"
	moveRecursive    = movePrefix + Recursive
	moveFlat         = movePrefix + flat
	moveProps        = movePrefix + props
	moveExcludeProps = movePrefix + excludeProps

	// Unique copy flags
	copyPrefix       = "copy-"
	copyRecursive    = copyPrefix + Recursive
	copyFlat         = copyPrefix + flat
	copyProps        = copyPrefix + props
	copyExcludeProps = copyPrefix + excludeProps

	// Unique delete flags
	deletePrefix       = "delete-"
	deleteRecursive    = deletePrefix + Recursive
	deleteProps        = deletePrefix + props
	deleteExcludeProps = deletePrefix + excludeProps
	deleteQuiet        = deletePrefix + quiet

	// Unique search flags
	searchInclude      = "include"
	searchPrefix       = "search-"
	searchRecursive    = searchPrefix + Recursive
	searchProps        = searchPrefix + props
	searchExcludeProps = searchPrefix + excludeProps
	count              = "count"
	searchTransitive   = searchPrefix + transitive

	// Unique properties flags
	propertiesPrefix  = "props-"
	propsRecursive    = propertiesPrefix + Recursive
	propsProps        = propertiesPrefix + props
	propsExcludeProps = propertiesPrefix + excludeProps

	// Unique go publish flags
	goPublishExclusions = GoPublish + exclusions

	// Unique build-publish flags
	buildPublishPrefix = "bp-"
	bpDryRun           = buildPublishPrefix + dryRun
	bpDetailedSummary  = buildPublishPrefix + detailedSummary
	envInclude         = "env-include"
	envExclude         = "env-exclude"
	buildUrl           = "build-url"
	Project            = "project"
	bpOverwrite        = "bpOverwrite"
	collectEnv         = "collect-env"
	collectGitInfo     = "collect-git-info"
	dotGitPath         = "dot-git-path"
	gitConfigFilePath  = "git-config-file-path"
	depExclude         = "dep-exclude-scopes"

	// Unique build-add-dependencies flags
	badPrefix    = "bad-"
	badDryRun    = badPrefix + dryRun
	badRecursive = badPrefix + Recursive
	badRegexp    = badPrefix + regexpFlag
	badFromRt    = badPrefix + fromRt
	badModule    = badPrefix + module

	// Unique build-add-git flags
	configFlag = "config"

	// Unique build-scan flags
	fail = "fail"

	// Unique build-promote flags
	buildPromotePrefix  = "bpr-"
	bprDryRun           = buildPromotePrefix + dryRun
	bprProps            = buildPromotePrefix + props
	comment             = "comment"
	sourceRepo          = "source-repo"
	includeDependencies = "include-dependencies"
	copyFlag            = "copy"
	failFast            = "fail-fast"

	Async = "async"

	// Unique build-discard flags
	buildDiscardPrefix = "bdi-"
	bdiAsync           = buildDiscardPrefix + Async
	maxDays            = "max-days"
	maxBuilds          = "max-builds"
	excludeBuilds      = "exclude-builds"
	deleteArtifacts    = "delete-artifacts"

	repo = "repo"

	// Unique git-lfs-clean flags
	glcPrefix = "glc-"
	glcDryRun = glcPrefix + dryRun
	glcQuiet  = glcPrefix + quiet
	glcRepo   = glcPrefix + repo
	refs      = "refs"

	// Build tool config flags
	global          = "global"
	serverIdResolve = "server-id-resolve"
	serverIdDeploy  = "server-id-deploy"
	repoResolve     = "repo-resolve"
	repoDeploy      = "repo-deploy"

	// Unique maven-config flags
	repoResolveReleases  = "repo-resolve-releases"
	repoResolveSnapshots = "repo-resolve-snapshots"
	repoDeployReleases   = "repo-deploy-releases"
	repoDeploySnapshots  = "repo-deploy-snapshots"
	includePatterns      = "include-patterns"
	excludePatterns      = "exclude-patterns"

	// Unique gradle-config flags
	usesPlugin          = "uses-plugin"
	UseWrapper          = "use-wrapper"
	deployMavenDesc     = "deploy-maven-desc"
	deployIvyDesc       = "deploy-ivy-desc"
	ivyDescPattern      = "ivy-desc-pattern"
	ivyArtifactsPattern = "ivy-artifacts-pattern"

	// Build tool flags
	deploymentThreads = "deployment-threads"
	skipLogin         = "skip-login"
	validateSha       = "validate-sha"

	// Unique docker promote flags
	dockerPromotePrefix = "docker-promote-"
	targetDockerImage   = "target-docker-image"
	sourceTag           = "source-tag"
	targetTag           = "target-tag"
	dockerPromoteCopy   = dockerPromotePrefix + Copy

	// Unique build docker create
	imageFile = "image-file"

	// Unique oc start-build flags
	ocStartBuildPrefix = "oc-start-build-"
	ocStartBuildRepo   = ocStartBuildPrefix + repo

	// Unique npm flags
	npmPrefix             = "npm-"
	npmDetailedSummary    = npmPrefix + detailedSummary
	runNative             = "run-native"
	npmWorkspaces         = "workspaces"
	disableCVSCheck       = "disable-cvs-check"
	failOnUncollectedDeps = "fail-on-uncollected-deps"

	// Unique nuget/dotnet config flags
	nugetV2                  = "nuget-v2"
	allowInsecureConnections = "allow-insecure-connections"

	// Unique go flags
	noFallback = "no-fallback"

	// Unique Terraform flags
	namespace = "namespace"
	provider  = "provider"
	Tag       = "tag"

	// Template user flags
	vars = "vars"

	// User Management flags
	csv            = "csv"
	usersCreateCsv = "users-create-csv"
	usersDeleteCsv = "users-delete-csv"
	UsersGroups    = "users-groups"
	Replace        = "replace"
	Admin          = "admin"

	// Mutual *-access-token-create flags
	Groups      = "groups"
	GrantAdmin  = "grant-admin"
	Expiry      = "expiry"
	Refreshable = "refreshable"
	Audience    = "audience"

	// Unique artifactory-access-token-create flags
	artifactoryAccessTokenCreatePrefix = "rt-atc-"
	rtAtcGroups                        = artifactoryAccessTokenCreatePrefix + Groups
	rtAtcGrantAdmin                    = artifactoryAccessTokenCreatePrefix + GrantAdmin
	rtAtcExpiry                        = artifactoryAccessTokenCreatePrefix + Expiry
	rtAtcRefreshable                   = artifactoryAccessTokenCreatePrefix + Refreshable
	rtAtcAudience                      = artifactoryAccessTokenCreatePrefix + Audience

	// Unique Xray Flags for upload/publish commands
	xrayScan = "scan"

	// *** Distribution Commands' flags ***
	// Base flags
	distUrl = "dist-url"

	// Unique release-bundle-* v1 flags
	releaseBundleV1Prefix = "rbv1-"
	rbDryRun              = releaseBundleV1Prefix + dryRun
	rbRepo                = releaseBundleV1Prefix + repo
	rbPassphrase          = releaseBundleV1Prefix + passphrase
	distTarget            = releaseBundleV1Prefix + target
	rbDetailedSummary     = releaseBundleV1Prefix + detailedSummary
	sign                  = "sign"
	desc                  = "desc"
	releaseNotesPath      = "release-notes-path"
	releaseNotesSyntax    = "release-notes-syntax"
	deleteFromDist        = "delete-from-dist"

	// Common release-bundle-* v1&v2 flags
	DistRules       = "dist-rules"
	site            = "site"
	city            = "city"
	countryCodes    = "country-codes"
	sync            = "sync"
	maxWaitMinutes  = "max-wait-minutes"
	CreateRepo      = "create-repo"
	Priority        = "priority"
	IncludeEvidence = "include-evidence"

	// Unique offline-update flags
	target = "target"

	// Unique scan flags
	xrOutput            = "format"
	BypassArchiveLimits = "bypass-archive-limits"

	// Audit commands
	watches       = "watches"
	repoPath      = "repo-path"
	licenses      = "licenses"
	vuln          = "vuln"
	ExtendedTable = "extended-table"
	MinSeverity   = "min-severity"
	FixableOnly   = "fixable-only"

	// *** Config Commands' flags ***
	configPrefix      = "config-"
	configPlatformUrl = configPrefix + url
	configRtUrl       = "artifactory-url"
	configDistUrl     = "distribution-url"
	configXrUrl       = "xray-url"
	configMcUrl       = "mission-control-url"
	configPlUrl       = "pipelines-url"
	configAccessToken = configPrefix + accessToken
	configUser        = configPrefix + user
	configPassword    = configPrefix + password
	configInsecureTls = configPrefix + InsecureTls

	// Generic commands flags
	name            = "name"
	IncludeRepos    = "include-repos"
	ExcludeRepos    = "exclude-repos"
	IncludeProjects = "include-projects"
	ExcludeProjects = "exclude-projects"

	// Unique lifecycle flags
	Sync                     = "sync"
	lifecyclePrefix          = "lc-"
	lcSync                   = lifecyclePrefix + Sync
	lcProject                = lifecyclePrefix + Project
	Builds                   = "builds"
	lcBuilds                 = lifecyclePrefix + Builds
	ReleaseBundles           = "release-bundles"
	lcReleaseBundles         = lifecyclePrefix + ReleaseBundles
	SigningKey               = "signing-key"
	lcSigningKey             = lifecyclePrefix + SigningKey
	PathMappingPattern       = "mapping-pattern"
	lcPathMappingPattern     = lifecyclePrefix + PathMappingPattern
	PathMappingTarget        = "mapping-target"
	lcPathMappingTarget      = lifecyclePrefix + PathMappingTarget
	lcDryRun                 = lifecyclePrefix + dryRun
	lcIncludeRepos           = lifecyclePrefix + IncludeRepos
	lcExcludeRepos           = lifecyclePrefix + ExcludeRepos
	PromotionType            = "promotion-type"
	lcTag                    = lifecyclePrefix + Tag
	lcProperties             = lifecyclePrefix + Properties
	DeleteProperty           = "del-prop"
	lcDeleteProperties       = lifecyclePrefix + DeleteProperty
	SourceTypeReleaseBundles = "source-type-release-bundles"
	SourceTypeBuilds         = "source-type-builds"
	Draft                    = "draft"
	AddSources               = "add"

	// Skills commands keys
	SkillsPublish = "skills-publish"
	SkillsInstall = "skills-install"
	SkillsUpdate  = "skills-update"
	SkillsSearch  = "skills-search"
	SkillsDelete  = "skills-delete"
	SkillsList    = "skills-list"

	// Agent APM commands key. install/publish/update take only build-info flags; auth always
	// resolves from the default configured JFrog server, no --server-id/--repo/direct-credential
	// override - apm's own registry/config resolution (~/.apm/config.json, apm.yml) is what
	// package managers are for. The generic passthrough takes no flags of its own at all.
	AgentApm = "agent-apm"

	// Agent plugin commands keys
	AgentPluginsPublish = "agent-plugins-publish"
	AgentPluginsInstall = "agent-plugins-install"
	AgentPluginsUpdate  = "agent-plugins-update"
	AgentPluginsDelete  = "agent-plugins-delete"
	AgentPluginsList    = "agent-plugins-list"
	AgentPluginsSearch  = "agent-plugins-search"

	// Agent namespace-specific flags (shared by skills and agent-plugins commands)
	version    = "version"
	agentQuiet = "agent-" + quiet

	// Skills-specific flags
	installPath         = "path"
	agentForce          = "force"
	agentAll            = "all"
	agentSlug           = "slug"
	signingKey          = "signing-key"
	keyAlias            = "key-alias"
	propSearch          = "prop"
	agentFormat         = "agent-" + Format
	skipScan            = "skip-scan"
	autoDeleteOnFailure = "auto-delete-on-failure"
	harness             = "harness"
	projectDir          = "project-dir"
	agentGlobal         = "agent-global"
	agentLimit          = "agent-" + limit
	agentOffset         = "agent-offset"
	skillSource         = "skill-source"
	skillAllowGitHub    = "skill-allow-github-install"
	skillVersion        = "skill-version"
	skillDeleteVersion  = "skill-delete-version"
	agentFilter         = "agent-filter"
	agentSortBy         = "agent-" + sortBy
	agentSortOrder      = "agent-" + sortOrder
	agentCheckUpdates   = "agent-check-updates"
	checkUpdates        = "check-updates"
)

var commandFlags = map[string][]string{
	cmddefs.ReleaseBundleV1Create: {
		distUrl, user, password, accessToken, serverId, specFlag, specVars, targetProps,
		rbDryRun, sign, desc, exclusions, releaseNotesPath, releaseNotesSyntax, rbPassphrase, rbRepo, InsecureTls, distTarget, rbDetailedSummary,
	},
	cmddefs.ReleaseBundleV1Update: {
		distUrl, user, password, accessToken, serverId, specFlag, specVars, targetProps,
		rbDryRun, sign, desc, exclusions, releaseNotesPath, releaseNotesSyntax, rbPassphrase, rbRepo, InsecureTls, distTarget, rbDetailedSummary,
	},
	cmddefs.ReleaseBundleV1Sign: {
		distUrl, user, password, accessToken, serverId, rbPassphrase, rbRepo,
		InsecureTls, rbDetailedSummary,
	},
	cmddefs.ReleaseBundleV1Distribute: {
		distUrl, user, password, accessToken, serverId, rbDryRun, DistRules,
		site, city, countryCodes, sync, maxWaitMinutes, InsecureTls, CreateRepo,
	},
	cmddefs.ReleaseBundleV1Delete: {
		distUrl, user, password, accessToken, serverId, rbDryRun, DistRules,
		site, city, countryCodes, sync, maxWaitMinutes, InsecureTls, deleteFromDist, deleteQuiet,
	},
	cmddefs.ReleaseBundleCreate: {
		platformUrl, user, password, accessToken, serverId, lcSigningKey, lcSync, lcProject, lcBuilds, lcReleaseBundles,
		specFlag, specVars, BuildName, BuildNumber, SourceTypeReleaseBundles, SourceTypeBuilds, Draft,
	},
	cmddefs.ReleaseBundleUpdate: {
		platformUrl, user, password, accessToken, serverId, lcSync, lcProject,
		specFlag, specVars, SourceTypeReleaseBundles, SourceTypeBuilds, AddSources,
	},
	cmddefs.ReleaseBundleFinalize: {
		platformUrl, user, password, accessToken, serverId, lcSigningKey, lcSync, lcProject,
	},
	cmddefs.ReleaseBundlePromote: {
		platformUrl, user, password, accessToken, serverId, lcSigningKey, lcSync, lcProject, lcIncludeRepos,
		lcExcludeRepos, PromotionType,
	},
	cmddefs.ReleaseBundleDistribute: {
		platformUrl, user, password, accessToken, serverId, lcProject, DistRules, site, city, countryCodes,
		lcDryRun, CreateRepo, lcPathMappingPattern, lcPathMappingTarget, lcSync, maxWaitMinutes, Priority, IncludeEvidence,
	},
	cmddefs.ReleaseBundleDeleteLocal: {
		platformUrl, user, password, accessToken, serverId, deleteQuiet, lcSync, lcProject,
	},
	cmddefs.ReleaseBundleDeleteRemote: {
		platformUrl, user, password, accessToken, serverId, deleteQuiet, lcDryRun, DistRules, site, city, countryCodes,
		lcSync, maxWaitMinutes, lcProject, Priority,
	},
	cmddefs.ReleaseBundleExport: {
		platformUrl, user, password, accessToken, serverId, lcPathMappingTarget, lcPathMappingPattern, Project,
		downloadMinSplit, downloadSplitCount,
	},
	cmddefs.ReleaseBundleImport: {
		user, password, accessToken, serverId, platformUrl,
	},
	cmddefs.ReleaseBundleAnnotate: {
		platformUrl, user, password, accessToken, serverId, lcProject, lcTag, lcProperties, lcDeleteProperties, propsRecursive,
	},
	AddConfig: {
		interactive, EncPassword, configPlatformUrl, configRtUrl, configDistUrl, configXrUrl, configMcUrl, configPlUrl, configUser, configPassword, configAccessToken, sshKeyPath, sshPassphrase, ClientCertPath,
		ClientCertKeyPath, BasicAuthOnly, configInsecureTls, Overwrite, passwordStdin, accessTokenStdin,
	},
	EditConfig: {
		interactive, EncPassword, configPlatformUrl, configRtUrl, configDistUrl, configXrUrl, configMcUrl, configPlUrl, configUser, configPassword, configAccessToken, sshKeyPath, sshPassphrase, ClientCertPath,
		ClientCertKeyPath, BasicAuthOnly, configInsecureTls, passwordStdin, accessTokenStdin,
	},
	DeleteConfig: {
		deleteQuiet,
	},
	Upload: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath, uploadTargetProps,
		ClientCertKeyPath, specFlag, specVars, BuildName, BuildNumber, module, uploadExclusions, deb,
		uploadRecursive, uploadFlat, uploadRegexp, retries, retryWaitTime, dryRun, uploadExplode, symlinks, includeDirs,
		failNoOp, threads, uploadSyncDeletes, syncDeletesQuiet, InsecureTls, detailedSummary, Project,
		uploadAnt, uploadArchive, uploadMinSplit, uploadSplitCount, chunkSize,
	},
	Download: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, specFlag, specVars, BuildName, BuildNumber, module, exclusions, sortBy,
		sortOrder, limit, offset, downloadRecursive, downloadFlat, build, includeDeps, excludeArtifacts, downloadMinSplit, downloadSplitCount,
		retries, retryWaitTime, dryRun, downloadExplode, bypassArchiveInspection, validateSymlinks, bundle, publicGpgKey, includeDirs,
		downloadProps, downloadExcludeProps, failNoOp, threads, archiveEntries, downloadSyncDeletes, syncDeletesQuiet, InsecureTls, detailedSummary, Project,
		skipChecksum,
	},
	DirectDownload: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, specFlag, specVars, BuildName, BuildNumber, module, exclusions,
		downloadRecursive, downloadFlat, build, includeDeps, excludeArtifacts, downloadMinSplit, downloadSplitCount,
		retries, retryWaitTime, dryRun, downloadExplode, threads, downloadSyncDeletes, syncDeletesQuiet, skipChecksum, failNoOp, detailedSummary, Project,
		bypassArchiveInspection, validateSymlinks, InsecureTls, bundle,
	},
	Move: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, specFlag, specVars, exclusions, sortBy, sortOrder, limit, offset, moveRecursive,
		moveFlat, dryRun, build, includeDeps, excludeArtifacts, moveProps, moveExcludeProps, failNoOp, threads, archiveEntries,
		InsecureTls, retries, retryWaitTime, Project,
	},
	Copy: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, specFlag, specVars, exclusions, sortBy, sortOrder, limit, offset, copyRecursive,
		copyFlat, dryRun, build, includeDeps, excludeArtifacts, bundle, copyProps, copyExcludeProps, failNoOp, threads,
		archiveEntries, InsecureTls, retries, retryWaitTime, Project,
	},
	Delete: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, specFlag, specVars, exclusions, sortBy, sortOrder, limit, offset,
		deleteRecursive, dryRun, build, includeDeps, excludeArtifacts, deleteQuiet, deleteProps, deleteExcludeProps, failNoOp, threads, archiveEntries,
		InsecureTls, retries, retryWaitTime, Project,
	},
	Search: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, specFlag, specVars, exclusions, sortBy, sortOrder, limit, offset,
		searchRecursive, build, includeDeps, excludeArtifacts, count, bundle, includeDirs, searchProps, searchExcludeProps, failNoOp, archiveEntries,
		InsecureTls, searchTransitive, retries, retryWaitTime, Project, searchInclude,
	},
	Properties: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, specFlag, specVars, exclusions, sortBy, sortOrder, limit, offset,
		propsRecursive, build, includeDeps, excludeArtifacts, bundle, includeDirs, failNoOp, threads, archiveEntries, propsProps, propsExcludeProps,
		InsecureTls, retries, retryWaitTime, Project, repoOnly,
	},
	BuildPublish: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, buildUrl, bpDryRun,
		envInclude, envExclude, InsecureTls, Project, bpDetailedSummary, bpOverwrite, collectEnv, collectGitInfo, gitConfigFilePath, dotGitPath, depExclude,
	},
	BuildAppend: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, buildUrl, bpDryRun,
		envInclude, envExclude, InsecureTls, Project,
	},
	BuildAddDependencies: {
		specFlag, specVars, uploadExclusions, badRecursive, badRegexp, badDryRun, Project, badFromRt, serverId, badModule,
	},
	BuildAddGit: {
		configFlag, serverId, Project,
	},
	BuildCollectEnv: {
		Project,
	},
	BuildDockerCreate: {
		BuildName, BuildNumber, module, url, user, password, accessToken, sshPassphrase, sshKeyPath,
		serverId, imageFile, Project,
	},
	OcStartBuild: {
		BuildName, BuildNumber, module, Project, serverId, ocStartBuildRepo,
	},
	BuildScanLegacy: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, fail, InsecureTls,
		Project,
	},
	BuildPromote: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, Status, comment,
		sourceRepo, includeDependencies, copyFlag, failFast, bprDryRun, bprProps, InsecureTls, Project,
	},
	BuildDiscard: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, maxDays, maxBuilds,
		excludeBuilds, deleteArtifacts, bdiAsync, InsecureTls, Project,
	},
	GitLfsClean: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, refs, glcRepo, glcDryRun,
		glcQuiet, InsecureTls, retries, retryWaitTime,
	},
	CocoapodsConfig: {
		global, serverIdResolve, repoResolve,
	},
	SwiftConfig: {
		global, serverIdResolve, repoResolve,
	},
	MvnConfig: {
		global, serverIdResolve, serverIdDeploy, repoResolveReleases, repoResolveSnapshots, repoDeployReleases, repoDeploySnapshots, includePatterns, excludePatterns, UseWrapper,
	},
	GradleConfig: {
		global, serverIdResolve, serverIdDeploy, repoResolve, repoDeploy, usesPlugin, UseWrapper, deployMavenDesc,
		deployIvyDesc, ivyDescPattern, ivyArtifactsPattern,
	},
	Mvn: {
		BuildName, BuildNumber, deploymentThreads, InsecureTls, Project, detailedSummary, xrayScan, xrOutput,
	},
	Gradle: {
		BuildName, BuildNumber, deploymentThreads, Project, detailedSummary, xrayScan, xrOutput,
	},
	Docker: {
		BuildName, BuildNumber, module, Project,
		serverId, skipLogin, threads, detailedSummary, watches, repoPath, licenses, xrOutput, fail, ExtendedTable, BypassArchiveLimits, MinSeverity, FixableOnly, vuln,
	},
	DockerPush: {
		BuildName, BuildNumber, module, Project,
		serverId, skipLogin, threads, detailedSummary,
	},
	DockerPull: {
		BuildName, BuildNumber, module, Project,
		serverId, skipLogin,
	},
	DockerPromote: {
		targetDockerImage, sourceTag, targetTag, dockerPromoteCopy, url, user, password, accessToken, sshPassphrase, sshKeyPath,
		serverId,
	},
	ContainerPush: {
		BuildName, BuildNumber, module, url, user, password, accessToken, sshPassphrase, sshKeyPath,
		serverId, skipLogin, threads, Project, detailedSummary, validateSha,
	},
	ContainerPull: {
		BuildName, BuildNumber, module, url, user, password, accessToken, sshPassphrase, sshKeyPath,
		serverId, skipLogin, Project,
	},
	NpmConfig: {
		global, serverIdResolve, serverIdDeploy, repoResolve, repoDeploy,
	},
	NpmInstallCi: {
		BuildName, BuildNumber, module, Project, runNative, disableCVSCheck, failOnUncollectedDeps,
	},
	NpmPublish: {
		BuildName, BuildNumber, module, Project, npmDetailedSummary, xrayScan, xrOutput, runNative, npmWorkspaces,
	},
	PnpmConfig: {
		global, serverIdResolve, repoResolve,
	},
	Pnpm: {
		BuildName, BuildNumber, module, Project,
	},
	YarnConfig: {
		global, serverIdResolve, repoResolve,
	},
	Yarn: {
		BuildName, BuildNumber, module, Project,
	},
	NugetConfig: {
		global, serverIdResolve, repoResolve, nugetV2,
	},
	Nuget: {
		BuildName, BuildNumber, module, Project, allowInsecureConnections,
	},
	DotnetConfig: {
		global, serverIdResolve, repoResolve, nugetV2,
	},
	Dotnet: {
		BuildName, BuildNumber, module, Project,
	},
	GoConfig: {
		global, serverIdResolve, serverIdDeploy, repoResolve, repoDeploy,
	},
	GoPublish: {
		url, user, password, accessToken, BuildName, BuildNumber, module, Project, detailedSummary, goPublishExclusions,
	},
	Go: {
		BuildName, BuildNumber, module, Project, noFallback,
	},
	TerraformConfig: {
		global, serverIdDeploy, repoDeploy,
	},
	Terraform: {
		namespace, provider, Tag, exclusions,
		BuildName, BuildNumber, module, Project,
	},
	Twine: {
		BuildName, BuildNumber, module, Project,
	},
	Ping: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, InsecureTls,
	},
	NugetDepsTree: {},
	RtCurl: {
		serverId,
	},
	PipConfig: {
		global, serverIdResolve, serverIdDeploy, repoResolve, repoDeploy,
	},
	PipInstall: {
		BuildName, BuildNumber, module, Project,
	},
	PipenvConfig: {
		global, serverIdResolve, serverIdDeploy, repoResolve, repoDeploy,
	},
	PipenvInstall: {
		BuildName, BuildNumber, module, Project,
	},
	PoetryConfig: {
		global, serverIdResolve, repoResolve,
	},
	Poetry: {
		BuildName, BuildNumber, module, Project,
	},
	TemplateConsumer: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, vars,
	},
	ReplicationCreate: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, vars,
	},
	RepoCreate: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, vars,
	},
	RepoUpdate: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, vars,
	},
	RepoDelete: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, deleteQuiet,
	},
	ReplicationDelete: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, deleteQuiet,
	},
	PermissionTargetDelete: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, deleteQuiet,
	},
	ArtifactoryAccessTokenCreate: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, ClientCertPath,
		ClientCertKeyPath, rtAtcGroups, rtAtcGrantAdmin, rtAtcExpiry, rtAtcRefreshable, rtAtcAudience,
	},
	UserCreate: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId,
		UsersGroups, Replace, Admin,
	},
	UsersCreate: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId,
		usersCreateCsv, UsersGroups, Replace,
	},
	UsersDelete: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId,
		usersDeleteCsv, deleteQuiet,
	},
	GroupCreate: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId,
		Replace,
	},
	GroupAddUsers: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId,
	},
	GroupDelete: {
		url, user, password, accessToken, sshPassphrase, sshKeyPath, serverId, deleteQuiet,
	},
	ReleaseBundleSearch: {
		Format, OrderBy, FilterBy, OrderAsc, Limit, Offset, Includes, Project,
	},
	SkillsPublish: {
		url, user, password, accessToken, serverId, repo, version, signingKey, keyAlias, agentQuiet, skipScan, autoDeleteOnFailure,
		BuildName, BuildNumber, module, Project,
	},
	AgentPluginsPublish: {
		url, user, password, accessToken, serverId, repo, version, signingKey, keyAlias, agentQuiet,
		BuildName, BuildNumber, module, Project,
	},
	AgentPluginsInstall: {
		url, user, password, accessToken, serverId, repo, version, harness, projectDir, agentGlobal, installPath, agentFormat, agentQuiet,
	},
	AgentPluginsUpdate: {
		url, user, password, accessToken, serverId, repo, version, harness, projectDir, agentGlobal, installPath, agentFormat, agentQuiet, dryRun, agentForce, agentAll, agentSlug,
	},
	AgentPluginsDelete: {
		url, user, password, accessToken, serverId, repo, version, dryRun,
	},
	AgentPluginsList: {
		url, user, password, accessToken, serverId, repo, harness, projectDir, agentGlobal, agentFormat, agentLimit, agentSortBy, agentSortOrder, agentCheckUpdates,
	},
	AgentPluginsSearch: {
		url, user, password, accessToken, serverId, repo, agentFormat,
	},
	SkillsInstall: {
		url, user, password, accessToken, serverId, repo, skillVersion, skillSource, skillAllowGitHub, harness, projectDir, agentGlobal, installPath, agentFormat, agentQuiet,
	},
	SkillsUpdate: {
		url, user, password, accessToken, serverId, repo, skillVersion, skillSource, harness, projectDir, agentGlobal, installPath, agentFormat, agentQuiet, dryRun, agentForce,
	},
	SkillsDelete: {
		url, user, password, accessToken, serverId, repo, skillDeleteVersion, dryRun,
	},
	SkillsSearch: {
		url, user, password, accessToken, serverId, repo, agentFormat, propSearch, agentLimit, agentOffset,
	},
	SkillsList: {
		url, user, password, accessToken, serverId, repo, harness, projectDir, agentGlobal, agentFormat, agentFilter, agentLimit, agentSortBy, agentSortOrder, agentCheckUpdates,
	},
	AgentApm: {
		serverId, BuildName, BuildNumber, module, Project,
	},
}

var flagsMap = map[string]components.Flag{

	// Common commands flags
	url:               components.NewStringFlag(url, "JFrog Platform URL. (example: https://acme.jfrog.io)", components.SetMandatoryFalse()),
	user:              components.NewStringFlag(user, "JFrog username.", components.SetMandatoryFalse()),
	password:          components.NewStringFlag(password, "JFrog password.", components.SetMandatoryFalse()),
	accessToken:       components.NewStringFlag(accessToken, "JFrog access token.", components.SetMandatoryFalse()),
	sshPassphrase:     components.NewStringFlag(sshPassphrase, "SSH key passphrase.", components.SetMandatoryFalse()),
	sshKeyPath:        components.NewStringFlag(sshKeyPath, "SSH key file path.", components.SetMandatoryFalse()),
	serverId:          components.NewStringFlag(serverId, "Server ID configured using the 'jf config' command.", components.SetMandatoryFalse()),
	ClientCertPath:    components.NewStringFlag(ClientCertPath, "Client certificate file in PEM format.", components.SetMandatoryFalse()),
	ClientCertKeyPath: components.NewStringFlag(ClientCertKeyPath, "Private key file for the client certificate in PEM format.", components.SetMandatoryFalse()),
	specFlag:          components.NewStringFlag(specFlag, "Path to a File Spec.", components.SetMandatoryFalse()),
	specVars:          components.NewStringFlag(specVars, "List of semicolon-separated(;) variables in the form of \"key1=value1;key2=value2;...\" (wrapped by quotes) to be replaced in the File Spec. In the File Spec, the variables should be used as follows: ${key1}.", components.SetMandatoryFalse()),
	BuildName:         components.NewStringFlag(BuildName, "Providing this option will collect and record build info for this build name. Build number option is mandatory when this option is provided.", components.SetMandatoryFalse()),
	BuildNumber:       components.NewStringFlag(BuildNumber, "Providing this option will collect and record build info for this build number. Build name option is mandatory when this option is provided.", components.SetMandatoryFalse()),
	module:            components.NewStringFlag(module, "Optional module name for the build-info. Build name and number options are mandatory when this option is provided.", components.SetMandatoryFalse()),
	retries:           components.NewStringFlag(retries, "[Default: "+strconv.Itoa(Retries)+"] Number of HTTP retries.", components.SetMandatoryFalse()),
	retryWaitTime:     components.NewStringFlag(retryWaitTime, "[Default: 0] Number of seconds or milliseconds to wait between retries. The numeric value should either end with s for seconds or ms for milliseconds (for example: 10s or 100ms).", components.SetMandatoryFalse()),
	dryRun:            components.NewBoolFlag(dryRun, "Set to true to disable communication with Artifactory.", components.WithBoolDefaultValueFalse()),
	InsecureTls:       components.NewBoolFlag(InsecureTls, "Set to true to skip TLS certificates verification.", components.WithBoolDefaultValueFalse()),
	detailedSummary:   components.NewBoolFlag(detailedSummary, "Set to true to include a list of the affected files in the command summary.", components.WithBoolDefaultValueFalse()),
	Project:           components.NewStringFlag(Project, "JFrog Artifactory project key.", components.SetMandatoryFalse()),
	failNoOp:          components.NewBoolFlag(failNoOp, "Set to true if you'd like the command to return exit code 2 in case of no files are affected.", components.WithBoolDefaultValueFalse()),
	threads:           components.NewStringFlag(threads, "[Default: "+strconv.Itoa(commonCliUtils.Threads)+"] Number of working threads.", components.SetMandatoryFalse()),
	syncDeletesQuiet:  components.NewBoolFlag(quiet, "[Default: $CI] Set to true to skip the sync-deletes confirmation message.", components.WithBoolDefaultValueFalse()),
	sortBy:            components.NewStringFlag(sortBy, "List of semicolon-separated(;) fields to sort by. The fields must be part of the 'items' AQL domain. For more information, see %sjfrog-artifactory-documentation/artifactory-query-language.", components.SetMandatoryFalse()),
	FilterBy:          components.NewStringFlag(FilterBy, "Filter by Defines a filter using a prefix of the Release Bundle name.", components.SetMandatoryFalse()),
	OrderAsc:          components.NewBoolFlag(OrderAsc, "If set to true then the ascending order will be followed for displaying results.", components.WithBoolDefaultValueFalse()),
	OrderBy:           components.NewStringFlag(OrderBy, "Defines the criterion by which to order the list of promotions: created (standard timestamp or milliseconds), createdBy", components.SetMandatoryFalse()),
	Includes:          components.NewStringFlag(Includes, "Either messages: Returns any error messages generated when creating the Release Bundle version.or permissions: Returns the permission settings for promoting, distributing, and deleting these Release Bundle versions.", components.SetMandatoryFalse()),
	bundle:            components.NewStringFlag(bundle, "If specified, only artifacts of the specified bundle are matched. The value format is bundle-name/bundle-version.", components.SetMandatoryFalse()),
	imageFile:         components.NewStringFlag(imageFile, "[Mandatory] Path to a file which includes one line in the following format: <IMAGE-TAG>@sha256:<MANIFEST-SHA256>.", components.SetMandatoryTrue()),
	ocStartBuildRepo:  components.NewStringFlag(repo, "[Mandatory] The name of the repository to which the image was pushed.", components.SetMandatoryTrue()),
	runNative:         components.NewBoolFlag(runNative, "Set to true if you'd like to use the native client configurations. Note: This flag would invoke native client behind the scenes, has performance implications and does not support deployment view and detailed summary.", components.WithBoolDefaultValueFalse()),
	npmWorkspaces:     components.NewBoolFlag(npmWorkspaces, "Set to true if you'd like to use npm workspaces.", components.WithBoolDefaultValueFalse()),

	// Config specific commands flags
	interactive:       components.NewBoolFlag(interactive, "[Default: true, unless $CI is true] Set to false if you do not want the config command to be interactive. If true, the --url option becomes optional.", components.WithBoolDefaultValueFalse()),
	EncPassword:       components.NewBoolFlag(EncPassword, "[Default: true] If set to false then the configured password will not be encrypted using Artifactory's encryption API.", components.WithBoolDefaultValueFalse()),
	configPlatformUrl: components.NewStringFlag(url, "JFrog platform URL. (example: https://acme.jfrog.io)", components.SetMandatoryFalse()),
	configRtUrl:       components.NewStringFlag(configRtUrl, "JFrog Artifactory URL. (example: https://acme.jfrog.io/artifactory)", components.SetMandatoryFalse()),
	configDistUrl:     components.NewStringFlag(configDistUrl, "JFrog Distribution URL. (example: https://acme.jfrog.io/distribution)", components.SetMandatoryFalse()),
	configXrUrl:       components.NewStringFlag(configXrUrl, "JFrog Xray URL. (example: https://acme.jfrog.io/xray)", components.SetMandatoryFalse()),
	configMcUrl:       components.NewStringFlag(configMcUrl, "JFrog Mission Control URL. (example: https://acme.jfrog.io/mc)", components.SetMandatoryFalse()),
	configPlUrl:       components.NewStringFlag(configPlUrl, "JFrog Pipelines URL. (example: https://acme.jfrog.io/pipelines)", components.SetMandatoryFalse()),
	configUser:        components.NewStringFlag(user, "JFrog Platform username.", components.SetMandatoryFalse()),
	configPassword:    components.NewStringFlag(password, "JFrog Platform password or API key.", components.SetMandatoryFalse()),
	configAccessToken: components.NewStringFlag(accessToken, "JFrog Platform access token.", components.SetMandatoryFalse()),
	BasicAuthOnly:     components.NewBoolFlag(BasicAuthOnly, "Set to true to disable replacing username and password/API key with an automatically created access token that's refreshed hourly. Username and password/API key will still be used with commands which use external tools or the JFrog Distribution service. Can only be passed along with username and password/API key options.", components.WithBoolDefaultValueFalse()),
	configInsecureTls: components.NewBoolFlag(InsecureTls, "Set to true to skip TLS certificates verification, while encrypting the Artifactory password during the config process.", components.WithBoolDefaultValueFalse()),
	Overwrite:         components.NewBoolFlag(Overwrite, "Overwrites the instance configuration if an instance with the same ID already exists.", components.WithBoolDefaultValueFalse()),
	passwordStdin:     components.NewBoolFlag(passwordStdin, "Set to true if you'd like to provide the password via stdin.", components.WithBoolDefaultValueFalse()),
	accessTokenStdin:  components.NewBoolFlag(accessTokenStdin, "Set to true if you'd like to provide the access token via stdin.", components.WithBoolDefaultValueFalse()),

	// Download specific commands flags
	exclusions:              components.NewStringFlag(exclusions, "List of semicolon-separated(;) exclusions. Exclusions can include the * and the ? wildcards.", components.SetMandatoryFalse()),
	sortOrder:               components.NewStringFlag(sortOrder, "[Default: asc] The order by which fields in the 'sort-by' option should be sorted. Accepts 'asc' or 'desc'.", components.SetMandatoryFalse()),
	limit:                   components.NewStringFlag(limit, "The maximum number of items to fetch. Usually used with the 'sort-by' option.", components.SetMandatoryFalse()),
	offset:                  components.NewStringFlag(offset, "The offset from which to fetch items (i.e. how many items should be skipped). Usually used with the 'sort-by' option.", components.SetMandatoryFalse()),
	downloadRecursive:       components.NewBoolFlag(Recursive, "Set to false if you do not wish to include the download of artifacts inside sub-folders in Artifactory.", components.WithBoolDefaultValueTrue()),
	downloadFlat:            components.NewBoolFlag(flat, "Set to true if you do not wish to have the Artifactory repository path structure created locally for your downloaded files.", components.WithBoolDefaultValueFalse()),
	build:                   components.NewStringFlag(build, "If specified, only artifacts of the specified build are matched. The property format is build-name/build-number. If you do not specify the build number, the artifacts are filtered by the latest build number. If the build is assigned to a specific project please provide the project key using the --project flag.", components.SetMandatoryFalse()),
	includeDeps:             components.NewStringFlag(includeDeps, "If specified, also dependencies of the specified build are matched. Used together with the --build flag.", components.SetMandatoryFalse()),
	excludeArtifacts:        components.NewStringFlag(excludeArtifacts, "If specified, build artifacts are not matched. Used together with the --build flag.", components.SetMandatoryFalse()),
	downloadMinSplit:        components.NewStringFlag(MinSplit, "[Default: "+strconv.Itoa(DownloadMinSplitKb)+"] Minimum file size in KB to split into ranges when downloading. Set to -1 for no splits.", components.SetMandatoryFalse()),
	downloadSplitCount:      components.NewStringFlag(SplitCount, "[Default: "+strconv.Itoa(DownloadSplitCount)+"] Number of parts to split a file when downloading. Set to 0 for no splits.", components.SetMandatoryFalse()),
	downloadExplode:         components.NewBoolFlag(explode, "Set to true to extract an archive after it is downloaded from Artifactory.", components.WithBoolDefaultValueFalse()),
	bypassArchiveInspection: components.NewBoolFlag(bypassArchiveInspection, "Set to true to bypass the archive security inspection before it is unarchived. Use it only for trusted archives. Used with the 'explode' option.", components.WithBoolDefaultValueFalse()),
	validateSymlinks:        components.NewBoolFlag(validateSymlinks, "Set to true to perform a checksum validation when downloading symbolic links.", components.WithBoolDefaultValueFalse()),
	publicGpgKey:            components.NewStringFlag(publicGpgKey, "Path to the public GPG key file located on the file system, used to validate downloaded release bundles.", components.SetMandatoryFalse()),
	includeDirs:             components.NewBoolFlag(includeDirs, "Set to true if you'd like to also apply the source path pattern for directories and not just for files.", components.WithBoolDefaultValueFalse()),
	downloadProps:           components.NewStringFlag(props, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts with these properties will be downloaded.", components.SetMandatoryFalse()),
	downloadExcludeProps:    components.NewStringFlag(excludeProps, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts without the specified properties will be downloaded.", components.SetMandatoryFalse()),
	archiveEntries:          components.NewStringFlag(archiveEntries, "This option is no longer supported since version 7.90.5 of Artifactory. If specified, only archive artifacts containing entries matching this pattern are matched. You can use wildcards to specify multiple artifacts.", components.SetMandatoryFalse()),
	downloadSyncDeletes:     components.NewStringFlag(syncDeletes, "Specific path in the local file system, under which to sync dependencies after the download. After the download, this path will include only the dependencies downloaded during this download operation. The other files under this path will be deleted.", components.SetMandatoryFalse()),
	skipChecksum:            components.NewBoolFlag(skipChecksum, "Set to true to skip checksum verification when downloading.", components.WithBoolDefaultValueFalse()),

	// Upload specific commands flags
	uploadTargetProps: components.NewStringFlag(targetProps, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Those properties will be attached to the uploaded artifacts.", components.SetMandatoryFalse()),
	uploadExclusions:  components.NewStringFlag(exclusions, "List of semicolon-separated(;) exclude patterns. Exclude patterns may contain the * and the ? wildcards or a regex pattern, according to the value of the 'regexp' option.", components.SetMandatoryFalse()),
	deb:               components.NewStringFlag(deb, "Used for Debian packages in the form of distribution/component/architecture. If the value for distribution, component or architecture includes a slash, the slash should be escaped with a back-slash.", components.SetMandatoryFalse()),
	uploadRecursive:   components.NewBoolFlag(Recursive, "[Default: true] Set to false if you do not wish to collect artifacts in sub-folders to be uploaded to Artifactory.", components.WithBoolDefaultValueFalse()),
	uploadFlat:        components.NewBoolFlag(flat, "If set to false, files are uploaded according to their file system hierarchy.", components.WithBoolDefaultValueFalse()),
	uploadRegexp:      components.NewBoolFlag(regexpFlag, "Set to true to use a regular expression instead of wildcards expression to collect files to upload.", components.WithBoolDefaultValueFalse()),
	uploadExplode:     components.NewBoolFlag(explode, "Set to true to extract an archive after it is deployed to Artifactory.", components.WithBoolDefaultValueFalse()),
	symlinks:          components.NewBoolFlag(symlinks, "Set to true to preserve symbolic links structure in Artifactory.", components.WithBoolDefaultValueFalse()),
	uploadSyncDeletes: components.NewStringFlag(syncDeletes, "Specific path in Artifactory, under which to sync artifacts after the upload. After the upload, this path will include only the artifacts uploaded during this upload operation. The other files under this path will be deleted.", components.SetMandatoryFalse()),
	uploadAnt:         components.NewBoolFlag(antFlag, "Set to true to use an ant pattern instead of wildcards expression to collect files to upload.", components.WithBoolDefaultValueFalse()),
	uploadArchive:     components.NewStringFlag(archive, "Set to \"zip\" to pack and deploy the files to Artifactory inside a ZIP archive. Currently, the only packaging format supported is zip.", components.SetMandatoryFalse()),
	uploadMinSplit:    components.NewStringFlag(MinSplit, "[Default: "+strconv.Itoa(UploadMinSplitMb)+"] The minimum file size in MiB required to attempt a multi-part upload. This option, as well as the functionality of multi-part upload, requires Artifactory with S3 or GCP storage.", components.SetMandatoryFalse()),
	uploadSplitCount:  components.NewStringFlag(SplitCount, "[Default: "+strconv.Itoa(UploadSplitCount)+"] The maximum number of parts that can be concurrently uploaded per file during a multi-part upload. Set to 0 to disable multi-part upload. This option, as well as the functionality of multi-part upload, requires Artifactory with S3 or GCP storage.", components.SetMandatoryFalse()),
	chunkSize:         components.NewStringFlag(chunkSize, "[Default: "+strconv.Itoa(UploadChunkSizeMb)+"] The upload chunk size in MiB that can be concurrently uploaded during a multi-part upload. This option, as well as the functionality of multi-part upload, requires Artifactory with S3 or GCP storage.", components.SetMandatoryFalse()),

	// Move specific commands flags
	moveRecursive:    components.NewBoolFlag(Recursive, "[Default: true] Set to false if you do not wish to move artifacts inside sub-folders in Artifactory.", components.WithBoolDefaultValueFalse()),
	moveFlat:         components.NewBoolFlag(flat, "If set to false, files are moved according to their file system hierarchy.", components.WithBoolDefaultValueFalse()),
	moveProps:        components.NewStringFlag(props, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts with these properties will be moved.", components.SetMandatoryFalse()),
	moveExcludeProps: components.NewStringFlag(excludeProps, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts without the specified properties will be moved.", components.SetMandatoryFalse()),

	// Copy specific commands flags
	copyRecursive:    components.NewBoolFlag(Recursive, "[Default: true] Set to false if you do not wish to copy artifacts inside sub-folders in Artifactory.", components.WithBoolDefaultValueFalse()),
	copyFlat:         components.NewBoolFlag(flat, "If set to false, files are copied according to their file system hierarchy.", components.WithBoolDefaultValueFalse()),
	copyProps:        components.NewStringFlag(props, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts with these properties will be copied.", components.SetMandatoryFalse()),
	copyExcludeProps: components.NewStringFlag(excludeProps, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts without the specified properties will be copied.", components.SetMandatoryFalse()),

	// Delete specific commands flags
	deleteRecursive:    components.NewBoolFlag(Recursive, "[Default: true] Set to false if you do not wish to delete artifacts inside sub-folders in Artifactory.", components.WithBoolDefaultValueFalse()),
	deleteQuiet:        components.NewBoolFlag(quiet, "[Default: $CI] Set to true to skip the delete confirmation message.", components.WithBoolDefaultValueFalse()),
	deleteProps:        components.NewStringFlag(props, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts with these properties will be deleted.", components.SetMandatoryFalse()),
	deleteExcludeProps: components.NewStringFlag(excludeProps, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts without the specified properties will be deleted.", components.SetMandatoryFalse()),

	// Search specific commands flags
	searchRecursive:    components.NewBoolFlag(Recursive, "[Default: true] Set to false if you do not wish to search artifacts inside sub-folders in Artifactory.", components.WithBoolDefaultValueFalse()),
	count:              components.NewBoolFlag(count, "Set to true to display only the total of files or folders found.", components.WithBoolDefaultValueFalse()),
	searchProps:        components.NewStringFlag(props, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts with these properties will be returned.", components.SetMandatoryFalse()),
	searchExcludeProps: components.NewStringFlag(excludeProps, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts without the specified properties will be returned.", components.SetMandatoryFalse()),
	searchTransitive:   components.NewBoolFlag(transitive, "Set to true to look for artifacts also in remote repositories. The search will run on the first five remote repositories within the virtual repository. Available on Artifactory version 7.17.0 or higher.", components.WithBoolDefaultValueFalse()),
	searchInclude:      components.NewStringFlag(searchInclude, "List of semicolon-separated(;) fields in the form of \"value1;value2;...\". Only the path and the fields that are specified will be returned. The fields must be part of the 'items' AQL domain. For the full supported items list, check %sjfrog-artifactory-documentation/artifactory-query-language.", components.SetMandatoryFalse()),

	// Properties specific commands flags
	propsRecursive:    components.NewBoolFlag(Recursive, "[Default: true] When false, artifacts inside sub-folders in Artifactory will not be affected.", components.WithBoolDefaultValueFalse()),
	propsProps:        components.NewStringFlag(props, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts with these properties are affected.", components.SetMandatoryFalse()),
	propsExcludeProps: components.NewStringFlag(excludeProps, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\". Only artifacts without the specified properties are affected.", components.SetMandatoryFalse()),
	repoOnly:          components.NewBoolFlag(repoOnly, "When true, properties will be applicable only on repository level.", components.WithBoolDefaultValueFalse()),

	// Build Publish and Append specific commands flags
	buildUrl:          components.NewStringFlag(buildUrl, "Can be used for setting the CI server build URL in the build-info.", components.SetMandatoryFalse()),
	bpDryRun:          components.NewBoolFlag(dryRun, "Set to true to get a preview of the recorded build info, without publishing it to Artifactory.", components.WithBoolDefaultValueFalse()),
	envInclude:        components.NewStringFlag(envInclude, "[Default: *] List of patterns in the form of \"value1;value2;...\" Only environment variables match those patterns will be included.", components.SetMandatoryFalse()),
	envExclude:        components.NewStringFlag(envExclude, "[Default: *password*;*psw*;*secret*;*key*;*token*;*auth*] List of case insensitive patterns in the form of \"value1;value2;...\". Environment variables match those patterns will be excluded.", components.SetMandatoryFalse()),
	bpDetailedSummary: components.NewBoolFlag(detailedSummary, "Set to true to get a command summary with details about the build info artifact.", components.WithBoolDefaultValueFalse()),
	bpOverwrite:       components.NewBoolFlag(Overwrite, "Overwrites all existing occurrences of build infos with the provided name and number. Build artifacts will not be deleted.", components.WithBoolDefaultValueFalse()),
	collectEnv:        components.NewBoolFlag(collectEnv, "Set to true to collect all environment variables and add them to the build-info.", components.WithBoolDefaultValueFalse()),
	collectGitInfo:    components.NewBoolFlag(collectGitInfo, "Set to true to collect Git revision and URL from the local .git directory and adds it to the build-info.", components.WithBoolDefaultValueFalse()),
	dotGitPath:        components.NewStringFlag(dotGitPath, "Path to the .git directory. If not provided, the .git directory will be searched in the current working directory or its parent directories. Only respected when collect-git-info is enabled.", components.SetMandatoryFalse()),
	gitConfigFilePath: components.NewStringFlag(gitConfigFilePath, "Path to the git configuration file. Only respected when collect-git-info is enabled.", components.SetMandatoryFalse()),
	depExclude:        components.NewStringFlag(depExclude, "List of semicolon-separated(;) dependency scopes to exclude from the published build info. Relevant for Package managers with supported dependency scopes (e.g. Maven, NPM). For example: \"test;provided\".", components.SetMandatoryFalse()),

	// Build Add Dependencies specific commands flags
	badRecursive: components.NewBoolFlag(Recursive, "[Default: true] Set to false if you do not wish to collect artifacts in sub-folders to be added to the build info.", components.WithBoolDefaultValueFalse()),
	badRegexp:    components.NewBoolFlag(regexpFlag, "Set to true to use a regular expression instead of wildcards expression to collect files to be added to the build info."),
	badDryRun:    components.NewBoolFlag(dryRun, "Set to true to only get a summary of the dependencies that will be added to the build info.", components.WithBoolDefaultValueFalse()),
	badFromRt:    components.NewBoolFlag(fromRt, "Set true to search the files in Artifactory, rather than on the local file system. The --regexp option is not supported when --from-rt is set to true.", components.WithBoolDefaultValueFalse()),
	badModule:    components.NewStringFlag(module, "Optional module name in the build-info for adding the dependency.", components.SetMandatoryFalse()),

	// Build Add Git specific commands flags
	configFlag: components.NewStringFlag(configFlag, "Path to a configuration file.", components.SetMandatoryFalse()),

	// BuildScanLegacy specific commands flags
	fail: components.NewBoolFlag(fail, "Set to true if you'd like the command to return exit code 2 in case of no files are affected.", components.WithBoolDefaultValueFalse()),

	// BuildPromote specific commands flags
	Status:              components.NewStringFlag(Status, "Build promotion status.", components.SetMandatoryFalse()),
	comment:             components.NewStringFlag(comment, "Build promotion comment.", components.SetMandatoryFalse()),
	sourceRepo:          components.NewStringFlag(sourceRepo, "Build promotion source repository.", components.SetMandatoryFalse()),
	includeDependencies: components.NewBoolFlag(includeDependencies, "If true, the build dependencies are also promoted.", components.WithBoolDefaultValueFalse()),
	copyFlag:            components.NewBoolFlag(copyFlag, "If true, the build artifacts and dependencies are copied to the target repository, otherwise they are moved.", components.WithBoolDefaultValueFalse()),
	failFast:            components.NewBoolFlag(failFast, "[Default: true] If true, fail and abort the operation upon receiving an error.", components.WithBoolDefaultValueFalse()),
	bprDryRun:           components.NewBoolFlag(dryRun, "If true, promotion is only simulated. The build is not promoted.", components.WithBoolDefaultValueFalse()),
	bprProps:            components.NewStringFlag(props, "List of semicolon-separated(;) properties in the form of \"key1=value1;key2=value2;...\" to be attached to the build artifacts.", components.SetMandatoryFalse()),

	// BuildDiscard specific commands flags
	maxDays:         components.NewStringFlag(maxDays, "The maximum number of days to keep builds in Artifactory.", components.SetMandatoryFalse()),
	maxBuilds:       components.NewStringFlag(maxBuilds, "The maximum number of builds to store in Artifactory.", components.SetMandatoryFalse()),
	excludeBuilds:   components.NewStringFlag(excludeBuilds, "List of comma-separated(,) build numbers in the form of \"value1,value2,...\", that should not be removed from Artifactory.", components.SetMandatoryFalse()),
	deleteArtifacts: components.NewBoolFlag(deleteArtifacts, "If set to true, automatically removes build artifacts stored in Artifactory.", components.WithBoolDefaultValueFalse()),
	bdiAsync:        components.NewBoolFlag(Async, "If set to true, build discard will run asynchronously and will not wait for response.", components.WithBoolDefaultValueFalse()),

	// GitLfsClean specific commands flags
	refs:      components.NewStringFlag(refs, "[Default: refs/remotes/*] List of comma-separated(,) Git references in the form of \"ref1,ref2,...\" which should be preserved.", components.SetMandatoryFalse()),
	glcRepo:   components.NewStringFlag(repo, "Local Git LFS repository which should be cleaned. If omitted, this is detected from the Git repository.", components.SetMandatoryFalse()),
	glcDryRun: components.NewBoolFlag(dryRun, "If true, cleanup is only simulated. No files are actually deleted.", components.WithBoolDefaultValueFalse()),
	glcQuiet:  components.NewBoolFlag(quiet, "[Default: $CI] Set to true to skip the delete confirmation message.", components.WithBoolDefaultValueFalse()),

	// Config commands flags
	global:          components.NewBoolFlag(global, "Set to true if you'd like the configuration to be global (for all projects). Specific projects can override the global configuration.", components.WithBoolDefaultValueFalse()),
	serverIdResolve: components.NewStringFlag(serverIdResolve, "Artifactory server ID for resolution. The server should be configured using the 'jfrog c add' command.", components.SetMandatoryFalse()),
	repoResolve:     components.NewStringFlag(repoResolve, "Repository for dependencies resolution.", components.SetMandatoryFalse()),

	// MvnConfig specific commands flags
	serverIdDeploy:       components.NewStringFlag(serverIdDeploy, "Artifactory server ID for deployment. The server should be configured using the 'jfrog c add' command.", components.SetMandatoryFalse()),
	repoResolveReleases:  components.NewStringFlag(repoResolveReleases, "Resolution repository for release dependencies.", components.SetMandatoryFalse()),
	repoResolveSnapshots: components.NewStringFlag(repoResolveSnapshots, "Resolution repository for snapshot dependencies.", components.SetMandatoryFalse()),
	repoDeployReleases:   components.NewStringFlag(repoDeployReleases, "Deployment repository for release artifacts.", components.SetMandatoryFalse()),
	repoDeploySnapshots:  components.NewStringFlag(repoDeploySnapshots, "Deployment repository for snapshot artifacts.", components.SetMandatoryFalse()),
	includePatterns:      components.NewStringFlag(includePatterns, "Filter deployed artifacts by setting a wildcard pattern that specifies which artifacts to include. You may provide multiple patterns separated by ', '.", components.SetMandatoryFalse()),
	excludePatterns:      components.NewStringFlag(excludePatterns, "Filter deployed artifacts by setting a wildcard pattern that specifies which artifacts to exclude. You may provide multiple patterns separated by ', '.", components.SetMandatoryFalse()),
	UseWrapper:           components.NewBoolFlag(UseWrapper, "Set to true if you wish to use the wrapper.", components.WithBoolDefaultValueFalse()),

	// GradleConfig specific commands flags
	repoDeploy:          components.NewStringFlag(repoDeploy, "Repository for artifacts deployment.", components.SetMandatoryFalse()),
	usesPlugin:          components.NewBoolFlag(usesPlugin, "Set to true if the Gradle Artifactory Plugin is already applied in the build script.", components.WithBoolDefaultValueFalse()),
	deployMavenDesc:     components.NewBoolFlag(deployMavenDesc, "[Default: true] Set to false if you do not wish to deploy Maven descriptors.", components.WithBoolDefaultValueFalse()),
	deployIvyDesc:       components.NewBoolFlag(deployIvyDesc, "[Default: true] Set to false if you do not wish to deploy Ivy descriptors.", components.WithBoolDefaultValueFalse()),
	ivyDescPattern:      components.NewStringFlag(ivyDescPattern, "[Default: '[organization]/[module]/ivy-[revision].xml' Set the deployed Ivy descriptor pattern.", components.SetMandatoryFalse()),
	ivyArtifactsPattern: components.NewStringFlag(ivyArtifactsPattern, "[Default: '[organization]/[module]/[revision]/[artifact]-[revision](-[classifier]).[ext]' Set the deployed Ivy artifacts pattern.", components.SetMandatoryFalse()),

	// Mvn and Gradle specific commands flags
	deploymentThreads: components.NewStringFlag(threads, "[Default: "+strconv.Itoa(commonCliUtils.Threads)+"] Number of threads for uploading build artifacts.", components.SetMandatoryFalse()),
	xrayScan:          components.NewBoolFlag(xrayScan, "Set if you'd like all files to be scanned by Xray on the local file system prior to the upload, and skip the upload if any of the files are found vulnerable.", components.WithBoolDefaultValueFalse()),
	xrOutput:          components.NewStringFlag(xrOutput, "[Default: table] Defines the output format of the command. Acceptable values are: table, json, simple-json and sarif. Note: the json format doesn't include information about scans that are included as part of the Advanced Security package.", components.SetMandatoryFalse()),

	// Docker specific commands flags
	skipLogin:           components.NewBoolFlag(skipLogin, "Set to true if you'd like the command to skip performing docker login.", components.WithBoolDefaultValueFalse()),
	validateSha:         components.NewBoolFlag(validateSha, "Set to true to enable SHA validation during Docker push.", components.WithBoolDefaultValueFalse()),
	watches:             components.NewStringFlag(watches, "A comma-separated(,) list of Xray watches, to determine Xray's violations creation.", components.SetMandatoryFalse()),
	repoPath:            components.NewStringFlag(repoPath, "Target repo path, to enable Xray to determine watches accordingly.", components.SetMandatoryFalse()),
	licenses:            components.NewBoolFlag(licenses, "Set to true if you'd like to receive licenses from Xray scanning.", components.WithBoolDefaultValueFalse()),
	ExtendedTable:       components.NewBoolFlag(ExtendedTable, "Set to true if you'd like the table to include extended fields such as 'CVSS' & 'Xray Issue Id'. Ignored if the 'format' provided is not 'table'.", components.WithBoolDefaultValueFalse()),
	BypassArchiveLimits: components.NewBoolFlag(BypassArchiveLimits, "Set to true to bypass the indexer-app archive limits.", components.WithBoolDefaultValueFalse()),
	MinSeverity:         components.NewStringFlag(MinSeverity, "Set the minimum severity of issues to display. The following values are accepted: Low, Medium, High or Critical.", components.SetMandatoryFalse()),
	FixableOnly:         components.NewBoolFlag(FixableOnly, "Set to true if you wish to display issues that have a fixed version only.", components.WithBoolDefaultValueFalse()),
	vuln:                components.NewBoolFlag(vuln, "Set to true if you'd like to receive an additional view of all vulnerabilities, regardless of the policy configured in Xray. Ignored if the provided 'format' is 'sarif'.", components.WithBoolDefaultValueFalse()),

	// DockerPromote specific commands flags
	targetDockerImage: components.NewStringFlag("target-docker-image", "Docker target image name.", components.SetMandatoryFalse()),
	sourceTag:         components.NewStringFlag("source-tag", "The tag name to promote.", components.SetMandatoryFalse()),
	targetTag:         components.NewStringFlag("target-tag", "The target tag to assign the image after promotion.", components.SetMandatoryFalse()),
	dockerPromoteCopy: components.NewBoolFlag("copy", "If set true, the Docker image is copied to the target repository, otherwise it is moved.", components.WithBoolDefaultValueFalse()),

	allowInsecureConnections: components.NewBoolFlag(allowInsecureConnections, "Set to true if you wish to configure NuGet sources with unsecured connections. This is recommended for testing purposes only.", components.WithBoolDefaultValueFalse()),
	npmDetailedSummary:       components.NewBoolFlag(detailedSummary, "Set to true to include a list of the affected files in the command summary.", components.WithBoolDefaultValueFalse()),
	nugetV2:                  components.NewBoolFlag(nugetV2, "Set to true if you'd like to use the NuGet V2 protocol when restoring packages from Artifactory.", components.WithBoolDefaultValueFalse()),
	disableCVSCheck:          components.NewBoolFlag(disableCVSCheck, "Set to true to disable the CVS check that verifies if 404 errors are due to blocked packages.", components.WithBoolDefaultValueFalse()),
	failOnUncollectedDeps:    components.NewStringFlag(failOnUncollectedDeps, "Fail the build if a dependency's integrity/checksum can't be collected for build-info. Accepts 'all' (every type), or a comma-separated combination of 'regular', 'peer', 'optional', 'bundle' to fail only for those. Requires --build-name and --build-number.", components.SetMandatoryFalse()),

	// GoPublish specific commands flags
	goPublishExclusions: components.NewStringFlag(exclusions, "List of semicolon-separated(;) exclusions. Exclusions can include the * and the ? wildcards.", components.SetMandatoryFalse()),
	noFallback:          components.NewBoolFlag(noFallback, "Set to true to avoid downloading packages from the VCS, if they are missing in Artifactory.", components.WithBoolDefaultValueFalse()),

	// Terraform specific commands flags
	namespace:       components.NewStringFlag(namespace, "[Mandatory] Terraform namespace.", components.SetMandatoryTrue()),
	provider:        components.NewStringFlag(provider, "[Mandatory] Terraform provider.", components.SetMandatoryTrue()),
	Tag:             components.NewStringFlag(Tag, "[Mandatory] Terraform package tag.", components.SetMandatoryTrue()),
	IncludeProjects: components.NewStringFlag(IncludeProjects, "List of semicolon-separated(;) JFrog Project keys to include in the transfer. You can use wildcards to specify patterns for the JFrog Project keys.", components.SetMandatoryFalse()),
	ExcludeProjects: components.NewStringFlag(ExcludeProjects, "List of semicolon-separated(;) JFrog Projects to exclude from the transfer. You can use wildcards to specify patterns for the project keys.", components.SetMandatoryFalse()),

	// TemplateConsumer specific commands flags
	vars: components.NewStringFlag(vars, "List of semicolon-separated(;) variables in the form of \"key1=value1;key2=value2;...\" (wrapped by quotes) to be replaced in the template. In the template, the variables should be used as follows: ${key1}.", components.SetMandatoryFalse()),

	// ArtifactoryAccessTokenCreate specific commands flags
	rtAtcGroups:      components.NewStringFlag(Groups, "[Default: *] A list of comma-separated(,) groups for the access token to be associated with. Specify * to indicate that this is a 'user-scoped token', i.e., the token provides the same access privileges that the current subject has, and is therefore evaluated dynamically. ", components.SetMandatoryFalse()),
	rtAtcGrantAdmin:  components.NewBoolFlag(GrantAdmin, "Set to true to provide admin privileges to the access token. This is only available for administrators.", components.WithBoolDefaultValueFalse()),
	rtAtcExpiry:      components.NewStringFlag(Expiry, "[Default: "+strconv.Itoa(ArtifactoryTokenExpiry)+"] The time in seconds for which the token will be valid. To specify a token that never expires, set to zero. Non-admin may only set a value that is equal to or less than the default 3600.", components.SetMandatoryFalse()),
	rtAtcRefreshable: components.NewBoolFlag(Refreshable, "Set to true if you'd like the token to be refreshable. A refresh token will also be returned in order to be used to generate a new token once it expires.", components.WithBoolDefaultValueFalse()),
	rtAtcAudience:    components.NewStringFlag(Audience, "A space-separated list of the other Artifactory instances or services that should accept this token identified by their Artifactory Service IDs, as obtained by the 'jfrog rt curl api/system/service_id' command.", components.SetMandatoryFalse()),

	// UserCreate
	Admin:          components.NewBoolFlag(Admin, "Set to true if you'd like to create an admin user.", components.WithBoolDefaultValueFalse()),
	usersCreateCsv: components.NewStringFlag(csv, "[Mandatory] Path to a CSV file with the users' details. The first row of the file is reserved for the cells' headers. It must include \"username\",\"password\",\"email\"", components.SetMandatoryTrue()),
	UsersGroups:    components.NewStringFlag(UsersGroups, "A list of comma-separated(,) groups for the new users to be associated with.` `", components.SetMandatoryFalse()),

	// UsersDelete
	usersDeleteCsv: components.NewStringFlag(csv, "Path to a CSV file with the users' details. The first row of the file is reserved for the cells' headers. It must include \"username\"", components.SetMandatoryFalse()),

	// GroupCreate
	Replace: components.NewBoolFlag(Replace, "Set to true if you'd like existing groups to be replaced.", components.WithBoolDefaultValueFalse()),

	distUrl:              components.NewStringFlag(url, "JFrog Distribution URL. (example: https://acme.jfrog.io/distribution)", components.SetMandatoryFalse()),
	targetProps:          components.NewStringFlag(targetProps, "List of semicolon-separated(;) properties, in the form of \"key1=value1;key2=value2;...\" to be added to the artifacts after distribution of the release bundle.", components.SetMandatoryFalse()),
	rbDryRun:             components.NewBoolFlag(dryRun, "Set to true to disable communication with JFrog Distribution.", components.WithBoolDefaultValueFalse()),
	sign:                 components.NewBoolFlag(sign, "If set to true, automatically signs the release bundle version.", components.WithBoolDefaultValueFalse()),
	desc:                 components.NewStringFlag(desc, "Description of the release bundle.", components.SetMandatoryFalse()),
	releaseNotesPath:     components.NewStringFlag(releaseNotesPath, "Path to a file describes the release notes for the release bundle version.", components.SetMandatoryFalse()),
	releaseNotesSyntax:   components.NewStringFlag(releaseNotesSyntax, "The syntax for the release notes. Can be one of 'markdown', 'asciidoc', or 'plain_text.", components.SetMandatoryFalse()),
	rbPassphrase:         components.NewStringFlag(passphrase, "The passphrase for the signing key.", components.SetMandatoryFalse()),
	rbRepo:               components.NewStringFlag(repo, "A repository name at source Artifactory to store release bundle artifacts in. If not provided, Artifactory will use the default one.", components.SetMandatoryFalse()),
	distTarget:           components.NewStringFlag(target, "The target path for distributed artifacts on the edge node.", components.SetMandatoryFalse()),
	rbDetailedSummary:    components.NewBoolFlag(detailedSummary, "Set to true to get a command summary with details about the release bundle artifact.", components.WithBoolDefaultValueFalse()),
	DistRules:            components.NewStringFlag(DistRules, "Path to distribution rules.", components.SetMandatoryFalse()),
	site:                 components.NewStringFlag(site, "Wildcard filter for site name.", components.SetMandatoryFalse()),
	city:                 components.NewStringFlag(city, "Wildcard filter for site city name.", components.SetMandatoryFalse()),
	countryCodes:         components.NewStringFlag(countryCodes, "List of semicolon-separated(;) wildcard filters for site country codes.", components.SetMandatoryFalse()),
	sync:                 components.NewBoolFlag(sync, "Set to true to enable sync distribution (the command execution will end when the distribution process ends).", components.WithBoolDefaultValueFalse()),
	maxWaitMinutes:       components.NewStringFlag(maxWaitMinutes, "Max minutes to wait for sync distribution."),
	deleteFromDist:       components.NewBoolFlag(deleteFromDist, "Set to true to delete release bundle version in JFrog Distribution itself after deletion is complete.", components.WithBoolDefaultValueFalse()),
	CreateRepo:           components.NewBoolFlag(CreateRepo, "Set to true to create the repository on the edge if it does not exist.", components.WithBoolDefaultValueFalse()),
	IncludeEvidence:      components.NewBoolFlag(IncludeEvidence, "Set to true to also move Evidence attached to the Release Bundle and to the artifacts in its hierarchy to the target.", components.WithBoolDefaultValueFalse()),
	Priority:             components.NewStringFlag(Priority, "Distribution priority. Valid values: low, medium, high. Defaults to medium on the server when omitted.", components.SetMandatoryFalse()),
	lcSync:               components.NewBoolFlag(Sync, "Set to false to run asynchronously.", components.WithBoolDefaultValueTrue()),
	lcProject:            components.NewStringFlag(Project, "Project key associated with the Release Bundle version.", components.SetMandatoryFalse()),
	lcBuilds:             components.NewStringFlag(Builds, "Path to a JSON file containing information of the source builds from which to create a release bundle.", components.SetHiddenStrFlag(), components.SetMandatoryFalse()),
	lcReleaseBundles:     components.NewStringFlag(ReleaseBundles, "Path to a JSON file containing information of the source release bundles from which to create a release bundle.", components.SetHiddenStrFlag(), components.SetMandatoryFalse()),
	lcSigningKey:         components.NewStringFlag(SigningKey, "The GPG/RSA key-pair name given in Artifactory. If the key isn't provided, the command creates or uses the default key.", components.SetMandatoryFalse()),
	lcPathMappingPattern: components.NewStringFlag(PathMappingPattern, "Specify along with "+PathMappingTarget+" to distribute artifacts to a different path on the edge node. You can use wildcards to specify multiple artifacts.", components.SetMandatoryFalse()),
	lcPathMappingTarget: components.NewStringFlag(PathMappingTarget, "The target path for distributed artifacts on the edge node. If not specified, the artifacts will have the same path and name on the edge node, as on the source Artifactory server. "+
		"For flexibility in specifying the distribution path, you can include placeholders in the form of {1}, {2} which are replaced by corresponding tokens in the pattern path that are enclosed in parenthesis.` `", components.SetMandatoryFalse()),
	lcDryRun: components.NewBoolFlag(dryRun, "Set to true to only simulate the distribution of the release bundle.", components.WithBoolDefaultValueFalse()),
	lcIncludeRepos: components.NewStringFlag(IncludeRepos, "List of semicolon-separated(;) repositories to include in the promotion. If this property is left undefined, all repositories (except those specifically excluded) are included in the promotion. "+
		"If one or more repositories are specifically included, all other repositories are excluded.` `", components.SetMandatoryFalse()),
	lcExcludeRepos:           components.NewStringFlag(ExcludeRepos, "List of semicolon-separated(;) repositories to exclude from the promotion.` `", components.SetMandatoryFalse()),
	platformUrl:              components.NewStringFlag(url, "JFrog platform URL. (example: https://acme.jfrog.io)` `", components.SetMandatoryFalse()),
	PromotionType:            components.NewStringFlag(PromotionType, "The promotion type. Can be one of 'copy' or 'move'.", components.WithStrDefaultValue("copy")),
	lcTag:                    components.NewStringFlag(Tag, "Tag to put on Release Bundle version.", components.SetMandatoryFalse()),
	lcProperties:             components.NewStringFlag(Properties, "Properties to put on the of Manifest Release Bundle version.", components.SetMandatoryFalse()),
	lcDeleteProperties:       components.NewStringFlag(DeleteProperty, "Properties to be deleted on the of Manifest Release Bundle version.", components.SetMandatoryFalse()),
	SourceTypeReleaseBundles: components.NewStringFlag(SourceTypeReleaseBundles, "List of semicolon-seperated(;) release bundles in the form of 'name=releaseBundleName1, version=version1; name=releaseBundleName2, version=version2' to be included in the new bundle.", components.SetMandatoryFalse()),
	SourceTypeBuilds:         components.NewStringFlag(SourceTypeBuilds, "List of semicolon-separated(;) builds in the form of 'name=buildName1, id=runID1, include-deps=true; name=buildName2, id=runID2' to be included in the new bundle.", components.SetMandatoryFalse()),
	Draft:                    components.NewBoolFlag(Draft, "Set to true to create the release bundle as a draft. A draft release bundle can be updated and finalized later.", components.WithBoolDefaultValueFalse()),
	AddSources:               components.NewBoolFlag(AddSources, "Add sources to an existing draft release bundle.", components.WithBoolDefaultValueFalse()),

	// Agent namespace-specific flags (shared by skills and agent-plugins commands)
	repo:       components.NewStringFlag(repo, "Repository key in Artifactory.", components.SetMandatoryFalse()),
	version:    components.NewStringFlag(version, "Package version (semver, e.g. 1.2.0) or \"latest\".", components.SetMandatoryFalse()),
	agentQuiet: components.NewBoolFlag(quiet, "Set to true to skip interactive prompts. When the CI environment variable is true, the default is true.", components.WithBoolDefaultValueFalse()),

	// Skills-specific flags
	installPath:         components.NewStringFlag(installPath, "Base directory for a direct install or update: files go under <path>/<slug>. Mutually exclusive with --harness, --project-dir, and --global.", components.SetMandatoryFalse()),
	agentForce:          components.NewBoolFlag(agentForce, "Re-download and reinstall even if the skill is already at the target version.", components.WithBoolDefaultValueFalse()),
	agentAll:            components.NewBoolFlag(agentAll, "Update every installed plugin for the given --harness list to its latest version. Mutually exclusive with --slug, --version, and --path.", components.WithBoolDefaultValueFalse()),
	agentSlug:           components.NewStringFlag(agentSlug, "Slug (name) of the plugin to update. Required unless --all is set.", components.SetMandatoryFalse()),
	signingKey:          components.NewStringFlag(signingKey, "Path to PGP private key for signing evidence. Overrides EVD_SIGNING_KEY_PATH env var.", components.SetMandatoryFalse()),
	keyAlias:            components.NewStringFlag(keyAlias, "Alias for the signing key. Overrides EVD_KEY_ALIAS env var.", components.SetMandatoryFalse()),
	agentFormat:         components.NewStringFlag(Format, "Output format: \"table\" (default) or \"json\".", components.SetMandatoryFalse()),
	propSearch:          components.NewBoolFlag(propSearch, "Use Artifactory property search (skill.name) instead of Skills API search.", components.WithBoolDefaultValueFalse()),
	skipScan:            components.NewBoolFlag(skipScan, "Skip Xray security scan after publish. Can also be set via JFROG_CLI_SKIP_SKILLS_SCAN=true.", components.WithBoolDefaultValueFalse()),
	autoDeleteOnFailure: components.NewBoolFlag(autoDeleteOnFailure, "Automatically delete the artifact if Xray scan identifies it as malicious.", components.WithBoolDefaultValueFalse()),
	harness:             components.NewStringFlag(harness, "Comma-separated harness names for install or update; a single name for list (e.g. cursor, claude-code, vscode). Resolved from ~/.jfrog/agents/agent-config.json first, then built-in fallbacks.", components.SetMandatoryFalse()),
	projectDir:          components.NewStringFlag(projectDir, "Project root directory combined with each agent's project path from config. Default: current directory when --global is not set. Mutually exclusive with --global.", components.SetMandatoryFalse()),
	agentGlobal:         components.NewBoolFlag(global, "Install, update, or list under each agent's global directory from config instead of under the project root. Mutually exclusive with --project-dir.", components.WithBoolDefaultValueFalse()),
	agentLimit:          components.NewStringFlag(limit, "Maximum number of skills to return. Fetches all by default.", components.SetMandatoryFalse()),
	agentOffset:         components.NewStringFlag("offset", "Number of results to skip (paging). Search only.", components.SetMandatoryFalse()),
	skillVersion:        components.NewStringFlag(version, "Skill version. A local skill: a semver version (for example 1.2.0) or \"latest\". A GitHub skill: a Git tag, a version label (the version shown by list and search) or the full 40-character commit. Default: the latest version, or the latest commit of the default branch.", components.SetMandatoryFalse()),
	skillDeleteVersion:  components.NewStringFlag(version, "Version of the skill to delete (for example 1.2.0).", components.SetMandatory()),
	skillSource:         components.NewStringFlag("source", "GitHub repository of the skill as owner/repo. Installs the skill through a Skills remote repository, or a virtual repository with a GitHub remote member. Without it, the skill is a local skill, or a GitHub skill already downloaded through the repository.", components.SetMandatoryFalse()),
	skillAllowGitHub:    components.NewBoolFlag("allow-github-install", "Install a GitHub skill that was already downloaded through the repository, without --source and without asking. Without it, the command asks in a terminal and fails in quiet or CI mode. Environment variable: JFROG_SKILLS_ALLOW_GITHUB_INSTALL.", components.WithBoolDefaultValueFalse()),
	agentFilter:         components.NewStringFlag("filter", "With --repo: keep only skills whose name, description or source contains this text.", components.SetMandatoryFalse()),
	agentSortBy:         components.NewStringFlag(sortBy, "Field to sort by. With --repo: updated (default), downloads. With --harness: name (default, only option).", components.SetMandatoryFalse()),
	agentSortOrder:      components.NewStringFlag(sortOrder, "Sort order for --harness. Supported: asc (default), desc. Not supported with --repo.", components.SetMandatoryFalse()),
	agentCheckUpdates:   components.NewBoolFlag(checkUpdates, "With --harness only: compare installed skills to the registry (requires jf config server). Adds registry latest and status columns. Not supported with --repo.", components.WithBoolDefaultValueFalse()),
}

func GetCommandFlags(cmdKey string) []components.Flag {
	return pluginsCommon.GetCommandFlags(cmdKey, commandFlags, flagsMap)
}
