variable "artifact_path" {
  type        = string
  description = "Locally verified hosted Linux ARM64 ZIP; never a build directory or unreviewed executable."
}

variable "artifact_sha256" {
  type        = string
  description = "SHA256 independently verified against the hosted source revision's artifact."
  validation {
    condition     = can(regex("^[a-f0-9]{64}$", var.artifact_sha256))
    error_message = "A reviewed SHA256 is required."
  }
}

locals {
  function_name = "helivanta-development-outbox-dispatcher"
  function_arn  = "arn:aws:lambda:ap-south-1:737498657979:function:helivanta-development-outbox-dispatcher"
  subnet_ids    = toset(["subnet-0afa85944a8906a80", "subnet-03d79a64e7c301b89", "subnet-0e1f55b4974bdf170"])
}

data "aws_subnet" "private" {
  for_each = local.subnet_ids
  id       = each.value
  lifecycle {
    postcondition {
      condition     = self.vpc_id == "vpc-0bdd0f13b1cb22fdd" && !self.map_public_ip_on_launch
      error_message = "Only the existing shared development private subnets may be used."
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

data "aws_secretsmanager_secret" "outbox" {
  name = "helivanta/development/outbox"
  lifecycle {
    postcondition {
      condition     = can(regex("^arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/outbox-[A-Za-z0-9]{6}$", self.arn))
      error_message = "Only the existing Helivanta publication-only credential metadata may be used."
    }
    postcondition {
      condition     = self.kms_key_id == null || self.kms_key_id == "" || self.kms_key_id == "alias/aws/secretsmanager"
      error_message = "A changed secret encryption key needs an explicitly scoped decrypt policy before deployment."
    }
  }
}

data "aws_sns_topic" "events" {
  name = "helivanta-development-events"
  lifecycle {
    postcondition {
      condition     = self.arn == "arn:aws:sns:ap-south-1:737498657979:helivanta-development-events"
      error_message = "Only the real development product event topic may be used."
    }
  }
}

data "aws_kms_key" "sns" { key_id = "alias/aws/sns" }

resource "aws_cloudwatch_log_group" "dispatcher" {
  name              = "/aws/lambda/${local.function_name}"
  retention_in_days = 7
}

resource "aws_iam_role" "dispatcher" {
  name = local.function_name
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow", Principal = { Service = "lambda.amazonaws.com" }, Action = "sts:AssumeRole"
    }]
  })
}

resource "aws_iam_role_policy" "dispatcher" {
  name = "publication-only"
  role = aws_iam_role.dispatcher.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow", Action = ["secretsmanager:GetSecretValue"], Resource = data.aws_secretsmanager_secret.outbox.arn
      }, {
      Effect = "Allow", Action = ["sns:Publish"], Resource = data.aws_sns_topic.events.arn
      }, {
      Effect    = "Allow", Action = ["kms:Decrypt", "kms:GenerateDataKey"], Resource = data.aws_kms_key.sns.arn,
      Condition = { StringEquals = { "kms:ViaService" = "sns.ap-south-1.amazonaws.com", "kms:CallerAccount" = "737498657979" } }
      }, {
      Effect = "Allow", Action = ["logs:CreateLogStream", "logs:PutLogEvents"], Resource = "${aws_cloudwatch_log_group.dispatcher.arn}:*"
      }, {
      Effect = "Allow", Resource = "*",
      Action = ["ec2:CreateNetworkInterface", "ec2:DescribeNetworkInterfaces", "ec2:DescribeSubnets", "ec2:DeleteNetworkInterface", "ec2:AssignPrivateIpAddresses", "ec2:UnassignPrivateIpAddresses"]
      }, {
      Effect    = "Deny", Resource = "*", Action = "ec2:*",
      Condition = { ArnEquals = { "lambda:SourceFunctionArn" = local.function_arn } }
    }]
  })
}

resource "aws_lambda_function" "dispatcher" {
  function_name                  = local.function_name
  role                           = aws_iam_role.dispatcher.arn
  runtime                        = "provided.al2023"
  handler                        = "bootstrap"
  architectures                  = ["arm64"]
  filename                       = var.artifact_path
  source_code_hash               = filebase64sha256(var.artifact_path)
  publish                        = true
  memory_size                    = 256
  timeout                        = 150
  reserved_concurrent_executions = 1
  vpc_config {
    subnet_ids         = [for subnet in data.aws_subnet.private : subnet.id]
    security_group_ids = [data.aws_security_group.database.id]
  }
  environment {
    variables = { HELIVANTA_OUTBOX_DATABASE_SECRET_ARN = data.aws_secretsmanager_secret.outbox.arn }
  }
  lifecycle {
    precondition {
      condition     = filesha256(var.artifact_path) == var.artifact_sha256
      error_message = "The deployment artifact differs from the reviewed hosted ZIP."
    }
  }
  depends_on = [aws_iam_role_policy.dispatcher, aws_cloudwatch_log_group.dispatcher]
}

resource "aws_lambda_alias" "live" {
  name             = "live"
  function_name    = aws_lambda_function.dispatcher.function_name
  function_version = aws_lambda_function.dispatcher.version
}

output "dispatcher_alias_arn" { value = aws_lambda_alias.live.arn }
