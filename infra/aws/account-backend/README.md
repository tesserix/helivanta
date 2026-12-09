# Identity-only account backends

Deploys real Linux ARM64 account and Global API ZIPs behind `live`, IAM-only
Function URLs. ZIP inputs require independently verified SHA256 values. Tests
use a deliberately non-executable file with a mocked provider only. There are
no dummy handlers or anonymous origins in a real deployment.

Both functions use the existing shared private VPC subnets; only the account
owner reads the app-only database credential and account-state key. The Global
API can invoke only the account alias through its IAM URL, and the owner checks
the actual execution-role identity. Clinical upstreams are not configured.
See [the release boundary](../application/account/README.md).


Gateway configuration uses the actual Global API contract:
`GLOBAL_API_TRANSPORT_SECURITY=aws-lambda`, `GLOBAL_API_UPSTREAMS` containing only
`platform`, and `GLOBAL_API_TRUSTED_PROXY_CIDRS=none`. The earlier descriptive
`HELIVANTA_GLOBAL_API_*` names are not loader inputs and must never be deployed.
