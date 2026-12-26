package picfit

import (
	"net/http"
	"strings"
)

// isConditional reports whether the client of r holds the image of etag already: it is answered
// 304 when the image is still stored. If-None-Match takes precedence over If-Modified-Since (RFC 9110).
func isConditional(r *http.Request, etag string) bool {
	if noneMatch := r.Header.Values("If-None-Match"); len(noneMatch) > 0 && r.Method == http.MethodGet {
		return matchETag(strings.Join(noneMatch, ","), etag)
	}
	return r.Header.Get("If-Modified-Since") != ""
}

// matchETag reports whether etag is listed in an If-None-Match header. The comparison is weak,
// and the quotes are optional: picfit sends its ETag without them, a proxy may add them.
func matchETag(noneMatch, etag string) bool {
	for value := range strings.SplitSeq(noneMatch, ",") {
		value = strings.TrimSpace(value)
		if value == "*" {
			return true
		}
		if strings.Trim(strings.TrimPrefix(value, "W/"), `"`) == etag {
			return true
		}
	}
	return false
}
