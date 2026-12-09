mock_provider "aws" {}
override_data {
  target = data.aws_caller_identity.current
  values = { account_id = "737498657979" }
}
override_data {
  target = data.aws_route53_zone.dev
  values = { name = "dev.helivanta.app", private_zone = false, zone_id = "Z0780942A3AO3MRO235C" }
}
variables {
  frontend_origin = "https://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.lambda-url.ap-south-1.on.aws/"
  gateway_origin  = "https://bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.lambda-url.ap-south-1.on.aws/"
}
run "only_development_dns_and_signed_origins" {
  command = plan
  assert {
    condition     = aws_cloudfront_distribution.site.aliases == toset(["dev.helivanta.app"]) && aws_cloudfront_origin_access_control.lambda.origin_access_control_origin_type == "lambda" && aws_cloudfront_origin_access_control.lambda.signing_behavior == "always"
    error_message = "Only the approved development hostname and signed Lambda origins may be published."
  }
  assert {
    condition     = length(aws_route53_record.site) == 2 && alltrue([for r in aws_route53_record.site : r.name == "dev.helivanta.app" && !r.allow_overwrite])
    error_message = "Create the dev A/AAAA aliases without overwriting other DNS records."
  }
  assert {
    condition     = alltrue([for p in aws_lambda_permission.url : p.principal == "cloudfront.amazonaws.com" && p.source_account == "737498657979" && p.qualifier == "live" && p.function_url_auth_type == "AWS_IAM"])
    error_message = "Only this account's CloudFront distribution may invoke the immutable IAM URL aliases."
  }
}
run "wrong_zone_refused" {
  command = plan
  override_data {
    target = data.aws_route53_zone.dev
    values = { name = "helivanta.app", private_zone = false, zone_id = "Z0780942A3AO3MRO235C" }
  }
  expect_failures = [data.aws_route53_zone.dev]
}
run "wrong_account_refused" {
  command = plan
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "111111111111" }
  }
  expect_failures = [data.aws_caller_identity.current]
}
