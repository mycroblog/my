// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_otel

package platform

import (
	"context"
	"net/http"

	"github.com/mycroblog/my/internal/adapter/telemetry/otlpauth"
	"github.com/mycroblog/my/internal/platform/config"
)

// otlpHTTPClient returns the HTTP client that every OTLP exporter sends through (otlp_auth,
// ADR-0055 §21): nil, the exporter's own client, with otlp_auth = none, and with google one
// client for all of them, which adds the service account's access token. The first OTLP exporter
// set up builds it and fetches the first token, so that the server fails to start outside Google
// Cloud; with no OTLP exporter on, nothing calls it and the metadata server is never asked.
func (a *App) otlpHTTPClient(ctx context.Context, cfg *config.Config) (*http.Client, error) {
	if cfg.OTLPAuth != config.OTLPAuthGoogle {
		return nil, nil
	}
	if a.otlpClient == nil {
		c, err := otlpauth.NewGoogleClient(ctx, otlpauth.GoogleOptions{})
		if err != nil {
			return nil, err
		}
		a.otlpClient = c
	}
	return a.otlpClient, nil
}
