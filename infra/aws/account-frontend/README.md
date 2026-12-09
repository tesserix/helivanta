# Development account frontend Lambda

Runs the existing Next standalone server with a pinned ARM64 Lambda Web Adapter.
Accepts only a verified private product ECR digest, with concurrency one, 512 MiB
and no provisioned capacity. The origin is IAM-only and shares the existing dev
VPC/subnets; it has no secret, database credential or backend invoke permission.
Account mode is mandatory and disables clinical pages and legacy renewal.
