resource "aws_ecr_repository" "shell" {
  name                 = "helivanta-development-shell"
  image_tag_mutability = "IMMUTABLE"
  force_delete         = false
  image_scanning_configuration { scan_on_push = true }
  encryption_configuration { encryption_type = "AES256" }
  lifecycle { prevent_destroy = true }
}

# Key bytes are created once through the owner SDK after metadata creation.
# No secret version or random key resource belongs in Terraform state.
resource "aws_secretsmanager_secret" "handshake" {
  name                    = "helivanta/development/account-handshake"
  description             = "Identity-only account OAuth state encryption; not a clinical session signing key"
  recovery_window_in_days = 30
  lifecycle { prevent_destroy = true }
}
output "shell_repository_url" { value = aws_ecr_repository.shell.repository_url }
output "handshake_secret_arn" { value = aws_secretsmanager_secret.handshake.arn }
