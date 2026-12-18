package common

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveHoldingRepo(t *testing.T) {
	classes := map[string]string{"v": "virtual", "v2": "virtual", "loc": "local", "loc2": "local", "gh": "remote"}
	members := map[string][]string{"v": {"gh", "v2"}, "v2": {"loc", "loc2"}}
	tests := []struct {
		name    string
		repoKey string
		version string
		want    string
	}{
		{name: "nested virtual: the member that holds the zip is found", repoKey: "v", version: "1.0.0", want: "loc2"},
		{name: "no member holds the version: keep the virtual key", repoKey: "v", version: "9.9.9", want: "v"},
		{name: "a local repository is used as it is", repoKey: "loc2", version: "1.0.0", want: "loc2"},
		{name: "an unknown repository keeps its key", repoKey: "zzz", version: "1.0.0", want: "zzz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var probed []string
			lookup := repoLookup{
				details: func(key string) (string, []string, error) {
					if class, ok := classes[key]; ok {
						return class, members[key], nil
					}
					return "", nil, errors.New("not found")
				},
				hasFile: func(path string) bool {
					probed = append(probed, path)
					return path == "loc2/s/1.0.0/s-1.0.0.zip"
				},
			}
			assert.Equal(t, tt.want, resolveHoldingRepo(lookup, tt.repoKey, "s", tt.version))
			for _, path := range probed {
				assert.NotContains(t, path, "gh/", "a remote member is never asked for a local file")
			}
		})
	}
}
