// SPDX-License-Identifier: AGPL-3.0-only

package otel_test

import (
	"testing"

	"github.com/mycroblog/my/internal/adapter/telemetry/otel"
)

func TestDefaultInsecure(t *testing.T) {
	vars := []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_INSECURE",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_INSECURE",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "OTEL_EXPORTER_OTLP_LOGS_INSECURE",
	}
	tests := []struct {
		name   string
		signal string
		env    map[string]string
		want   bool
	}{
		{"nothing set: the default endpoint in plain HTTP", otel.SignalTraces, nil, true},
		{"blank variables are unset", otel.SignalTraces, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": " ", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": ""}, true},
		{"an endpoint for every signal keeps its scheme", otel.SignalTraces, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector.example:4318"}, false},
		{"the signal's endpoint keeps its scheme", otel.SignalTraces, map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "https://collector.example/v1/traces"}, false},
		{"another signal's endpoint does not count", otel.SignalTraces, map[string]string{"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "https://collector.example/v1/logs"}, true},
		{"INSECURE decides by itself", otel.SignalLogs, map[string]string{"OTEL_EXPORTER_OTLP_INSECURE": "false"}, false},
		{"the signal's INSECURE decides by itself", otel.SignalLogs, map[string]string{"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "false"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, v := range vars {
				t.Setenv(v, tt.env[v])
			}
			if got := otel.DefaultInsecure(tt.signal); got != tt.want {
				t.Fatalf("DefaultInsecure(%q) = %v, want %v", tt.signal, got, tt.want)
			}
		})
	}
}
