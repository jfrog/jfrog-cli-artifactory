package common

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testCommit = "0123456789abcdef0123456789abcdef01234567"

func TestGitHubSkillRequestValidate(t *testing.T) {
	assert.NoError(t, GitHubSkillRequest{Source: "o/r", Skill: "s"}.Validate())
	assert.NoError(t, GitHubSkillRequest{Source: "o/r", Skill: "s", Commit: testCommit}.Validate())
	assert.Error(t, GitHubSkillRequest{Source: "bad", Skill: "s"}.Validate())
	assert.Error(t, GitHubSkillRequest{Source: "o/r", Skill: "s", Tag: "v1", Commit: testCommit}.Validate())
	assert.Error(t, GitHubSkillRequest{Source: "o/r", Skill: "s", Commit: "abc"}.Validate())
	assert.Equal(t, "v1", GitHubSkillRequest{Source: "o/r", Skill: "s", Tag: "v1"}.RequestedRef())
}

func TestGitHubSkillRequestValidateRejectsUnsafeSkillName(t *testing.T) {
	for _, name := range []string{"", "../escape", "a/b", "Upper", "with space", "-leading"} {
		assert.Error(t, GitHubSkillRequest{Source: "o/r", Skill: name}.Validate(), "skill name %q", name)
	}
}

func TestDownloadSkillFromSourceBadRequestWithEmptyBody(t *testing.T) {
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	_, err := DownloadSkillFromSource(sd, "skills", GitHubSkillRequest{Source: "o/r", Skill: "s"}, t.TempDir())
	var downloadErr *SourceDownloadError
	require.ErrorAs(t, err, &downloadErr)
	assert.Equal(t, BlockBadRequest, downloadErr.Kind)
	assert.Contains(t, downloadErr.Error(), "'s'")
	assert.Contains(t, downloadErr.Error(), "400")
}

func TestListSkillsStopsAfterMaxPages(t *testing.T) {
	requests := 0
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		// Every page is not empty and has a new cursor: only the page cap ends the loop.
		_, _ = fmt.Fprintf(w, `{"items":[{"slug":"s%d"}],"nextCursor":"c%d"}`, requests, requests)
	})
	items, err := ListSkills(sd, "skills", 0, "")
	require.NoError(t, err)
	assert.Equal(t, listMaxPages, requests)
	assert.Len(t, items, listMaxPages)
}

func newServer(t *testing.T, handler http.HandlerFunc) *config.ServerDetails {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &config.ServerDetails{Url: srv.URL + "/", ArtifactoryUrl: srv.URL + "/artifactory/"}
}

func TestDownloadSkillFromSource(t *testing.T) {
	var gotQuery string
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set(SkillVersionHeader, testCommit)
		_, _ = w.Write([]byte("zip"))
	})
	for _, tc := range []struct {
		req   GitHubSkillRequest
		param string
	}{
		{GitHubSkillRequest{Source: "o/r", Skill: "s"}, ""},
		{GitHubSkillRequest{Source: "o/r", Skill: "s", Tag: "v1.2.0"}, "tag=v1.2.0"},
		{GitHubSkillRequest{Source: "o/r", Skill: "s", Commit: testCommit}, "commit=" + testCommit},
	} {
		res, err := DownloadSkillFromSource(sd, "skills", tc.req, t.TempDir())
		require.NoError(t, err)
		assert.Equal(t, testCommit, res.Commit)
		assert.Contains(t, gotQuery, "source=o%2Fr")
		assert.Contains(t, gotQuery, "skill=s")
		if tc.param == "" {
			assert.NotContains(t, gotQuery, "tag=")
			assert.NotContains(t, gotQuery, "commit=")
		} else {
			assert.Contains(t, gotQuery, tc.param)
		}
		_, statErr := os.Stat(res.ZipPath)
		assert.NoError(t, statErr)
	}
}

func TestDownloadSkillFromSourceErrors(t *testing.T) {
	for _, tc := range []struct {
		status    int
		body      string
		kind      BlockKind
		contains  string
		retryable bool
	}{
		{403, `{"errors":[{"message":"Not permitted to read repository skills"}]}`, BlockForbidden, "read permission", false},
		{404, `{"errors":[{"message":"no tag"}]}`, BlockNotFound, "no tag", false},
		{404, `{"errors":[{"message":"Commit 0123 does not exist"}]}`, BlockNotFound, "does not exist", false},
		{400, `{"errors":[{"message":"Use either 'tag' or 'commit', not both"}]}`, BlockBadRequest, "not both", false},
		{400, `{"errors":[{"message":"Invalid source: must be owner/repo"}]}`, BlockBadRequest, "Invalid source", false},
		{400, `{"errors":[{"message":"the commit archive is too large"}]}`, BlockBadRequest, "too large", false},
		{400, `{"errors":[{"message":"has a Git submodule"}]}`, BlockBadRequest, "Git submodule", false},
		{501, `{}`, BlockNoRemote, "GitHub remote", false},
		// The design doc knows no block states: every 403 is a permission error, other statuses are generic.
		{403, `{"errors":[{"message":"Blocked by JFrog governance policy"}]}`, BlockForbidden, "read permission", false},
		{429, `{"errors":[{"message":"scan"}]}`, BlockOther, "status 429", false},
		{502, `{}`, BlockOther, "status 502", false},
	} {
		sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		})
		_, err := DownloadSkillFromSource(sd, "skills", GitHubSkillRequest{Source: "o/r", Skill: "s"}, t.TempDir())
		var de *SourceDownloadError
		require.ErrorAs(t, err, &de, "status %d", tc.status)
		assert.Equal(t, tc.kind, de.Kind)
		assert.Contains(t, de.Error(), tc.contains)
	}
}

func TestDiscoverSourcesAndSearch(t *testing.T) {
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/artifactory/api/skills/skills/api/v1/search", r.URL.Path)
		_, _ = w.Write([]byte(`{"results":[{"name":"fd","version":"2.1.0"},{"name":"fd","source":"a/b"},{"name":"fd","source":"a/b"},{"name":"fd2","source":"c/d"}],"total":4}`))
	})
	sources, err := DiscoverSources(sd, "skills", "fd")
	require.NoError(t, err)
	assert.Equal(t, []string{"a/b"}, sources)
}

func TestListSkillEntriesKeepsSource(t *testing.T) {
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[{"slug":"a","latestVersion":{"version":"1.0.0"}},{"slug":"b","source":"o/r","downloadUrl":"api/v1/download?x","latestVersion":{"version":"v1"}}]}`))
	})
	entries, err := ListSkillEntries(sd, "skills", 0, "")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Empty(t, entries[0].Source)
	assert.Equal(t, "o/r", entries[1].Source)
	assert.Equal(t, "v1", entries[1].Version)
}

func TestSearchSkillEntriesSendsOffsetAndReturnsTotal(t *testing.T) {
	var query string
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"results":[{"name":"fd","source":"a/b"}],"total":7}`))
	})
	entries, total, err := SearchSkillEntries(sd, "skills", "fd", 1, 3)
	require.NoError(t, err)
	assert.Equal(t, 7, total)
	assert.Equal(t, "a/b", entries[0].Source)
	assert.Contains(t, query, "offset=3")
}

func TestShortCommit(t *testing.T) {
	assert.Equal(t, testCommit[:12], ShortCommit(testCommit))
	assert.Equal(t, "1.0.0", ShortCommit("1.0.0"))
}

func TestSplitRef(t *testing.T) {
	tag, commit := SplitRef("v1.2.0")
	assert.Equal(t, "v1.2.0", tag)
	assert.Empty(t, commit)
	tag, commit = SplitRef(testCommit)
	assert.Empty(t, tag)
	assert.Equal(t, testCommit, commit)
	tag, commit = SplitRef("")
	assert.Empty(t, tag)
	assert.Empty(t, commit)
}

func TestForbiddenCallsNoXray(t *testing.T) {
	var paths []string
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"errors":[{"message":"no permission"}]}`))
	})
	_, err := DownloadSkillFromSource(sd, "skills", GitHubSkillRequest{Source: "o/r", Skill: "s"}, t.TempDir())
	var de *SourceDownloadError
	require.ErrorAs(t, err, &de)
	assert.Equal(t, BlockForbidden, de.Kind)
	for _, p := range paths {
		assert.NotContains(t, strings.ToLower(p), "xray")
	}
}

func TestDownloadLabelHeader(t *testing.T) {
	label := "0.0.0-20261204153020-0123456789ab"
	for _, tc := range []struct{ header, want string }{{label, label}, {"", ""}} {
		sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(SkillVersionHeader, testCommit)
			if tc.header != "" {
				w.Header().Set("X-JFrog-Skill-Label", tc.header)
			}
			_, _ = w.Write([]byte("zip"))
		})
		res, err := DownloadSkillFromSource(sd, "skills", GitHubSkillRequest{Source: "o/r", Skill: "s"}, t.TempDir())
		require.NoError(t, err)
		assert.Equal(t, tc.want, res.Label, "the label is empty when the header is absent")
		assert.Equal(t, testCommit, res.Commit)
	}
}

func TestMatchRefToCommit(t *testing.T) {
	other := "0123456789abcdefffffffffffffffffffffffff"
	label := "0.0.0-20261204153020-0123456789ab"
	entries := []SkillEntry{
		{Name: "s", Source: "o/r", Version: label, Commit: testCommit},
		{Name: "s", Source: "x/y", Version: "v1.0.0", Commit: other},
		{Name: "other", Source: "o/r", Version: "0.0.0-20261204153020-aaaaaaaaaaaa", Commit: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	}
	got, err := matchRefToCommit(entries, "o/r", "s", label, true)
	require.NoError(t, err)
	assert.Equal(t, testCommit, got)
	got, err = matchRefToCommit(entries, "o/r", "s", "0123456", false)
	require.NoError(t, err)
	assert.Equal(t, testCommit, got)
	// A pseudo-version that is not cached is an error.
	_, err = matchRefToCommit(entries, "o/r", "s", "0.0.0-20261204153020-bbbbbbbbbbbb", true)
	assert.ErrorContains(t, err, "not cached")
	// A short commit that is not cached is an error.
	_, err = matchRefToCommit(entries, "o/r", "s", "1234567", false)
	assert.ErrorContains(t, err, "not cached")
	// A short value that matches two commits is an error.
	entries = append(entries, SkillEntry{Name: "s", Source: "o/r", Version: "v2", Commit: "0123456789abcdef9999999999999999999999ff"})
	_, err = matchRefToCommit(entries, "o/r", "s", "0123456", false)
	assert.ErrorContains(t, err, "more than one")
}

func TestResolveRefToCommitSkipsTagsAndFullCommits(t *testing.T) {
	// No server call: a tag and a full commit need no lookup.
	for _, ref := range []string{"v1.2.0", testCommit, "main"} {
		got, err := ResolveRefToCommit(nil, "skills", "o/r", "s", ref)
		require.NoError(t, err)
		assert.Empty(t, got)
	}
}

func TestDiscoverSourcesExactName(t *testing.T) {
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[
			{"name":"design","source":"a/one"},{"name":"design","source":"b/two"},{"name":"design","source":"a/one"},
			{"name":"frontend-design","source":"c/three"}],"total":4}`))
	})
	sources, err := DiscoverSources(sd, "skills", "design")
	require.NoError(t, err)
	assert.Equal(t, []string{"a/one", "b/two"}, sources)
}

func TestListSkillEntriesPagesAndKeepsCommit(t *testing.T) {
	var cursors []string
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		cursor := r.URL.Query().Get("cursor")
		cursors = append(cursors, cursor)
		if cursor == "" {
			_, _ = w.Write([]byte(`{"items":[{"slug":"one","source":"a/b","latestVersion":{"version":"v1","commit":"` + testCommit + `"}}],"nextCursor":"1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"items":[{"slug":"two","source":"c/d","latestVersion":{"version":"v2","commit":"` + testCommit + `"}}]}`))
	})
	entries, err := ListSkillEntries(sd, "skills", 0, "")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, []string{"", "1"}, cursors)
	assert.Equal(t, "v2", entries[1].Version)
	assert.Equal(t, testCommit, entries[1].Commit)
	assert.Equal(t, "c/d", entries[1].Source)
}

func TestLookupsFollowSearchPages(t *testing.T) {
	// 250 matches in 3 pages: the skill we look for is on the last page.
	var offsets []string
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		offsets = append(offsets, r.URL.Query().Get("offset"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		var items []string
		for i := offset; i < offset+100 && i < 250; i++ {
			name := fmt.Sprintf("fd%d", i)
			if i == 249 {
				name = "fd"
			}
			items = append(items, fmt.Sprintf(`{"name":%q,"source":"a/b","version":"v%d","commit":"%040d"}`, name, i, i))
		}
		_, _ = w.Write([]byte(`{"results":[` + strings.Join(items, ",") + `],"total":250}`))
	})
	sources, err := DiscoverSources(sd, "skills", "fd")
	require.NoError(t, err)
	assert.Equal(t, []string{"a/b"}, sources)
	assert.Equal(t, []string{"", "100", "200"}, offsets) // the first page sends no offset
}

func TestListSkillEntriesReadsCommitFromTopLevelOrLatestVersion(t *testing.T) {
	sd := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[{"slug":"top","source":"a/b","commit":"` + testCommit + `","latestVersion":{"version":"v1"}},{"slug":"nested","source":"c/d","latestVersion":{"version":"v2","commit":"` + testCommit + `"}},{"slug":"local","latestVersion":{"version":"1.0.0"}}]}`))
	})
	entries, err := ListSkillEntries(sd, "skills", 0, "")
	require.NoError(t, err)
	require.Len(t, entries, 3)
	assert.Equal(t, testCommit, entries[0].Commit)
	assert.Equal(t, testCommit, entries[1].Commit)
	assert.Equal(t, "", entries[2].Commit)
}

func TestStripControlChars(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "plain text is unchanged", text: "Skill for review", want: "Skill for review"},
		{name: "escape sequence loses its escape character", text: "a\x1b[31mred\x1b[0m", want: "a[31mred[0m"},
		{name: "tab and newline become spaces", text: "a\tb\nc\r", want: "a b c "},
		{name: "bell and null are removed", text: "x\x07y\x00z", want: "xyz"},
		{name: "unicode text is kept", text: "技能 café", want: "技能 café"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, StripControlChars(tt.text))
		})
	}
}

func TestCleanEntryStripsEveryTextField(t *testing.T) {
	dirty := SkillEntry{Name: "n\x1b", Version: "v\x1b", Description: "d\x1b[2J", Source: "o/r\x07", Commit: "c\x00"}
	assert.Equal(t, SkillEntry{Name: "n", Version: "v", Description: "d[2J", Source: "o/r", Commit: "c"}, cleanEntry(dirty))
}

func TestCollectEntries(t *testing.T) {
	page := func(count int) []SkillEntry { return make([]SkillEntry, count) }

	t.Run("all matches fit in the page cap", func(t *testing.T) {
		var offsets []int
		entries, complete, err := collectEntries(func(limit, offset int) ([]SkillEntry, int, error) {
			offsets = append(offsets, offset)
			if offset == 0 {
				return page(lookupPageSize), lookupPageSize + 5, nil
			}
			return page(5), lookupPageSize + 5, nil
		})
		require.NoError(t, err)
		assert.True(t, complete)
		assert.Len(t, entries, lookupPageSize+5)
		assert.Equal(t, []int{0, lookupPageSize}, offsets)
	})

	t.Run("the page cap stops the search", func(t *testing.T) {
		calls := 0
		entries, complete, err := collectEntries(func(limit, offset int) ([]SkillEntry, int, error) {
			calls++
			return page(lookupPageSize), lookupMaxPages*lookupPageSize + 1, nil
		})
		require.NoError(t, err)
		assert.False(t, complete, "more matches exist than the cap reads")
		assert.Equal(t, lookupMaxPages, calls)
		assert.Len(t, entries, lookupMaxPages*lookupPageSize)
	})

	t.Run("an empty page ends the search", func(t *testing.T) {
		_, complete, err := collectEntries(func(limit, offset int) ([]SkillEntry, int, error) {
			return nil, 10, nil
		})
		require.NoError(t, err)
		assert.True(t, complete)
	})

	t.Run("a search error is returned", func(t *testing.T) {
		_, _, err := collectEntries(func(limit, offset int) ([]SkillEntry, int, error) {
			return nil, 0, errors.New("boom")
		})
		require.Error(t, err)
	})
}
