# SPDX-License-Identifier: AGPL-3.0-only

# Where the logs, the metrics, the traces, and the error reports of a server on Cloud Run go: Google Cloud's own destinations,
# which read what Cloud Run already sends them, so the server exports nothing and holds no Google credentials for them.
#
# - Cloud Logging: the server's lines in its shape (logs_exporter = gcp), which link each line to its trace and show the
#   access lines as requests.
# - Cloud Monitoring: Cloud Run's metrics, and the log-based metrics of monitoring-gcp, made from the server's log lines.
# - Cloud Trace: the trace Cloud Run records of each request, whose ID the log lines carry. Cloud Run's spans are stored only in
#   the project's _Trace observability bucket, which they never create, so the module creates it.
# - Error Reporting: the error report line, which it reads from Cloud Logging.
#
# A signal set to settings is left to the settings input: the module sets nothing for it, so that Sentry, for one, goes
# through errors_exporter there. The server's exporters to Google that would need a collector beside it (otlp) are not here:
# monitoring-gcp/README.md says why.

terraform {
  required_version = ">= 1.11"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = ">= 8.0, < 9.0"
    }
  }
}

variable "project_id" {
  description = "The project of the service, where the APIs of the destinations are enabled."
  type        = string
  nullable    = false
}

variable "trace_location" {
  description = "Where the _Trace bucket of Cloud Trace keeps the spans with traces = cloud-trace: a region, or the multi-region us or eu. It cannot change once the bucket exists."
  type        = string
  nullable    = false
}

variable "logs" {
  description = "cloud-logging, or settings to leave logs_exporter to the settings input."
  type        = string
  default     = "cloud-logging"
  nullable    = false

  validation {
    condition     = contains(["cloud-logging", "settings"], var.logs)
    error_message = "logs must be cloud-logging or settings."
  }
}

variable "metrics" {
  description = "cloud-monitoring, or settings to leave metrics_exporter to the settings input."
  type        = string
  default     = "cloud-monitoring"
  nullable    = false

  validation {
    condition     = contains(["cloud-monitoring", "settings"], var.metrics)
    error_message = "metrics must be cloud-monitoring or settings."
  }
}

variable "traces" {
  description = "cloud-trace, or settings to leave traces_exporter to the settings input."
  type        = string
  default     = "cloud-trace"
  nullable    = false

  validation {
    condition     = contains(["cloud-trace", "settings"], var.traces)
    error_message = "traces must be cloud-trace or settings."
  }
}

variable "server_spans" {
  description = "With traces = cloud-trace, also send the server's own spans (requests, queries, jobs, deliveries) to Cloud Trace: the server exports over OTLP straight to the Telemetry API with its service account's token (ADR-0055 §21), and they join the trace that Cloud Run records of each request."
  type        = bool
  default     = false
  nullable    = false

  validation {
    condition     = !var.server_spans || var.traces == "cloud-trace"
    error_message = "server_spans needs traces = cloud-trace."
  }
}

variable "errors" {
  description = "error-reporting, or settings to leave errors_exporter to the settings input, as for Sentry."
  type        = string
  default     = "error-reporting"
  nullable    = false

  validation {
    condition     = contains(["error-reporting", "settings"], var.errors)
    error_message = "errors must be error-reporting or settings."
  }
}

locals {
  # Each destination, by its signal: the API it needs, and the server's exporter for it: none since Cloud Run delivers, and
  # for the logs, which Cloud Run delivers too, the shape of Cloud Logging.
  # The server's spans, straight to the Telemetry API: sent before each recorded request answers, since Cloud Run takes the CPU
  # away after it, under the project that the receiver reads from the resource.
  server_spans_env = var.server_spans ? {
    MY_TRACES_FLUSH                    = "unit"
    MY_OTLP_AUTH                       = "google"
    OTEL_EXPORTER_OTLP_TRACES_ENDPOINT = "https://telemetry.googleapis.com/v1/traces"
    OTEL_RESOURCE_ATTRIBUTES           = "gcp.project_id=${var.project_id}"
  } : {}

  # The APIs of each destination beyond its own: Cloud Trace stores the spans through the Telemetry API, in an observability bucket.
  extra_apis = {
    traces = ["telemetry.googleapis.com", "observability.googleapis.com"]
  }

  destinations = {
    logs    = { on = var.logs == "cloud-logging", api = "logging.googleapis.com", env = "MY_LOGS_EXPORTER", value = "gcp" }
    metrics = { on = var.metrics == "cloud-monitoring", api = "monitoring.googleapis.com", env = "MY_METRICS_EXPORTER", value = "none" }
    traces  = { on = var.traces == "cloud-trace", api = "cloudtrace.googleapis.com", env = "MY_TRACES_EXPORTER", value = var.server_spans ? "otlp" : "none" }
    errors  = { on = var.errors == "error-reporting", api = "clouderrorreporting.googleapis.com", env = "MY_ERRORS_EXPORTER", value = "none" }
  }
}

# Kept when the module goes: the project may use them for other things, and the platform keeps writing to them.
resource "google_project_service" "destination" {
  for_each = merge(
    { for signal, d in local.destinations : signal => d.api if d.on },
    merge([for signal, apis in local.extra_apis : { for api in apis : api => api } if local.destinations[signal].on]...),
  )

  project            = var.project_id
  service            = each.value
  disable_on_destroy = false
}

# The bucket where Cloud Trace keeps Cloud Run's spans, 30 days. A project has at most one, so a project where the console's
# Enable already made it imports it (README.md). Google lets nobody delete it: destroy forgets it and leaves it in the project.
resource "google_observability_bucket" "trace" {
  count = var.traces == "cloud-trace" ? 1 : 0

  project   = var.project_id
  location  = var.trace_location
  bucket_id = "_Trace"

  lifecycle {
    destroy = false
  }

  depends_on = [google_project_service.destination]
}

output "platform" {
  description = "The platform of this module: it works only with an app of Google Cloud."
  value       = "gcp"
}

output "env" {
  description = "The exporter of each signal that goes to Google Cloud: gcp for the logs, and none for the others, since Cloud Run sends the logs, the metrics, and the request traces itself; with server_spans, otlp for the traces and the settings that send them to the Telemetry API."
  value       = merge({ for signal, d in local.destinations : d.env => d.value if d.on }, local.server_spans_env)
  depends_on  = [google_project_service.destination, google_observability_bucket.trace]
}

output "secret_env" {
  description = "No secrets."
  value       = {}
}

output "permissions" {
  description = "With server_spans, roles/telemetry.tracesWriter on the project, for the server's spans. Otherwise nothing: Cloud Run writes the logs, the metrics, and the request traces with its own identity."
  value = var.server_spans ? [{
    permission = "roles/telemetry.tracesWriter"
    scope      = "project"
    resource   = null
  }] : []
  depends_on = [google_project_service.destination]
}
