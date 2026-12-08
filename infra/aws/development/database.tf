resource "aws_db_snapshot" "final" {
  db_instance_identifier = "helivanta-development"
  db_snapshot_identifier = "helivanta-development-retirement-20261208"
  tags = {
    purpose            = "legacy-helivanta-recovery"
    source-resource-id = "db-WCLJA66UK636ITMBQ23MAFBO5M"
  }
  lifecycle { prevent_destroy = true }
}

import {
  to = aws_db_snapshot.final
  id = "helivanta-development-retirement-20261208"
}
