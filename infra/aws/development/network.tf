data "aws_caller_identity" "current" {
  lifecycle {
    postcondition {
      condition     = self.account_id == "737498657979"
      error_message = "Helivanta development may run only in account 737498657979."
    }
  }
}

locals {
  name = "helivanta-development"
}
