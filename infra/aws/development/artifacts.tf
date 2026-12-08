output "retained_recovery" {
  value = {
    snapshot         = aws_db_snapshot.final.id
    required_kms_key = aws_kms_key.storage.arn
  }
}
