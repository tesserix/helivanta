variable "global_api_package_path" {
  description = "Downloaded, verified global-api-lambda.zip from the exact hosted build commit."
  type        = string
}

variable "global_api_package_sha256" {
  description = "Hex SHA256 from that build's immutable deployment artifact."
  type        = string
  validation {
    condition     = can(regex("^[a-f0-9]{64}$", var.global_api_package_sha256))
    error_message = "Use the exact hexadecimal SHA256 of the hosted deployment ZIP."
  }
}

variable "owner_api_origin" {
  description = "IAM-protected owner API Function URL. Requires the signed upstream transport before deployment."
  type        = string
  validation {
    condition     = can(regex("^https://[a-z0-9]+\\.lambda-url\\.ap-south-1\\.on\\.aws/?$", var.owner_api_origin))
    error_message = "The AWS gateway may target only an explicit Mumbai Lambda owner origin."
  }
}

data "aws_caller_identity" "current" {
  lifecycle {
    postcondition {
      condition     = self.account_id == "737498657979"
      error_message = "Helivanta development runtime belongs only in account 737498657979."
    }
  }
}

data "aws_ssm_parameter" "vpc" {
  name            = "/platform/network/vpc-id"
  with_decryption = false
}

data "aws_ssm_parameter" "private_subnets" {
  name            = "/platform/network/private-subnet-ids"
  with_decryption = false
}

locals {
  name               = "helivanta-development-global-api"
  function_arn       = "arn:aws:lambda:ap-south-1:737498657979:function:${local.name}"
  owner_arn          = "arn:aws:lambda:ap-south-1:737498657979:function:helivanta-development-api:live"
  private_subnet_ids = toset(split(",", nonsensitive(data.aws_ssm_parameter.private_subnets.value)))
  owners             = toset(["platform", "mediconnect", "medicore", "workforce", "pharmacy", "supply", "lab", "emergency"])
}

data "aws_subnet" "private" {
  for_each = local.private_subnet_ids
  id       = each.value
  lifecycle {
    postcondition {
      condition     = self.vpc_id == nonsensitive(data.aws_ssm_parameter.vpc.value) && !self.map_public_ip_on_launch
      error_message = "Lambda subnets must be private and belong to the foundation VPC."
    }
  }
}

resource "aws_security_group" "gateway" {
  name        = local.name
  description = "Private Lambda gateway; HTTPS outbound only, no database or public ingress"
  vpc_id      = nonsensitive(data.aws_ssm_parameter.vpc.value)
  ingress     = []
  egress {
    protocol    = "tcp"
    from_port   = 443
    to_port     = 443
    cidr_blocks = ["0.0.0.0/0"]
    description = "AWS HTTPS origins through the existing foundation NAT"
  }
}

resource "aws_cloudwatch_log_group" "gateway" {
  name              = "/aws/lambda/${local.name}"
  retention_in_days = 14
}

resource "aws_iam_role" "gateway" {
  name = local.name
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow", Action = "sts:AssumeRole", Principal = { Service = "lambda.amazonaws.com" }
    }]
  })
}

resource "aws_iam_role_policy" "gateway" {
  name = "gateway-runtime"
  role = aws_iam_role.gateway.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect   = "Allow", Action = ["logs:CreateLogStream", "logs:PutLogEvents"],
        Resource = "${aws_cloudwatch_log_group.gateway.arn}:*"
      },
      {
        Effect   = "Allow",
        Action   = ["ec2:CreateNetworkInterface", "ec2:DescribeNetworkInterfaces", "ec2:DescribeSubnets", "ec2:DeleteNetworkInterface", "ec2:AssignPrivateIpAddresses", "ec2:UnassignPrivateIpAddresses"],
        Resource = "*"
      },
      {
        Effect    = "Deny", Action = "ec2:*", Resource = "*",
        Condition = { ArnEquals = { "lambda:SourceFunctionArn" = local.function_arn } }
      },
      {
        Effect    = "Allow", Action = "lambda:InvokeFunctionUrl", Resource = local.owner_arn,
        Condition = { StringEquals = { "lambda:FunctionUrlAuthType" = "AWS_IAM" } }
      },
      {
        Effect    = "Allow", Action = "lambda:InvokeFunction", Resource = local.owner_arn,
        Condition = { Bool = { "lambda:InvokedViaFunctionUrl" = "true" } }
      }
    ]
  })
}

resource "aws_lambda_function" "gateway" {
  function_name                  = local.name
  description                    = "Helivanta development Global API streaming HTTP runtime"
  role                           = aws_iam_role.gateway.arn
  filename                       = var.global_api_package_path
  source_code_hash               = filebase64sha256(var.global_api_package_path)
  runtime                        = "provided.al2023"
  handler                        = "bootstrap"
  architectures                  = ["arm64"]
  publish                        = true
  timeout                        = 45
  memory_size                    = 512
  reserved_concurrent_executions = 2
  vpc_config {
    subnet_ids         = [for subnet in data.aws_subnet.private : subnet.id]
    security_group_ids = [aws_security_group.gateway.id]
  }
  environment {
    variables = {
      HELIVANTA_ENV                  = "aws-development"
      HELIVANTA_AWS_ACCOUNT_ID       = "737498657979"
      GLOBAL_API_TRANSPORT_SECURITY  = "aws-lambda"
      GLOBAL_API_TRUSTED_PROXY_CIDRS = "none"
      GLOBAL_API_UPSTREAMS           = jsonencode({ for owner in local.owners : owner => var.owner_api_origin })
    }
  }
  lifecycle {
    precondition {
      condition     = filesha256(var.global_api_package_path) == var.global_api_package_sha256
      error_message = "The deployment artifact changed; use the exact reviewed hosted build and digest."
    }
  }
  depends_on = [aws_iam_role_policy.gateway]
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

output "global_api_origin" {
  value = aws_lambda_function_url.gateway.function_url
}

output "global_api_role_id" {
  description = "Immutable IAM gateway role ID for owner ingress; changes when the role is recreated."
  value       = aws_iam_role.gateway.unique_id
}
