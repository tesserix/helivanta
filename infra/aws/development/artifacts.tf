output "retained_recovery" {
  value = {
    required_kms_key = aws_kms_key.storage.arn
  }
}
