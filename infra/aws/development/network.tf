data "aws_caller_identity" "current" {
  lifecycle {
    postcondition {
      condition     = self.account_id == "737498657979"
      error_message = "Helivanta development may run only in account 737498657979."
    }
  }
}

data "aws_ssm_parameter" "vpc" {
  name            = "/platform/network/vpc-id"
  with_decryption = false
}

data "aws_ssm_parameter" "private_subnets" {
  name            = "/platform/network/private-subnet-ids"
  with_decryption = false
}

locals {
  name               = "helivanta-development"
  private_subnet_ids = toset(split(",", nonsensitive(data.aws_ssm_parameter.private_subnets.value)))
}

data "aws_subnet" "private" {
  for_each = local.private_subnet_ids
  id       = each.value
  lifecycle {
    postcondition {
      condition     = self.vpc_id == nonsensitive(data.aws_ssm_parameter.vpc.value) && !self.map_public_ip_on_launch
      error_message = "Database subnets must be private and belong to the foundation VPC."
    }
  }
}

resource "aws_security_group" "runtime" {
  name        = "${local.name}-runtime"
  description = "Helivanta runtime identities; no public ingress"
  vpc_id      = nonsensitive(data.aws_ssm_parameter.vpc.value)
}

resource "aws_security_group" "database" {
  name        = "${local.name}-database"
  description = "Postgres reachable only from Helivanta runtimes"
  vpc_id      = nonsensitive(data.aws_ssm_parameter.vpc.value)
}

resource "aws_vpc_security_group_ingress_rule" "database" {
  security_group_id            = aws_security_group.database.id
  referenced_security_group_id = aws_security_group.runtime.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
}
