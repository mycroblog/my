# SPDX-License-Identifier: AGPL-3.0-only

output "platform" {
  description = "The platform of this module: it works only with an app of AWS."
  value       = "aws"
}

output "env" {
  description = "Settings of the server: the dimensions that the alarms name. The exporter and the namespace are observability-aws's."
  value = {
    MY_METRICS_EMF_DIMENSIONS = join(",", local.emf_dimensions)
  }
}

output "secret_env" {
  description = "Secret settings of the server: none."
  value       = {}
}

output "permissions" {
  description = "What the app's identity is permitted: nothing more, since the tasks' log driver writes the logs with the execution role and CloudWatch Logs takes the metrics from them."
  value       = []
}

output "canary_name" {
  description = "The canary's name."
  value       = aws_synthetics_canary.ready.name
}

output "topic_arn" {
  description = "The SNS topic of the alarms."
  value       = aws_sns_topic.alerts.arn
}

output "alerts" {
  description = "The alerts of docs/operations/alerts.md: those this module has, by name, and those it cannot express."
  value = {
    alarms          = local.runbook_alarms
    not_expressible = var.ecs == null ? concat(local.not_expressible, ["MyMemoryNearLimit"]) : local.not_expressible
  }
}

output "platform_alarms" {
  description = "The alarms of what AWS runs for the server, outside the runbook: those of the RDS instance."
  value       = sort([for name, alarm in local.enabled_alarms : name if try(alarm.platform, false)])
}

output "alarm_metrics" {
  description = "How many metrics the alarms read in all, each of them billed. The first 10 are free."
  value       = sum([for alarm in values(local.enabled_alarms) : length(alarm.metrics)])
}
