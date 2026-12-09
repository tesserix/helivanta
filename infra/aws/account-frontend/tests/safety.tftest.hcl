mock_provider "aws" {
  mock_data "aws_subnet" {
    defaults = { vpc_id = "vpc-0bdd0f13b1cb22fdd", map_public_ip_on_launch = false }
  }
  mock_data "aws_security_group" {
    defaults = { vpc_id = "vpc-0bdd0f13b1cb22fdd" }
  }
  mock_resource "aws_iam_role" {
    defaults = { arn = "arn:aws:iam::737498657979:role/mock" }
  }
  mock_resource "aws_lambda_function" {
    defaults = { version = "1" }
  }
}
override_data {
  target = data.aws_caller_identity.current
  values = { account_id = "737498657979" }
}
variables {
  image_uri = "737498657979.dkr.ecr.ap-south-1.amazonaws.com/helivanta-development-shell@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
}
run "private_bounded_account_frontend" {
  command = plan
  assert {
    condition     = aws_lambda_function.shell.memory_size == 512 && aws_lambda_function.shell.reserved_concurrent_executions == 1 && aws_lambda_function.shell.environment[0].variables.HELIVANTA_ACCOUNT_ONLY == "true"
    error_message = "The low-capacity frontend must explicitly disable clinical pages."
  }
  assert {
    condition     = aws_lambda_function_url.shell.authorization_type == "AWS_IAM" && aws_lambda_function_url.shell.qualifier == "live"
    error_message = "The frontend origin must not be anonymous."
  }
}
run "foreign_image_refused" {
  command = plan
  variables { image_uri = "public.ecr.aws/unreviewed/image:latest" }
  expect_failures = [var.image_uri]
}
