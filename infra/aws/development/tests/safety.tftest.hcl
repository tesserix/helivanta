mock_provider "aws" {
  mock_resource "aws_kms_key" {
    defaults = {
      arn    = "arn:aws:kms:ap-south-1:737498657979:key/00000000-0000-4000-8000-000000000001"
      key_id = "00000000-0000-4000-8000-000000000001"
    }
  }
  mock_resource "aws_security_group" {
    defaults = { id = "sg-0123456789abcdef0" }
  }
  mock_resource "aws_s3_bucket" {
    defaults = { arn = "arn:aws:s3:::helivanta-test", id = "helivanta-test" }
  }
  mock_resource "aws_db_instance" {
    defaults = {
      master_user_secret = [{ secret_arn = "arn:aws:secretsmanager:ap-south-1:737498657979:secret:test" }]
    }
  }
  mock_data "aws_caller_identity" {
    defaults = { account_id = "737498657979" }
  }
  mock_data "aws_db_instance" {
    defaults = { resource_id = "db-WCLJA66UK636ITMBQ23MAFBO5M" }
  }
  mock_data "aws_ssm_parameter" {
    defaults = { value = "unused" }
  }
  mock_data "aws_subnet" {
    defaults = {
      vpc_id                  = "vpc-0123456789abcdef0"
      map_public_ip_on_launch = false
    }
  }
}

override_data {
  target = data.aws_ssm_parameter.vpc
  values = { value = "vpc-0123456789abcdef0" }
}

override_data {
  target = data.aws_ssm_parameter.private_subnets
  values = { value = "subnet-0123456789abcdef0,subnet-0123456789abcdef1" }
}

run "private_persistent_foundation" {
  command = apply

  assert {
    condition     = !aws_db_instance.helivanta.publicly_accessible && aws_db_instance.helivanta.storage_encrypted
    error_message = "The Helivanta database must be private and encrypted."
  }
  assert {
    condition     = aws_db_instance.helivanta.manage_master_user_password && aws_db_instance.helivanta.iam_database_authentication_enabled
    error_message = "The database must use an AWS-managed master credential and support IAM runtime authentication."
  }
  assert {
    condition     = !aws_db_instance.helivanta.deletion_protection && !aws_db_instance.helivanta.skip_final_snapshot && aws_db_instance.helivanta.backup_retention_period >= 7
    error_message = "Owner-approved legacy retirement must keep a final recoverable snapshot."
  }
  assert {
    condition     = alltrue([for b in aws_s3_bucket.documents : !b.force_destroy]) && alltrue([for b in aws_s3_bucket_public_access_block.documents : b.block_public_acls && b.block_public_policy && b.ignore_public_acls && b.restrict_public_buckets])
    error_message = "Private files must never be public or implicitly emptied during teardown."
  }
  assert {
    condition     = alltrue([for b in aws_s3_bucket_versioning.documents : b.versioning_configuration[0].status == "Enabled"])
    error_message = "A scan verdict must remain bound to an exact, retained object version."
  }
  assert {
    condition     = aws_kms_key.storage.enable_key_rotation && aws_kms_key.storage.deletion_window_in_days == 30
    error_message = "Storage encryption must rotate and retain a recovery window."
  }
  assert {
    condition     = aws_vpc_security_group_ingress_rule.database.referenced_security_group_id == aws_security_group.runtime.id && aws_vpc_security_group_ingress_rule.database.from_port == 5432 && aws_vpc_security_group_ingress_rule.database.to_port == 5432
    error_message = "Only the Helivanta runtime security group may reach Postgres."
  }
  assert {
    condition     = alltrue([for r in aws_ecr_repository.runtime : r.image_tag_mutability == "IMMUTABLE"])
    error_message = "A deployed runtime image must not change behind its tag."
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

run "reject_public_network" {
  command = plan
  override_data {
    target = data.aws_subnet.private["subnet-0123456789abcdef0"]
    values = {
      vpc_id                  = "vpc-0123456789abcdef0"
      map_public_ip_on_launch = true
    }
  }
  expect_failures = [data.aws_subnet.private]
}

run "reject_replacement_dedicated_database" {
  command = plan
  override_data {
    target = data.aws_db_instance.retained_helivanta
    values = { resource_id = "db-recreated-dedicated-instance" }
  }
  expect_failures = [aws_db_instance.helivanta]
}

run "reject_missing_retained_database_identity" {
  command = plan
  override_data {
    target = data.aws_db_instance.retained_helivanta
    values = { resource_id = "" }
  }
  expect_failures = [aws_db_instance.helivanta]
}
