package search

import (
	"testing"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/stretchr/testify/require"
)

func TestPrintResults_DelegatesToCommon(t *testing.T) {
	sc := &SearchCommand{query: "q", format: "table"}
	err := sc.printResults(nil)
	require.NoError(t, err)
}

func TestSearchResultRowShape(t *testing.T) {
	_ = agentcommon.SearchResultRow{
		Name: "skill-a", Version: "1.0.0", Repository: "skills-local", Description: "desc",
	}
}

// A property search lists every match, so a page flag has no meaning. The command stops before any network call.
func TestRunRejectsPagingWithProp(t *testing.T) {
	tests := []struct {
		name   string
		limit  int
		offset int
		given  bool // the flag was typed with its default value, for example --offset 0
	}{
		{name: "offset zero", given: true},
		{name: "limit", limit: 1},
		{name: "offset", offset: 1},
		{name: "limit and offset", limit: 1, offset: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc := (&SearchCommand{query: "q"}).SetPropSearch(true).SetLimit(tt.limit).SetOffset(tt.offset).SetPagingFlagGiven(tt.given)
			err := sc.Run()
			require.Error(t, err)
			require.Contains(t, err.Error(), "cannot be used with --prop")
		})
	}
}

// The search API accepts a limit from 1 to 100. The command rejects other values before any network call.
func TestParseLimitOffsetRejectsLimitOutsideRange(t *testing.T) {
	flags := func(limit string) *components.Context {
		c := &components.Context{}
		c.AddStringFlag("limit", limit)
		return c
	}
	for _, value := range []string{"0", "-1", "101", "1000", "abc"} {
		_, _, err := parseLimitOffset(flags(value))
		require.Error(t, err, value)
		require.Contains(t, err.Error(), "--limit must be a number from 1 to 100", value)
	}
	for _, value := range []string{"1", "50", "100"} {
		limit, _, err := parseLimitOffset(flags(value))
		require.NoError(t, err, value)
		require.NotZero(t, limit)
	}
}

// RunSearch reads the flags itself: --offset 0 is a typed flag, so --prop rejects it before any network call.
func TestRunSearchRejectsTypedZeroOffsetWithProp(t *testing.T) {
	for _, flag := range []string{"offset", "limit"} {
		t.Run(flag, func(t *testing.T) {
			c := &components.Context{Arguments: []string{"q"}}
			c.AddStringFlag("url", "http://127.0.0.1:1/")
			c.AddStringFlag("access-token", "t")
			c.AddBoolFlag("prop", true)
			value := "0"
			if flag == "limit" {
				value = "20"
			}
			c.AddStringFlag(flag, value)
			err := RunSearch(c)
			require.Error(t, err)
			require.Contains(t, err.Error(), "cannot be used with --prop")
		})
	}
}
