# SPDX-License-Identifier: AGPL-3.0-only

terraform {
  required_version = ">= 1.11"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 6.0, < 7.0"
    }
  }
}

variable "from" {
  description = "Sender address of emails, as a bare address such as noreply@social.example."
  type        = string
  nullable    = false

  validation {
    condition     = can(regex("^[^@<>[:space:]]+@[^@<>[:space:]]+$", var.from))
    error_message = "from must be a bare address, such as noreply@social.example."
  }
}

variable "configuration_set" {
  description = "Name of a configuration set to create and apply to every message, for its event destinations. Null sends without one."
  type        = string
  default     = null
}

variable "existing_configuration_set" {
  description = "Applies configuration_set, which already exists, perhaps beside other instances, in place of creating it. Its event destinations stay yours."
  type        = bool
  default     = false
  nullable    = false

  validation {
    condition     = !var.existing_configuration_set || var.configuration_set != null
    error_message = "existing_configuration_set needs configuration_set, the name of the set."
  }
}

locals {
  domain = split("@", var.from)[1]
}

resource "aws_sesv2_configuration_set" "this" {
  configuration_set_name = var.configuration_set

  lifecycle {
    enabled = var.configuration_set != null && !var.existing_configuration_set
  }
}

# A set of yours, read so that a missing one fails the plan.
data "aws_sesv2_configuration_set" "existing" {
  configuration_set_name = var.configuration_set

  lifecycle {
    enabled = var.existing_configuration_set
  }
}

# The domain, so that any address of it can send. It verifies once dns_records are in place.
resource "aws_sesv2_email_identity" "domain" {
  email_identity = local.domain
}

output "platform" {
  description = "The platform of this module: it works only with an app of AWS."
  value       = "aws"
}

output "env" {
  description = "The settings of the mailer. No region: Fargate sets AWS_REGION on a task, which the server takes when mail_ses_region is empty, so the identity must be in the app's region."
  value = merge(
    {
      MY_MAIL      = "ses"
      MY_MAIL_FROM = var.from
    },
    var.configuration_set == null ? {} : { MY_MAIL_SES_CONFIGURATION_SET = var.configuration_set },
  )
}

output "secret_env" {
  description = "No secrets: the server authenticates with its execution role."
  value       = {}
}

output "permissions" {
  description = "Sending from the identity and, with one, through the configuration set. IAM authorizes SES v2 SendEmail by its content, and the server sends raw content, which needs ses:SendRawEmail."
  value = [
    for pair in setproduct(
      concat(
        [aws_sesv2_email_identity.domain.arn],
        var.configuration_set == null ? [] : [var.existing_configuration_set ? data.aws_sesv2_configuration_set.existing.arn : aws_sesv2_configuration_set.this.arn],
      ),
      ["ses:SendEmail", "ses:SendRawEmail"],
    ) : { permission = pair[1], resource = pair[0] }
  ]
}

output "dns_records" {
  description = "The DKIM records that verify the domain, to add at the DNS provider."
  value = [
    for token in try(aws_sesv2_email_identity.domain.dkim_signing_attributes[0].tokens, []) : {
      name   = "${token}._domainkey.${local.domain}"
      type   = "CNAME"
      rrdata = "${token}.dkim.amazonses.com"
    }
  ]
}
