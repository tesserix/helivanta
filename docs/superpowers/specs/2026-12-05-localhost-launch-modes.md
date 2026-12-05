# Reliable localhost launch modes

Issue: [#1980](https://github.com/tesserix/helivanta/issues/1980)

## Scope and ownership

Reuse the existing Compose infrastructure and bootstrap commands, adding an
application overlay (`make local-up`) for production API/Global API and standalone
UI artifacts. Keep `make up` for host-process development. Reuse the remote QA runner
for localhost UI against GKE. Product owners retain data ownership, verified
session/tenant/resource authorization, canonical schemas and audit. No business
API, migration, release capability or wire contract changes.

Expose `pnpm dev:local`, `pnpm dev:remote`, and `pnpm dev:check`. The remote CLI
defaults to read-only regardless of ambient QA_ACCESS; writes require explicit
`--write --tenant <QA UUID>`. Keep legacy Make commands compatible. Refuse
unknown, repeated and conflicting flags before loading the runner.

A successful HTML response is insufficient readiness. Fetch the current landing
page and every referenced Next CSS/JavaScript asset, checking HTTP success,
content type and nonempty content. Fail before remote readiness is announced;
apply the same check to local verification and hosted compiled-UI acceptance.

## Evidence and alternatives

The existing server on 4399 was a standalone build in another worktree. Its
HTML returned 200 while CSS returned 500 and matching static output was absent.
Next standalone output requires separately copying static/public assets. Use
the source-based dev runner instead of modifying or rebuilding that old output.
The fully local overlay reuses those same migrations, identity bootstrap, seeding
and Global API configuration. Its separate Compose project and private source
snapshot isolate database volumes and identity credentials from earlier fixtures.
The user explicitly requested local builds and browser validation in this task.

The local URL remains http://helivanta.localhost:4301; 4399 is an idle-timeout
fixture port. Remote URL remains https://localhost:14301. Production database
access for UI flows stays behind owner APIs. A raw SQL tunnel cannot enforce a
read-only application policy, so no production SQL credentials are copied.
Local API startup must never target production databases because it migrates,
reconciles authorization and starts background writers.

## Acceptance

Observe failed assertions for access flags and missing assets, then passing
focused tests. Check the real localhost CSS/JS and the production-backed login,
dashboard/session/navigation and business-write rejection. Run hosted local QA
and protected checks before merge. Record local-runtime availability separately;
no clinical, financial or all-product readiness is inferred from these checks.

## Local acceptance findings

The pinned local Zitadel login image lacks its own HEALTHCHECK (#1983). Add a
Compose-owned readiness probe with a timeout and refusal of redirects/errors;
retain the startup gate and test actual endpoint responses.

Fresh self-service signup still targets the production onboarding owner in the
local API, and the local identity fixture excludes native provisioning (#1982).
Add a separate opt-in no-mock local admission case and record its failure. The
launcher change must not claim this missing integration is implemented.

The no-mock browser also found that the shell denied the public onboarding
availability GET with 401 (#1984), although its owner returned 200. Permit only
that exact GET and the existing public receipt-reset POST, with regression
coverage for wrong methods/lookalikes and protected routes. After the fix the
real retail form submits, then fails with 403 at the missing local owner/origin
boundary. Preserve that failed acceptance rather than mock a successful receipt.
