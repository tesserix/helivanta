mock_provider "aws" {
  mock_data "aws_subnet" { defaults = { vpc_id = "vpc-0bdd0f13b1cb22fdd", map_public_ip_on_launch = false } }
  mock_data "aws_security_group" { defaults = { vpc_id = "vpc-0bdd0f13b1cb22fdd" } }
  mock_data "aws_secretsmanager_secret" { defaults = { arn = "arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/outbox-SYNTH1", name = "helivanta/development/outbox", kms_key_id = "" } }
  mock_data "aws_kms_key" { defaults = { arn = "arn:aws:kms:ap-south-1:737498657979:key/30c87547-ff48-45ec-9bd8-a53c637065e0" } }
  mock_data "aws_sns_topic" { defaults = { arn = "arn:aws:sns:ap-south-1:737498657979:helivanta-development-events" } }
}
override_data {
  target = data.aws_caller_identity.current
  values = { account_id = "737498657979" }
}
variables {
  artifact_path   = "tests/not-a-deployment.txt"
  artifact_sha256 = "ed580c3949817fedff086d0ab6df78af89cde933c66da9f592f7c85ad96e53d1"
}
run "bounded_private_publication_only_lambda" {
  command = plan
  assert {
    condition     = aws_lambda_function.dispatcher.reserved_concurrent_executions == 1 && aws_lambda_function.dispatcher.timeout == 150 && aws_lambda_function.dispatcher.memory_size == 256 && one(aws_lambda_function.dispatcher.architectures) == "arm64"
    error_message = "The publisher must have one bounded execution and no provisioned capacity."
  }
  assert {
    condition     = aws_lambda_alias.live.name == "live" && aws_lambda_function.dispatcher.publish && aws_lambda_function.dispatcher.runtime == "provided.al2023"
    error_message = "Deploy the real Linux ARM64 bootstrap behind the fixed alias."
  }
  assert {
    condition     = length(aws_lambda_function.dispatcher.vpc_config[0].subnet_ids) == 3 && aws_lambda_function.dispatcher.vpc_config[0].security_group_ids == toset(["sg-04bd446d22b9175eb"])
    error_message = "The existing shared development networking and product database group are mandatory."
  }
}
run "wrong_account_is_refused" {
  command = plan
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "111111111111" }
  }
  expect_failures = [data.aws_caller_identity.current]
}
run "public_subnet_is_refused" {
  command = plan
  override_data {
    target = data.aws_subnet.private["subnet-03d79a64e7c301b89"]
    values = { vpc_id = "vpc-0bdd0f13b1cb22fdd", map_public_ip_on_launch = true }
  }
  expect_failures = [data.aws_subnet.private["subnet-03d79a64e7c301b89"]]
}
run "changed_artifact_is_refused" {
  command = plan
  variables { artifact_sha256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" }
  expect_failures = [aws_lambda_function.dispatcher]
}
