# Helivanta development Cognito identity

This independent Terraform stack owns the new development Cognito pool, public
browser code client, hosted domain and non-secret SSM metadata. It uses the
retained foundation-owned encrypted backend with the new key
`products/helivanta/development/identity.tfstate`; it must not reuse or destroy
the legacy platform/recovery state or another product's identity state.

Target: account `737498657979`, region `ap-south-1`. There is no VPC, RDS,
network, clinical-data import or GKE mutation in this stack. The owner explicitly
selected Cognito for AWS. GKE was subsequently retired at the owner's explicit
request; retaining legacy source does not keep that deployment running.

## Identity and assurance boundary

The owner explicitly removed MFA from development on 9 December 2026. The
reviewed configuration sets pool MFA OFF, disables software-token MFA, offers
PASSWORD as the only native first factor, and removes application passkey
configuration/choice-based authentication. Hosted Cognito/Google is the simple
sign-in path. No TOTP, SMS, passkey-enrollment or mandatory second-factor flow
should be introduced into the AWS dev UI. Existing password strength, verified
email, S256 PKCE, state/nonce, issuer/audience, revocation and tenant/resource
permissions still apply. The historical passkey RP SSM string is unused metadata.

Native account creation is owner-managed. This stack does not create any test
or real account, set a password, send mail or establish organization membership.
No Cognito group is an application permission. Current identity-owner
projections, session issuance, per-session logout and email delivery still need
actual integration acceptance. Google login is single-factor identity evidence;
it does not manufacture membership, clinical credentials or session receipts.

The browser client has no client secret, permits only the code flow, and uses
the existing server callback:
`https://dev.helivanta.app/api/v1/auth/oidc/callback`.
The application must enforce S256 PKCE, state, nonce, issuer/audience and exact
callback binding. Refresh tokens rotate with a bounded retry grace; legacy
`REFRESH_TOKEN_AUTH` is disabled. The adapter must use the compatible OAuth token
or `GetTokensFromRefreshToken` path and retain revocable per-session receipts.
The browser cannot write the verified-email attribute.

## Google integration

`google_enabled=true` is the reviewed development configuration. Initial bootstrap
used `false`; enabling it requires a reviewed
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


## Verified native deployment and Google preparation — 9 December 2026

Native identity source `388fd95c3ec9772d292c1db8d6afe06412e161ae` was applied:
twelve resources created, none changed/deleted. Pool `ap-south-1_LLvIpJE4a`
and public browser client `2vfqb6mjvrb3u8i32qpnlhro5t` passed API readback,
OIDC issuer/JWKS discovery and S256 authorization checks. An unregistered
callback was rejected; subsequent Terraform plan reported no changes.

The owner created and supplied the dedicated `helivanta-development-cognito`
Google client in project `tesseracthub-480811`, with only the Cognito callback
above and no JavaScript origins. The supplied local download was validated in
memory against its project, public client ID and exact redirect. Both product
credential paths were created as SecureString version 1 with overwrite disabled;
decrypted readback matched without printing values. No other product's client
or credentials were changed. The user's original download remains retained.

Google activation uses the same protected stack. Formatting, validation and
three mocked safety runs passed with the bootstrap test explicitly retaining
its disabled-provider fixture. This is a configuration-only activation; no
application/session behavior was added. Private plans and live acceptance
reports remain under the identity evidence directory above.

Google activation source `3ff8f3f8` was applied successfully: one provider created,
browser provider list and non-secret enabled contract updated, no resources
deleted. Live Cognito readback confirmed the dedicated public Google client,
both browser providers and exact app callback. A fresh S256 authorization
request returned HTTP 302 to `accounts.google.com` with that Google client and
the exact Cognito `/oauth2/idpresponse` redirect. No personal sign-in or product
session was exercised. Safe evidence: `google-enable.safe-plan.json` and
`google-enable.safe-verification.json`; protected plan/apply logs remain local.

Post-activation `terraform plan -detailed-exitcode` returned 0: no drift.


## Owner-directed single-factor update

The no-MFA source is separately tested for the existing pool/client;
plan/apply/readback evidence is retained privately. It must be an in-place
configuration update: keep the same pool, client, Google provider, redirect,
credentials and non-secret metadata. Never recreate or rotate them to disable
MFA. The earlier native-factor verification above is historical, not the current
development requirement.

The Cognito ID-token verifier pins Mumbai's issuer namespace, the issuer's exact
JWKS URL, RS256 and one app-client audience. It checks ID-token purpose,
authentication/issue times and canonical subject UUID. It deliberately supplies
no tenant, provider-session receipt or MFA claim from groups, `sid` or
`origin_jti`. Real signed-JWT tests cover issuer/audience/purpose/time failures,
symmetric-token substitution and ignored privilege/session claims. The new
verifier is a component; it is not yet browser-session acceptance.


The AWS 6.75.0 provider sends a software-token block even when its `enabled`
value is false. Cognito rejects that block together with MFA OFF. Omit the block
entirely for the owner-selected no-MFA configuration; do not work around this by
recreating the pool or ignoring credential/factor drift. The rejected first apply
left the live MFA setting unchanged. The corrected saved plan at `dcc8a991`
applied successfully on 9 December 2026 with two in-place updates. Live
`get-user-pool-mfa-config` confirms `OFF`; native first factors contain only
`PASSWORD`. The same client retains Cognito/Google, authorization-code OAuth,
token revocation and the exact development callback. Post-apply
`terraform plan -detailed-exitcode` returned 0 (no drift).

`go test -race ./pkg/authn` passed. These checks verify the identity
configuration; the AWS application runtime and browser sign-in acceptance
remain incomplete.
