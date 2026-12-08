data "aws_db_instance" "retained_helivanta" {
  db_instance_identifier = local.name
}

resource "aws_db_subnet_group" "helivanta" {
  name       = local.name
  subnet_ids = [for subnet in data.aws_subnet.private : subnet.id]
}

resource "aws_db_parameter_group" "helivanta" {
  name   = local.name
  family = "postgres17"
  parameter {
    name         = "rds.force_ssl"
    value        = "1"
    apply_method = "pending-reboot"
  }
  parameter {
    name         = "shared_preload_libraries"
    value        = "pg_stat_statements"
    apply_method = "pending-reboot"
  }
}

resource "aws_db_instance" "helivanta" {
  identifier                          = local.name
  engine                              = "postgres"
  engine_version                      = "17"
  instance_class                      = "db.t4g.small"
  allocated_storage                   = 20
  max_allocated_storage               = 100
  storage_type                        = "gp3"
  storage_encrypted                   = true
  kms_key_id                          = aws_kms_key.storage.arn
  db_name                             = "helivanta"
  username                            = "helivanta_owner"
  manage_master_user_password         = true
  master_user_secret_kms_key_id       = aws_kms_key.storage.arn
  iam_database_authentication_enabled = true
  publicly_accessible                 = false
  multi_az                            = false
  db_subnet_group_name                = aws_db_subnet_group.helivanta.name
  vpc_security_group_ids              = [aws_security_group.database.id]
  parameter_group_name                = aws_db_parameter_group.helivanta.name
  backup_retention_period             = 7
  backup_window                       = "20:00-21:00"
  maintenance_window                  = "sun:21:00-sun:22:00"
  enabled_cloudwatch_logs_exports     = ["postgresql", "upgrade"]
  auto_minor_version_upgrade          = true
  allow_major_version_upgrade         = false
  apply_immediately                   = false
  deletion_protection                 = false
  skip_final_snapshot                 = false
  final_snapshot_identifier           = "${local.name}-final"
  copy_tags_to_snapshot               = true
  performance_insights_enabled        = false
  lifecycle {
    prevent_destroy = true
    precondition {
      condition     = data.aws_db_instance.retained_helivanta.resource_id == "db-WCLJA66UK636ITMBQ23MAFBO5M"
      error_message = "The dedicated Helivanta dev database is retained only for approved consolidation. Do not recreate it; use the shared development RDS."
    }
  }
  depends_on = [aws_cloudwatch_log_group.database]
}

resource "aws_cloudwatch_log_group" "database" {
  for_each          = toset(["postgresql", "upgrade"])
  name              = "/aws/rds/instance/${local.name}/${each.key}"
  retention_in_days = 30
}
