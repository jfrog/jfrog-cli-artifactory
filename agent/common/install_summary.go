package common

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/jfrog/jfrog-cli-core/v2/utils/coreutils"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// commitIDPattern matches a full commit (40 characters) or the short form that the CLI shows (12 characters).
var commitIDPattern = regexp.MustCompile(`^(?:[0-9a-fA-F]{12}|[0-9a-fA-F]{40})$`)

// WarningError wraps an error that should be reported as a warning, not a fatal failure.
type WarningError struct {
	msg string
}

// NewWarningError creates a warning error that is not fatal but should be reported to the user.
func NewWarningError(msg string) *WarningError {
	return &WarningError{msg: msg}
}

// Error implements the error interface.
func (we *WarningError) Error() string {
	return we.msg
}

// IsWarning returns true if an error is a WarningError.
func IsWarning(err error) bool {
	_, ok := err.(*WarningError)
	return ok
}

// Summary row statuses for install/update tables and JSON output.
const (
	SummaryStatusOK        = "ok"
	SummaryStatusFailed    = "failed"
	SummaryStatusSkipped   = "skipped"
	SummaryStatusWarning   = "warning"
	SummaryDetailOKInstall = "Executed successfully with no issues."
	SummaryDetailOKUpdate  = "Updated successfully with no issues."
)

// SummaryRow is one row in the install/update summary table.
type SummaryRow struct {
	Agent  string `json:"agent" col-name:"Agent"`
	Scope  string `json:"scope" col-name:"Scope"`
	Path   string `json:"path" col-name:"Path"`
	Status string `json:"status" col-name:"Status"`
	Detail string `json:"detail" col-name:"Detail"`
	// Commit is the full commit that this target got (GitHub skills). It is for scripts: JSON only, no table column.
	Commit string `json:"commit,omitempty"`
}

type summaryJSON struct {
	Slug    string `json:"slug"`
	Version string `json:"version"`
	// Commit is the full commit of a GitHub skill. It is for scripts. The table does not print it.
	Commit  string       `json:"commit,omitempty"`
	Results []SummaryRow `json:"results"`
}

// InstallFailureRow builds a failed install/update summary row for one target.
func InstallFailureRow(agentName, scope, destinationDir string, err error) SummaryRow {
	return SummaryRow{
		Agent:  agentName,
		Scope:  scope,
		Path:   destinationDir,
		Status: SummaryStatusFailed,
		Detail: err.Error(),
	}
}

// InstallWarningRow builds a warning install/update summary row for one target.
// Warning rows indicate partial success (e.g., files copied but native registration skipped).
func InstallWarningRow(agentName, scope, destinationDir, detail string) SummaryRow {
	return SummaryRow{
		Agent:  agentName,
		Scope:  scope,
		Path:   destinationDir,
		Status: SummaryStatusWarning,
		Detail: detail,
	}
}

// UpdateAllSummaryRow is one row in a combined install/update summary for update --all.
// Table columns (struct field order): Agent, Name, Scope, Path, Status, Detail, Version.
type UpdateAllSummaryRow struct {
	Agent   string `json:"agent" col-name:"Agent"`
	Name    string `json:"name" col-name:"Name"`
	Scope   string `json:"scope" col-name:"Scope"`
	Path    string `json:"path" col-name:"Path"`
	Status  string `json:"status" col-name:"Status"`
	Detail  string `json:"detail" col-name:"Detail"`
	Version string `json:"version,omitempty" col-name:"Version"`
}

// AppendUpdateAllSummaryRows copies per-target summary rows into a combined --all summary.
func AppendUpdateAllSummaryRows(dest []UpdateAllSummaryRow, name, version string, rows []SummaryRow) []UpdateAllSummaryRow {
	for _, row := range rows {
		dest = append(dest, UpdateAllSummaryRow{
			Agent:   row.Agent,
			Name:    name,
			Scope:   row.Scope,
			Path:    row.Path,
			Status:  row.Status,
			Detail:  row.Detail,
			Version: version,
		})
	}
	return dest
}

type updateAllSummaryJSON struct {
	Results []UpdateAllSummaryRow `json:"results"`
}

// PrintUpdateAllSummary renders one table or JSON blob for update --all across many packages.
func PrintUpdateAllSummary(entityLabel string, results []UpdateAllSummaryRow, format string) error {
	if len(results) == 0 {
		return nil
	}
	if strings.EqualFold(format, "json") {
		payload := updateAllSummaryJSON{Results: results}
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal update-all summary: %w", err)
		}
		fmt.Println(string(data))
		return nil
	}
	log.Info(entityLabel + " update summary (--all):")
	emptyMsg := "No " + strings.ToLower(entityLabel) + "s updated"
	if err := coreutils.PrintTable(results, "Updated", emptyMsg, false); err != nil {
		log.Warn("Failed to render update-all summary: " + err.Error())
	}
	return nil
}

// PrintInstallSummary renders a table or JSON summary of an install/update run.
// entityLabel is used in the table heading (e.g. "Skill" or "Plugin").
func PrintInstallSummary(entityLabel, slug, version string, results []SummaryRow, format string) error {
	return PrintInstallSummaryWithCommit(entityLabel, slug, version, "", false, results, format)
}

// PrintInstallSummaryWithCommit is PrintInstallSummary for a GitHub skill when fromGitHub is true. version is the
// label or the tag. commit is the full commit, or empty when the run installed several commits (each row of the
// JSON then has its own commit). JSON has it in the commit field for scripts. The table does not print it.
func PrintInstallSummaryWithCommit(entityLabel, slug, version, commit string, fromGitHub bool, results []SummaryRow, format string) error {
	return printRunSummary(summaryWording{
		heading:    entityLabel + " installation summary",
		tableTitle: "Installed",
		emptyText:  noEntitiesText(entityLabel, "installed"),
	}, slug, version, commit, fromGitHub, results, format)
}

// PrintUpdateSummaryWithCommit is PrintInstallSummaryWithCommit for an update. The heading says "update", and the
// table title says "Updated" (or "Dry run"), because an update often installs nothing: the skill can be current, and
// a dry run changes no file.
func PrintUpdateSummaryWithCommit(entityLabel, slug, version, commit string, fromGitHub, dryRun bool, results []SummaryRow, format string) error {
	wording := summaryWording{
		heading:    entityLabel + " update summary",
		tableTitle: "Updated",
		emptyText:  noEntitiesText(entityLabel, "updated"),
	}
	if dryRun {
		wording.heading += " (dry run)"
		wording.tableTitle = "Dry run"
		wording.emptyText = noEntitiesText(entityLabel, "would be updated")
	}
	return printRunSummary(wording, slug, version, commit, fromGitHub, results, format)
}

// noEntitiesText is the text of an empty summary table, for example "No skills installed".
func noEntitiesText(entityLabel, outcome string) string {
	return "No " + strings.ToLower(entityLabel) + "s " + outcome
}

// summaryWording holds the words of a summary that change between an install and an update.
type summaryWording struct {
	heading    string
	tableTitle string
	emptyText  string
}

func printRunSummary(wording summaryWording, slug, version, commit string, fromGitHub bool, results []SummaryRow, format string) error {
	if len(results) == 0 {
		return nil
	}
	if strings.EqualFold(format, "json") {
		payload := summaryJSON{Slug: slug, Version: version, Commit: commit, Results: results}
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal install summary: %w", err)
		}
		fmt.Println(string(data))
		return nil
	}
	// A GitHub skill shows its label as the server sent it. Adding "v" would change a label such as
	// 0.0.0-<time>-<sha12>, which a user can pass back to --version.
	shown := version
	if !fromGitHub {
		shown = WithVersionPrefix(version)
	}
	subject := "'" + slug + "'"
	if shown != "" {
		subject += " " + shown
	}
	log.Info(wording.heading + " for " + subject + ":")
	if err := coreutils.PrintTableWrapWords(results, wording.tableTitle, wording.emptyText, false); err != nil {
		log.Warn("Failed to render install summary: " + err.Error())
	}
	return nil
}

// WithVersionPrefix adds the "v" prefix to a version that starts with a digit. A tag such as v1.2.0, a branch
// name, a label that starts with a letter, and a commit id (12 or 40 hexadecimal characters) are printed as they are.
func WithVersionPrefix(version string) string {
	if version == "" || version[0] < '0' || version[0] > '9' || commitIDPattern.MatchString(version) {
		return version
	}
	return "v" + version
}
