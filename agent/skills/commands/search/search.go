package search

import (
	"fmt"
	"strconv"
	"strings"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/common"
	"github.com/jfrog/jfrog-cli-artifactory/cliutils/flagkit"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// maxSearchLimit is the largest page that the search API accepts. A larger value gets an HTTP 400.
const maxSearchLimit = 100

type SearchCommand struct {
	serverDetails *config.ServerDetails
	query         string
	repoKey       string
	format        string
	propSearch    bool
	limit         int
	offset        int
	// pagingFlagGiven is true when the user typed --limit or --offset, whatever the value.
	pagingFlagGiven bool
}

func (sc *SearchCommand) SetLimit(limit int) *SearchCommand {
	sc.limit = limit
	return sc
}

func (sc *SearchCommand) SetOffset(offset int) *SearchCommand {
	sc.offset = offset
	return sc
}

func (sc *SearchCommand) SetServerDetails(details *config.ServerDetails) *SearchCommand {
	sc.serverDetails = details
	return sc
}

func (sc *SearchCommand) SetQuery(query string) *SearchCommand {
	sc.query = query
	return sc
}

func (sc *SearchCommand) SetRepoKey(repoKey string) *SearchCommand {
	sc.repoKey = repoKey
	return sc
}

func (sc *SearchCommand) SetFormat(format string) *SearchCommand {
	sc.format = format
	return sc
}

// SetPagingFlagGiven records that --limit or --offset was given, even with its default value (for example
// --offset 0). A property search cannot page, so it rejects both flags.
func (sc *SearchCommand) SetPagingFlagGiven(given bool) *SearchCommand {
	sc.pagingFlagGiven = given
	return sc
}

func (sc *SearchCommand) SetPropSearch(prop bool) *SearchCommand {
	sc.propSearch = prop
	return sc
}

func (sc *SearchCommand) Run() error {
	if sc.propSearch {
		if sc.limit > 0 || sc.offset > 0 || sc.pagingFlagGiven {
			return fmt.Errorf("--limit and --offset cannot be used with --prop: a property search lists all matches")
		}
		return sc.runPropSearch()
	}
	return sc.runSkillsAPISearch()
}

func (sc *SearchCommand) runSkillsAPISearch() error {
	var repos []string
	if sc.repoKey != "" {
		repos = []string{sc.repoKey}
	} else {
		discovered, err := agentcommon.ListRepositoriesByPackageTypeAndKinds(sc.serverDetails, common.PackageType, "virtual", "remote", "local")
		if err != nil {
			return err
		}
		if len(discovered) == 0 {
			return fmt.Errorf("no skills repositories found")
		}
		repos = discovered
		log.Debug(fmt.Sprintf("Discovered %d skills repositories: %v", len(repos), repos))
	}

	var results []agentcommon.SearchResultRow
	var failedRepos []string
	var firstErr error
	for _, repo := range repos {
		limit := sc.limit
		if limit <= 0 {
			limit = 50
		}
		items, total, err := common.SearchSkillEntries(sc.serverDetails, repo, sc.query, limit, sc.offset)
		if err != nil {
			log.Warn(fmt.Sprintf("Skills search failed for repo '%s': %s", repo, err.Error()))
			failedRepos = append(failedRepos, repo)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, item := range items {
			results = append(results, agentcommon.SearchResultRow{
				Name:        item.Name,
				Version:     item.Version,
				Repository:  repo,
				Description: item.Description,
				Source:      item.Source,
				Commit:      item.Commit,
			})
		}
		if len(items) == 0 && sc.offset > 0 && total > 0 {
			log.Info(fmt.Sprintf("Repository '%s': --offset %d is past the last result (%d matches).", repo, sc.offset, total))
		}
		if total > sc.offset+len(items) {
			log.Info(fmt.Sprintf("Repository '%s': showing %d of %d matches. Use --offset %d for the next page.", repo, len(items), total, sc.offset+len(items)))
		} else if len(items) == limit {
			// The server sent no total, or the total ends at this page. A full page can have a next page.
			log.Info(fmt.Sprintf("Repository '%s': showing %d matches. More matches may exist. Use --offset %d for the next page.", repo, len(items), sc.offset+len(items)))
		}
	}

	if len(results) == 0 && len(failedRepos) == len(repos) {
		return fmt.Errorf("skills search for %q failed in %s: %w",
			sc.query, strings.Join(failedRepos, ", "), firstErr)
	}

	if anyRepoMayHoldGitHubSkills(sc.serverDetails, repos) {
		log.Info(common.ScopeNote)
	}
	return sc.printResults(results)
}

// anyRepoMayHoldGitHubSkills reports whether the scope note applies to at least one of the searched repositories.
func anyRepoMayHoldGitHubSkills(serverDetails *config.ServerDetails, repos []string) bool {
	for _, repo := range repos {
		if common.RepoMayHoldGitHubSkills(serverDetails, repo) {
			return true
		}
	}
	return false
}

func (sc *SearchCommand) runPropSearch() error {
	rows, err := agentcommon.SearchRowsByProperty(sc.serverDetails, agentcommon.PropertySearchOptions{
		NamePropertyKey: common.SearchNamePropertyKey,
		Query:           sc.query,
		RepoKey:         sc.repoKey,
	}, common.SearchDescriptionPropertyKeys)
	if err != nil {
		return fmt.Errorf("property search failed: %w", err)
	}
	log.Info("Note: --prop lists skills published to local repositories. GitHub skills cached in a remote repository are not listed. Search without --prop to see them.")
	return sc.printResults(rows)
}

func (sc *SearchCommand) printResults(results []agentcommon.SearchResultRow) error {
	return agentcommon.PrintSearchResults(results, agentcommon.PrintSearchResultsOptions{
		Query:           sc.query,
		Format:          sc.format,
		TableTitle:      "Skills",
		EmptyTableLabel: "No skills found",
		NotFoundMessage: "No skills found matching '%s'.",
		WrapWords:       true,
	})
}

// RunSearch is the CLI action for `jf agent skills search`.
func RunSearch(c *components.Context) error {
	if c.GetNumberOfArgs() < 1 {
		return fmt.Errorf("usage: jf agent skills search <query> [--repo <repo>] [--format json] [--prop]")
	}

	query := strings.TrimSpace(c.GetArgumentAt(0))
	if query == "" {
		return fmt.Errorf("search query cannot be empty. Usage: jf agent skills search <query>")
	}

	serverDetails, err := agentcommon.GetServerDetails(c)
	if err != nil {
		return err
	}

	format := "table"
	if c.GetStringFlagValue("format") != "" {
		format = c.GetStringFlagValue("format")
	}

	limit, offset, err := parseLimitOffset(c)
	if err != nil {
		return err
	}

	cmd := &SearchCommand{}
	cmd.SetServerDetails(serverDetails).
		SetQuery(query).
		SetRepoKey(c.GetStringFlagValue("repo")).
		SetFormat(format).
		SetPropSearch(c.GetBoolFlagValue("prop")).
		SetLimit(limit).
		SetOffset(offset).
		SetPagingFlagGiven(strings.TrimSpace(c.GetStringFlagValue("limit")) != "" || strings.TrimSpace(c.GetStringFlagValue("offset")) != "")

	return cmd.Run()
}

func GetSearchFlags() []components.Flag {
	return flagkit.GetCommandFlags(flagkit.SkillsSearch)
}

func parseLimitOffset(c *components.Context) (limit, offset int, err error) {
	if v := strings.TrimSpace(c.GetStringFlagValue("limit")); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxSearchLimit {
			return 0, 0, fmt.Errorf("--limit must be a number from 1 to %d", maxSearchLimit)
		}
	}
	if v := strings.TrimSpace(c.GetStringFlagValue("offset")); v != "" {
		if offset, err = strconv.Atoi(v); err != nil || offset < 0 {
			return 0, 0, fmt.Errorf("--offset must be zero or a positive number")
		}
	}
	return limit, offset, nil
}
