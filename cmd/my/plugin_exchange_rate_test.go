// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_plugins

package main

import (
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/pkg/testkit/financetest"
)

// Done when of #3999: my plugin test --kind exchange_rate reports a working plugin, and a broken one. The kind allows
// plain TCP with a warning.
func TestPluginTestExchangeRate(t *testing.T) {
	provider := financetest.NewFakeRateSource(finance.RateProvider{Name: "Example Rates", URL: "https://rates.example/"})
	for _, c := range finance.Currencies() {
		provider.SetRate(appfinance.FetchedRate{Currency: string(c), Rate: "1.5", AsOf: "2026-10-20"})
	}
	h, _ := fakeplugin.JSON(fakeplugin.Options{ExchangeRates: provider})

	code, stdout, stderr := runPluginTest("--kind", "exchange_rate", fakeplugin.ServeUnix(t, h))
	if code != 0 {
		t.Fatalf("code = %d\n%s%s", code, stdout, stderr)
	}
	for _, want := range []string{"PASS reachable\n", "PASS get_rates", "PASS get_rates_unknown_currency", "3 passed, 0 failed, 0 skipped\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if len(provider.Requests()) == 0 {
		t.Error("the plugin was not asked for rates")
	}

	broken, _ := fakeplugin.JSON(fakeplugin.Options{Broken: true, ExchangeRates: provider})
	code, stdout, stderr = runPluginTest("--kind", "exchange_rate", fakeplugin.ServeTCP(t, broken))
	if code != 1 {
		t.Fatalf("a broken plugin: code = %d\n%s%s", code, stdout, stderr)
	}
	for _, want := range []string{"PASS reachable\n", "FAIL get_rates: ", "0 skipped\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("a broken plugin: stdout lacks %q:\n%s", want, stdout)
		}
	}
	if !strings.Contains(stderr, "warning: address is plain TCP") {
		t.Errorf("no warning about plain TCP: %s", stderr)
	}
}
