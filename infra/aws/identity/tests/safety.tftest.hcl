mock_provider "aws" {
  mock_data "aws_caller_identity" {
    defaults = { account_id = "737498657979" }
  }
}

run "isolated_identity_has_simple_sign_in_without_mfa" {
  command = plan
  variables { google_enabled = false }
  assert {
    condition     = aws_cognito_user_pool.users.user_pool_tier == "ESSENTIALS" && aws_cognito_user_pool.users.mfa_configuration == "OFF" && length(aws_cognito_user_pool.users.software_token_mfa_configuration) == 0
    error_message = "Development Cognito must not require or offer TOTP MFA."
  }
  assert {
    condition     = length(aws_cognito_user_pool.users.web_authn_configuration) == 0 && aws_cognito_user_pool.users.sign_in_policy[0].allowed_first_auth_factors == toset(["PASSWORD"])
    error_message = "Development offers simple password/Google sign-in without passkey setup."
  }
  assert {
    condition     = aws_cognito_user_pool.users.deletion_protection == "ACTIVE" && aws_cognito_user_pool.users.admin_create_user_config[0].allow_admin_create_user_only
    error_message = "Identity data must be protected and native accounts provisioned through their owner."
  }
  assert {
    condition     = length(aws_cognito_user_pool.users.sms_configuration) == 0 && length(aws_cognito_identity_provider.google) == 0
    error_message = "Bootstrap must not provision SMS or enable Google before verified OAuth credentials."
  }
}

run "browser_client_is_code_only_with_revocable_rotating_tokens" {
  command = plan
  assert {
    condition     = aws_cognito_user_pool_client.browser.allowed_oauth_flows == toset(["code"]) && aws_cognito_user_pool_client.browser.generate_secret == false
    error_message = "The browser uses the public PKCE code client, never an implicit token flow or client secret."
  }
  assert {
    condition     = aws_cognito_user_pool_client.browser.callback_urls == toset(["https://dev.helivanta.app/api/v1/auth/oidc/callback"]) && aws_cognito_user_pool_client.browser.logout_urls == toset(["https://dev.helivanta.app/login"])
    error_message = "Callbacks and logout must remain on the exact development host."
  }
  assert {
    condition     = aws_cognito_user_pool_client.browser.enable_token_revocation && aws_cognito_user_pool_client.browser.refresh_token_rotation[0].feature == "ENABLED" && !contains(aws_cognito_user_pool_client.browser.explicit_auth_flows, "ALLOW_REFRESH_TOKEN_AUTH")
    error_message = "Refresh rotation and revocation must not retain the incompatible legacy refresh flow."
  }
  assert {
    condition     = !contains(aws_cognito_user_pool_client.browser.write_attributes, "email_verified") && aws_cognito_user_pool_client.browser.prevent_user_existence_errors == "ENABLED"
    error_message = "Clients cannot assert verified email or enumerate native account existence."
  }
}

run "wrong_account_refused" {
  command = plan
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  expect_failures = [data.aws_caller_identity.current]
}
