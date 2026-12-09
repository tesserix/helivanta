variable "frontend_origin" {
  type = string
  validation {
    condition     = can(regex("^https://[a-z0-9]{26,63}\\.lambda-url\\.ap-south-1\\.on\\.aws/$", var.frontend_origin))
    error_message = "The frontend must be the verified Mumbai IAM Function URL."
  }
}
variable "gateway_origin" {
  type = string
  validation {
    condition     = can(regex("^https://[a-z0-9]{26,63}\\.lambda-url\\.ap-south-1\\.on\\.aws/$", var.gateway_origin))
    error_message = "The gateway must be the verified Mumbai IAM Function URL."
  }
}
locals {
  origins   = { shell = trimsuffix(trimprefix(var.frontend_origin, "https://"), "/"), api = trimsuffix(trimprefix(var.gateway_origin, "https://"), "/") }
  functions = { shell = "helivanta-development-shell", api = "helivanta-development-global-api" }
}
data "aws_route53_zone" "dev" {
  zone_id      = "Z0780942A3AO3MRO235C"
  private_zone = false
  lifecycle {
    postcondition {
      condition     = trimsuffix(self.name, ".") == "dev.helivanta.app" && !self.private_zone
      error_message = "Only the delegated public development product zone may be modified."
    }
  }
}
resource "aws_cloudfront_origin_access_control" "lambda" {
  name                              = "helivanta-development-account"
  origin_access_control_origin_type = "lambda"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}
resource "aws_cloudfront_function" "scope" {
  name    = "helivanta-development-account-scope"
  runtime = "cloudfront-js-2.0"
  comment = "Identity-only release: no clinical routes or alternate account hosts"
  publish = true
  code    = file("${path.module}/request.js")
}
resource "aws_cloudfront_response_headers_policy" "security" {
  name = "helivanta-development-account-security"
  security_headers_config {
    content_type_options { override = true }
    frame_options {
      frame_option = "DENY"
      override     = true
    }
    referrer_policy {
      referrer_policy = "no-referrer"
      override        = true
    }
    strict_transport_security {
      access_control_max_age_sec = 31536000
      include_subdomains         = false
      preload                    = false
      override                   = true
    }
  }
}
resource "aws_cloudfront_distribution" "site" {
  enabled         = true
  is_ipv6_enabled = true
  aliases         = ["dev.helivanta.app"]
  comment         = "Helivanta development identity-only account release"
  http_version    = "http2and3"
  price_class     = "PriceClass_100"
  dynamic "origin" {
    for_each = local.origins
    content {
      domain_name              = origin.value
      origin_id                = origin.key
      origin_access_control_id = aws_cloudfront_origin_access_control.lambda.id
      custom_origin_config {
        http_port              = 80
        https_port             = 443
        origin_protocol_policy = "https-only"
        origin_ssl_protocols   = ["TLSv1.2"]
        origin_read_timeout    = 60
      }
    }
  }
  default_cache_behavior {
    target_origin_id           = "shell"
    allowed_methods            = ["GET", "HEAD", "OPTIONS"]
    cached_methods             = ["GET", "HEAD"]
    viewer_protocol_policy     = "redirect-to-https"
    cache_policy_id            = "4135ea2d-6df8-44a3-9df3-4b5a84be39ad"
    origin_request_policy_id   = "b689b0a8-53d0-40ab-baf2-68738e2966ac"
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security.id
    compress                   = true
    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.scope.arn
    }
  }
  ordered_cache_behavior {
    path_pattern               = "/api/*"
    target_origin_id           = "api"
    allowed_methods            = ["DELETE", "GET", "HEAD", "OPTIONS", "PATCH", "POST", "PUT"]
    cached_methods             = ["GET", "HEAD"]
    viewer_protocol_policy     = "redirect-to-https"
    cache_policy_id            = "4135ea2d-6df8-44a3-9df3-4b5a84be39ad"
    origin_request_policy_id   = "b689b0a8-53d0-40ab-baf2-68738e2966ac"
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security.id
    compress                   = true
    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.scope.arn
    }
  }
  ordered_cache_behavior {
    path_pattern               = "/_next/static/*"
    target_origin_id           = "shell"
    allowed_methods            = ["GET", "HEAD", "OPTIONS"]
    cached_methods             = ["GET", "HEAD"]
    viewer_protocol_policy     = "redirect-to-https"
    cache_policy_id            = "658327ea-f89d-4fab-a63d-7e88639e58f6"
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security.id
    compress                   = true
    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.scope.arn
    }
  }
  viewer_certificate {
    acm_certificate_arn      = "arn:aws:acm:us-east-1:737498657979:certificate/844c773b-952f-472f-b833-3a296df81686"
    ssl_support_method       = "sni-only"
    minimum_protocol_version = "TLSv1.2_2021"
  }
  restrictions {
    geo_restriction { restriction_type = "none" }
  }
  lifecycle { prevent_destroy = true }
}
resource "aws_lambda_permission" "url" {
  for_each               = local.functions
  statement_id           = "HelivantaAccountCloudFrontURL"
  function_name          = each.value
  qualifier              = "live"
  action                 = "lambda:InvokeFunctionUrl"
  principal              = "cloudfront.amazonaws.com"
  function_url_auth_type = "AWS_IAM"
  source_arn             = aws_cloudfront_distribution.site.arn
  source_account         = "737498657979"
}
resource "aws_lambda_permission" "invoke" {
  for_each                 = local.functions
  statement_id             = "HelivantaAccountCloudFrontInvoke"
  function_name            = each.value
  qualifier                = "live"
  action                   = "lambda:InvokeFunction"
  principal                = "cloudfront.amazonaws.com"
  invoked_via_function_url = true
  source_arn               = aws_cloudfront_distribution.site.arn
  source_account           = "737498657979"
}
resource "aws_route53_record" "site" {
  for_each        = toset(["A", "AAAA"])
  zone_id         = data.aws_route53_zone.dev.zone_id
  name            = "dev.helivanta.app"
  type            = each.value
  allow_overwrite = false
  alias {
    name                   = aws_cloudfront_distribution.site.domain_name
    zone_id                = aws_cloudfront_distribution.site.hosted_zone_id
    evaluate_target_health = false
  }
  depends_on = [aws_lambda_permission.url, aws_lambda_permission.invoke]
}
output "url" { value = "https://dev.helivanta.app" }
output "distribution_id" { value = aws_cloudfront_distribution.site.id }
output "distribution_domain" { value = aws_cloudfront_distribution.site.domain_name }
