package api

import (
	"log/slog"

	"github.com/ncarlier/webhookd/pkg/auth"
	"github.com/ncarlier/webhookd/pkg/config"
	"github.com/ncarlier/webhookd/pkg/helper"
	"github.com/ncarlier/webhookd/pkg/middleware"
	"github.com/ncarlier/webhookd/pkg/truststore"
)

var commonMiddlewares = middleware.Middlewares{
	middleware.XFF,
	middleware.Cors,
	middleware.Logger,
	middleware.Tracing(nextRequestID),
}

func buildMiddlewares(conf *config.Config) middleware.Middlewares {
	var middlewares = commonMiddlewares
	if conf.TLS.Enabled {
		middlewares = middlewares.UseAfter(middleware.HSTS)
	}

	// Load trust store...
	ts, err := truststore.New(conf.TruststoreFile)
	if err != nil {
		slog.Warn("unable to load trust store", "filename", conf.TruststoreFile, "err", err)
	}
	if ts != nil {
		middlewares = middlewares.UseAfter(middleware.Signature(ts))
	}

	// Load authenticator...
	authenticator, err := auth.NewHtpasswdFromFile(conf.PasswdFile)
	if err != nil {
		slog.Warn("unable to load htpasswd file", "filename", conf.PasswdFile, "err", err)
	}

	if authenticator != nil {
		middlewares = middlewares.UseAfter(middleware.AuthN(authenticator))
		if !helper.ContainsFold(conf.AllowedUpstreamHeaders, middleware.UpstreamAuthHeader) {
			conf.AllowedUpstreamHeaders = append(conf.AllowedUpstreamHeaders, middleware.UpstreamAuthHeader)
		}
	} else if helper.ContainsFold(conf.AllowedUpstreamHeaders, middleware.UpstreamAuthHeader) {
		slog.Info("using upstream authentication", "header", middleware.UpstreamAuthHeader)
	}
	return middlewares
}

func routes(conf *config.Config) Routes {
	middlewares := buildMiddlewares(conf)
	staticPath := conf.Static.Path + "/"
	return Routes{
		route(
			"/",
			index,
			middlewares...,
		),
		route(
			staticPath,
			static(staticPath),
			middlewares.UseBefore(middleware.Methods("GET"))...,
		),
		route(
			"/healthz",
			healthz,
			commonMiddlewares.UseBefore(middleware.Methods("GET"))...,
		),
		route(
			"/varz",
			varz,
			middlewares.UseBefore(middleware.Methods("GET"))...,
		),
	}
}
