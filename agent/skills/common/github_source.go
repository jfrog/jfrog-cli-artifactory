package common

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-core/v2/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/jfrog/jfrog-client-go/artifactory/services"
)

// SkillVersionHeader carries the 40-character commit a GitHub skill zip was cut from.
const SkillVersionHeader = "X-JFrog-Skill-Version"

var (
	sourcePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	commitPattern = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	// shortCommitPattern matches an abbreviated commit id, which the server does not accept.
	shortCommitPattern = regexp.MustCompile(`^[0-9a-fA-F]{7,39}$`)
)

// GitHubSkillRequest identifies one skill of a GitHub repository served by a Skills remote
// (or by a virtual repository with a GitHub remote member).
type GitHubSkillRequest struct {
	Source string // owner/repo
	Skill  string
	Tag    string
	Commit string
}

// Validate checks the request before any network call.
func (r GitHubSkillRequest) Validate() error {
	if !sourcePattern.MatchString(r.Source) {
		return fmt.Errorf("invalid --source %q: use the form owner/repo", r.Source)
	}
	if strings.TrimSpace(r.Skill) == "" {
		return fmt.Errorf("the skill name is empty")
	}
	// The skill name is part of a file name, so it must be a valid slug.
	if err := agentcommon.ValidateSlug(r.Skill); err != nil {
		return err
	}
	if r.Tag != "" && r.Commit != "" {
		return fmt.Errorf("a tag and a commit cannot both be set")
	}
	if r.Commit != "" && !commitPattern.MatchString(r.Commit) {
		return fmt.Errorf("invalid commit %q: use the full 40-character commit id", r.Commit)
	}
	return nil
}

// RequestedRef returns the user-requested ref (tag or commit); empty means the default branch.
func (r GitHubSkillRequest) RequestedRef() string {
	if r.Commit != "" {
		return r.Commit
	}
	return r.Tag
}

// SourceDownloadResult is the outcome of a successful GitHub skill download.
type SourceDownloadResult struct {
	ZipPath string
	Commit  string
	// Label is the version label from X-JFrog-Skill-Label (the tag, or 0.0.0-<time>-<sha12>). It can be empty.
	Label string
}

// BlockKind classifies a failed GitHub skill download.
type BlockKind int

const (
	BlockNone BlockKind = iota
	BlockNotFound
	BlockBadRequest
	BlockNoRemote
	BlockForbidden // 403: the caller has no read permission
	BlockOther
)

// SourceDownloadError is a classified download failure. Error() holds the user-facing message.
type SourceDownloadError struct {
	Status int
	Kind   BlockKind
	Msg    string
}

func (e *SourceDownloadError) Error() string { return e.Msg }

// DownloadSkillFromSource downloads a GitHub skill through the Skills API of repoKey and stores the zip in tmpDir.
// Statuses other than 200 are returned as a classified *SourceDownloadError.
func DownloadSkillFromSource(serverDetails *config.ServerDetails, repoKey string, req GitHubSkillRequest, tmpDir string) (*SourceDownloadResult, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	sm, err := utils.CreateServiceManager(serverDetails, 3, 0, false)
	if err != nil {
		return nil, err
	}
	download, err := sm.DownloadSkillFromSource(repoKey, services.SkillSourceDownloadParams{
		Source: req.Source, Skill: req.Skill, Tag: req.Tag, Commit: req.Commit,
	})
	if err != nil {
		var statusErr *services.SkillDownloadError
		if errors.As(err, &statusErr) {
			if statusErr.StatusCode == http.StatusNotFound {
				if missingErr := missingRepoError(sm, serverDetails, repoKey); missingErr != nil {
					return nil, &SourceDownloadError{Status: http.StatusNotFound, Kind: BlockNotFound, Msg: missingErr.Error()}
				}
			}
			return nil, classifyDownloadFailure(statusErr.StatusCode, statusErr.Body, req.Skill, repoKey, req.RequestedRef())
		}
		return nil, err
	}
	if !commitPattern.MatchString(download.Commit) {
		return nil, fmt.Errorf("the server did not return a valid %s header for skill '%s'", SkillVersionHeader, req.Skill)
	}
	if req.Commit != "" && !strings.EqualFold(download.Commit, req.Commit) {
		return nil, fmt.Errorf("the server returned commit %s for skill '%s', but commit %s was requested", strings.ToLower(download.Commit), req.Skill, strings.ToLower(req.Commit))
	}
	zipPath := filepath.Join(tmpDir, fmt.Sprintf("%s-%s.zip", req.Skill, download.Commit))
	if err := os.WriteFile(zipPath, download.Content, 0o600); err != nil {
		return nil, fmt.Errorf("write skill zip: %w", err)
	}
	return &SourceDownloadResult{ZipPath: zipPath, Commit: strings.ToLower(download.Commit), Label: download.Label}, nil
}

// missingRepoError returns an error when repoKey does not exist on the server. It returns nil when the repository
// exists, or when its settings cannot be read, so the caller keeps the error of the original request.
func missingRepoError(serviceManager artifactory.ArtifactoryServicesManager, serverDetails *config.ServerDetails, repoKey string) error {
	_, _, err := agentcommon.RepoClassAndMembers(serviceManager, repoKey)
	if !isUnknownRepoStatus(err) {
		return nil
	}
	return fmt.Errorf("repository '%s' was not found on server %s", repoKey, serverURL(serverDetails))
}

// isUnknownRepoStatus reports whether a read of the repository settings failed because the repository does not exist.
// Artifactory answers 400 (not 404) for an unknown repository key on this call.
func isUnknownRepoStatus(err error) bool {
	status, ok := agentcommon.HTTPStatusOf(err)
	return ok && (status == http.StatusNotFound || status == http.StatusBadRequest)
}

// serverURL returns the URL to show in an error message.
func serverURL(serverDetails *config.ServerDetails) string {
	if serverDetails.Url != "" {
		return serverDetails.Url
	}
	return serverDetails.ArtifactoryUrl
}

// isHTMLBody reports whether body is an HTML page, such as the error page of a proxy or a rate limiter.
func isHTMLBody(body []byte) bool {
	trimmed := bytes.ToLower(bytes.TrimSpace(body))
	return bytes.HasPrefix(trimmed, []byte("<!doctype html")) || bytes.HasPrefix(trimmed, []byte("<html"))
}

// serverMessage extracts the first Artifactory error message from a JSON error body.
// An HTML page gives no message, because it is not meant for the user.
func serverMessage(body []byte) string {
	if isHTMLBody(body) {
		return ""
	}
	var parsed services.ErrorResponseWithMessage
	if json.Unmarshal(body, &parsed) == nil && len(parsed.Errors) > 0 {
		return strings.TrimSpace(parsed.Errors[0].Message)
	}
	return strings.TrimSpace(string(body))
}

func classifyDownloadFailure(status int, body []byte, skill, repoKey, ref string) error {
	msg := serverMessage(body)
	var kind BlockKind
	var text string
	switch status {
	case http.StatusForbidden:
		kind = BlockForbidden
		text = forbiddenText(skill, repoKey, msg, isHTMLBody(body))
	case http.StatusNotFound:
		kind = BlockNotFound
		text = fmt.Sprintf("skill '%s' was not found at the requested source, tag or commit", skill)
		if msg != "" {
			text += ": " + msg
		}
		if shortCommitPattern.MatchString(ref) {
			text += ", a commit must be the full 40-character commit"
		}
	case http.StatusBadRequest:
		kind = BlockBadRequest
		text = msg
		if text == "" {
			text = fmt.Sprintf("the server rejected the request to download '%s' from repository '%s' (400)", skill, repoKey)
		}
	case http.StatusNotImplemented:
		kind = BlockNoRemote
		text = fmt.Sprintf("repository '%s' has no GitHub remote. Add a GitHub Skills remote repository to the virtual repository (or use a remote repository directly).", repoKey)
	default:
		kind = BlockOther
		text = fmt.Sprintf("download of '%s' failed with status %d: %s", skill, status, msg)
	}
	return &SourceDownloadError{Status: status, Kind: kind, Msg: text}
}

// forbiddenText explains a 403 on a download. A page from a proxy or a rate limiter (an HTML body) is not a
// permission answer from Artifactory, so the text names the rate limit and does not print the page.
func forbiddenText(skill, repoKey, msg string, htmlBody bool) string {
	if htmlBody {
		return fmt.Sprintf("the server refused the request to download '%s' from repository '%s' (403), it can be a rate limit: wait a minute and try again, and if it stays, check your read permission", skill, repoKey)
	}
	text := fmt.Sprintf("download of '%s' from repository '%s' was denied (403), you may lack read permission", skill, repoKey)
	if msg != "" {
		text += ": " + msg
	}
	return text
}

// SkillEntry is one list or search row, including GitHub metadata.
type SkillEntry struct {
	Name        string
	Version     string
	Description string
	Source      string
	// Commit is the full 40-character commit id of a GitHub skill. Version is then the label.
	Commit string
}

// SearchSkillEntries searches repoKey and keeps the GitHub fields (source, commit).
// It returns the entries and the total number of matches.
func SearchSkillEntries(serverDetails *config.ServerDetails, repoKey, query string, limit, offset int) ([]SkillEntry, int, error) {
	sm, err := utils.CreateServiceManager(serverDetails, 3, 0, false)
	if err != nil {
		return nil, 0, err
	}
	page, err := sm.SearchSkillsPage(repoKey, query, limit, offset)
	if err != nil {
		return nil, 0, explainNotFound(sm, serverDetails, repoKey, err)
	}
	entries := make([]SkillEntry, 0, len(page.Results))
	for _, r := range page.Results {
		entries = append(entries, cleanEntry(SkillEntry{Name: r.Name, Version: r.Version, Description: r.Description, Source: r.Source, Commit: r.Commit}))
	}
	return entries, page.Total, nil
}

const (
	lookupPageSize = 100 // the largest page the search API allows
	lookupMaxPages = 20  // stop after 2000 matches
)

// searchAllEntries reads every page of a search, so a lookup does not miss a skill when more than one
// page of skills match the query. It stops when all matches are read, or after lookupMaxPages pages.
// complete is false when the page limit stopped the search. Then more matches may exist.
func searchAllEntries(serverDetails *config.ServerDetails, repoKey, query string) (entries []SkillEntry, complete bool, err error) {
	return collectEntries(func(limit, offset int) ([]SkillEntry, int, error) {
		return SearchSkillEntries(serverDetails, repoKey, query, limit, offset)
	})
}

// collectEntries reads pages with fetch until it has all matches or reaches lookupMaxPages. It does not trust
// the total of a page: a server can send no total. It keeps reading while a page is full, and stops at a page that
// is shorter than the page size (an empty page included).
func collectEntries(fetch func(limit, offset int) ([]SkillEntry, int, error)) (all []SkillEntry, complete bool, err error) {
	for page := 0; page < lookupMaxPages; page++ {
		entries, _, err := fetch(lookupPageSize, len(all))
		if err != nil {
			return nil, false, err
		}
		all = append(all, entries...)
		if len(entries) < lookupPageSize {
			return all, true, nil
		}
	}
	return all, false, nil
}

// ErrSourceListIncomplete means that the search for GitHub sources stopped at its page limit. The CLI never picks a
// source from a partial list.
var ErrSourceListIncomplete = errors.New("the list of GitHub sources is incomplete")

// DiscoverSources returns the distinct GitHub sources of already downloaded skills named slug.
func DiscoverSources(serverDetails *config.ServerDetails, repoKey, slug string) ([]string, error) {
	entries, complete, err := searchAllEntries(serverDetails, repoKey, slug)
	if err != nil {
		return nil, err
	}
	if !complete {
		// A partial list could show one source when there are more. Do not guess: ask for --source.
		return nil, fmt.Errorf("%w: search for '%s' has more than %d matches, so its GitHub sources cannot be listed completely. Pass --source owner/repo", ErrSourceListIncomplete, slug, lookupMaxPages*lookupPageSize)
	}
	seen := map[string]bool{}
	var sources []string
	for _, e := range entries {
		if e.Name == slug && e.Source != "" && !seen[e.Source] {
			seen[e.Source] = true
			sources = append(sources, e.Source)
		}
	}
	return sources, nil
}

// ListSkillEntries lists skills of a repository with GitHub metadata. limit <= 0 fetches all.
func ListSkillEntries(serverDetails *config.ServerDetails, repoKey string, limit int, sortBy string) ([]SkillEntry, error) {
	items, err := ListSkills(serverDetails, repoKey, limit, sortBy)
	if err != nil {
		return nil, err
	}
	entries := make([]SkillEntry, 0, len(items))
	for _, item := range items {
		entry := SkillEntry{Name: item.Slug, Description: item.Summary, Source: item.Source, Commit: item.Commit}
		if item.LatestVersion != nil {
			entry.Version = item.LatestVersion.Version
			// The commit is at the top level of the item on some servers and in latestVersion on others.
			if entry.Commit == "" {
				entry.Commit = item.LatestVersion.Commit
			}
		}
		entries = append(entries, cleanEntry(entry))
	}
	return entries, nil
}

// StripControlChars removes control characters (such as the escape character) from text that comes from
// a server, so it cannot move the cursor or recolor the terminal. Tabs and newlines become spaces.
func StripControlChars(text string) string {
	return strings.Map(func(char rune) rune {
		switch {
		case char == '\t' || char == '\n' || char == '\r':
			return ' '
		case unicode.IsControl(char):
			return -1
		}
		return char
	}, text)
}

// cleanEntry strips control characters from every text field of a server answer.
func cleanEntry(entry SkillEntry) SkillEntry {
	entry.Name = StripControlChars(entry.Name)
	entry.Version = StripControlChars(entry.Version)
	entry.Description = StripControlChars(entry.Description)
	entry.Source = StripControlChars(entry.Source)
	entry.Commit = StripControlChars(entry.Commit)
	return entry
}

// ScopeNote tells the user which skills search and list cover.
const ScopeNote = "Note: results show only local repositories and skills already cached in the remote. GitHub is not searched. To install a skill that is not listed, use --source owner/repo."

// RepoMayHoldGitHubSkills reports whether skills from GitHub can be in the repository: a remote repository caches
// them, and a virtual repository can have a remote member. A local repository cannot. When a repository cannot be
// read, the answer is true, so that a note or hint is never wrongly left out.
func RepoMayHoldGitHubSkills(serverDetails *config.ServerDetails, repoKey string) bool {
	serviceManager, err := utils.CreateServiceManager(serverDetails, 3, 0, false)
	if err != nil {
		return true
	}
	class, members, err := agentcommon.RepoClassAndMembers(serviceManager, repoKey)
	if err != nil {
		return true
	}
	switch class {
	case "local":
		return false
	case "virtual":
		for _, member := range members {
			if memberClass, _, memberErr := agentcommon.RepoClassAndMembers(serviceManager, member); memberErr != nil || memberClass != "local" {
				return true
			}
		}
		return false
	}
	return true
}

// IsFullCommit reports whether value is a full 40-character commit id.
func IsFullCommit(value string) bool {
	return commitPattern.MatchString(value)
}

// ShortCommit shortens a 40-character commit for display.
func ShortCommit(version string) string {
	if commitPattern.MatchString(version) {
		return version[:12]
	}
	return version
}

// SplitRef turns the value of --version for a GitHub skill into a ref: a full 40-character commit
// is a commit, any other value is sent as the tag parameter. The server accepts a Git tag or a version label there.
func SplitRef(ref string) (tag, commit string) {
	ref = strings.TrimSpace(ref)
	if commitPattern.MatchString(ref) {
		return "", ref
	}
	return ref, ""
}

// NormalizeSource trims spaces and a ".git" suffix from --source, so that "owner/repo.git" means "owner/repo".
// The server adds nothing to the name, so a ".git" suffix would give a repository that does not exist.
func NormalizeSource(source string) string {
	source = strings.TrimSpace(source)
	if len(source) > len(".git") && strings.EqualFold(source[len(source)-len(".git"):], ".git") {
		source = source[:len(source)-len(".git")]
	}
	return source
}

// SourceFlags holds --source.
type SourceFlags struct {
	Source string
}

// ReadSourceFlags reads and validates the GitHub flag of install, add and update.
// For a GitHub skill, --version is a tag, a version label or a full commit.
func ReadSourceFlags(c *components.Context) (SourceFlags, error) {
	flags := SourceFlags{Source: NormalizeSource(c.GetStringFlagValue("source"))}
	if flags.Source != "" && !sourcePattern.MatchString(flags.Source) {
		return flags, fmt.Errorf("invalid --source %q: use the form owner/repo", flags.Source)
	}
	return flags, nil
}
