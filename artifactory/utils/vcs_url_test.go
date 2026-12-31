package utils

import (
	"testing"

	buildinfo "github.com/jfrog/build-info-go/entities"
	"github.com/stretchr/testify/assert"
)

func TestGetMatchingRevisionFromBuild(t *testing.T) {
	buildInfo := &buildinfo.BuildInfo{VcsList: []buildinfo.Vcs{
		{Url: "https://github.com/jfrog/other.git", Revision: "other"},
		{Url: "https://github.com/jfrog/repo.git", Revision: "with-suffix"},
		{Url: "https://dev.azure.com/org/project/_git/repo", Revision: "no-suffix"},
	}}
	tests := []struct {
		name     string
		vcsUrl   string
		expected string
	}{
		{"same url", "https://github.com/jfrog/repo.git", "with-suffix"},
		{"build has .git, clone doesn't", "https://github.com/jfrog/repo", "with-suffix"},
		{"clone has .git, build doesn't", "https://dev.azure.com/org/project/_git/repo.git", "no-suffix"},
		{"other repository", "https://github.com/jfrog/missing", ""},
		{"name is a prefix of another", "https://github.com/jfrog/re", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, getMatchingRevisionFromBuild(buildInfo, test.vcsUrl))
		})
	}
}
