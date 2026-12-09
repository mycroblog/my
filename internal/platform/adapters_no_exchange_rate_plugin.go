// SPDX-License-Identifier: AGPL-3.0-only

//go:build no_plugins

package platform

import (
	"context"

	"github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/platform/config"
)

// newPluginExchangeRateSource reports that the build tag no_plugins left the plugins out.
func newPluginExchangeRateSource(context.Context, *config.Config, kernel.Meter, kernel.Tracer) (finance.ExchangeRateSource, error) {
	return nil, config.ExcludedError("exchange_rates", "plugin", "no_plugins")
}
