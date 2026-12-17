package ocicontainer

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jfrog/jfrog-client-go/utils/errorutils"
)

// IsXrayDownloadBlockedError reports whether err is the answer of Artifactory to a download that an Xray policy blocks.
//
// Build-info collection of a pushed image downloads manifest.json, list.manifest.json and the image config right after
// the push. An Xray watch with "Block download of unscanned artifacts" (or of artifacts with violations) blocks these
// downloads: Artifactory answers HTTP 403, and its message names Xray as the reason.
// A 403 without Xray in the message, for example a missing read permission, isn't an Xray block.
func IsXrayDownloadBlockedError(err error) bool {
	var httpErr *errorutils.HttpResponseError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusForbidden {
		return false
	}
	return strings.Contains(strings.ToLower(string(httpErr.Body)), "xray")
}
