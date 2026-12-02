# SPDX-License-Identifier: AGPL-3.0-only

# On a mocked provider: nothing here reaches Google Cloud.

mock_provider "google" {}

variables {
  project_id     = "my-project"
  trace_location = "asia-northeast1"
}

run "every_signal_to_google_cloud" {
  command = plan

  assert {
    condition     = output.env == { MY_LOGS_EXPORTER = "gcp", MY_METRICS_EXPORTER = "none", MY_TRACES_EXPORTER = "none", MY_ERRORS_EXPORTER = "none" }
    error_message = "the server exports nothing itself: Cloud Run delivers to the destinations, and the logs are in the shape of Cloud Logging"
  }

  assert {
    condition = (
      toset([for s in google_project_service.destination : s.service]) == toset(["logging.googleapis.com", "monitoring.googleapis.com", "cloudtrace.googleapis.com", "telemetry.googleapis.com", "observability.googleapis.com", "clouderrorreporting.googleapis.com"]) &&
      alltrue([for s in google_project_service.destination : s.project == "my-project" && !s.disable_on_destroy])
    )
    error_message = "the API of each destination must be enabled in the project, and stay enabled when the module goes"
  }

  assert {
    condition = (
      length(google_observability_bucket.trace) == 1 &&
      google_observability_bucket.trace[0].bucket_id == "_Trace" &&
      google_observability_bucket.trace[0].project == "my-project" &&
      google_observability_bucket.trace[0].location == "asia-northeast1"
    )
    error_message = "Cloud Run's spans are stored only once the project has the _Trace bucket, which they never create"
  }

  assert {
    condition     = length(output.permissions) == 0 && length(output.secret_env) == 0
    error_message = "the destinations need no grant to the server"
  }
}

run "errors_left_to_the_settings" {
  command = plan

  variables {
    errors = "settings"
  }

  assert {
    condition     = !contains(keys(output.env), "MY_ERRORS_EXPORTER") && !contains(keys(google_project_service.destination), "errors")
    error_message = "a signal left to the settings is set nowhere here"
  }
}

run "traces_left_to_the_settings" {
  command = plan

  variables {
    traces = "settings"
  }

  assert {
    condition = (
      length(google_observability_bucket.trace) == 0 &&
      length(setintersection([for s in google_project_service.destination : s.service], ["cloudtrace.googleapis.com", "telemetry.googleapis.com", "observability.googleapis.com"])) == 0
    )
    error_message = "with the traces left to the settings, no trace API is enabled and no bucket is made"
  }
}

run "every_signal_left_to_the_settings" {
  command = plan

  variables {
    logs    = "settings"
    metrics = "settings"
    traces  = "settings"
    errors  = "settings"
  }

  assert {
    condition     = output.env == {} && length(google_project_service.destination) == 0 && length(google_observability_bucket.trace) == 0
    error_message = "nothing is enabled or set"
  }
}

run "the_server_spans" {
  command = plan

  variables {
    server_spans = true
  }

  assert {
    condition = output.env == {
      MY_LOGS_EXPORTER                   = "gcp"
      MY_METRICS_EXPORTER                = "none"
      MY_TRACES_EXPORTER                 = "otlp"
      MY_ERRORS_EXPORTER                 = "none"
      MY_TRACES_FLUSH                    = "unit"
      MY_OTLP_AUTH                       = "google"
      OTEL_EXPORTER_OTLP_TRACES_ENDPOINT = "https://telemetry.googleapis.com/v1/traces"
      OTEL_RESOURCE_ATTRIBUTES           = "gcp.project_id=my-project"
    }
    error_message = "the server sends its spans to the Telemetry API with its token, before each recorded request answers, under the project"
  }

  assert {
    condition = (
      length(output.permissions) == 1 && output.permissions[0].permission == "roles/telemetry.tracesWriter" &&
      output.permissions[0].scope == "project" && output.permissions[0].resource == null
    )
    error_message = "the service account may write the spans to the project"
  }
}

run "the_server_spans_without_cloud_trace" {
  command = plan

  variables {
    traces       = "settings"
    server_spans = true
  }

  expect_failures = [var.server_spans]
}

run "an_unknown_destination" {
  command = plan

  variables {
    traces = "otlp"
  }

  expect_failures = [var.traces]
}
