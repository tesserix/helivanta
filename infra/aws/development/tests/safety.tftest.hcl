mock_provider "aws" {
  mock_data "aws_caller_identity" { defaults = { account_id = "737498657979" } }
}

run "keep_storage_key_protected" {
  command = apply
  assert {
    condition     = aws_kms_key.storage.enable_key_rotation && aws_kms_key.storage.deletion_window_in_days == 30 && aws_kms_alias.storage.target_key_id == aws_kms_key.storage.key_id
    error_message = "Expiry of old snapshots must not delete the storage key."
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
