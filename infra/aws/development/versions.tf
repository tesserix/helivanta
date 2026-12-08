terraform {
  required_version = ">= 1.11, < 2.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.28"
    }
  }
  backend "s3" {
    bucket              = "helivanta-development-tfstate-737498657979"
    kms_key_id          = "arn:aws:kms:ap-south-1:737498657979:key/3860531c-6fda-4125-bebf-3b0f99582217"
    key                 = "helivanta/development/platform.tfstate"
    region              = "ap-south-1"
    encrypt             = true
    use_lockfile        = true
    allowed_account_ids = ["737498657979"]
  }
}

provider "aws" {
  region              = "ap-south-1"
  allowed_account_ids = ["737498657979"]
  default_tags {
    tags = {
      product     = "helivanta"
      environment = "development"
      managed-by  = "terraform"
      stack       = "helivanta-development-platform"
    }
  }
}
