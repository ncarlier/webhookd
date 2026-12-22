package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ncarlier/webhookd/pkg/helper"
)

// IsForbiddenParamName checks if a parameter name (in snake_case) is forbidden from being set via query/form parameters.
func IsForbiddenParamName(name string) bool {
	snakeName := helper.ToSnake(name)
	// Built-in hook metadata
	if strings.HasPrefix(snakeName, "hook_") {
		return true
	}
	// Proxy configuration variables (e.g. http_proxy, https_proxy, all_proxy, no_proxy, etc.)
	if snakeName == "proxy" || strings.HasSuffix(snakeName, "_proxy") {
		return true
	}
	// Trusted identity and network parameters
	if snakeName == "x_webauth_user" || snakeName == "x_forwarded_for" {
		return true
	}
	// Dangerous system and shell environment variables
	switch snakeName {
	case "path", "ifs", "ld_preload", "ld_library_path", "bash_env", "env":
		return true
	}
	return false
}

// FilterQueryParams filters out forbidden and reserved query or form parameters.
func FilterQueryParams(params url.Values) url.Values {
	filtered := make(url.Values)
	for k, v := range params {
		if IsForbiddenParamName(k) {
			continue
		}
		filtered[k] = v
	}
	return filtered
}

// HTTPParamsToShellVars convert URL values to shell vars.
func HTTPParamsToShellVars[T url.Values | http.Header](params T) []string {
	var result []string
	for k, v := range params {
		varName := helper.ToSnake(k)
		if varName == "proxy" || strings.HasSuffix(varName, "_proxy") || strings.HasPrefix(varName, "hook_") {
			continue
		}
		var buf bytes.Buffer
		value, err := url.QueryUnescape(strings.Join(v, ","))
		if err != nil {
			continue
		}
		buf.WriteString(varName)
		buf.WriteString("=")
		buf.WriteString(value)
		result = append(result, buf.String())
	}
	return result
}

func nextRequestID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
