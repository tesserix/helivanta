# Helivanta development Cognito identity

This independent Terraform stack owns the new development Cognito pool, public
browser code client, hosted domain and non-secret SSM metadata. It uses the
retained foundation-owned encrypted backend with the new key
`products/helivanta/development/identity.tfstate`; it must not reuse or destroy
the legacy platform/recovery state or another product's identity state.

Target: account `737498657979`, region `ap-south-1`. There is no VPC, RDS,
network, clinical-data import or GKE mutation in this stack. The owner explicitly
selected Cognito for AWS; existing Zitadel code is retained only for the GKE
deployment until the replacement is accepted.

## Identity and assurance boundary

Pool `helivanta-development-users` uses Essentials, the lowest Cognito tier
supporting the existing passkey requirement. Plus/adaptive-security and SMS
resources are not provisioned. Native passwords have a twelve-character minimum,
verified-email recovery and user-existence protection. TOTP remains available;
passkeys require user verification and the exact `dev.helivanta.app` relying party.
Optional pool MFA permits the passkey flow; it does not waive the application's
existing session/factor or staff/professional checks. A configured TOTP factor or
Google sign-in alone is not evidence that a required challenge was completed.

Native account creation is owner-managed. The pool does not create any test or
real account, set a password, send mail or establish an organization/tenant
membership. No Cognito group is an application permission. The native passkey
UI/API adapter, scoped identity-owner projections, session/factor issuance,
per-session logout and email delivery must pass their actual integration checks
before application sign-in is claimed complete. Classic hosted UI is used for
provider/password authorization; passkey ceremonies belong to the application
origin and its configured RP, not the Amazon Cognito hosted origin.

The browser client has no client secret, permits only the code flow, and uses
the existing server callback:
`https://dev.helivanta.app/api/v1/auth/oidc/callback`.
The application must enforce S256 PKCE, state, nonce, issuer/audience and exact
callback binding. Refresh tokens rotate with a bounded retry grace; legacy
`REFRESH_TOKEN_AUTH` is disabled. The adapter must use the compatible OAuth token
or `GetTokensFromRefreshToken` path and retain revocable per-session receipts.
The browser cannot write the verified-email attribute.

## Google integration

`google_enabled=false` is the bootstrap default. Enabling it requires a reviewed
Helivanta development Google OAuth client, published/authorized consent as
applicable, and exact redirect registration:

```text
https://helivanta-development-737498657979.auth.ap-south-1.amazoncognito.com/oauth2/idpresponse
```

The credential inputs are the two product-scoped SecureString parameters:

```text
/helivanta/development/auth/google/client-id
/helivanta/development/auth/google/client-secret
```

Never display their values or copy another product's credentials without its
reviewed ownership/redirect configuration. Terraform reads them only when Google
is explicitly enabled. The provider stores protected credential configuration
in the encrypted, access-controlled remote state; private saved plans must stay
outside Git and must never be printed or shared raw. No credential is exported
by this stack. Provider-discovered Google endpoint fields are ignored without
ignoring actual client credential changes.

## Deployment and acceptance

Use verified development administrator SSO with `AWS_PROFILE=tesserix-development`.
Run formatting, backend-free validation and mocked tests, then initialize the
exact backend and review a privately saved plan before applying the committed
source. Initial creation must contain only this product's pool/domain/client and
SSM contracts. A changed/deleting plan or preexisting unmanaged identity requires
inspection; never blindly recreate/import another product's pool.

Published non-secret contract prefix:
`/helivanta/development/auth/cognito/`.
It contains the pool ID, issuer, hosted/authorization/token/revocation origins,
browser client ID, Google-enabled status and passkey RP. There are no Google
client-secret or application session-key outputs.

The native pool and client are deletion-protected, independently retained from
runtime compute. Plan/apply, provider checksums, API readback, OIDC discovery,
JWKS and code/PKCE callback behavior must be recorded. None of these infrastructure
checks proves a signed-in product session, tenant authority, recovery, clinical
workflow or working `dev.helivanta.app` web application. Keep GKE until full
application and retained-backup recovery acceptance.

## Local evidence

The initial tests failed while resources were absent, then passed after the
implementation. `terraform validate` and all three mocked-provider runs passed:
factor/RP/native-account protection, exact code-only callbacks/rotation and
wrong-account refusal. The signed AWS 6.75.0 provider is pinned with macOS/Linux
checksums. Hosted checks cover this stack separately from retained recovery.

The verified-account read-only inventory found no existing Helivanta pool or
unmanaged Cognito contract. The real privately saved bootstrap plan contains
exactly twelve creates: pool, public browser client, domain and nine non-secret
SSM contract parameters; zero changes/deletions. Google is disabled and no Google
credential parameter is read in this plan. Evidence is protected under
`~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-identity/`:
`before-native-bootstrap.json`, `native-bootstrap.tfplan`,
`native-bootstrap.plan.log` and `native-bootstrap.safe-plan.json`.
