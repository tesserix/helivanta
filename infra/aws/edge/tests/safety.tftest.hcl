mock_provider "aws" {}
mock_provider "aws" { alias = "certificate" }

override_data {
  target = data.aws_caller_identity.current
  values = { account_id = "737498657979" }
}
override_data {
  target = data.aws_route53_zone.development
  values = { name = "dev.helivanta.app.", private_zone = false }
}
override_resource {
  target = aws_acm_certificate.web
  values = {
    domain_validation_options = [{
      domain_name = "dev.helivanta.app", resource_record_name = "_synthetic.dev.helivanta.app.", resource_record_type = "CNAME", resource_record_value = "_synthetic.acm-validations.aws."
    }]
  }
}

run "certificate_is_bound_only_to_the_delegated_development_host" {
  command = apply
  assert {
    condition     = aws_acm_certificate.web.domain_name == "dev.helivanta.app" && aws_acm_certificate.web.validation_method == "DNS" && aws_acm_certificate.web.key_algorithm == "RSA_2048"
    error_message = "The public certificate must cover only the actual development host."
  }
  assert {
    condition     = aws_route53_record.certificate.type == "CNAME" && aws_route53_record.certificate.ttl == 300 && aws_route53_record.certificate.name == "_synthetic.dev.helivanta.app."
    error_message = "Only the certificate validation record may be published before the application exists."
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
run "wrong_dns_zone_is_refused" {
  command = plan
  override_data {
    target = data.aws_route53_zone.development
    values = { name = "helivanta.app.", private_zone = false }
  }
  expect_failures = [data.aws_route53_zone.development]
}

run "provider_normalized_zone_name_is_accepted" {
  command = plan
  override_data {
    target = data.aws_route53_zone.development
    values = { name = "dev.helivanta.app", private_zone = false }
  }
}
