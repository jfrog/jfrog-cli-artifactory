package common

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveHoldingRepo(t *testing.T) {
	classes := map[string]string{"v": "virtual", "v2": "virtual", "loc": "local", "loc2": "local", "gh": "remote", "d0": "virtual", "d1": "virtual", "d2": "virtual", "d3": "virtual", "mix": "virtual"}
	members := map[string][]string{"v": {"gh", "v2"}, "v2": {"loc", "loc2"}, "d0": {"d1"}, "d1": {"d2"}, "d2": {"d3"}, "d3": {"loc2"}, "mix": {"loc2", "d0"}}
	tests := []struct {
		name    string
		repoKey string
		version string
		sha     string // SHA-256 of the installed zip
		want    string
		wantErr bool
		// wantLookupErr means a failed lookup, which is not ErrEvidenceZipMismatch.
		wantLookupErr bool
	}{
		{name: "nested virtual: the member that holds the zip is found", repoKey: "v", version: "1.0.0", sha: "sha-b", want: "loc2"},
		{name: "one holder with another zip fails", repoKey: "v", version: "1.0.0", sha: "sha-x", wantErr: true},
		{name: "one holder, the installed checksum is unknown: fails", repoKey: "v", version: "1.0.0", wantErr: true},
		{name: "no member holds the version: keep the virtual key", repoKey: "v", version: "9.9.9", want: "v"},
		{name: "a local repository is used as it is", repoKey: "loc2", version: "1.0.0", sha: "sha-b", want: "loc2"},
		{name: "a local repository with another zip fails", repoKey: "loc2", version: "1.0.0", sha: "sha-x", wantErr: true},
		{name: "an unreadable repository fails", repoKey: "zzz", version: "1.0.0", wantLookupErr: true},
		{name: "an unreadable file in a member fails", repoKey: "v", version: "7.7.7", wantLookupErr: true},
		{name: "two holders: the member with the installed zip wins", repoKey: "v", version: "2.0.0", sha: "sha-b", want: "loc2"},
		{name: "two holders: the first member wins when the installed zip is the first one", repoKey: "v", version: "2.0.0", sha: "SHA-A", want: "loc"},
		{name: "two holders without a checksum: fails", repoKey: "v", version: "2.0.0", wantErr: true},
		{name: "a virtual chain deeper than the limit fails", repoKey: "d0", version: "1.0.0", sha: "sha-b", wantLookupErr: true},
		{name: "a holder before a too deep chain: still fails, the deep chain was not read", repoKey: "mix", version: "1.0.0", sha: "sha-b", wantLookupErr: true},
		{name: "two holders, no match: fails", repoKey: "v", version: "2.0.0", sha: "sha-x", wantErr: true},
	}
	zips := map[string]string{
		"loc2/s/1.0.0/s-1.0.0.zip": "sha-b",
		"loc/s/2.0.0/s-2.0.0.zip":  "sha-a",
		"loc2/s/2.0.0/s-2.0.0.zip": "sha-b",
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
				fileSHA256: func(path string) (string, bool, error) {
					probed = append(probed, path)
					if strings.Contains(path, "/7.7.7/") {
						return "", false, errors.New("server error")
					}
					sha, exists := zips[path]
					return sha, exists, nil
				},
			}
			got, err := resolveHoldingRepo(lookup, tt.repoKey, "s", tt.version, tt.sha)
			if tt.wantLookupErr {
				require.Error(t, err)
				assert.NotErrorIs(t, err, ErrEvidenceZipMismatch)
				return
			}
			if tt.wantErr {
				require.ErrorIs(t, err, ErrEvidenceZipMismatch)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			for _, path := range probed {
				assert.NotContains(t, path, "gh/", "a remote member is never asked for a local file")
			}
		})
	}
}
