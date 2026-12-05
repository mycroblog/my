// SPDX-License-Identifier: AGPL-3.0-only

package otel

import (
	"os"
	"strings"
)

// Signals of DefaultInsecure, as they appear in the names of the OTLP environment variables.
const (
	SignalTraces  = "TRACES"
	SignalMetrics = "METRICS"
	SignalLogs    = "LOGS"
)

// DefaultInsecure reports whether the OTLP/HTTP exporter of signal must be given WithInsecure to
// send to the specification's default endpoint, http://localhost:4318: the Go exporters default to
// https://localhost:4318 instead. It is true only when no environment variable names the signal's
// endpoint or its transport security (OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_EXPORTER_OTLP_<signal>_ENDPOINT,
// OTEL_EXPORTER_OTLP_INSECURE, OTEL_EXPORTER_OTLP_<signal>_INSECURE), since an option given to the
// exporter overrides the environment. A variable that is empty or blank is unset, as the exporters
// read it.
func DefaultInsecure(signal string) bool {
	for _, key := range []string{"ENDPOINT", signal + "_ENDPOINT", "INSECURE", signal + "_INSECURE"} {
		if strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_"+key)) != "" {
			return false
		}
	}
	return true
}
