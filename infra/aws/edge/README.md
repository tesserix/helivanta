# Helivanta development edge

This independently owned product stack initially provisions only the real
CloudFront-compatible certificate and its DNS validation record. It creates no
application, placeholder handler, DNS A/AAAA alias or public backend. Workloads
remain in Mumbai; CloudFront requires ACM in `us-east-1` (global-service region
exception). The existing foundation-owned public zone is validated by its exact
ID and `dev.helivanta.app` name. The production apex is untouched.

State key: `products/helivanta/development/edge.tfstate` in the protected shared
product-state bucket. The state bucket/key and identity stack are independently
retained. The certificate is protected from destruction. Review actual saved
plans for only the certificate, DNS CNAME and validation resource before apply.
No Google credentials are read by this stack.

`terraform validate` and four mocked runs pass: the exact development host and
one validation record, wrong-account refusal wrong-zone refusal and provider-normalized zone names. Parent NS
delegation was verified publicly before planning. A certificate being issued is
not evidence that the application or HTTPS endpoint is working. Deploy the real
request runtime, Global API and frontend before adding application edge routes.


## Live certificate verification, 9 December 2026

Source `cfc87932` applied the three-create certificate/validation plan. The
certificate is ISSUED in CloudFront's required `us-east-1` region:
`arn:aws:acm:us-east-1:737498657979:certificate/844c773b-952f-472f-b833-3a296df81686`.
The post-apply plan returned 0 (no drift). This does not create an application
alias, CloudFront distribution or working HTTPS application.
