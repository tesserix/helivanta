data "aws_route53_zone" "development" {
  zone_id      = "Z0780942A3AO3MRO235C"
  private_zone = false
  lifecycle {
    postcondition {
      condition     = trimsuffix(self.name, ".") == "dev.helivanta.app" && !self.private_zone
      error_message = "Only the existing delegated Helivanta development zone may be used."
    }
  }
}

# CloudFront requires its public certificate in us-east-1; workloads stay in Mumbai.
resource "aws_acm_certificate" "web" {
  provider          = aws.certificate
  domain_name       = "dev.helivanta.app"
  validation_method = "DNS"
  key_algorithm     = "RSA_2048"
  lifecycle { prevent_destroy = true }
}

resource "aws_route53_record" "certificate" {
  zone_id = data.aws_route53_zone.development.zone_id
  name    = one(aws_acm_certificate.web.domain_validation_options).resource_record_name
  type    = one(aws_acm_certificate.web.domain_validation_options).resource_record_type
  records = [one(aws_acm_certificate.web.domain_validation_options).resource_record_value]
  ttl     = 300
}

resource "aws_acm_certificate_validation" "web" {
  provider                = aws.certificate
  certificate_arn         = aws_acm_certificate.web.arn
  validation_record_fqdns = [aws_route53_record.certificate.fqdn]
  timeouts { create = "20m" }
}

output "certificate_arn" {
  value = aws_acm_certificate_validation.web.certificate_arn
}
