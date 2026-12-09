locals {
  origin = "https://dev.helivanta.app"
  domain = "helivanta-development-737498657979"
}

variable "google_enabled" {
  description = "Enable only after the dedicated Google client and exact Cognito redirect are verified."
  type        = bool
  default     = false
}

resource "aws_cognito_user_pool" "users" {
  name                     = "helivanta-development-users"
  user_pool_tier           = "ESSENTIALS"
  username_attributes      = ["email"]
  auto_verified_attributes = ["email"]
  deletion_protection      = "ACTIVE"
  mfa_configuration        = "OPTIONAL"

  admin_create_user_config { allow_admin_create_user_only = true }
  username_configuration { case_sensitive = false }
  software_token_mfa_configuration { enabled = true }
  sign_in_policy { allowed_first_auth_factors = ["PASSWORD", "WEB_AUTHN"] }
  web_authn_configuration {
    relying_party_id  = "dev.helivanta.app"
    user_verification = "required"
  }
  user_attribute_update_settings { attributes_require_verification_before_update = ["email"] }
  account_recovery_setting {
    recovery_mechanism {
      name     = "verified_email"
      priority = 1
    }
  }
  password_policy {
    minimum_length                   = 12
    require_lowercase                = true
    require_uppercase                = true
    require_numbers                  = true
    require_symbols                  = true
    temporary_password_validity_days = 7
  }
  lifecycle { prevent_destroy = true }
}

resource "aws_cognito_user_pool_domain" "login" {
  domain                = local.domain
  user_pool_id          = aws_cognito_user_pool.users.id
  managed_login_version = 1
}

data "aws_ssm_parameter" "google_id" {
  count           = var.google_enabled ? 1 : 0
  name            = "/helivanta/development/auth/google/client-id"
  with_decryption = true
}
data "aws_ssm_parameter" "google_secret" {
  count           = var.google_enabled ? 1 : 0
  name            = "/helivanta/development/auth/google/client-secret"
  with_decryption = true
}

resource "aws_cognito_identity_provider" "google" {
  count         = var.google_enabled ? 1 : 0
  user_pool_id  = aws_cognito_user_pool.users.id
  provider_name = "Google"
  provider_type = "Google"
  provider_details = {
    client_id        = data.aws_ssm_parameter.google_id[0].value
    client_secret    = data.aws_ssm_parameter.google_secret[0].value
    authorize_scopes = "openid email profile"
  }
  attribute_mapping = { email = "email", email_verified = "email_verified", name = "name", username = "sub" }
  lifecycle {
    ignore_changes = [
      provider_details["attributes_url"], provider_details["attributes_url_add_attributes"],
      provider_details["authorize_url"], provider_details["oidc_issuer"],
      provider_details["token_request_method"], provider_details["token_url"],
    ]
  }
}

resource "aws_cognito_user_pool_client" "browser" {
  name                                 = "helivanta-development-browser"
  user_pool_id                         = aws_cognito_user_pool.users.id
  generate_secret                      = false
  allowed_oauth_flows_user_pool_client = true
  allowed_oauth_flows                  = ["code"]
  allowed_oauth_scopes                 = ["openid", "email", "profile", "aws.cognito.signin.user.admin"]
  callback_urls                        = ["${local.origin}/api/v1/auth/oidc/callback"]
  logout_urls                          = ["${local.origin}/login"]
  supported_identity_providers         = var.google_enabled ? ["COGNITO", "Google"] : ["COGNITO"]
  explicit_auth_flows                  = ["ALLOW_USER_SRP_AUTH", "ALLOW_USER_AUTH"]
  prevent_user_existence_errors        = "ENABLED"
  enable_token_revocation              = true
  access_token_validity                = 15
  id_token_validity                    = 15
  refresh_token_validity               = 7
  token_validity_units {
    access_token  = "minutes"
    id_token      = "minutes"
    refresh_token = "days"
  }
  refresh_token_rotation {
    feature                    = "ENABLED"
    retry_grace_period_seconds = 30
  }
  read_attributes  = ["email", "email_verified", "name", "given_name", "family_name"]
  write_attributes = ["email", "name", "given_name", "family_name"]
  depends_on       = [aws_cognito_identity_provider.google]
  lifecycle { prevent_destroy = true }
}

locals {
  hosted_origin = "https://${local.domain}.auth.ap-south-1.amazoncognito.com"
  metadata = {
    user-pool-id      = aws_cognito_user_pool.users.id
    issuer            = "https://${aws_cognito_user_pool.users.endpoint}"
    hosted-origin     = local.hosted_origin
    authorization-url = "${local.hosted_origin}/oauth2/authorize"
    token-url         = "${local.hosted_origin}/oauth2/token"
    revocation-url    = "${local.hosted_origin}/oauth2/revoke"
    "clients/browser" = aws_cognito_user_pool_client.browser.id
    google-enabled    = tostring(var.google_enabled)
    passkey-rp-id     = "dev.helivanta.app"
  }
}

resource "aws_ssm_parameter" "contract" {
  for_each = local.metadata
  name     = "/helivanta/development/auth/cognito/${each.key}"
  type     = "String"
  value    = each.value
  lifecycle { prevent_destroy = true }
}

output "user_pool_id" { value = aws_cognito_user_pool.users.id }
output "browser_client_id" { value = aws_cognito_user_pool_client.browser.id }
output "hosted_origin" { value = local.hosted_origin }
output "google_redirect_uri" { value = "${local.hosted_origin}/oauth2/idpresponse" }
