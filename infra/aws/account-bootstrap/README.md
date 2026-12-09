# Development account bootstrap

Creates only the private immutable scanned frontend ECR repository and retained
`helivanta/development/account-handshake` secret metadata. Secret values and
secret versions never enter Terraform. Create the first encrypted-state key once
using the owner SDK/CLI, preserving any existing version; credential rotation
requires its own approval. See [delivery notes](../application/account/README.md).
