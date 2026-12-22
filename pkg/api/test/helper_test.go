package test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/ncarlier/webhookd/pkg/api"
	"github.com/ncarlier/webhookd/pkg/assert"
)

func TestQueryParamsToShellVars(t *testing.T) {
	tc := url.Values{
		"string": []string{"foo"},
		"list":   []string{"foo", "bar"},
	}
	values := api.HTTPParamsToShellVars(tc)
	assert.Contains(t, "string=foo", values, "")
	assert.Contains(t, "list=foo,bar", values, "")
}

func TestHTTPHeadersToShellVars(t *testing.T) {
	tc := http.Header{
		"Content-Type": []string{"text/plain"},
		"X-Foo-Bar":    []string{"foo", "bar"},
		"Http-Proxy":   []string{"http://attacker:3128"},
		"Hook-Id":      []string{"123"},
	}
	values := api.HTTPParamsToShellVars(tc)
	assert.Contains(t, "content_type=text/plain", values, "")
	assert.Contains(t, "x_foo_bar=foo,bar", values, "")
	assert.False(t, containsPrefix(values, "http_proxy="), "http_proxy must not be included")
	assert.False(t, containsPrefix(values, "hook_id="), "hook_id must not be included")
}

func TestFilterQueryParams(t *testing.T) {
	tc := url.Values{
		"foo":             []string{"bar"},
		"action":          []string{"deploy"},
		"http_proxy":      []string{"http://attacker:3128"},
		"HTTP_PROXY":      []string{"http://attacker:3128"},
		"https_proxy":     []string{"http://attacker:3128"},
		"all_proxy":       []string{"http://attacker:3128"},
		"no_proxy":        []string{"localhost"},
		"proxy":           []string{"http://attacker:3128"},
		"x_webauth_user":  []string{"admin"},
		"X-WebAuth-User":  []string{"admin"},
		"x_forwarded_for": []string{"1.2.3.4"},
		"hook_id":         []string{"42"},
		"hook_name":       []string{"fake"},
		"hook_method":     []string{"POST"},
		"path":            []string{"/bad"},
		"PATH":            []string{"/bad"},
		"ld_preload":      []string{"/evil.so"},
		"bash_env":        []string{"/evil.sh"},
		"env":             []string{"/evil.sh"},
		"ifs":             []string{":"},
	}

	filtered := api.FilterQueryParams(tc)
	values := api.HTTPParamsToShellVars(filtered)

	assert.Contains(t, "foo=bar", values, "")
	assert.Contains(t, "action=deploy", values, "")
	assert.False(t, containsPrefix(values, "http_proxy="), "http_proxy must be dropped")
	assert.False(t, containsPrefix(values, "https_proxy="), "https_proxy must be dropped")
	assert.False(t, containsPrefix(values, "all_proxy="), "all_proxy must be dropped")
	assert.False(t, containsPrefix(values, "no_proxy="), "no_proxy must be dropped")
	assert.False(t, containsPrefix(values, "proxy="), "proxy must be dropped")
	assert.False(t, containsPrefix(values, "x_webauth_user="), "x_webauth_user must be dropped")
	assert.False(t, containsPrefix(values, "x_forwarded_for="), "x_forwarded_for must be dropped")
	assert.False(t, containsPrefix(values, "hook_id="), "hook_id must be dropped")
	assert.False(t, containsPrefix(values, "hook_name="), "hook_name must be dropped")
	assert.False(t, containsPrefix(values, "hook_method="), "hook_method must be dropped")
	assert.False(t, containsPrefix(values, "path="), "path must be dropped")
	assert.False(t, containsPrefix(values, "ld_preload="), "ld_preload must be dropped")
	assert.False(t, containsPrefix(values, "bash_env="), "bash_env must be dropped")
	assert.False(t, containsPrefix(values, "env="), "env must be dropped")
	assert.False(t, containsPrefix(values, "ifs="), "ifs must be dropped")
}

func containsPrefix(list []string, prefix string) bool {
	for _, item := range list {
		if len(item) >= len(prefix) && item[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}
