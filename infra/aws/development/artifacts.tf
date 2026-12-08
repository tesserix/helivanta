resource "aws_ecr_repository" "runtime" {
  for_each             = toset(["api", "shell", "jobs"])
  name                 = "helivanta/development/${each.key}"
  image_tag_mutability = "IMMUTABLE"
  force_delete         = false
  encryption_configuration {
    encryption_type = "KMS"
    kms_key         = aws_kms_key.storage.arn
  }
  image_scanning_configuration { scan_on_push = true }
}

output "runtime_security_group_id" {
  value = aws_security_group.runtime.id
}

output "database_endpoint" {
  value = aws_db_instance.helivanta.endpoint
}

output "database_master_secret_arn" {
  description = "Operator/migration credential reference only; never grant this to application roles."
  value       = aws_db_instance.helivanta.master_user_secret[0].secret_arn
}

output "document_buckets" {
  value = { for purpose, bucket in aws_s3_bucket.documents : purpose => bucket.id }
}

output "image_repositories" {
  value = { for runtime, repository in aws_ecr_repository.runtime : runtime => repository.repository_url }
}
