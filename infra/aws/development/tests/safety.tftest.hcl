mock_provider "aws" {
  mock_data "aws_caller_identity" { defaults = { account_id = "737498657979" } }
}

override_resource {
  target = aws_db_snapshot.final
  values = { id = "helivanta-development-retirement-20261208" }
}

run "retain_only_source_recovery" {
  command = apply
  assert {
    condition     = aws_db_snapshot.final.db_instance_identifier == "helivanta-development" && aws_db_snapshot.final.db_snapshot_identifier == "helivanta-development-retirement-20261208"
    error_message = "Retain the exact approved source snapshot."
  }
  assert {
    condition     = aws_kms_key.storage.enable_key_rotation && aws_kms_key.storage.deletion_window_in_days == 30 && aws_kms_alias.storage.target_key_id == aws_kms_key.storage.key_id
    error_message = "The source storage key remains required to decrypt retained snapshots."
  }
}

run "reject_other_account" {
  command = plan
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "838547582458" }
  }
  expect_failures = [data.aws_caller_identity.current]
}
