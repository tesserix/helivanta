# Full local Compose stack

Use Node 24, Go 1.27.4, pnpm and a running local Docker-compatible engine with
Compose v2.24.4 or later. Install repository dependencies with `pnpm install`.
Docker Desktop and the tested Podman engine are supported; no GKE credentials,
production database or port-forward is used.

```sh
make local-up             # equivalent to pnpm dev:local
make local-status
make local-rebuild        # rebuild changed app source against the existing local data
make local-test           # equivalent to pnpm test:local
make local-down           # stop/remove containers; retain database volumes
```

Open **http://helivanta.localhost:4301**. Keep `auth.tesserix.localhost` and
`helivanta.localhost` resolving to loopback so the browser exercises separate
application and identity sites, as it does in production. The command checks
actual UI stylesheets/scripts, the public API capability read and a second signup
status request carrying its private receipt before reporting readiness. Bare
`http://localhost:4301` redirects to the canonical application origin. Existing
`make up` remains the host-process development workflow.

## Runtime and data ownership

`compose.local.yml` overlays `docker-compose.dev.yml`. It adds the production API
image, the Global API binary, the standalone production shell image, an ingress
and the local identity-owner adapter. Browser business traffic follows ingress →
Global API → owning backend. Postgres, NATS, cache, OpenFGA and Zitadel remain
local infrastructure. Business API containers have no published ports; public
app/identity and bootstrap database port mappings bind to `127.0.0.1`. Postgres
is available to host bootstrap tools on **25432**. NATS, cache, OpenFGA and the
identity database have no host ports; an older host API must not reconnect to
these stores or consume this project's events.
The identity proxy gates API startup on Zitadel's actual HTTP readiness; the
upstream CLI healthcheck, documented as unreliable in the base file, is disabled
in this overlay. The login service retains its independent readiness probe.

The `helivanta-local` Compose project has its own persistent volumes. A private
source snapshot under `.local-qa/compose-workspace` receives current source files
but excludes credentials, environment files and prior runtime evidence. Bootstrap
uses that directory so its issuer credentials and synthetic QA identities are
separate from an existing `helivanta-dev` stack. Existing databases and secrets
are retained. Stop the older stack before first use if it occupies the same
infrastructure ports. Do not run both projects on those ports simultaneously.

Synthetic accounts are seeded through the existing local bootstrap and owner
commands, including explicitly enabled password/MFA recovery fixtures. Repeated
bootstrap restores only the dedicated native password-recovery account after that
test changes its password. Restoration requires the exact local issuer, explicit
fixture opt-in and live account/organization ownership proof; other login failures
remain errors. Native Staff MFA tests create a fresh synthetic subject per run through the
local identity API, verify its organization ownership and enroll it through the
application membership API. Prior subjects, Staff links and recovery audit history
remain intact.

The identity adapter, APIs and Global APIs share a small dedicated app-network
container's network namespace, similar to a pod. This preserves the owner's
loopback endpoints and the gateway's development HTTP loopback restriction.
The bridge/owner becomes healthy before the API starts, so workflow and vault
connections cannot race proxy startup. A fixed SQL bridge reaches local Postgres.
This local network layout does not implement a production service mesh, and
the identity fixture never becomes a production onboarding service.
Runtime credentials and test evidence remain private and ignored by Git.

## Fresh local workspace onboarding

The local overlay enables the production customer onboarding state machine and
project/organization controllers against local Zitadel. A private Kubernetes
API/etcd container supplies the canonical CRDs, real signed service-account tokens
and TokenReview; it does not use an ambient kubeconfig or schedule application
Pods. Workloads mount only their own credentials. The control-plane signing key,
database and serving CA persist under the ignored local runtime directory.

Open `/signup`, choose **Independent pharmacy**, and use a workspace name starting
with `TEST ` and an owner address ending in `@helivanta.invalid`. Verification
messages are delivered through local SMTP to
**http://mail.helivanta.localhost:4304**. Follow the real verification link and
password setup, then sign in and complete the business/outlet setup. No production
email provider is called. These synthetic contact restrictions apply to fresh
local provisioning; normal seeded QA accounts remain available.

Provisioning archive revisions use retained, create-only local filesystem files
with content generations and conflicting-replay refusal. This validates local
workflow persistence; it does not validate GCS retention holds or regulatory
compliance. The local control plane, inbox and archives survive `local-down`.

## Full browser acceptance

Install the matching Playwright browser before `make local-test`:

```sh
pnpm --filter @helivanta/e2e exec playwright install chromium
make local-up
make local-test
# Alternatively, use an installed Chrome:
make local-test HELIVANTA_BROWSER_CHANNEL=chrome
```

The suite uses the real local app, APIs, database, identity owner and scoped
OpenBao. Existing payment and evidence fixtures supply synthetic external
providers, a storage emulator, real Temporal and a bounded test scanner. They
do not exercise a bank, production storage or production malware signatures.
Those existing fixture drivers and their restricted worker run as host helpers;
the application UI, gateways, APIs and database stay in Compose.
The three API instances share an event bus, so each receives the same workflow,
vault and provider configuration. A short authentication lifetime must not turn
an API replica into an event consumer without its required integrations.

`compose.local-e2e.yml` adds separate API/gateway/shell instances with a 20-second
idle limit and a three-minute session lifetime. Their browser ports are 14399
and 14398; they do not change the main app's session settings. Their direct API
ports 8099/8098 bind only to loopback for server-enforcement assertions. The
fixture sidecar forwards only the fixed local integration ports when E2E mode
is explicitly enabled.

The command runs native recovery + main + bulk tests, idle timeout, renewal and
the additional unmocked retail-admission tests in separate phases. Existing
tests that intercept responses remain mocked tests; native signup is evaluated
separately. A failed phase makes the command fail. JSON summaries and private
logs are stored in `.local-qa/compose-workspace/.local-qa`. Browser traces,
screenshots and videos are disabled to avoid retaining credential-bearing UI.
The command restores the normal main app and stops only its integration helpers
and short-session fixtures after testing.
Each run and browser phase has its own evidence directory so later phases do
not erase an earlier failure's page context. The latest run is identified by
`latest-acceptance.json` in that private directory.

For an explicit focused rerun after retaining the full run's result:

```sh
make local-test HELIVANTA_LOCAL_TEST_FILES=pharmacy-interstate.spec.ts,pharmacy-payment-return.spec.ts
make local-test HELIVANTA_LOCAL_TEST_PHASES=idle,renewal
```

Filtered runs print their selection and prove only that subset. Manual local
sign-in uses the synthetic development accounts listed in the repository README.

The original fresh-retail failure is tracked in
[#1982](https://github.com/tesserix/helivanta/issues/1982). See the dated QA report
for executed acceptance and remaining failures. Passing existing pharmacy
screens or mocked signup tests alone does not establish successful admission,
email verification, owner sign-in or activation.
