// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_plugins

package platform

import (
	"context"

	exchangerateplugin "github.com/mycroblog/my/internal/adapter/exchangerate/plugin"
	"github.com/mycroblog/my/internal/adapter/plugin/kind"
	"github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/platform/config"
)

// newPluginExchangeRateSource returns the ExchangeRateSource of exchange_rates = plugin (ADR-0146, ADR-0067 §24). It
// opens no connection: a plugin that is down at start fails the fetch, which is retried, and the server still starts
// (ADR-0146 §15).
func newPluginExchangeRateSource(_ context.Context, cfg *config.Config, meter kernel.Meter, tracer kernel.Tracer) (finance.ExchangeRateSource, error) {
	conn, err := NewPluginConn(cfg, kind.ExchangeRate, meter, tracer)
	if err != nil {
		return nil, err
	}
	return exchangerateplugin.New(conn)
}
