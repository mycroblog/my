# SPDX-License-Identifier: AGPL-3.0-only

# ElastiCache Serverless for Valkey on a network it takes from outside, with TLS, which it always has. No user group: a password would need
# a secret and the server reads the URL alone, so what keeps others out is the security group, and the URL holds no secret.
# Its public endpoint is not an option: that requires IAM authentication, which the server cannot do.

terraform {
  required_version = ">= 1.11"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 6.0, < 7.0"
    }
  }
}

variable "name" {
  description = "Name of the cache and start of the security groups' names."
  type        = string
  default     = "my-valkey"
  nullable    = false
}

variable "network" {
  description = "The network of the cache, from network-aws-vpc or an object of the same shape for a VPC of yours. The cache takes its addresses in the private subnets, and the app must take the same network."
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
    condition     = length(var.network.private_subnet_ids) > 0
    error_message = "network.private_subnet_ids must name at least one subnet: left empty, ElastiCache would choose the default ones of the VPC."
  }
}

variable "max_data_storage_gb" {
  description = "The most data the cache may hold, in GB, from 1 to 5000. A serverless cache bills by what it holds, so a client that writes without bound stops here, where it would otherwise bill without one."
  type        = number
  default     = 5
  nullable    = false

  validation {
    condition     = var.max_data_storage_gb >= 1 && var.max_data_storage_gb <= 5000 && floor(var.max_data_storage_gb) == var.max_data_storage_gb
    error_message = "max_data_storage_gb must be a whole number from 1 to 5000."
  }
}

variable "max_ecpu_per_second" {
  description = "The most ElastiCache Processing Units the cache may use each second, from 1000 to 15000000. Requests above it are throttled."
  type        = number
  default     = 5000
  nullable    = false

  validation {
    condition     = var.max_ecpu_per_second >= 1000 && var.max_ecpu_per_second <= 15000000 && floor(var.max_ecpu_per_second) == var.max_ecpu_per_second
    error_message = "max_ecpu_per_second must be a whole number from 1000 to 15000000."
  }
}

variable "snapshot_retention_days" {
  description = "How many days of daily snapshots to keep, up to 35. 0, the default, keeps none: the cache holds caches and rate limits, which the server builds again."
  type        = number
  default     = 0
  nullable    = false

  validation {
    condition     = var.snapshot_retention_days >= 0 && var.snapshot_retention_days <= 35 && floor(var.snapshot_retention_days) == var.snapshot_retention_days
    error_message = "snapshot_retention_days must be a whole number from 0 to 35."
  }
}

resource "aws_security_group" "cache" {
  name_prefix = "${var.name}-cache-"
  description = "The cache of ${var.name}: only its clients reach it."
  vpc_id      = var.network.vpc_id

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_security_group" "client" {
  name_prefix = "${var.name}-client-"
  description = "Attach to what reaches the cache of ${var.name}."
  vpc_id      = var.network.vpc_id

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_vpc_security_group_ingress_rule" "from_client" {
  security_group_id            = aws_security_group.cache.id
  referenced_security_group_id = aws_security_group.client.id
  ip_protocol                  = "tcp"
  from_port                    = 6379
  to_port                      = 6379
  description                  = "Valkey over TLS from the clients"
}

# On its own the group would allow nothing out, so a task that has only this group can still reach the cache.
resource "aws_vpc_security_group_egress_rule" "to_cache" {
  security_group_id            = aws_security_group.client.id
  referenced_security_group_id = aws_security_group.cache.id
  ip_protocol                  = "tcp"
  from_port                    = 6379
  to_port                      = 6379
  description                  = "Valkey over TLS to the cache"
}

resource "aws_elasticache_serverless_cache" "valkey" {
  name               = var.name
  engine             = "valkey"
  subnet_ids         = var.network.private_subnet_ids
  security_group_ids = [aws_security_group.cache.id]

  cache_usage_limits {
    data_storage {
      maximum = var.max_data_storage_gb
      unit    = "GB"
    }
    ecpu_per_second {
      maximum = var.max_ecpu_per_second
    }
  }

  snapshot_retention_limit = var.snapshot_retention_days
}

output "platform" {
  description = "The platform of this module: it works only with an app of AWS."
  value       = "aws"
}

output "env" {
  description = "The settings of the key-value store. The URL holds no password, so it needs no secret, and no CA file is named, so the server uses the system roots."
  value = {
    MY_KV         = "valkey"
    MY_VALKEY_URL = "valkeys://${aws_elasticache_serverless_cache.valkey.endpoint[0].address}:${aws_elasticache_serverless_cache.valkey.endpoint[0].port}"
  }
}

output "secret_env" {
  description = "No secrets."
  value       = {}
}

output "permissions" {
  description = "Nothing: with no IAM authentication, no IAM action reaches the cache."
  value       = []
}

output "security_group_ids" {
  description = "The group that the app joins to reach the cache, in the same VPC: nothing else reaches it."
  value       = [aws_security_group.client.id]
}

output "private_network" {
  description = "The VPC of the cache, which must be the app's."
  value       = var.network.vpc_id
}
