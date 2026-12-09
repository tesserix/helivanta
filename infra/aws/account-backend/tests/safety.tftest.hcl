mock_provider "aws" {
  mock_data "aws_subnet" {
    defaults = { vpc_id = "vpc-0bdd0f13b1cb22fdd", map_public_ip_on_launch = false }
  }
  mock_data "aws_security_group" {
    defaults = { vpc_id = "vpc-0bdd0f13b1cb22fdd" }
  }
  mock_data "aws_secretsmanager_secret" { defaults = { kms_key_id = "" } }
  mock_resource "aws_iam_role" {
    defaults = { arn = "arn:aws:iam::737498657979:role/mock", unique_id = "AROA12345678901234567" }
  }
  mock_resource "aws_lambda_function" {
    defaults = { version = "1" }
  }
  mock_resource "aws_lambda_function_url" {
    defaults = { function_url = "https://abcdefghijklmnopqrstuvwx12.lambda-url.ap-south-1.on.aws/" }
  }
}
override_data {
  target = data.aws_caller_identity.current
  values = { account_id = "737498657979" }
}
override_data {
  target = data.aws_secretsmanager_secret.app
  values = { arn = "arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/database-app-SYNTH1", kms_key_id = "" }
}
override_data {
  target = data.aws_secretsmanager_secret.handshake
  values = { arn = "arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/account-handshake-SYNTH1", kms_key_id = "" }
}
variables {
  account_artifact_path   = "tests/not-a-deployment.txt"
  account_artifact_sha256 = "cf3012e748442c2b8b3a09981742dec79bbbb57692426cac4dc3e891302d481c"
  gateway_artifact_path   = "tests/not-a-deployment.txt"
  gateway_artifact_sha256 = "cf3012e748442c2b8b3a09981742dec79bbbb57692426cac4dc3e891302d481c"
}
run "private_identity_only_backends" {
  command = apply
  assert {
    condition     = aws_lambda_function.account.reserved_concurrent_executions == 1 && aws_lambda_function.gateway.reserved_concurrent_executions == 1 && aws_lambda_function.account.memory_size == 256 && aws_lambda_function.gateway.memory_size == 256
    error_message = "Development backends must be bounded with no provisioned capacity."
  }
  assert {
    condition     = aws_lambda_function_url.account.authorization_type == "AWS_IAM" && aws_lambda_function_url.gateway.authorization_type == "AWS_IAM" && aws_lambda_function_url.account.qualifier == "live" && aws_lambda_function_url.gateway.qualifier == "live"
    error_message = "Only IAM-authenticated immutable aliases may be origins."
  }
  assert {
    condition     = aws_lambda_function.account.environment[0].variables.HELIVANTA_ENV == "aws-development-account" && toset(keys(jsondecode(aws_lambda_function.gateway.environment[0].variables.HELIVANTA_GLOBAL_API_UPSTREAMS))) == toset(["platform"])
    error_message = "This deployment must not activate clinical owners or development auth bypasses."
  }
}
run "wrong_account_refused" {
  command = plan
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "111111111111" }
  }
  expect_failures = [data.aws_caller_identity.current]
}
run "changed_zip_refused" {
  command = plan
  variables { account_artifact_sha256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" }
  expect_failures = [aws_lambda_function.account]
}
