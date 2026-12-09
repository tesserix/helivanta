mock_provider "aws" {}
override_data {
  target = data.aws_caller_identity.current
  values = { account_id = "737498657979" }
}
run "immutable_private_source_and_metadata_only_secret" {
  command = plan
  assert {
    condition     = aws_ecr_repository.shell.image_tag_mutability == "IMMUTABLE" && !aws_ecr_repository.shell.force_delete && aws_ecr_repository.shell.image_scanning_configuration[0].scan_on_push
    error_message = "Only an immutable private scanned image repository is allowed."
  }
  assert {
    condition     = aws_secretsmanager_secret.handshake.name == "helivanta/development/account-handshake" && aws_secretsmanager_secret.handshake.recovery_window_in_days == 30
    error_message = "Create only retained secret metadata; key material must never enter Terraform."
  }
}
run "wrong_account_refused" {
  command = plan
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "111111111111" }
  }
  expect_failures = [data.aws_caller_identity.current]
}
