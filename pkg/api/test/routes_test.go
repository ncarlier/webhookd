package test

import (
	"testing"

	"github.com/ncarlier/webhookd/pkg/api"
	"github.com/ncarlier/webhookd/pkg/assert"
	"github.com/ncarlier/webhookd/pkg/config"
	"github.com/ncarlier/webhookd/pkg/helper"
	"github.com/ncarlier/webhookd/pkg/middleware"
)

func TestRouterWithAuthentication(t *testing.T) {
	conf := &config.Config{
		PasswdFile:             "../../auth/test/test.htpasswd",
		AllowedUpstreamHeaders: []string{"accept", "content-type"},
		Static: config.StaticConfig{
			Path: "/static",
		},
	}

	api.NewRouter(conf)

	assert.True(t, helper.ContainsFold(conf.AllowedUpstreamHeaders, middleware.UpstreamAuthHeader), "UpstreamAuthHeader should be added to AllowedUpstreamHeaders")
}

func TestRouterWithoutAuthentication(t *testing.T) {
	conf := &config.Config{
		PasswdFile:             "non-existent.htpasswd",
		AllowedUpstreamHeaders: []string{"accept", "content-type"},
		Static: config.StaticConfig{
			Path: "/static",
		},
	}

	api.NewRouter(conf)

	assert.False(t, helper.ContainsFold(conf.AllowedUpstreamHeaders, middleware.UpstreamAuthHeader), "UpstreamAuthHeader should not be added when htpasswd is not loaded")
}
