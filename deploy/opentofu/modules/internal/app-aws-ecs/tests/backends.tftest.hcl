# SPDX-License-Identifier: AGPL-3.0-only

# The contract of the backends, on mocked providers: nothing here reaches a cloud.

mock_provider "google" {}

mock_provider "aws" {
  mock_data "aws_iam_policy_document" {
    defaults = {
      json          = "{}"
      minified_json = "{}"
    }
  }
  mock_data "aws_region" {
    defaults = {
      region = "ap-northeast-1"
    }
  }
  mock_resource "aws_iam_role" {
    defaults = {
      arn = "arn:aws:iam::111122223333:role/my"
    }
  }
  mock_resource "aws_cloudwatch_log_group" {
    defaults = {
      arn = "arn:aws:logs:ap-northeast-1:111122223333:log-group:/ecs/my"
    }
  }
  mock_resource "aws_ecs_cluster" {
    defaults = {
      arn = "arn:aws:ecs:ap-northeast-1:111122223333:cluster/my"
    }
  }
  mock_resource "aws_ecs_task_definition" {
    defaults = {
      arn = "arn:aws:ecs:ap-northeast-1:111122223333:task-definition/my:1"
    }
  }
}

variables {
  image = "ghcr.io/mycroblog/my:0.1.0"
  host  = "social.example.org"
  network = {
    platform            = "aws"
    vpc_id              = "vpc-1"
    vpc_cidr            = "10.0.0.0/16"
    public_subnet_ids   = ["subnet-1", "subnet-2"]
    public_subnet_cidrs = ["10.0.0.0/24", "10.0.1.0/24"]
    private_subnet_ids  = ["subnet-a", "subnet-b"]
    nat                 = true
  }
  assign_public_ip = true
  backends = [
    {
      platform   = "aws"
      env        = { MY_DATABASE = "postgres" }
      secret_env = { MY_DATABASE_URL = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:db-AbCdEf" }
    },
    {
      platform   = "aws"
      secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }
    },
    {
      platform = "aws"
      env      = { MY_BLOB = "s3", MY_QUEUE = "db" }
      permissions = [
        {
          permission = "s3:GetObject"
          resource   = "arn:aws:s3:::media/*"
          conditions = [
            { test = "StringEquals", variable = "s3:ExistingObjectTag/x", values = ["y"] },
          ]
        },
      ]
    },
  ]
}

run "merges_every_source" {
  command = plan

  variables {
    env        = { MY_MAIL = "smtp" }
    secret_env = { MY_VAPID_PRIVATE_KEY = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:vapid-AbCdEf" }
  }

  assert {
    condition = output.env == {
      MY_BLOB     = "s3"
      MY_DATABASE = "postgres"
      MY_HOST     = "social.example.org"
      MY_MAIL     = "smtp"
      MY_PROFILE  = "production"
      MY_QUEUE    = "db"
    }
    error_message = "the settings must merge, and nothing of the platform stands in front of a task"
  }

  assert {
    condition     = [for s in jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].secrets : s if s.name == "MY_VAPID_PRIVATE_KEY"][0].valueFrom == "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:vapid-AbCdEf"
    error_message = "a secret reaches the task through ECS's own secrets, by its ARN"
  }

  assert {
    condition     = length([for e in jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].environment : e if e.name == "MY_DATABASE_URL" || startswith(e.name, "SECRET_ARN_")]) == 0
    error_message = "a secret must not reach the plain settings, in its value or as a reference that the server would have to read"
  }
}

run "the_service_is_one_process_that_stays_up" {
  command = plan

  assert {
    condition = (
      contains(jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].environment, { name = "MY_ROLE", value = "all" }) &&
      contains(jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].environment, { name = "GOMEMLIMIT", value = "921MiB" })
    )
    error_message = "the process runs the web and the jobs, and GOMEMLIMIT follows its memory"
  }

  assert {
    condition     = aws_ecs_service.server.launch_type == "FARGATE" && aws_ecs_service.server.deployment_circuit_breaker[0].enable && aws_ecs_service.server.deployment_circuit_breaker[0].rollback
    error_message = "a deployment that fails must go back on its own"
  }

  assert {
    condition     = length(aws_ecs_service.server.load_balancer) == 0 && aws_ecs_service.server.health_check_grace_period_seconds == null
    error_message = "without an ingress nothing is attached, and AWS refuses a grace period without a load balancer"
  }

  assert {
    condition     = output.console == null && !contains(keys(aws_ecs_task_definition.task), "console")
    error_message = "the console must not exist while it is off"
  }

  assert {
    condition     = aws_ecs_service.server.network_configuration[0].assign_public_ip
    error_message = "a task in a public subnet must get a public address"
  }

  assert {
    condition     = aws_ecs_task_definition.task["server"].track_latest && aws_ecs_task_definition.task["migrate"].track_latest
    error_message = "a revision that console.sh registered must show as a change, which the next apply puts back"
  }

  assert {
    condition     = aws_ecs_service.server.wait_for_steady_state && aws_ecs_service.server.deployment_circuit_breaker[0].rollback
    error_message = "the apply must wait for the service to settle, which goes back from a revision that does not start"
  }

  assert {
    condition     = output.migration_id == null
    error_message = "without migration, the module runs none"
  }

  assert {
    condition     = aws_ecs_task_definition.task["server"].skip_destroy && !aws_ecs_task_definition.task["migrate"].skip_destroy
    error_message = "a revision must stay for a rollback, on the service alone"
  }

  assert {
    condition     = output.images == { service = "ghcr.io/mycroblog/my:0.1.0", workers = {}, migration = "ghcr.io/mycroblog/my:0.1.0" }
    error_message = "every task definition takes the image of the input"
  }

  assert {
    condition     = length(aws_vpc_security_group_ingress_rule.from_load_balancer) == 0 || aws_vpc_security_group_ingress_rule.from_load_balancer == null
    error_message = "without a load balancer no rule opens the tasks"
  }

  assert {
    condition     = output.origin_host == null
    error_message = "a task has no host of its own"
  }
}

# The seam for a database whose service goes through a pooler.
run "one_off_tasks_take_the_direct_settings_in_the_place_of_the_services" {
  command = plan

  variables {
    backends = [
      {
        platform          = "aws"
        env               = { MY_DATABASE = "postgres", MY_BLOB = "s3" }
        secret_env        = { MY_DATABASE_URL = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:pooled-AbCdEf" }
        direct_secret_env = { MY_DATABASE_URL = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:direct-AbCdEf" }
      },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
    ]
    console_enabled = true
  }

  assert {
    condition     = output.secret_env["MY_DATABASE_URL"] == "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:pooled-AbCdEf"
    error_message = "the service keeps the pooled connection"
  }

  assert {
    condition = (
      [for s in jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].secrets : s.valueFrom if s.name == "MY_DATABASE_URL"][0] == "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:pooled-AbCdEf" &&
      [for s in jsondecode(aws_ecs_task_definition.task["migrate"].container_definitions)[0].secrets : s.valueFrom if s.name == "MY_DATABASE_URL"][0] == "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:direct-AbCdEf" &&
      [for s in jsondecode(aws_ecs_task_definition.task["console"].container_definitions)[0].secrets : s.valueFrom if s.name == "MY_DATABASE_URL"][0] == "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:direct-AbCdEf"
    )
    error_message = "the migration and the console take the direct connection, and the service does not"
  }

  assert {
    condition     = output.one_off_secret_env["MY_KEK"] == output.secret_env["MY_KEK"]
    error_message = "the one-off tasks keep every other secret"
  }
}

run "the_roles_are_two" {
  command = plan

  assert {
    condition = (
      contains(flatten(data.aws_iam_policy_document.execution.statement[*].actions), "secretsmanager:GetSecretValue") &&
      !contains(flatten(data.aws_iam_policy_document.task.statement[*].actions), "secretsmanager:GetSecretValue")
    )
    error_message = "the role that starts a task reads the secrets, and the server's own role does not"
  }

  assert {
    condition     = contains(flatten(data.aws_iam_policy_document.task.statement[*].actions), "s3:GetObject") && length(flatten(data.aws_iam_policy_document.task.statement[*].condition)) == 1
    error_message = "the server's role holds what the backends ask, with their conditions"
  }
}

run "no_permission_makes_no_policy" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
    ]
  }

  assert {
    condition     = aws_iam_role_policy.task == null
    error_message = "IAM refuses a policy with no statement"
  }
}

run "a_secret_file_is_a_secret_env" {
  command = plan

  variables {
    secret_files = { MY_VAPID_PRIVATE_KEY_FILE = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:hook-AbCdEf" }
  }

  assert {
    condition     = output.secret_env["MY_VAPID_PRIVATE_KEY"] == "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:hook-AbCdEf"
    error_message = "Fargate mounts nothing, so a file is the same as a variable"
  }
}

run "the_console_names_its_platform" {
  command = apply

  variables {
    console_enabled = true
  }

  assert {
    condition     = output.console.platform == "aws-ecs" && output.console.region == "ap-northeast-1" && output.console.task_definition == "my-console" && output.console.service == "my" && output.console.log_prefix == "console"
    error_message = "console.sh chooses by platform, and needs where to start the task"
  }

  assert {
    condition     = jsondecode(aws_ecs_task_definition.task["console"].container_definitions)[0].command == ["version"] && jsondecode(aws_ecs_task_definition.task["console"].container_definitions)[0].logConfiguration.options.awslogs-stream-prefix == "console"
    error_message = "a one-off task started by hand must do nothing, and its logs must be where console.sh reads them"
  }

  assert {
    condition     = output.migration_task_definition == "my-migrate" && output.service_name == "my"
    error_message = "the families are named after the service"
  }
}

run "an_ingress_attaches_the_service" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      {
        platform        = "aws"
        env             = { MY_TRUSTED_PROXY_HEADER = "x-forwarded-for" }
        service_ingress = "load-balancer"
        trusted_proxies = ["10.0.0.0/24", "10.0.1.0/24"]
        load_balancer   = { target_group_arn = "arn:aws:elasticloadbalancing:ap-northeast-1:111122223333:targetgroup/my/abc", security_group_id = "sg-lb" }
      },
    ]
  }

  assert {
    condition     = output.env["MY_TRUSTED_PROXIES"] == "10.0.0.0/24, 10.0.1.0/24"
    error_message = "the service trusts what the ingress says, with nothing of the platform to add"
  }

  assert {
    condition     = one(aws_ecs_service.server.load_balancer).container_port == 8080 && one(aws_ecs_service.server.load_balancer).container_name == "my" && aws_ecs_service.server.health_check_grace_period_seconds == 120
    error_message = "the service must attach to the target group"
  }

  assert {
    condition     = aws_vpc_security_group_ingress_rule.from_load_balancer.referenced_security_group_id == "sg-lb" && aws_vpc_security_group_ingress_rule.from_load_balancer.from_port == 8080
    error_message = "the tasks must admit the load balancer, and only by its group"
  }
}

run "a_setting_named_twice_fails" {
  command = plan

  variables {
    env = { MY_DATABASE = "sqlite" }
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_setting_and_its_file_form_fail" {
  command = plan

  variables {
    secret_files = { MY_KEK_FILE = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }
  }

  expect_failures = [aws_iam_role.execution]
}

run "trust_in_env_beside_an_ingress_fails" {
  command = plan

  variables {
    env = { MY_TRUSTED_PROXIES = "10.0.0.0/8" }
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      { platform = "aws", service_ingress = "load-balancer", trusted_proxies = ["10.0.0.0/24"] },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "no_kek_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } }]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_secret_named_other_than_by_arn_fails" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "my-kek" } },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_direct_secret_named_other_than_by_arn_fails" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" }, direct_secret_env = { MY_DATABASE_URL = "direct" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_queue_that_needs_a_caller_fails" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3", MY_QUEUE = "cloudtasks" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "two_tasks_on_the_stream_of_one_process_fail" {
  command = plan

  variables {
    desired_count = 2
  }

  expect_failures = [aws_iam_role.execution]
}

run "two_tasks_with_a_broker_pass" {
  command = plan

  variables {
    desired_count = 2
    env           = { MY_STREAM = "postgres" }
  }

  # The service exists in the state of the runs above, with one task: the plan passes the check of the stream, and leaves the
  # running count alone, which is the operator's once the service exists.
  assert {
    condition     = aws_ecs_service.server.desired_count == 1
    error_message = "a broker reaches every task, and an apply must leave the count of an existing service alone"
  }
}

run "data_on_the_disk_of_a_task_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } }]
  }

  expect_failures = [aws_iam_role.execution]
}

run "two_load_balancers_fail" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      { platform = "aws", load_balancer = { target_group_arn = "a", security_group_id = "b" } },
      { platform = "aws", load_balancer = { target_group_arn = "c", security_group_id = "d" } },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "the_bucket_of_google_cloud" {
  command = apply

  module {
    source = "../blob-gcp-gcs"
  }

  variables {
    project_id  = "p"
    bucket_name = "media"
    location    = "asia-northeast1"
  }

  assert {
    condition     = output.platform == "gcp"
    error_message = "the module must say that it belongs to Google Cloud"
  }
}

run "a_module_of_google_cloud_fails" {
  command = plan

  variables {
    backends = [run.the_bucket_of_google_cloud]
  }

  expect_failures = [var.backends]
}

run "billing_gcp_fails" {
  command = plan

  variables {
    backends = [{ platform = "gcp", env = { MY_BILLING_GCP_METHOD = "budget" }, billing_sources = ["gcp"] }]
  }

  expect_failures = [var.backends]
}

run "a_backend_of_no_known_platform_fails" {
  command = plan

  variables {
    backends = [{ platform = "azure" }]
  }

  expect_failures = [var.backends]
}

# A role, whichever platform the backend says it has, is not one IAM action.
run "a_permission_that_is_no_iam_action_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", permissions = [{ permission = "roles/storage.objectUser", resource = "b" }] }]
  }

  expect_failures = [var.backends]
}

run "an_ingress_that_needs_a_host_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", service_ingress = "all" }]
  }

  expect_failures = [var.backends]
}

run "an_ingress_for_cloud_run_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", service_ingress = "internal-and-load-balancer" }]
  }

  expect_failures = [var.backends]
}

run "invokers_fail" {
  command = plan

  variables {
    backends = [{ platform = "aws", invokers = ["invoker@p.iam.gserviceaccount.com"] }]
  }

  expect_failures = [var.backends]
}

# Several backends add to the one setting, which is absent while none does.
run "billing_sources_are_absent_without_a_billing_backend" {
  command = plan

  assert {
    condition     = !contains(keys(output.env), "MY_BILLING_SOURCES")
    error_message = "a deployment without a billing backend must not name the setting"
  }
}

run "two_backends_add_to_billing_sources" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      { platform = "aws", billing_sources = ["gcp"] },
      { platform = "aws", billing_sources = ["aws"] },
    ]
  }

  assert {
    condition     = output.env["MY_BILLING_SOURCES"] == "aws,gcp"
    error_message = "the app must set the one setting from every backend, in a stable order"
  }
}

run "a_billing_source_named_twice_fails" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      { platform = "aws", billing_sources = ["aws"] },
      { platform = "aws", billing_sources = ["aws"] },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "billing_sources_beside_the_setting_in_env_fail" {
  command = plan

  variables {
    env = { MY_BILLING_SOURCES = "gcp" }
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      { platform = "aws", billing_sources = ["aws"] },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_task_joins_the_group_of_every_backend" {
  command = plan

  override_resource {
    target = aws_security_group.task
    values = {
      id = "sg-task"
    }
  }

  variables {
    console_enabled = true
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" }, security_group_ids = ["sg-db"] },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      { platform = "aws", security_group_ids = ["sg-cache"] },
    ]
  }

  assert {
    condition     = toset(aws_ecs_service.server.network_configuration[0].security_groups) == toset(["sg-task", "sg-db", "sg-cache"])
    error_message = "the service must join its own group and that of every backend"
  }

  assert {
    condition     = toset(jsondecode(output.console.network).awsvpcConfiguration.securityGroups) == toset(["sg-task", "sg-db", "sg-cache"])
    error_message = "a one-off task must join them too: a migration needs the database"
  }
}

run "a_direct_setting_with_nothing_to_override_fails" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      { platform = "aws", direct_secret_env = { MY_DATABASE_URL = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:direct-AbCdEf" } },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "the_same_direct_setting_from_two_backends_fails" {
  command = plan

  variables {
    backends = [
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" }, secret_env = { MY_DATABASE_URL = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:pooled-AbCdEf" } },
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
      { platform = "aws", direct_secret_env = { MY_DATABASE_URL = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:direct-AbCdEf" } },
      { platform = "aws", direct_secret_env = { MY_DATABASE_URL = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:other-AbCdEf" } },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_field_of_google_cloud_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", cloud_sql_instances = ["p:r:db"] }]
  }

  expect_failures = [var.backends]
}

run "a_backend_in_another_vpc_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", private_network = "vpc-other" }]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_network_of_another_platform_fails" {
  command = plan

  variables {
    network = { platform = "gcp", network = "projects/p/global/networks/n" }
  }

  expect_failures = [var.network]
}

run "a_task_with_a_public_address_takes_the_public_subnets" {
  command = plan

  assert {
    condition     = toset(aws_ecs_service.server.network_configuration[0].subnets) == toset(["subnet-1", "subnet-2"]) && toset(output.task_subnet_ids) == toset(["subnet-1", "subnet-2"])
    error_message = "the service and the one-off tasks must take the public subnets"
  }
}

run "a_task_with_no_public_address_takes_the_private_subnets" {
  command = plan

  variables {
    assign_public_ip = false
  }

  assert {
    condition     = toset(aws_ecs_service.server.network_configuration[0].subnets) == toset(["subnet-a", "subnet-b"]) && !aws_ecs_service.server.network_configuration[0].assign_public_ip
    error_message = "the service must take the private subnets"
  }
}

run "the_queue_in_the_database" {
  command = apply

  module {
    source = "../queue-db"
  }

  assert {
    condition     = output.platform == "neutral"
    error_message = "the module works wherever a process stays up, which each app decides"
  }
}

run "the_queue_in_the_database_passes_here" {
  command = plan

  variables {
    backends = [
      run.the_queue_in_the_database,
      { platform = "aws", env = { MY_DATABASE = "postgres", MY_BLOB = "s3" }, secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" } },
    ]
  }

  assert {
    condition     = output.env["MY_QUEUE"] == "db"
    error_message = "a process here stays up, so this is the queue that fits"
  }
}

run "the_guard_of_outbound_http_stays_on_a_network" {
  command = plan

  variables {
    env = { MY_HTTP_ALLOW_PRIVATE_NETWORKS = "true" }
  }

  expect_failures = [aws_iam_role.execution]
}

run "no_public_address_and_no_nat_fails" {
  command = plan

  variables {
    assign_public_ip = false
    network = {
      platform           = "aws"
      vpc_id             = "vpc-1"
      private_subnet_ids = ["subnet-a", "subnet-b"]
      nat                = false
    }
  }

  expect_failures = [var.network]
}

run "a_public_address_needs_no_nat" {
  command = plan

  variables {
    assign_public_ip = true
    network = {
      platform          = "aws"
      vpc_id            = "vpc-1"
      public_subnet_ids = ["subnet-1", "subnet-2"]
      nat               = false
    }
  }

  assert {
    condition     = aws_ecs_service.server.network_configuration[0].assign_public_ip
    error_message = "a task in a public subnet needs its public address to reach the internet"
  }
}

run "no_workers_builds_nothing_more" {
  command = plan

  assert {
    condition     = length(aws_ecs_service.worker) == 0 && aws_security_group.worker == null && length(output.worker_services) == 0 && !contains(keys(output.env), "MY_WORKER_JOB_TYPES_EXCEPT")
    error_message = "an empty workers must plan as it did"
  }
}

run "a_worker_is_a_service_with_no_way_in" {
  command = plan

  override_resource {
    target = aws_security_group.worker
    values = {
      id = "sg-worker"
    }
  }

  variables {
    workers = {
      delivery = { job_types = ["federation.fanout", "federation.deliver"], instances = 3, concurrency = 3, cpu = 512, memory_mib = 2048 }
    }
    backends = [
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "neutral", env = { MY_QUEUE = "db", MY_STREAM = "postgres" }, workers = { delivery = ["federation.deliver", "federation.fanout"] } },
      { platform = "aws", security_group_ids = ["sg-db"] },
    ]
  }

  assert {
    condition     = aws_ecs_service.worker["delivery"].name == "my-delivery" && aws_ecs_service.worker["delivery"].desired_count == 3 && length(aws_ecs_service.worker["delivery"].load_balancer) == 0
    error_message = "a worker must be a service of its name and count, with no load balancer"
  }

  assert {
    condition     = toset(aws_ecs_service.worker["delivery"].network_configuration[0].security_groups) == toset(["sg-worker", "sg-db"]) && toset(aws_ecs_service.worker["delivery"].network_configuration[0].subnets) == toset(["subnet-1", "subnet-2"])
    error_message = "a worker must reach the backends and take the subnets of the app, and be in no group that admits anything"
  }

  assert {
    condition     = aws_ecs_task_definition.task["worker-delivery"].family == "my-delivery" && aws_ecs_task_definition.task["worker-delivery"].cpu == "512" && aws_ecs_task_definition.task["worker-delivery"].memory == "2048"
    error_message = "the family must be the service's name, with the worker's size"
  }

  assert {
    condition     = output.worker_env["delivery"]["MY_WORKER_JOB_TYPES"] == "federation.deliver,federation.fanout" && output.worker_env["delivery"]["MY_WORKER_JOB_CONCURRENCY"] == "3"
    error_message = "the worker must run its types, as many as it says"
  }

  assert {
    condition     = output.env["MY_WORKER_JOB_TYPES_EXCEPT"] == "federation.deliver,federation.fanout"
    error_message = "the default must leave those types"
  }

  assert {
    condition     = contains([for e in jsondecode(aws_ecs_task_definition.task["worker-delivery"].container_definitions)[0].environment : "${e.name}=${e.value}"], "MY_ROLE=worker") && contains([for e in jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].environment : "${e.name}=${e.value}"], "MY_ROLE=all")
    error_message = "the worker runs jobs alone, and the default stays role = all"
  }

  assert {
    condition     = !contains([for e in jsondecode(aws_ecs_task_definition.task["migrate"].container_definitions)[0].environment : e.name], "MY_WORKER_JOB_TYPES_EXCEPT")
    error_message = "a one-off task runs no jobs, so it takes no split"
  }

  # EC2 refuses a rule whose description has another character, such as an apostrophe, only when the apply creates it.
  assert {
    condition = alltrue([
      for d in concat([for r in aws_vpc_security_group_egress_rule.out : r.description], [for r in aws_vpc_security_group_egress_rule.worker_out : r.description]) :
      can(regex("^[a-zA-Z0-9. _:/()#,@\\[\\]+=&;{}!$*-]{0,255}$", d))
    ])
    error_message = "a rule's description must use only the characters that EC2 takes"
  }
}

run "workers_that_the_queue_was_not_given_fail" {
  command = plan

  variables {
    workers = {
      delivery = { job_types = ["federation.*"] }
    }
    backends = [{ platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } }, { platform = "neutral", env = { MY_QUEUE = "db", MY_STREAM = "postgres" } }]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_split_fails" {
  command = plan

  variables {
    workers = {
      delivery = { job_types = ["federation.deliver"] }
    }
    backends = [{ platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } }, { platform = "neutral", env = { MY_QUEUE = "db", MY_STREAM = "postgres" }, workers = { delivery = ["federation.deliver"] } }]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_field_of_cloud_run_fails" {
  command = plan

  variables {
    workers = {
      delivery = { job_types = ["federation.*"], max_instances = 20 }
    }
    backends = [{ platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } }, { platform = "neutral", env = { MY_QUEUE = "db", MY_STREAM = "postgres" }, workers = { delivery = ["federation.*"] } }]
  }

  expect_failures = [aws_iam_role.execution]
}

run "workers_on_the_hub_fail" {
  command = plan

  variables {
    workers = {
      delivery = { job_types = ["federation.*"] }
    }
    backends = [{ platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } }, { platform = "neutral", env = { MY_QUEUE = "db" }, workers = { delivery = ["federation.*"] } }]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_concurrency_the_pool_cannot_serve_fails" {
  command = plan

  variables {
    workers = {
      delivery = { job_types = ["federation.*"], concurrency = 4 }
    }
    backends = [
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "neutral", env = { MY_QUEUE = "db", MY_STREAM = "postgres" }, workers = { delivery = ["federation.*"] } },
      { platform = "aws", pool_max_conns = 0 },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_sidecar_runs_beside_the_server_in_every_task" {
  command = plan

  variables {
    console_enabled = true
    workers = {
      delivery = { job_types = ["federation.*"], memory_mib = 2048 }
    }
    backends = [
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "neutral", env = { MY_QUEUE = "db", MY_STREAM = "postgres" }, workers = { delivery = ["federation.*"] } },
      {
        platform    = "aws"
        env         = { MY_TRACES_EXPORTER = "otlp" }
        permissions = [{ permission = "xray:PutTraceSegments", resource = "*" }]
        sidecars    = [{ name = "otel-collector", image = "public.ecr.aws/aws-observability/aws-otel-collector:v0.50.0", cpu = 32, memory_mib = 128, env = { AOT_CONFIG_CONTENT = "receivers: {}" } }]
      },
    ]
  }

  assert {
    condition = alltrue([
      for key in ["server", "worker-delivery", "migrate", "console"] : (
        length(jsondecode(aws_ecs_task_definition.task[key].container_definitions)) == 2 &&
        jsondecode(aws_ecs_task_definition.task[key].container_definitions)[0].name == "my" &&
        jsondecode(aws_ecs_task_definition.task[key].container_definitions)[1].name == "otel-collector" &&
        jsondecode(aws_ecs_task_definition.task[key].container_definitions)[1].essential == false &&
        jsondecode(aws_ecs_task_definition.task[key].container_definitions)[1].memory == 128 &&
        contains(jsondecode(aws_ecs_task_definition.task[key].container_definitions)[1].environment, { name = "AOT_CONFIG_CONTENT", value = "receivers: {}" }) &&
        jsondecode(aws_ecs_task_definition.task[key].container_definitions)[0].dependsOn == [{ containerName = "otel-collector", condition = "START" }]
      )
    ])
    error_message = "every task, the service, the worker, the migration, and the console, runs the sidecar after the server, which waits for it to start"
  }

  assert {
    condition = (
      jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].cpu == 224 &&
      contains(jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].environment, { name = "GOMEMLIMIT", value = "806MiB" }) &&
      jsondecode(aws_ecs_task_definition.task["migrate"].container_definitions)[0].cpu == 480 &&
      contains(jsondecode(aws_ecs_task_definition.task["worker-delivery"].container_definitions)[0].environment, { name = "GOMEMLIMIT", value = "1728MiB" })
    )
    error_message = "the server is given what the sidecar leaves of the task's CPU and memory"
  }

  assert {
    condition     = length([for e in jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0].environment : e if e.name == "AOT_CONFIG_CONTENT"]) == 0
    error_message = "the sidecar's settings stay in the sidecar"
  }

  assert {
    condition     = contains(flatten(data.aws_iam_policy_document.task.statement[*].actions), "xray:PutTraceSegments")
    error_message = "the task role holds what the sidecar's backend asks, since the sidecar runs as the task"
  }

  assert {
    condition     = alltrue([for key in ["server", "worker-delivery", "migrate", "console"] : output.containers[key] == ["my", "otel-collector"]])
    error_message = "the output names the containers of every task: ${jsonencode(output.containers)}"
  }
}

run "no_sidecar_leaves_the_server_alone" {
  command = plan

  assert {
    condition = (
      length(jsondecode(aws_ecs_task_definition.task["server"].container_definitions)) == 1 &&
      !contains(keys(jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0]), "dependsOn") &&
      !contains(keys(jsondecode(aws_ecs_task_definition.task["server"].container_definitions)[0]), "cpu")
    )
    error_message = "with no sidecar the task holds the server alone, with the whole of the task"
  }
}

run "a_task_too_small_for_its_sidecars_fails" {
  command = plan

  variables {
    memory_mib = 512
    backends = [
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3", MY_QUEUE = "db" } },
      { platform = "aws", sidecars = [{ name = "otel-collector", image = "collector:1.0.0", cpu = 32, memory_mib = 128 }] },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_sidecar_named_as_the_server_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", sidecars = [{ name = "my", image = "collector:1.0.0", cpu = 32, memory_mib = 128 }] }]
  }

  expect_failures = [var.backends]
}

run "a_sidecar_of_the_latest_image_fails" {
  command = plan

  variables {
    backends = [{ platform = "aws", sidecars = [{ name = "otel-collector", image = "collector:latest", cpu = 32, memory_mib = 128 }] }]
  }

  expect_failures = [var.backends]
}

run "two_sidecars_of_one_name_fail" {
  command = plan

  variables {
    backends = [
      { platform = "aws", sidecars = [{ name = "otel-collector", image = "collector:1.0.0", cpu = 32, memory_mib = 128 }] },
      { platform = "aws", sidecars = [{ name = "otel-collector", image = "collector:1.0.0", cpu = 32, memory_mib = 128 }] },
    ]
  }

  expect_failures = [var.backends]
}

run "a_size_fargate_does_not_run_fails" {
  command = plan

  variables {
    cpu        = 256
    memory_mib = 4096
  }

  expect_failures = [aws_iam_role.execution]
}

run "a_one_off_size_fargate_does_not_run_fails" {
  command = plan

  variables {
    job_cpu        = 1024
    job_memory_mib = 1024
  }

  expect_failures = [aws_iam_role.execution]
}

run "cpu_units_fargate_does_not_have_fail" {
  command = plan

  variables {
    cpu        = 768
    memory_mib = 2048
  }

  expect_failures = [aws_iam_role.execution]
}

run "the_largest_sizes_pass" {
  command = plan

  variables {
    cpu            = 16384
    memory_mib     = 122880
    job_cpu        = 8192
    job_memory_mib = 61440
  }

  assert {
    condition     = aws_ecs_task_definition.task["server"].memory == "122880" && aws_ecs_task_definition.task["migrate"].cpu == "8192"
    error_message = "a pair Fargate runs must pass"
  }
}

run "a_worker_size_fargate_does_not_run_fails" {
  command = plan

  variables {
    workers = {
      delivery = { job_types = ["federation.fanout", "federation.deliver"], cpu = 512, memory_mib = 512 }
    }
    backends = [
      { platform = "aws", secret_env = { MY_KEK = "arn:aws:secretsmanager:ap-northeast-1:111122223333:secret:kek-AbCdEf" }, env = { MY_DATABASE = "postgres", MY_BLOB = "s3" } },
      { platform = "neutral", env = { MY_QUEUE = "db", MY_STREAM = "postgres" }, workers = { delivery = ["federation.deliver", "federation.fanout"] } },
    ]
  }

  expect_failures = [aws_iam_role.execution]
}
