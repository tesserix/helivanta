terraform {
  backend "s3" {
    bucket              = "helivanta-development-tfstate-737498657979"
    key                 = "helivanta/development/bootstrap.tfstate"
    region              = "ap-south-1"
    kms_key_id          = "arn:aws:kms:ap-south-1:737498657979:key/3860531c-6fda-4125-bebf-3b0f99582217"
    encrypt             = true
    use_lockfile        = true
    allowed_account_ids = ["737498657979"]
  }
}
