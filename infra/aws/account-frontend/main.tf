variable "image_uri" {
  type = string
  validation {
    condition     = can(regex("^737498657979\\.dkr\\.ecr\\.ap-south-1\\.amazonaws\\.com/helivanta-development-shell@sha256:[a-f0-9]{64}$", var.image_uri))
    error_message = "Use only the independently verified immutable product frontend digest."
  }
}
locals {
  name       = "helivanta-development-shell"
  source_arn = "arn:aws:lambda:ap-south-1:737498657979:function:helivanta-development-shell"
  subnets    = toset(["subnet-0afa85944a8906a80", "subnet-03d79a64e7c301b89", "subnet-0e1f55b4974bdf170"])
}
data "aws_subnet" "private" {
  for_each = local.subnets
  id       = each.value
  lifecycle {
    postcondition {
      condition     = self.vpc_id == "vpc-0bdd0f13b1cb22fdd" && !self.map_public_ip_on_launch
      error_message = "Only existing shared private development subnets are allowed."
    }
  }
}
data "aws_security_group" "database" {
  id = "sg-04bd446d22b9175eb"
  lifecycle {
    postcondition {
      condition     = self.vpc_id == "vpc-0bdd0f13b1cb22fdd"
      error_message = "Use the existing product group in the shared development VPC."
    }
  }
}
data "aws_ecr_repository" "shell" { name = "helivanta-development-shell" }
resource "aws_ecr_repository_policy" "lambda" {
  repository = data.aws_ecr_repository.shell.name
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid       = "ExactLambdaImageRetrieval", Effect = "Allow", Principal = { Service = "lambda.amazonaws.com" },
      Action    = ["ecr:BatchGetImage", "ecr:GetDownloadUrlForLayer"],
      Condition = { ArnLike = { "aws:SourceArn" = [local.source_arn, "${local.source_arn}:*"] } }
    }]
  })
}
resource "aws_cloudwatch_log_group" "shell" {
  name              = "/aws/lambda/${local.name}"
  retention_in_days = 7
}
resource "aws_iam_role" "shell" {
  name = local.name
  assume_role_policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Principal = { Service = "lambda.amazonaws.com" }, Action = "sts:AssumeRole" }]
  })
}
resource "aws_iam_role_policy" "execution" {
  name = "frontend-only"
  role = aws_iam_role.shell.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow", Action = ["logs:CreateLogStream", "logs:PutLogEvents"], Resource = "${aws_cloudwatch_log_group.shell.arn}:*"
      }, {
      Effect = "Allow", Resource = "*", Action = ["ec2:CreateNetworkInterface", "ec2:DescribeNetworkInterfaces", "ec2:DescribeSubnets", "ec2:DeleteNetworkInterface", "ec2:AssignPrivateIpAddresses", "ec2:UnassignPrivateIpAddresses"]
      }, {
      Effect = "Deny", Resource = "*", Action = "ec2:*", Condition = { ArnEquals = { "lambda:SourceFunctionArn" = local.source_arn } }
    }]
  })
}
resource "aws_lambda_function" "shell" {
  function_name                  = local.name
  role                           = aws_iam_role.shell.arn
  package_type                   = "Image"
  architectures                  = ["arm64"]
  image_uri                      = var.image_uri
  publish                        = true
  memory_size                    = 512
  timeout                        = 30
  reserved_concurrent_executions = 1
  vpc_config {
    subnet_ids         = [for subnet in data.aws_subnet.private : subnet.id]
    security_group_ids = [data.aws_security_group.database.id]
  }
  environment {
    variables = {
      HELIVANTA_ACCOUNT_ONLY       = "true"
      NODE_ENV                     = "production"
      PORT                         = "4301"
      HOSTNAME                     = "0.0.0.0"
      AWS_LWA_PORT                 = "4301"
      AWS_LWA_READINESS_CHECK_PATH = "/login"
      AWS_LWA_INVOKE_MODE          = "response_stream"
    }
  }
  depends_on = [aws_iam_role_policy.execution, aws_ecr_repository_policy.lambda]
}
resource "aws_lambda_alias" "live" {
  name             = "live"
  function_name    = aws_lambda_function.shell.function_name
  function_version = aws_lambda_function.shell.version
}
resource "aws_lambda_function_url" "shell" {
  function_name      = aws_lambda_function.shell.function_name
  qualifier          = aws_lambda_alias.live.name
  authorization_type = "AWS_IAM"
  invoke_mode        = "RESPONSE_STREAM"
}
output "frontend_origin" { value = aws_lambda_function_url.shell.function_url }
