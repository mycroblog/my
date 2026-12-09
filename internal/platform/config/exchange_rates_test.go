// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"errors"
	"strings"
	"testing"
)

// TestExchangeRatesSource checks the configuration key exchange_rates (ADR-0067 §24): native by
// default, plugin from the environment or the configuration file, and nothing else. A build that
// leaves the plugins out refuses plugin.
func TestExchangeRatesSource(t *testing.T) {
	_, leftOut := excludedValues["exchange_rates"]["plugin"]
	if leftOut != (pluginsLeftOutTag != "") {
		t.Errorf("exchange_rates = plugin left out = %v in a build whose plugins are left out by %q", leftOut, pluginsLeftOutTag)
	}
	for _, tc := range []struct {
		name  string
		env   map[string]string
		files map[string]string
		want  string
	}{
		{"default", minimal(), nil, "native"},
		{"native from the environment", with(minimal(), "MY_EXCHANGE_RATES", "native"), nil, "native"},
		{"plugin from the environment", with(minimal(), "MY_EXCHANGE_RATES", "plugin", "MY_PLUGIN_EXCHANGE_RATE_ADDRESS", rateAddress), nil, "plugin"},
		{"plugin from the file", with(minimal(), "MY_CONFIG", "my.toml"),
			map[string]string{"my.toml": "exchange_rates = \"plugin\"\nplugin_exchange_rate_address = \"" + rateAddress + "\""}, "plugin"},
		{"the environment over the file", with(minimal(), "MY_CONFIG", "my.toml", "MY_EXCHANGE_RATES", "native"),
			map[string]string{"my.toml": `exchange_rates = "plugin"`}, "native"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _, err := Load(source(tc.env, tc.files))
			if tc.want == "plugin" && leftOut {
				var ve *ValidationError
				if !errors.As(err, &ve) || !strings.Contains(ve.Error(), "exchange_rates") {
					t.Errorf("Load(exchange_rates = plugin) without plugins = %v, want an issue of exchange_rates", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load = %v", err)
			}
			if cfg.ExchangeRates != tc.want {
				t.Errorf("ExchangeRates = %q, want %q", cfg.ExchangeRates, tc.want)
			}
		})
	}

	_, _, err := Load(source(with(minimal(), "MY_EXCHANGE_RATES", "ecb"), nil))
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Issues) != 1 || !strings.HasPrefix(ve.Issues[0].String(), `exchange_rates (MY_EXCHANGE_RATES): unknown value "ecb"`) {
		t.Errorf("Load(exchange_rates = ecb) = %v, want the one issue of an unknown value", err)
	}
}

const rateAddress = "unix:///run/my/exchange-rate.sock"

// TestExchangeRatePluginDestination checks the keys of the exchange_rate plugin (ADR-0146 §5, ADR-0067 §24):
// exchange_rates = plugin requires plugin_exchange_rate_address, and the destination's keys reach the configuration.
func TestExchangeRatePluginDestination(t *testing.T) {
	if _, leftOut := excludedValues["exchange_rates"]["plugin"]; leftOut {
		t.Skip("the plugins are left out of this build")
	}
	_, _, err := Load(source(with(minimal(), "MY_EXCHANGE_RATES", "plugin"), nil))
	var ve *ValidationError
	if !errors.As(err, &ve) || !strings.Contains(ve.Error(), "plugin_exchange_rate_address (MY_PLUGIN_EXCHANGE_RATE_ADDRESS)") {
		t.Errorf("Load(exchange_rates = plugin without an address) = %v, want an issue of plugin_exchange_rate_address", err)
	}

	cfg, _, err := Load(source(with(minimal(), "MY_EXCHANGE_RATES", "plugin", "MY_PLUGIN_EXCHANGE_RATE_ADDRESS", "http://127.0.0.1:7070",
		"MY_PLUGIN_EXCHANGE_RATE_PROTOCOL", "grpc", "MY_PLUGIN_EXCHANGE_RATE_TIMEOUT", "10s"), nil))
	if err != nil {
		t.Fatalf("Load(exchange_rates = plugin over plain TCP) = %v, want it allowed", err)
	}
	if cfg.ExchangeRates != "plugin" {
		t.Errorf("ExchangeRates = %q", cfg.ExchangeRates)
	}

	_, _, err = Load(source(with(minimal(), "MY_EXCHANGE_RATES", "plugin", "MY_PLUGIN_EXCHANGE_RATE_ADDRESS", rateAddress,
		"MY_PLUGIN_EXCHANGE_RATE_PROTOCOL", "soap"), nil))
	if !errors.As(err, &ve) || !strings.Contains(ve.Error(), "plugin_exchange_rate_protocol") {
		t.Errorf("Load(plugin_exchange_rate_protocol = soap) = %v, want an issue of the protocol", err)
	}
}
