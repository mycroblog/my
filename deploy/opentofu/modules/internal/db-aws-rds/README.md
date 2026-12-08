# db-aws-rds

PostgreSQL on Amazon RDS, on a network you give it. It creates the instance, its subnet group and security groups, and the secret that holds the
connection URL, and follows [the backend contract](../README.md#the-backend-contract).

**This module has never been applied**: read [AWS: unverified](../README.md#aws-unverified).
The tests mock the provider, and a plan with no credentials shows what the plan holds. Unverified:

- that an instance with these settings is created, in particular that version `18` is available on `db.t4g.micro` in your region;
- what the state holds beyond what the provider's schema says, since there is no stub of AWS and no apply here. The same mechanism
  was applied against a stub of Google Cloud, which shows that OpenTofu hands one value to both resources;
- that a function or a task reaches the instance, and that `my schema apply` runs on it;
- that `password_wo` changes the password at once rather than in the maintenance window.

## Source

Pin it to the release you deploy, like every module of the deployment:

```hcl
module "db" {
  source = "git::https://github.com/mycroblog/my.git//deploy/opentofu/modules/internal/db-aws-rds?ref=v0.2.0&depth=1"

  network = module.network
}
```

| Input | Default | Meaning |
| --- | --- | --- |
| `network` | required | A network from [`network-aws-vpc`](../network-aws-vpc/README.md), or an object of [its shape](../README.md#the-network-on-aws). It lives in the private subnets, of which it needs two zones |
| `name` | `my` | Start of the names |
| `database`, `username` | `my` | Names in the URL: lower-case letters, digits, and underscores |
| `url_secret_name` | `my-database-url` | Secret this module creates |
| `engine_version` | `18` | PostgreSQL version. A new major version is upgraded to by the apply that names it |
| `instance_class` | `db.t4g.micro` | Instance class |
| `allocated_storage_gb`, `max_allocated_storage_gb` | `20`, `100` | Storage, and how far it grows by itself: at least the first, or `0` for no growth |
| `apply_immediately` | `true` | Applies a change of the instance on the apply that makes it. A new class or version restarts a Single-AZ instance for a few minutes. `false` holds it until `maintenance_window` |
| `maintenance_window`, `backup_window` | AWS's choice | In UTC, as `sun:18:00-sun:19:00` and `16:00-16:30` |
| `parameters` | `{}` | Parameters of the instance's own parameter group, by name: `value`, and `apply_method`, `immediate` or `pending-reboot` for a static one |
| `log_export`, `log_retention_days` | `true`, `30` | The postgresql log in CloudWatch Logs, in a group this module creates |
| `performance_insights` | `false` | Performance Insights, with the 7 days of history that cost nothing more |
| `backup_retention_days` | `7` | Automated backups and point-in-time recovery, up to 35. `0` turns them off |
| `multi_az` | `false` | A standby in another Availability Zone |
| `deletion_protection` | `true` | Refuses to delete the instance in AWS. `prevent_destroy` refuses it in OpenTofu in any case |
| `password_version` | `1` | Raise it for a new password: read below |
| `url_parameters` | `{}` | More parameters of the URL, beside `sslmode` |

| Output | Value |
| --- | --- |
| `env` | `MY_DATABASE` |
| `secret_env` | `MY_DATABASE_URL`, by the secret's ARN |
| `direct_secret_env` | Empty: the only connection is direct |
| `permissions` | Empty: the app module grants access to every secret it is given |
| `security_group_ids` | The group that the app joins to reach the instance |
| `private_network` | The VPC, which the app must have too |
| `instance_identifier` | The instance's identifier, for its metrics in CloudWatch |
| `url_without_password` | The URL in the secret, with `PASSWORD` in place of the password |

## RDS, not Aurora Serverless v2

An instance has one price and answers at once. Aurora Serverless v2 can pause, which would suit a quiet server, but the server's tick
touches the database each minute by default, so it would rarely pause, and then each resume costs a request many seconds. Nothing
stops a module for it later: its provider resource has the same write-only password, `master_password_wo`, and it would return the
same outputs.

## The connection

```text
postgres://my:PASSWORD@ENDPOINT:5432/my?sslmode=require
```

**This is a direct connection**, to the instance's own endpoint, as `database_url` must be for `my schema apply`, which holds a
session-level lock. `sslmode=require` encrypts and does not check the certificate, since the server image does not hold the CA
bundle of RDS.

There is no pooled connection, and RDS Proxy is deliberately not an option here. Its
secret must be a JSON document of a user and a password rather than this URL, and AWS's documents say that session-level advisory
locks, `SET`, and `LISTEN` pin a client to one connection, which removes what the proxy is for. A proxy of your own can still go in through `pooled_url_secret_id` of `db-external`.

To set `pool_max_conns`, name it in `url_parameters`. The one-off work reads the same URL, and only the service opens a pool with it.

## Reaching it from the app

The instance has no public address. Its security group accepts only the group in `security_group_ids`, and the app joins that: give
`app-aws-ecs` the same `network`, and it takes the rest from `backends`. A task needs a way out to the internet for federation, Secrets
Manager, and the image: a public address in a public subnet, or a NAT gateway, `nat` of the network, which costs more than the database.

## The password

The first apply generates it through an ephemeral resource, and hands the same value to the instance and to the URL secret through
write-only attributes, so it reaches neither the plan nor the state. Nothing has to be done by hand. RDS's own
`manage_master_user_password` is not used: it keeps a JSON document in Secrets Manager, and the server reads a URL.

`password_version` moves both at once. Raise it to:

- **change the password**. What runs keeps the URL it started with, so restart it right afterwards;
- **recover from an apply that stopped between the two**. A value is lost once the apply ends, so a second apply that finishes the
  other resource would generate another: the plan shows no difference and the URL does not work. Raise the number and apply again;
- **write the URL again**, after changing `url_parameters`, or if the endpoint changes.

## Coming from db-external

**In practice this is not a one-block swap.** The block changes, and the `network` of the app with it, but the new
instance is empty, and everything your instance knows is in the other database. Moving means, in this order: the maintenance mode,
`pg_dump` from the old database, `pg_restore` to this one from inside the VPC, then swapping the block and applying, then leaving the
maintenance mode. Nothing here does this for you, and no one has tried it.

## Removing it

`prevent_destroy` stops any plan that would delete the instance, and `deletion_protection` stops the API. Deleting it leaves a final
snapshot, `<name>-final-<random>`, and keeps the automated backups, which go on costing until you delete them.

## What it costs

A fixed cost, whatever the traffic. On-demand, for 730 hours, from AWS's price list of 2026-10-29:

| Item | N. Virginia | Tokyo | Per month |
| --- | --- | --- | --- |
| `db.t4g.micro`, Single-AZ | $0.016 per hour | $0.025 per hour | $11.68, $18.25 |
| 20 GB of gp3 | $0.115 per GB-month | $0.138 per GB-month | $2.30, $2.76 |

That comes to **about $14 a month in N. Virginia and $21 in Tokyo**. CPU above the T4g baseline costs $0.075 per vCPU-hour, in Unlimited
mode. The price of backup storage could not be read: AWS's pricing pages load it in a way that was not available. Check your first bill.

With tasks that have no public address, add the NAT gateway, $0.045 per hour in Ohio or $32.85 a month plus $0.045 per GB, and its public address at $0.005 per hour,
or $3.65 a month. Only Ohio's price of the gateway could be read, so your region's may differ.
