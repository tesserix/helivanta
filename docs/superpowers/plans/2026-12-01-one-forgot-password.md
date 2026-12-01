# One Forgot-password flow — plan

Issue: [#1939](https://github.com/tesserix/helivanta/issues/1939).
Spec: [2026-12-01-one-forgot-password-design.md](../specs/2026-12-01-one-forgot-password-design.md).

Three changes, merged and deployed in this order. Each one is a complete slice
with its own tests.

## 1. tesserix-k8s: schema

- `account_discovery_challenges.purpose` (`accounts` | `password_recovery`,
  default `accounts`).
- `password_recovery_challenges.origin` (`mail` | `discovery`, default `mail`)
  and `discovery_id`; the `password_recovery_challenge_origin` check; the unique
  partial index `password_recovery_discovery_adoption`; the guard trigger keeps
  `origin` and `discovery_id` immutable.
- Chart `db-schema-bootstrap` version bump; schema unit test.
- Operator: apply through the bootstrap job with live approval before step 2
  deploys.

## 2. onboarding-service: owner command

- Contracts: `purpose` on `DiscoveryRequest`/`DiscoveryStart`;
  `PasswordRecoveryAdoption` (private) and `PasswordRecoveryAdoptionRequest`
  (browser), strict decoders; regenerated `contracts/customer-signup.ts`.
- Store: `ReserveDiscovery` stores the purpose; `RecoveryDiscoveryEmail`;
  `AdoptPasswordRecovery` (advisory lock, idempotent, copies the proof, one use);
  recovery mail budgets count `origin='mail'` only.
- Service: recovery-purpose discovery mails the existing reset message;
  `AdoptPasswordRecovery` checks scope and the native account first.
- API route `/password-recovery/adopt`; identity fixture allows the new paths.
- CI schema pin to the step-1 commit (re-pin to the squash-merge commit).
- Tests: contract, API strict input, service (PostgreSQL), store (PostgreSQL).

## 3. Helivanta: consumer and UI

- Pins: `backend/go.mod` replace and `@tesserix/onboarding-contracts` to the
  merged owner commit; CI schema pins (`scripts/ci/*`) to the merged schema
  commit; access-review ledger re-pin.
- Backend: `POST /v1/auth/password-recovery/adopt` (allowlist, mount, release
  capability `baseline`); discovery forwards `purpose`.
- Shell: one "Forgot password?" link; `/recover-password` reads the sign-in
  request scope; unscoped uses the finder with the recovery purpose and adopts
  the chosen account; scoped tries adoption once, then its own code.
- Copy: the two approved strings only.
- Regenerate in order: release capabilities, contractdocs, ledger sha256, staff
  inventory.
- Tests: handler (Go), component (Vitest), consumer Playwright specs.

## Not in this plan

A native (unstubbed) Playwright case for the unscoped one-code path: the
fixture mailbox names each message by the discovery ID, which the browser cannot
see. The existing native case still covers the scoped path end to end.
