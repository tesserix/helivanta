terraform {
  required_version = ">= 1.11, < 2.0"
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 6.28" }
  }
  backend "s3" {
    bucket              = "helivanta-development-tfstate-737498657979"
    key                 = "products/helivanta/development/edge.tfstate"
    region              = "ap-south-1"
    kms_key_id          = "arn:aws:kms:ap-south-1:737498657979:key/3860531c-6fda-4125-bebf-3b0f99582217"
    encrypt             = true
    use_lockfile        = true
    allowed_account_ids = ["737498657979"]
  }
}

provider "aws" {
  region              = "ap-south-1"
  allowed_account_ids = ["737498657979"]
  default_tags {
    tags = { product = "helivanta", environment = "development", managed-by = "terraform", component = "edge" }
  }
}

data "aws_caller_identity" "current" {
  lifecycle {
    postcondition {
      condition     = self.account_id == "737498657979"
      error_message = "Helivanta edge belongs only to the verified development account."
    }
  }
}

provider "aws" {
  alias               = "certificate"
  region              = "us-east-1"
  allowed_account_ids = ["737498657979"]
  default_tags {
    tags = { product = "helivanta", environment = "development", managed-by = "terraform", component = "edge" }
  }
}
