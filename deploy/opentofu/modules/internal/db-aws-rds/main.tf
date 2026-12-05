# SPDX-License-Identifier: AGPL-3.0-only

# PostgreSQL on Amazon RDS, in the operator's VPC, for the functions or tasks that join its client security group. This module
# has never been applied: read the README. The password is generated at apply through an ephemeral resource and goes to the
# instance and to the URL secret through write-only attributes, so it reaches neither the plan nor the state.

terraform {
  required_version = ">= 1.11"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 6.0, < 7.0"
    }
    random = {
      source  = "hashicorp/random"
      version = ">= 3.7, < 4.0"
    }
  }
}

variable "name" {
  description = "Start of the names."
  type        = string
  default     = "my"
  nullable    = false
}

variable "network" {
  description = "The network of the instance, from network-aws-vpc or an object of the same shape for a VPC of yours. The instance takes its private subnets, and RDS requires two zones even of a single instance."
  type = object({
    platform            = string
    vpc_id              = optional(string)
    vpc_cidr            = optional(string)
    public_subnet_ids   = optional(list(string), [])
    public_subnet_cidrs = optional(list(string), [])
    private_subnet_ids  = optional(list(string), [])
    nat                 = optional(bool, false)
  })
  nullable = false

  validation {
    condition     = var.network.platform == "aws"
    error_message = "network is of another platform: on AWS use network-aws-vpc, or an object of the shape in the README of deploy/opentofu."
  }

  validation {
    condition     = var.network.vpc_id != null
    error_message = "network.vpc_id is required."
  }

  validation {
    condition     = length(var.network.private_subnet_ids) >= 2
    error_message = "network.private_subnet_ids must name subnets in at least two Availability Zones: RDS needs them."
  }
}

variable "database" {
  description = "Name of the database."
  type        = string
  default     = "my"
  nullable    = false

  validation {
    condition     = can(regex("^[a-z][a-z0-9_]*$", var.database))
    error_message = "database goes into a URL as it is: lower-case letters, digits, and underscores, starting with a letter."
  }
}

variable "username" {
  description = "Name of the master user, which the server connects as."
  type        = string
  default     = "my"
  nullable    = false

  validation {
    condition     = can(regex("^[a-z][a-z0-9_]*$", var.username))
    error_message = "username goes into a URL as it is: lower-case letters, digits, and underscores, starting with a letter."
  }
}

variable "url_secret_name" {
  description = "Name of the secret this module creates to hold the connection URL."
  type        = string
  default     = "my-database-url"
  nullable    = false
}

variable "engine_version" {
  description = "PostgreSQL version of the instance, a major version such as 18 or a minor one such as 18.1. The server is tested on 18. The apply that names a new major version upgrades to it, through a parameter group of its family that it creates first."
  type        = string
  default     = "18"
  nullable    = false

  validation {
    condition     = can(regex("^[0-9]+(\\.[0-9]+)*$", var.engine_version))
    error_message = "engine_version must be a version number, such as 18 or 18.1."
  }
}

variable "instance_class" {
  description = "Instance class. The default is the smallest of its family."
  type        = string
  default     = "db.t4g.micro"
  nullable    = false
}

variable "allocated_storage_gb" {
  description = "Storage, in GB. Raising it applies at once; it never shrinks."
  type        = number
  default     = 20
  nullable    = false
}

variable "max_allocated_storage_gb" {
  description = "How far storage may grow by itself, in GB: at least allocated_storage_gb, or 0 for no growth."
  type        = number
  default     = 100
  nullable    = false
}

variable "backup_retention_days" {
  description = "How many days of automated backups and point-in-time recovery to keep, up to 35. 0 turns them off and leaves nothing to restore from."
  type        = number
  default     = 7
  nullable    = false
}

variable "multi_az" {
  description = "Keeps a standby in another Availability Zone, for about twice the price."
  type        = bool
  default     = false
  nullable    = false
}

variable "deletion_protection" {
  description = "Refuses to delete the instance in AWS's API. prevent_destroy refuses it in OpenTofu in any case."
  type        = bool
  default     = true
  nullable    = false
}

variable "apply_immediately" {
  description = "Applies a change of the instance, such as instance_class, multi_az, or engine_version, on the apply that makes it. A change of the class or of the version restarts a Single-AZ instance for a few minutes. False holds it until maintenance_window, and the plan shows no difference meanwhile."
  type        = bool
  default     = true
  nullable    = false
}

variable "maintenance_window" {
  description = "When RDS may apply its own maintenance, and a change held by apply_immediately = false, as ddd:hh24:mi-ddd:hh24:mi in UTC, such as sun:18:00-sun:19:00. Null leaves it to AWS."
  type        = string
  default     = null
}

variable "backup_window" {
  description = "When the daily backup runs, as hh24:mi-hh24:mi in UTC, at least 30 minutes, outside maintenance_window. Null leaves it to AWS."
  type        = string
  default     = null
}

variable "parameters" {
  description = "Parameters of the instance's parameter group, by name, such as max_connections or log_min_duration_statement. apply_method is immediate, or pending-reboot for a static parameter, which RDS refuses to apply at once. Empty, the default, keeps every parameter at the family's default."
  type = map(object({
    value        = string
    apply_method = optional(string, "immediate")
  }))
  default  = {}
  nullable = false

  validation {
    condition     = alltrue([for p in values(var.parameters) : contains(["immediate", "pending-reboot"], p.apply_method)])
    error_message = "A parameter's apply_method must be immediate or pending-reboot."
  }
}

variable "log_export" {
  description = "Exports the postgresql log of the instance to CloudWatch Logs, into a log group this module creates with log_retention_days."
  type        = bool
  default     = true
  nullable    = false
}

variable "log_retention_days" {
  description = "How long CloudWatch Logs keeps the exported log."
  type        = number
  default     = 30
  nullable    = false
}

variable "performance_insights" {
  description = "Turns on Performance Insights, with the 7 days of history that cost nothing more."
  type        = bool
  default     = false
  nullable    = false
}

variable "password_version" {
  description = "Raise it to generate a new password, which goes to the instance and into a new version of the URL secret in the same apply. Also the way out of an apply that stopped halfway, and what writes the URL again after url_parameters changed. What already runs keeps the URL it started with."
  type        = number
  default     = 1
  nullable    = false
}

variable "url_parameters" {
  description = "Parameters to add to the URL beside sslmode. Takes effect when password_version is raised, since nothing else rewrites the secret. pool_max_conns may be one of them."
  type        = map(string)
  default     = {}
  nullable    = false
}

locals {
  parameters = merge({ sslmode = "require" }, var.url_parameters)
  query      = join("&", [for k, v in local.parameters : "${k}=${v}"])
  # The instance's own endpoint, not RDS Proxy: my schema apply holds a session-level lock. sslmode=require encrypts and does
  # not check the certificate, since the server image does not hold the CA bundle of RDS.
  url_after_password = "@${aws_db_instance.db.address}:${aws_db_instance.db.port}/${var.database}?${local.query}"

  # The family of the parameter group follows the major version, as postgres18.
  family = "postgres${split(".", var.engine_version)[0]}"
}

# Letters and digits only, so that the URL needs no escaping and RDS takes it; 40 of them are about 238 bits.
ephemeral "random_password" "db" {
  length  = 40
  special = false
}

# The instance's own group from the first apply: moving an instance to another group later restarts it. A new major version
# needs a group of its family, made before the instance moves to it and dropped after.
resource "aws_db_parameter_group" "db" {
  name_prefix = "${var.name}-${local.family}-"
  family      = local.family
  description = "Parameters of the database of my"

  dynamic "parameter" {
    for_each = var.parameters
    content {
      name         = parameter.key
      value        = parameter.value.value
      apply_method = parameter.value.apply_method
    }
  }

  lifecycle {
    create_before_destroy = true
  }
}

# RDS writes to /aws/rds/instance/<identifier>/postgresql, and would make the group itself with no retention.
resource "aws_cloudwatch_log_group" "postgresql" {
  name              = "/aws/rds/instance/${var.name}/postgresql"
  retention_in_days = var.log_retention_days

  lifecycle {
    enabled = var.log_export
  }
}

# A part of the final snapshot's name that no other instance of this name had: one made again after a deletion would otherwise
# find the name taken by the snapshot of the one before.
resource "random_id" "final_snapshot" {
  byte_length = 4
}

resource "aws_db_subnet_group" "db" {
  name       = var.name
  subnet_ids = var.network.private_subnet_ids
}

resource "aws_security_group" "db" {
  name        = "${var.name}-db"
  description = "The database of my"
  vpc_id      = var.network.vpc_id
}

# What joins this group can reach the database, and nothing else about it changes: a function also needs a group of its own for
# the way out to the internet.
resource "aws_security_group" "clients" {
  name        = "${var.name}-db-clients"
  description = "What may connect to the database of my"
  vpc_id      = var.network.vpc_id
}

resource "aws_vpc_security_group_ingress_rule" "db_from_clients" {
  security_group_id            = aws_security_group.db.id
  referenced_security_group_id = aws_security_group.clients.id
  ip_protocol                  = "tcp"
  from_port                    = aws_db_instance.db.port
  to_port                      = aws_db_instance.db.port
}

resource "aws_vpc_security_group_egress_rule" "clients_to_db" {
  security_group_id            = aws_security_group.clients.id
  referenced_security_group_id = aws_security_group.db.id
  ip_protocol                  = "tcp"
  from_port                    = aws_db_instance.db.port
  to_port                      = aws_db_instance.db.port
}

resource "aws_db_instance" "db" {
  identifier     = var.name
  engine         = "postgres"
  engine_version = var.engine_version
  instance_class = var.instance_class
  db_name        = var.database

  parameter_group_name        = aws_db_parameter_group.db.name
  allow_major_version_upgrade = true
  apply_immediately           = var.apply_immediately
  maintenance_window          = var.maintenance_window
  backup_window               = var.backup_window

  username            = var.username
  password_wo         = ephemeral.random_password.db.result
  password_wo_version = var.password_version

  allocated_storage     = var.allocated_storage_gb
  max_allocated_storage = var.max_allocated_storage_gb
  storage_type          = "gp3"
  storage_encrypted     = true

  db_subnet_group_name   = aws_db_subnet_group.db.name
  vpc_security_group_ids = [aws_security_group.db.id]
  publicly_accessible    = false
  multi_az               = var.multi_az

  backup_retention_period  = var.backup_retention_days
  delete_automated_backups = false
  copy_tags_to_snapshot    = true

  deletion_protection       = var.deletion_protection
  skip_final_snapshot       = false
  final_snapshot_identifier = "${var.name}-final-${random_id.final_snapshot.hex}"

  auto_minor_version_upgrade = true

  enabled_cloudwatch_logs_exports       = var.log_export ? ["postgresql"] : []
  performance_insights_enabled          = var.performance_insights
  performance_insights_retention_period = var.performance_insights ? 7 : null

  depends_on = [aws_cloudwatch_log_group.postgresql]

  lifecycle {
    prevent_destroy = true

    precondition {
      condition     = var.max_allocated_storage_gb == 0 || var.max_allocated_storage_gb >= var.allocated_storage_gb
      error_message = "max_allocated_storage_gb must be 0, for no growth, or at least allocated_storage_gb."
    }
  }
}

resource "aws_secretsmanager_secret" "url" {
  name = var.url_secret_name
}

# The same ephemeral value as the instance's within one apply. Keep the two versions together: raising only one would leave a
# URL whose password the database does not know.
resource "aws_secretsmanager_secret_version" "url" {
  secret_id                = aws_secretsmanager_secret.url.id
  secret_string_wo         = "postgres://${var.username}:${ephemeral.random_password.db.result}${local.url_after_password}"
  secret_string_wo_version = var.password_version
}

output "platform" {
  description = "The platform of this module: it works only with an app of AWS."
  value       = "aws"
}

output "env" {
  description = "The settings of the database."
  value       = { MY_DATABASE = "postgres" }
}

output "secret_env" {
  description = "The connection URL, by the ARN of its secret."
  value       = { MY_DATABASE_URL = aws_secretsmanager_secret.url.arn }
  depends_on  = [aws_secretsmanager_secret_version.url]
}

output "direct_secret_env" {
  description = "Empty: the only connection is direct, so one-off work and the service use the same one."
  value       = {}
}

output "permissions" {
  description = "Nothing beyond reading the secret, which the app module grants for every secret it is given."
  value       = []
}

output "security_group_ids" {
  description = "The group that the app joins to reach the database."
  value       = [aws_security_group.clients.id]
}

output "private_network" {
  description = "The VPC of the instance, which must be the app's."
  value       = var.network.vpc_id
}

output "pool_max_conns" {
  description = "pool_max_conns of url_parameters, or 0 for the server's default: what a worker's concurrency must stay below."
  value       = try(tonumber(var.url_parameters.pool_max_conns), 0)
}

output "instance_identifier" {
  description = "The identifier of the instance, the DBInstanceIdentifier of its metrics in CloudWatch."
  value       = aws_db_instance.db.identifier
}

output "url_without_password" {
  description = "The URL in the secret, with PASSWORD in place of the password."
  value       = "postgres://${var.username}:PASSWORD${local.url_after_password}"
}
