package header

import (
	"net/http"
	"strings"
)

// IsForbiddenHeader checks if a header name is forbidden from being forwarded.
func IsForbiddenHeader(k string) bool {
	lk := strings.ToLower(k)
	nk := strings.ReplaceAll(lk, "-", "_")
	if nk == "proxy" || strings.HasSuffix(nk, "_proxy") || strings.HasPrefix(nk, "hook_") {
		return true
	}
	return false
}

// FilterHeaders filters the given HTTP headers based on a list of allowed header names.
// Forbidden headers (e.g. Proxy, Http-Proxy, Hook-*) are always filtered out.
func FilterHeaders(headers http.Header, allowedHeaders []string) http.Header {
	allowAll := false
	for _, h := range allowedHeaders {
		if h == "*" {
			allowAll = true
			break
		}
	}

	filteredHeaders := make(http.Header)
	for k, v := range headers {
		if IsForbiddenHeader(k) {
			continue
		}
		if allowAll {
			filteredHeaders[k] = v
			continue
		}
		for _, allowed := range allowedHeaders {
			if strings.EqualFold(k, allowed) {
				filteredHeaders[k] = v
				break
			}
		}
	}
	return filteredHeaders
}
