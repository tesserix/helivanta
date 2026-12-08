mock_provider "aws" {
  mock_data "aws_caller_identity" {
    defaults = { account_id = "737498657979" }
  }
  mock_data "aws_ssm_parameter" {
    defaults = { value = "unused" }
  }
  mock_data "aws_subnet" {
    defaults = { vpc_id = "vpc-0123456789abcdef0", map_public_ip_on_launch = false }
  }
  mock_resource "aws_iam_role" {
    defaults = {
      arn       = "arn:aws:iam::737498657979:role/helivanta-development-global-api"
      unique_id = "AROAAAAAAAAAAAAAAAAAA"
    }
  }
  mock_resource "aws_lambda_function" {
    defaults = { arn = "arn:aws:lambda:ap-south-1:737498657979:function:helivanta-development-global-api", version = "1" }
  }
}

override_data {
  target = data.aws_ssm_parameter.vpc
  values = { value = "vpc-0123456789abcdef0" }
}
override_data {
  target = data.aws_ssm_parameter.private_subnets
  values = { value = "subnet-0123456789abcdef0,subnet-0123456789abcdef1" }
}

variables {
  global_api_package_path   = "tests/fixtures/non-executable-artifact.txt"
  global_api_package_sha256 = filesha256("tests/fixtures/non-executable-artifact.txt")
  owner_api_origin          = "https://testowner.lambda-url.ap-south-1.on.aws"
}

run "private_immutable_bounded_gateway" {
  command = apply
  assert {
    condition     = output.global_api_role_id == "AROAAAAAAAAAAAAAAAAAA"
    error_message = "Owner ingress must bind the immutable gateway role identity, including after recreation."
  }
  assert {
    condition     = aws_lambda_function_url.gateway.authorization_type == "AWS_IAM" && aws_lambda_function_url.gateway.invoke_mode == "RESPONSE_STREAM" && aws_lambda_function_url.gateway.qualifier == "live"
    error_message = "HTTP origins must require IAM and use the tested streaming integration on an immutable alias."
  }
  assert {
    condition     = toset(aws_lambda_function.gateway.architectures) == toset(["arm64"]) && aws_lambda_function.gateway.reserved_concurrent_executions == 2 && aws_lambda_function.gateway.timeout == 45
    error_message = "The gateway must use the built architecture and bounded concurrency/deadlines."
  }
  assert {
    condition     = length(aws_lambda_function.gateway.vpc_config[0].subnet_ids) == 2 && length(aws_lambda_function.gateway.vpc_config[0].security_group_ids) == 1
    error_message = "The gateway must use the verified foundation private subnets and its own runtime group."
  }
  assert {
    condition     = aws_lambda_function.gateway.environment[0].variables["HELIVANTA_ENV"] == "aws-development" && aws_lambda_function.gateway.environment[0].variables["GLOBAL_API_TRUSTED_PROXY_CIDRS"] == "none" && !contains(keys(aws_lambda_function.gateway.environment[0].variables), "DATABASE_URL")
    error_message = "Lambda must not use local auth/proxy bypasses or receive a database administrator connection."
  }
  assert {
    condition     = length(aws_security_group.gateway.ingress) == 0
    error_message = "The runtime group must have no inbound network access."
  }
}

run "reject_wrong_account" {
  command = plan
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "111111111111" }
  }
  expect_failures = [data.aws_caller_identity.current]
}

run "reject_changed_artifact" {
  command = plan
  variables { global_api_package_sha256 = "0000000000000000000000000000000000000000000000000000000000000000" }
  expect_failures = [aws_lambda_function.gateway]
}

run "reject_public_subnet" {
  command = plan
  override_data {
    target = data.aws_subnet.private["subnet-0123456789abcdef0"]
    values = { vpc_id = "vpc-0123456789abcdef0", map_public_ip_on_launch = true }
  }
  expect_failures = [data.aws_subnet.private]
}
