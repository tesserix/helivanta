variable "account_artifact_path" { type = string }
variable "account_artifact_sha256" { type = string }
variable "gateway_artifact_path" { type = string }
variable "gateway_artifact_sha256" { type = string }
locals {
  names = {
    account = "helivanta-development-account-api"
    gateway = "helivanta-development-global-api"
  }
  subnets = toset(["subnet-0afa85944a8906a80", "subnet-03d79a64e7c301b89", "subnet-0e1f55b4974bdf170"])
}
data "aws_subnet" "private" {
  for_each = local.subnets
  id       = each.value
  lifecycle {
    postcondition {
      condition     = self.vpc_id == "vpc-0bdd0f13b1cb22fdd" && !self.map_public_ip_on_launch
      error_message = "Only the existing shared development private subnets are allowed."
    }
  }
}
data "aws_security_group" "database" {
  id = "sg-04bd446d22b9175eb"
  lifecycle {
    postcondition {
      condition     = self.vpc_id == "vpc-0bdd0f13b1cb22fdd"
      error_message = "The product database client group must remain in the shared development VPC."
    }
  }
}
data "aws_secretsmanager_secret" "app" {
  name = "helivanta/development/database-app"
  lifecycle {
    postcondition {
      condition     = can(regex("^arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/database-app-[A-Za-z0-9]{6}$", self.arn))
      error_message = "Only metadata for the unprivileged product credential is allowed."
    }
  }
}
data "aws_secretsmanager_secret" "handshake" {
  name = "helivanta/development/account-handshake"
  lifecycle {
    postcondition {
      condition     = can(regex("^arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/account-handshake-[A-Za-z0-9]{6}$", self.arn))
      error_message = "Only the identity-only state encryption key metadata is allowed."
    }
  }
}
resource "aws_cloudwatch_log_group" "runtime" {
  for_each          = local.names
  name              = "/aws/lambda/${each.value}"
  retention_in_days = 7
}
resource "aws_iam_role" "runtime" {
  for_each = local.names
  name     = each.value
  assume_role_policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Principal = { Service = "lambda.amazonaws.com" }, Action = "sts:AssumeRole" }]
  })
}
resource "aws_iam_role_policy" "execution" {
  for_each = local.names
  name     = "bounded-execution"
  role     = aws_iam_role.runtime[each.key].id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow", Action = ["logs:CreateLogStream", "logs:PutLogEvents"], Resource = "${aws_cloudwatch_log_group.runtime[each.key].arn}:*"
      }, {
      Effect = "Allow", Resource = "*", Action = ["ec2:CreateNetworkInterface", "ec2:DescribeNetworkInterfaces", "ec2:DescribeSubnets", "ec2:DeleteNetworkInterface", "ec2:AssignPrivateIpAddresses", "ec2:UnassignPrivateIpAddresses"]
      }, {
      Effect = "Deny", Resource = "*", Action = "ec2:*", Condition = { ArnEquals = { "lambda:SourceFunctionArn" = "arn:aws:lambda:ap-south-1:737498657979:function:${each.value}" } }
    }]
  })
}
resource "aws_iam_role_policy" "account" {
  name = "identity-only"
  role = aws_iam_role.runtime["account"].id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow", Action = ["secretsmanager:GetSecretValue"], Resource = [data.aws_secretsmanager_secret.app.arn, data.aws_secretsmanager_secret.handshake.arn],
      Condition = { StringEquals = { "secretsmanager:VersionStage" = "AWSCURRENT" } }
    }]
  })
}
resource "aws_lambda_function" "account" {
  function_name                  = local.names.account
  role                           = aws_iam_role.runtime["account"].arn
  runtime                        = "provided.al2023"
  handler                        = "bootstrap"
  architectures                  = ["arm64"]
  filename                       = var.account_artifact_path
  source_code_hash               = filebase64sha256(var.account_artifact_path)
  publish                        = true
  memory_size                    = 256
  timeout                        = 30
  reserved_concurrent_executions = 1
  vpc_config {
    subnet_ids         = [for subnet in data.aws_subnet.private : subnet.id]
    security_group_ids = [data.aws_security_group.database.id]
  }
  environment {
    variables = {
      HELIVANTA_ENV                          = "aws-development-account"
      HELIVANTA_AWS_ACCOUNT_ID               = "737498657979"
      HELIVANTA_ACCOUNT_DATABASE_SECRET_ARN  = data.aws_secretsmanager_secret.app.arn
      HELIVANTA_ACCOUNT_HANDSHAKE_SECRET_ARN = data.aws_secretsmanager_secret.handshake.arn
      HELIVANTA_GATEWAY_ROLE_ID              = aws_iam_role.runtime["gateway"].unique_id
    }
  }
  lifecycle {
    precondition {
      condition     = filesha256(var.account_artifact_path) == var.account_artifact_sha256
      error_message = "The account ZIP differs from the reviewed source artifact."
    }
  }
  depends_on = [aws_iam_role_policy.execution, aws_iam_role_policy.account]
}
resource "aws_lambda_alias" "account" {
  name             = "live"
  function_name    = aws_lambda_function.account.function_name
  function_version = aws_lambda_function.account.version
}
resource "aws_lambda_function_url" "account" {
  function_name      = aws_lambda_function.account.function_name
  qualifier          = aws_lambda_alias.account.name
  authorization_type = "AWS_IAM"
  invoke_mode        = "RESPONSE_STREAM"
}
resource "aws_iam_role_policy" "gateway" {
  name = "identity-owner-only"
  role = aws_iam_role.runtime["gateway"].id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow", Action = "lambda:InvokeFunctionUrl", Resource = aws_lambda_alias.account.arn,
      Condition = { StringEquals = { "lambda:FunctionUrlAuthType" = "AWS_IAM" } }
      }, {
      Effect    = "Allow", Action = "lambda:InvokeFunction", Resource = aws_lambda_alias.account.arn,
      Condition = { Bool = { "lambda:InvokedViaFunctionUrl" = "true" } }
    }]
  })
}
resource "aws_lambda_function" "gateway" {
  function_name                  = local.names.gateway
  role                           = aws_iam_role.runtime["gateway"].arn
  runtime                        = "provided.al2023"
  handler                        = "bootstrap"
  architectures                  = ["arm64"]
  filename                       = var.gateway_artifact_path
  source_code_hash               = filebase64sha256(var.gateway_artifact_path)
  publish                        = true
  memory_size                    = 256
  timeout                        = 35
  reserved_concurrent_executions = 1
  vpc_config {
    subnet_ids         = [for subnet in data.aws_subnet.private : subnet.id]
    security_group_ids = [data.aws_security_group.database.id]
  }
  environment {
    variables = {
      HELIVANTA_ENV                  = "aws-development-account"
      HELIVANTA_AWS_ACCOUNT_ID       = "737498657979"
      GLOBAL_API_TRANSPORT_SECURITY  = "aws-lambda"
      GLOBAL_API_TRUSTED_PROXY_CIDRS = "none"
      HELIVANTA_MAX_BODY_BYTES       = "65536"
      GLOBAL_API_UPSTREAMS           = jsonencode({ platform = aws_lambda_function_url.account.function_url })
    }
  }
  lifecycle {
    precondition {
      condition     = filesha256(var.gateway_artifact_path) == var.gateway_artifact_sha256
      error_message = "The gateway ZIP differs from the reviewed source artifact."
    }
  }
  depends_on = [aws_iam_role_policy.execution, aws_iam_role_policy.gateway]
}
resource "aws_lambda_alias" "gateway" {
  name             = "live"
  function_name    = aws_lambda_function.gateway.function_name
  function_version = aws_lambda_function.gateway.version
}
resource "aws_lambda_function_url" "gateway" {
  function_name      = aws_lambda_function.gateway.function_name
  qualifier          = aws_lambda_alias.gateway.name
  authorization_type = "AWS_IAM"
  invoke_mode        = "RESPONSE_STREAM"
}
output "account_origin" { value = aws_lambda_function_url.account.function_url }
output "gateway_origin" { value = aws_lambda_function_url.gateway.function_url }
