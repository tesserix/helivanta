# Local QA with real GKE services

The browser entry point is **https://localhost:14301**. Zitadel, Postgres, NATS,
OpenFGA and Valkey remain in GKE. The local request guard defaults to read-only
business traffic; login, session renewal, account discovery and audit can write.
No production tenant is seeded and no database migration runs in UI mode.

## Start

Use Node 24, pnpm 10.17.1, the toolchain in `backend/go.mod`, authenticated
`gcloud`/`kubectl`, and permission to port-forward the chosen context. Compose
mode also needs Docker Desktop or Colima and `docker compose` or `docker-compose`.

```sh
cp .env.qa.example .env.qa  # first setup only; preserve an existing configuration
pnpm dev:remote --check
pnpm dev:remote          # read-only even if .env.qa contains QA_ACCESS=write
make qa                  # legacy environment-driven runner; honors QA_ACCESS
make qa-compose          # build UI on host, run compiled UI in Compose
```

The QA runner supplies loopback-only forwards and a private container bridge.
The default target context is
`gke_tesseracthub-480811_asia-south1_tesseract-prod-in-gke`, project
`tesseracthub-480811`. App/Postgres/NATS/OpenFGA targets are in `helivanta`;
the existing cache is `global/global-valkey-cache`. The configured context is
explicit; ambient context does not override it. For Colima configurations
without `host.docker.internal`, set `QA_DOCKER_HOST=host.lima.internal`.

Supply a localhost TLS certificate using `QA_TLS_CERT`/`QA_TLS_KEY`. The real
session and handshake cookies are Secure and HttpOnly, so use HTTPS. If mkcert
is already trusted, generate the files with:

```sh
mkdir -p .local-qa
mkcert -cert-file .local-qa/localhost.pem \
  -key-file .local-qa/localhost-key.pem localhost 127.0.0.1 ::1
```

A self-signed localhost certificate also works after accepting it in your test
browser. No system CA is installed automatically and upstream TLS verification
is never disabled. Private files and backups stay in gitignored `.local-qa/`.

Host mode supports live reload; Compose serves a compiled QA build, so rerun it
after source changes. Use a separate QA browser profile.

## Fully local database and app

Run `pnpm dev:local` (the existing `make up` stack) for local Postgres, NATS,
cache, OpenFGA, Zitadel, core API, Global API, identity-owner fixture and Next
development UI. Compose owns the Zitadel login readiness healthcheck, including
on upstream images that do not provide one. Use **http://helivanta.localhost:4301**, rather than port 4399
(the dedicated idle-timeout test port). Local data is synthetic and persisted in
Compose volumes; this command does not need production port-forwards. Run
`make verify-local` in another terminal to verify dependencies, authentication
and UI assets. `make down` stops the stack without deleting volumes.

Fresh self-service signup is not yet connected to a local provisioning owner.
The local identity fixture supports existing synthetic accounts; do not interpret
its login checks as fresh pharmacy onboarding. Run `pnpm test:local-retail` for
the no-mock admission gate and use the
[retail acceptance cases](../qa/2026-12-05-retail-pharmacy-local-qa.md) to distinguish
passed, failed and blocked work. See [#1982](https://github.com/tesserix/helivanta/issues/1982).

`pnpm dev:check [origin]` checks the landing document and every referenced CSS
and JavaScript asset. Remote startup and hosted compiled-UI acceptance perform
this check before reporting readiness. HTML HTTP 200 alone is insufficient. A
standalone Next server also needs its matching `.next/static` and `public`
files; use the supported development runner rather than an old worktree build.

## Stop localhost testing

Press **Ctrl+C** in the terminal running `make qa` or `make qa-compose`. From a
different terminal, stop the QA runner with:

```sh
pkill -TERM -f 'node scripts/remote-qa[.]mjs$'
```

The runner stops its own local UI, Global API, port-forwards and QA Compose stack,
and removes its generated build staging. It leaves GKE services, the QA identity,
tenant, `.env.qa`, certificates and `.local-qa/account.json` intact. It does not
restart Docker/Colima or stop unrelated containers. Restart with `make qa` or
`make qa-compose`; use `make qa-check` and `make qa-test` to check configuration
and the local transport/policy tests.

## Current authentication flow

Main uses the API-owned OIDC handshake (`#915`). There is no browser UserManager,
browser token exchange or `/api/auth/callback` route. The UI navigates to
`/api/v1/auth/oidc/start`; the GKE API seals its state, nonce and PKCE verifier in
an HttpOnly cookie before redirecting to real Zitadel.

The QA guard changes only authentication navigation origins:

1. The API's authorization redirect passes through `/__qa/authorize`.
2. The configured Zitadel issuer receives the original state, PKCE challenge,
   optional nonce and registered callback unchanged.
3. Zitadel's registered Helivanta login-UI redirect returns to the local UI.
4. Authentication JSON `callback_url` and API redirects return to localhost.
5. The callback forwards the original sealed cookie and code to the owning GKE
   API, which verifies state/nonce/PKCE, exchanges the code and issues the session.

This is a transport adaptation, not a second authentication implementation.
No signing key or OAuth verifier is copied to the UI. Unexpected clients,
callbacks, duplicate security parameters and non-S256 challenges are refused.
Old browser-era authorization URLs without nonce restart a fresh server-owned
handshake at `/login?again=1`; they never finish at the removed callback route.
Only same-origin Next HMR WebSockets are relayed in host mode.

### Security keys and local QA identities

A security key registered for `helivanta.app` cannot be used from `localhost`.
When the browser rejects the origin, the UI explains the restriction and offers
the enrolled authenticator method or Start again instead of repeating the key
prompt. An enrolled factor can still be required even when the organization's
policy does not force MFA. Existing production accounts and their factors are
not changed by the QA organization's policy.

Use a dedicated password-only identity in **Helivanta Local QA** for real GKE
testing. The identity still needs onboarding and an authorized QA tenant before
authenticated business workflows can be tested. A mocked factor result cannot
complete the real Zitadel session; synthetic sign-in would require a separate
mock API mode that never forwards requests to GKE. That mode is not implemented.

For the provisioned local setup, find the unique username and generated password
in gitignored `.local-qa/account.json`. Use the username at `/login`; existing
personal accounts retain their enrolled factors. The synthetic QA identity uses
a non-deliverable `.invalid` email and belongs to the password-only Local QA org.
Its separate **Helivanta Local QA Workspace** was provisioned through a runtime
`ZitadelOrganization` claim and the operator's normal onboarding callback, with
the QA identity as initial administrator. The claim and private verification
receipt are retained in `.local-qa/qa-organization.json` and
`.local-qa/login-verification.json`. Do not run the general local seed script
against GKE.

The password-only account was browser-verified through localhost and real
GKE/Zitadel: dashboard reached, Secure/HttpOnly session issued, tenant membership
returned HTTP 200, and the local read-only guard refused a business POST with
HTTP 403. This verifies sign-in and the QA binding, not every product workflow.

## Modes and write policy

| Setting                           | Local                                                        | Remote                                    |
| --------------------------------- | ------------------------------------------------------------ | ----------------------------------------- |
| `QA_MODE=ui`                      | UI, guard, Global API                                        | All product APIs and dependencies         |
| `QA_MODE=hybrid`                  | UI, guard, Global API; selected independently started owners | Other APIs and all dependencies           |
| `QA_MODE=full QA_RUNTIME=compose` | UI, guard, Global API, current core Go API                   | Shared infrastructure and external owners |

`QA_ACCESS=readonly` allows GET/HEAD/OPTIONS and an exact allowlist of sign-in,
account discovery, session renewal/activity, sign-out and tenant selection POSTs.
Business writes, password changes and MFA enrollment are blocked. Discovery sends
real verification emails only when requested. This is a request policy, not a
read-only database transaction or a substitute for product authorization.

Remote writes require both `QA_ACCESS=write` and an explicitly provisioned
`QA_TENANT_ID`. The guard refuses business writes carrying another tenant's session
and refuses tenant switches outside the QA tenant. This additional deny-only
claim check does not authenticate tokens: owners still verify signatures,
identity, current membership, permissions and narrower resource scope.

```sh
pnpm dev:remote --write --tenant <qa-tenant-uuid>
# Legacy equivalent: QA_ACCESS=write QA_TENANT_ID=<qa-tenant-uuid> make qa
```

`pnpm dev:remote --readonly` explicitly selects read-only access; omitting flags
also selects read-only, overriding ambient `QA_ACCESS`. Write access always needs
both CLI flags. Unknown, duplicate and conflicting flags fail before any tunnel
starts. Existing `make qa` remains environment-driven for compatibility.

The UI connects to production Postgres through the product APIs, which retain
tenant/resource authorization and audit. A raw Postgres port-forward is not a
read-only control: SQL access needs a separately provisioned restricted role and
normal database authorization. Do not connect a local API to the production
database: API startup runs migrations, reconciliation and background writers.
Use the fully local stack or the isolated full-mode QA scopes below.

For hybrid routing, selected destinations must be local **Global APIs**:

```dotenv
QA_MODE=hybrid
QA_LOCAL_OWNERS='{"pharmacy":"http://127.0.0.1:18081"}'
```

Platform/session issuance stays remote in hybrid mode. A selected local owner
needs compatible session verification, revocation and QA data/authorization
projections. Never copy a production signing private key to make it authenticate.
The current core API is monolithic; splitting owner routes does not split its
process or establish those cross-process contracts.

## Zitadel QA policy and managed callbacks

The issuer is `https://auth.tesserix.app`. **Helivanta Local QA** has its own
password-only login policy: forced MFA off, enrollment skip lifetime zero, with
instance defaults verified unchanged. Dedicated QA users should have no enrolled
factors; this does not remove factors or change production users' policies.
An org alone grants no Helivanta tenant, Staff employment or permissions.

```sh
make qa-zitadel-plan       # inspect org, managed redirects and QA policy
make qa-zitadel-apply      # create/reuse QA org; apply only its password-only policy
```

The tool requires the exact QA name and the configured ID before changing an
existing org. It reads `zitadel/iam-admin-pat` into process memory only, saves the
prior QA policy, and checks the custom policy owner and unchanged instance policy.
It never overwrites the operator-owned OIDC app. The managed claim lives in
`tesserix-k8s/k8s/operators/zitadel/claims/helivanta.yaml`.

The legacy localhost callback/logout additions were published in
[tesserix-k8s #1767](https://github.com/tesserix/tesserix-k8s/pull/1767).
Remote-API UI mode uses the API's existing production BFF callback and preserves
it through the code exchange. The current `https://localhost:14301/api/v1/auth/oidc/callback` was registered
through [tesserix-k8s #1769](https://github.com/tesserix/tesserix-k8s/pull/1769)
for locally issued server handshakes. Kargo promotion
`prod.01m8zbfc9nwc253rk7ed39ybcb.1f44fad` succeeded; Argo is Synced/Healthy at
`c03fef7efdc361984f70ae0b7eb710a7cc425487`. Production callbacks and login settings
were retained. Hosted infrastructure checks remained queued at verification time;
local kustomization rendering passed.

## Full API prerequisites

Backend startup automatically migrates its configured database, reconciles
OpenFGA and starts background consumers/dispatchers. Full mode therefore refuses
read-only startup and production dependency scopes. Before starting it, obtain
approval for the named QA database migration and provision these QA-only scopes
on the existing GKE infrastructure:

```dotenv
# .local-qa/api.env — shape only; REPLACE values are not credentials
QA_SCOPE=qa_local
ADMIN_DATABASE_URL=postgres://qa_local_owner:REPLACE@bridge:15432/qa_local?sslmode=disable
APP_DATABASE_URL=postgres://qa_local_app:REPLACE@bridge:15432/qa_local?sslmode=disable
SYSTEM_DATABASE_URL=postgres://qa_local_system:REPLACE@bridge:15432/qa_local?sslmode=disable
NATS_URL=nats://qa_local:REPLACE@bridge:14222
OPENFGA_URL=http://bridge:18090
OPENFGA_STORE=qa_local
VALKEY_URL=redis://qa_local:REPLACE@bridge:16379/1
SESSION_SIGNING_KEY=REPLACE_WITH_SEPARATE_QA_KEY
SESSION_ISSUER=https://localhost:14301
ZITADEL_LOGIN_CLIENT_TOKEN=REPLACE_WITH_RESTRICTED_QA_LOGIN_CLIENT_TOKEN
```

The Postgres roles must retain runtime/system/owner separation and forced RLS.
The NATS user must belong to an isolated account, not production. Reserve a free
nonzero Valkey database and QA ACL before use. Destination naming is a check,
not proof of remote authorization. The runner does not provision these resources.
Full startup is unverified until these scopes and their migrations are approved.

```sh
QA_MODE=full QA_ACCESS=write make qa-compose
```

Cloud storage, workflow workers, OpenBao, onboarding/staff identity owners and
private callbacks still need their real QA workload identities and reachable
contracts. Missing integrations remain unavailable; there are no identity
fixtures, mock successes or copied production credentials.

## Validation evidence and limits

The setup was verified against main `efdea1b2`. Local checks passed for the Node
QA transport/policy/config tests, affected shell authentication/WebAuthn tests,
shell type checking, scoped ESLint and a production shell build. Both host and
compiled Compose modes reached the real GKE/Zitadel password form, recovered a
saved legacy authorization URL and refused unknown synthetic credentials. The
provisioned password-only QA account reached the dashboard in host mode, with a
real Secure/HttpOnly session and confirmed tenant membership. Read-only business
POSTs returned HTTP 403.

The IAM OIDC integration suite could not start its required Postgres fixture;
no local database was started or shared GKE database used for test fixtures.
Full/hybrid owner execution, clinical/financial workflows and all-service
end-to-end readiness remain unverified. Follow the isolated dependency and
owner-specific acceptance requirements before testing those modes.
