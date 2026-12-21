package common

import (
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
	"github.com/jfrog/jfrog-client-go/artifactory/services"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// SkillVersionHeader carries the 40-character commit a GitHub skill zip was cut from.
const SkillVersionHeader = "X-JFrog-Skill-Version"

var (
	sourcePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	commitPattern = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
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
			return nil, classifyDownloadFailure(statusErr.StatusCode, statusErr.Body, req.Skill, repoKey)
		}
		return nil, err
	}
	if !commitPattern.MatchString(download.Commit) {
		return nil, fmt.Errorf("the server did not return a valid %s header for skill '%s'", SkillVersionHeader, req.Skill)
	}
	zipPath := filepath.Join(tmpDir, fmt.Sprintf("%s-%s.zip", req.Skill, download.Commit))
	if err := os.WriteFile(zipPath, download.Content, 0o600); err != nil {
		return nil, fmt.Errorf("write skill zip: %w", err)
	}
	return &SourceDownloadResult{ZipPath: zipPath, Commit: strings.ToLower(download.Commit), Label: download.Label}, nil
}

// serverMessage extracts the first Artifactory error message from a JSON error body.
func serverMessage(body []byte) string {
	var parsed services.ErrorResponseWithMessage
	if json.Unmarshal(body, &parsed) == nil && len(parsed.Errors) > 0 {
		return strings.TrimSpace(parsed.Errors[0].Message)
	}
	return strings.TrimSpace(string(body))
}

func classifyDownloadFailure(status int, body []byte, skill, repoKey string) error {
	msg := serverMessage(body)
	var kind BlockKind
	var text string
	switch status {
	case http.StatusForbidden:
		kind = BlockForbidden
		text = fmt.Sprintf("download of '%s' from repository '%s' was denied (403). You may lack read permission. %s", skill, repoKey, msg)
	case http.StatusNotFound:
		kind = BlockNotFound
		text = fmt.Sprintf("skill '%s' was not found at the requested source, tag or commit: %s", skill, msg)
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
		return nil, 0, err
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

// collectEntries reads pages with fetch until it has all matches or reaches lookupMaxPages.
func collectEntries(fetch func(limit, offset int) ([]SkillEntry, int, error)) (all []SkillEntry, complete bool, err error) {
	for page := 0; page < lookupMaxPages; page++ {
		entries, total, err := fetch(lookupPageSize, len(all))
		if err != nil {
			return nil, false, err
		}
		all = append(all, entries...)
		if len(entries) == 0 || len(all) >= total {
			return all, true, nil
		}
	}
	return all, false, nil
}

// DiscoverSources returns the distinct GitHub sources of already downloaded skills named slug.
func DiscoverSources(serverDetails *config.ServerDetails, repoKey, slug string) ([]string, error) {
	entries, complete, err := searchAllEntries(serverDetails, repoKey, slug)
	if err != nil {
		return nil, err
	}
	if !complete {
		log.Warn(fmt.Sprintf("Search for '%s' has more than %d matches. Only the first %d were checked.", slug, lookupMaxPages*lookupPageSize, lookupMaxPages*lookupPageSize))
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
// is a commit, any other value is a tag.
func SplitRef(ref string) (tag, commit string) {
	ref = strings.TrimSpace(ref)
	if commitPattern.MatchString(ref) {
		return "", ref
	}
	return ref, ""
}

var (
	pseudoVersionPattern = regexp.MustCompile(`^0\.0\.0-\d{14}-[0-9a-f]{12}$`)
	shortCommitPattern   = regexp.MustCompile(`^[0-9a-fA-F]{7,39}$`)
)

// ResolveRefToCommit turns a --version value that the server does not accept into the full commit of an
// already downloaded skill. The server accepts only a tag or a full commit. A label from list or search
// (0.0.0-<time>-<sha12>) and a short commit are looked up in the commit field of search.
// It returns the commit, or "" when ref is a tag or a full commit and needs no lookup.
// A pseudo-version or a short commit that is not cached, or that matches several commits, is an error.
func ResolveRefToCommit(serverDetails *config.ServerDetails, repoKey, source, skill, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	isPseudo := pseudoVersionPattern.MatchString(ref)
	isShort := shortCommitPattern.MatchString(ref) && !commitPattern.MatchString(ref)
	if !isPseudo && !isShort {
		return "", nil
	}
	entries, complete, err := searchAllEntries(serverDetails, repoKey, skill)
	if err != nil {
		return "", fmt.Errorf("could not resolve version %q: %w", ref, err)
	}
	if !complete {
		// A partial list cannot show that the ref matches one commit only.
		return "", fmt.Errorf("could not resolve version %q: skill '%s' has more than %d cached versions. Use a tag or the full 40-character commit", ref, skill, lookupMaxPages*lookupPageSize)
	}
	return matchRefToCommit(entries, source, skill, ref, isPseudo)
}

func matchRefToCommit(entries []SkillEntry, source, skill, ref string, isPseudo bool) (string, error) {
	var commits []string
	for _, e := range entries {
		if e.Name != skill || !strings.EqualFold(e.Source, source) || !commitPattern.MatchString(e.Commit) {
			continue
		}
		if (isPseudo && e.Version == ref) || (!isPseudo && strings.HasPrefix(strings.ToLower(e.Commit), strings.ToLower(ref))) {
			commits = append(commits, strings.ToLower(e.Commit))
		}
	}
	switch len(commits) {
	case 1:
		return commits[0], nil
	case 0:
		return "", fmt.Errorf("version %q of skill '%s' from '%s' is not cached in this repository. Use a tag or the full 40-character commit", ref, skill, source)
	}
	return "", fmt.Errorf("version %q of skill '%s' from '%s' matches more than one commit. Use a tag or the full 40-character commit", ref, skill, source)
}

// SourceFlags holds --source.
type SourceFlags struct {
	Source string
}

// ReadSourceFlags reads and validates the GitHub flag of install, add and update.
// For a GitHub skill, --version is a tag or a full commit.
func ReadSourceFlags(c *components.Context) (SourceFlags, error) {
	flags := SourceFlags{Source: strings.TrimSpace(c.GetStringFlagValue("source"))}
	if flags.Source != "" && !sourcePattern.MatchString(flags.Source) {
		return flags, fmt.Errorf("invalid --source %q: use the form owner/repo", flags.Source)
	}
	return flags, nil
}
