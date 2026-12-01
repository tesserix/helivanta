# One Forgot-password flow

Issue: [#1939](https://github.com/tesserix/helivanta/issues/1939).
Status: design for owner review; not implemented.
Governing design: [tenant-owned account recovery](2026-11-19-account-recovery.md)
(#1703). This spec refines its "Password recovery" and "Browser/Global API
integration contract" sections; every rule there that this spec does not
explicitly replace still applies.

## Problem

Found in the owner's production test (2026-12-01, step 11) and auth audit A2/F1.
Resetting a password from the unscoped sign-in card takes about seven screens and
two emailed codes:

1. Unscoped card, "Forgot password?" opens the account finder, not recovery.
2. Email, then a "sign-in code" (discovery purpose).
3. The finder auto-picks a single account and starts a workspace sign-in, so the
   person lands on a scoped password card again.
4. That card's "Forgot password?" opens `/recover-password`, which asks for the
   email again and sends a second code (recovery purpose).
5. Then verify, choose a new password, back to sign-in.

Wanted: Forgot password? → email → one code → choose the account only when more
than one → new password → back to ordinary sign-in (password + MFA).

## Verified source findings

Reviewed against Helivanta `edbb1846` (origin/main, 2026-12-01), its pinned
identity owner `onboarding-service@1b8f4a4` (`go.mod` replace and
`@tesserix/onboarding-contracts`), and the owner schema at
`tesserix-k8s@origin/main` `charts/apps/db-schema-bootstrap/schemas/global/global/onboarding_db.sql`.

| Area                   | Current source                                                                                                                                                                                                                                                                                                                                                                        | Consequence                                                                                                |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| Sign-in link           | `apps/shell/app/login/login-card.tsx` `CredentialForm`: `scoped ? /recover-password?authRequest=… : FIND_ACCOUNTS_HREF`                                                                                                                                                                                                                                                               | Unscoped card never reaches recovery                                                                       |
| Finder                 | `apps/shell/components/account-discovery.tsx` `loadChoices` auto-calls `onSelect` for one account; `RedirectLanding.onSelect` starts `workspace-login`                                                                                                                                                                                                                                | Single account goes to a password card, not recovery                                                       |
| Recovery start (HMS)   | `backend/internal/customeronboarding/password_recovery.go` `Start`: `AuthRequestOrganization` must return one org, else `409 recovery_account_selection_required`                                                                                                                                                                                                                     | Recovery needs a scoped auth request before the code is sent                                               |
| Recovery start (owner) | `internal/onboarding/password_recovery.go` `StartPasswordRecovery` → `store.ReservePasswordRecovery`: tenant-bound row in `password_recovery_challenges` (`tenant_id NOT NULL`), budgets 3/h and 10/day per email, 10/h and 30/day per source, 1000/h global; sends "Reset your password" mail                                                                                        | The recovery proof is tenant-bound from the start                                                          |
| Discovery (owner)      | `internal/onboarding/account_discovery.go`, `store/account_discovery.go`: tenant-free row in `account_discovery_challenges`, same budget numbers, 10-minute expiry, 5 attempts, one successful verify; `AccountChoices` lists tenants where `TenantRecoveryAccount`-equivalent native accounts exist and `customerIdentityScope` is active, after the proof, with a recheck and audit | An unscoped mailbox proof and an owner-verified account list already exist                                 |
| Proof-to-recovery link | None. Recovery reads only `password_recovery_challenges` (`VerifiedPasswordRecovery`); commands FK `password_recovery_delivery_ids`                                                                                                                                                                                                                                                   | A discovery proof cannot authorize recovery today; an owner command is required                            |
| Baseline check         | `passwordRecoveryCandidate` refuses unless `recipient.VerifiedAt.After(passwordChangedAt)`                                                                                                                                                                                                                                                                                            | A proof older than the last password change can never reset it; adoption must keep the original proof time |
| Cookies                | `__Host-helivanta-accounts` (discovery, 600 s), `__Host-helivanta-password-recovery` and `…-recovery-command`; `iam/login.go` and `iam/signout.go` clear all three                                                                                                                                                                                                                    | The finder's proof is still in the browser on the scoped password card (no session minted yet)             |
| Mail copy              | Owner `signupmail/discovery.go`: "Your sign-in code"; `signupmail/password_recovery.go`: "Reset your password … does not turn off two-step verification"                                                                                                                                                                                                                              | A recovery-intent request can reuse the existing recovery mail; no new mail copy is needed                 |

The 2026-11-19 spec required "Account selection remains a separate mailbox
purpose" and recovery "not … discovery cookies". Those sentences are what forces
the second code. This spec replaces them with an explicit, one-use, owner-side
adoption of a verified mailbox proof into a tenant-bound recovery challenge.

## Decisions

### D1. Account choice happens after the code

The unscoped flow proves the mailbox first and only then discloses accounts,
exactly as the finder does today. Choosing before the code would need an
account list before proof (enumeration) or a per-tenant code (the current
two-code problem). Single account: chosen automatically, no chooser screen.
Several: the existing chooser. None: the existing empty-chooser wording.

### D2. The unscoped proof is a discovery challenge with a recovery purpose

"Forgot password?" on the unscoped card starts the existing discovery command
with a new optional `purpose: "password_recovery"` (default `"accounts"`). The
owner records the purpose on the discovery row and sends the existing
"Reset your password" mail for it instead of "Your sign-in code". Discovery
budgets, expiry, attempts and the identical `202 check_email` response are
unchanged. No account lookup happens before the proof.

Rejected: making `password_recovery_challenges.tenant_id` nullable and choosing
the tenant later. It rewrites the tenant-keyed budget, suppression and retained
queries and the guard trigger of a table the command fence depends on; adoption
leaves that table's semantics intact.

### D3. A new owner command adopts a verified proof for one tenant

New owner operation `POST /internal/v1/customer-signups/password-recovery/adopt`
(`customercontract.PasswordRecoveryAdoption`):

```
{ id, browserHash, sourceHash,            // new recovery challenge, as Start
  tenantId,
  discoveryId, discoveryBrowserHash }      // the verified discovery proof
```

Owner behaviour, in this order, with no transaction spanning native I/O:

1. Validate strictly (v7 IDs, 64-hex hashes, non-nil tenant).
2. Read the discovery row: verified, unexpired, `browser_hash` matches. Otherwise
   `404`.
3. `customerIdentityScope(tenant)` and `TenantRecoveryAccount(org, email)`; a
   missing account, inactive scope or foreign organization is `404`. The browser
   tenant ID only selects among accounts the owner proves for that mailbox; it
   never authorizes on its own.
4. One transaction (advisory lock shared with `ReservePasswordRecovery`):
   recheck step 2; if a challenge with this `id` exists and matches all inputs,
   return it (idempotent retry); insert a `password_recovery_delivery_ids` row
   and a `password_recovery_challenges` row with `origin='discovery'`,
   `discovery_id`, the discovery row's `email`, `created_at`, `verified_at`
   and `expires_at` copied verbatim (never extended), `attempts=1`, no code
   hash, `delivery_outcome='not_sent'`; append audit
   `account.password_recovery.adopted` (tenant, request ID; no email or code).
5. Return `200 {"state":"verified"}`.

`discovery_id` is `UNIQUE`: one proof adopts into at most one recovery
challenge, so one code resets at most one account. A concurrent second adoption
with a different `id` loses the unique race and gets `404`. Copying
`verified_at` keeps the `VerifiedAt.After(baseline)` rule honest.

From there, status, prepare, cancel and password run unchanged against the
adopted challenge: command fence, prepared-only dispatch, native code issued at
completion, capability consumed on completion, completion never mints a session.

### D4. Both discovery purposes may be adopted (owner to confirm)

The scoped card must not ask for a second code when the finder already proved
the mailbox in this browser. That proof has purpose `"accounts"` and was
delivered as "Your sign-in code". Accepting it means a phished sign-in code,
used from the attacker's own browser that requested it, can now reset the
password, where today it only lists accounts. Mitigations that remain: MFA is
still required at the next sign-in (recovery never removes factors), the owner
sends the existing "your password was changed" notice, the code is browser-bound
and one-use for adoption, and it expires in 10 minutes. The alternative,
`password_recovery` purpose only, removes this risk but keeps a second code on
the finder → scoped card path. Default in this spec: accept both. This is the
one decision the owner should explicitly confirm.

### D5. HMS route and browser contract

New public route `POST /v1/auth/password-recovery/adopt`, same broker
(`PasswordRecoveryHandlers`) and the same `browser()` checks: no query, single
same-origin `Origin`, JSON media type, per-IP limiter, `no-store`/`no-referrer`.
Body (strict, bounded): `{auth_request_id, request_id, tenant_id?}`.

- `auth_request_id` is validated for this deployment's client exactly as Start.
  Scoped request: its organization is the tenant and `tenant_id` must be absent
  (`400`). Unscoped request: `tenant_id` is required.
- Requires exactly one valid discovery cookie (missing/duplicate/malformed →
  identical `404 password_recovery_expired`).
- An active recovery-command marker is `409 password_recovery_conflict`, as Start.
- Mints a new recovery capability (never reuses the discovery secret), sets the
  recovery cookie with `request_id` before private I/O so a lost response
  retries the same ID, and on success clears the discovery cookie.
- Owner `404/400` → `404 password_recovery_expired`; `409` → conflict; other
  failures → `503`. The body never carries a challenge or discovery ID.

Discovery start (`POST /v1/auth/accounts`) accepts the optional `purpose` and
forwards it; nothing else in discovery changes.

### D6. One sign-in link and one recovery page

- `CredentialForm` "Forgot password?" links to
  `/recover-password?authRequest=<id>` for scoped and unscoped cards alike.
  "Find my accounts by email" stays as the finder link.
- `/recover-password`, scoped request: read status (a retained recovery wins);
  if none, try adoption once (silently uses a still-valid finder proof); on
  `404` show today's email form and recovery code (no change). This removes the
  second code without a second path through the UI.
- Unscoped request: email → discovery start with `purpose` → code → choices.
  One choice adopts automatically, several show the existing chooser, which
  adopts the picked tenant. Then today's status/prepare/password screens.
- Completion keeps today's "Sign in with your new password" link to
  `/login?authRequest=<id>`; an unscoped card resolves the account from email and
  password (#1751) and still requires MFA. An expired auth request shows the
  existing "start again" landing.
- The finder itself (`/login?find=accounts`) keeps starting workspace sign-in.

## Threats

| Threat                              | Control                                                                                                                                                                                                                                                        |
| ----------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Account enumeration                 | Discovery start unchanged (no lookup, identical `202`). Adoption returns one identical `404` for no/expired/used proof, wrong browser, missing account, inactive or foreign tenant, mismatched scope. Account names appear only after mailbox proof, as today. |
| Proof replay across browsers        | Discovery and the new recovery capability are both browser-hash bound; HttpOnly, host-only, SameSite=Strict cookies.                                                                                                                                           |
| One code, many accounts             | `UNIQUE(discovery_id)`; a second account needs a new code.                                                                                                                                                                                                     |
| Proof lifetime extension            | Adopted row copies `expires_at`; the schema's 10-minute check still holds.                                                                                                                                                                                     |
| Stale proof after a password change | `verified_at` copied; existing baseline refusal.                                                                                                                                                                                                               |
| Browser-chosen tenant               | Owner verifies the native account for the proven email in that tenant at adoption and again at prepare/complete.                                                                                                                                               |
| Phished sign-in code                | See D4.                                                                                                                                                                                                                                                        |
| CSRF / cross-origin                 | Existing recovery `browser()` checks.                                                                                                                                                                                                                          |
| Shared terminal                     | Adoption clears the discovery cookie; sign-in and sign-out already clear all recovery and discovery cookies.                                                                                                                                                   |
| Logs and URLs                       | No code, email, proof or challenge ID in URLs, logs, events or public bodies; audit carries tenant and request ID only.                                                                                                                                        |
| Lost responses                      | Request ID frozen before I/O; owner adoption is idempotent on the same ID and inputs.                                                                                                                                                                          |

Rate limits and quotas are unchanged. Unscoped recovery spends the discovery
budget instead of the recovery budget; scoped fallback still spends the recovery
budget. Total codes an email can receive per hour stay 3 + 3, as today. Adoption
sends no mail, is bounded by one adoption per discovery proof and by the
existing 60/min per-IP broker limiter. Adopted rows are excluded from the
recovery mail budget queries (`origin='mail'` only), so an adoption does not
spend a later scoped delivery.

## Owner (onboarding-service) changes required

Yes. Identity owner changes, in its own PR, before HMS:

1. `customercontract`: optional `Purpose` on `DiscoveryRequest` and
   `DiscoveryStart` (`accounts`|`password_recovery`); new
   `PasswordRecoveryAdoption` with `Validate`; regenerated Zod exports
   (`PasswordRecoveryAdoptionContract`).
2. Schema (tesserix-k8s `onboarding_db.sql`, additive, append-only):
   `account_discovery_challenges.purpose TEXT NOT NULL DEFAULT 'accounts'`;
   `password_recovery_challenges.origin TEXT NOT NULL DEFAULT 'mail'`,
   `discovery_id UUID UNIQUE`, `code_hash` nullable only for
   `origin='discovery'`, `delivery_outcome` gains `not_sent` (discovery origin
   only); a CHECK tying the three together; the guard trigger covers the new
   immutable columns. Owner CI schema pin and sha256 updated.
3. Store: `AdoptPasswordRecovery`; budget queries filter `origin='mail'`.
4. Service: purpose-selected mail template in `StartAccountDiscovery`
   (`SendPasswordRecovery` keyed by the discovery ID); `AdoptPasswordRecovery`.
5. API route and `respondErr` mapping; owner design doc
   `docs/design/2026-11-19-helivanta-credential-recovery.md` updated.

HMS then bumps the owner pin (`go.mod` replace and
`@tesserix/onboarding-contracts`), which re-pins the access-review ledger.

## Not covered

- Resetting several accounts with one code (one adoption per proof, D3).
- Staff MFA reset, lockout unlock, owner/self recovery (unchanged).
- Any quota, expiry or attempt-count change.
- Hosted-login reset (still rejected).
- New user-visible copy beyond the strings listed for approval below.
- Native browser acceptance in production; hosted CI and live checks are
  rollout gates, not claims of this spec.

## Tests

Owner (hosted PostgreSQL CI): adoption success copies email/created/verified/
expires; idempotent same-ID retry; different-ID second adoption `404`; unverified,
expired, wrong-browser, purged discovery `404`; missing native account and
inactive scope `404`; audit failure `503` with nothing inserted; budget queries
ignore adopted rows; purpose selects the mail template; guard trigger refuses
mutation of `origin`/`discovery_id`; prepare/complete on an adopted challenge
behave as on a mailed one, including the baseline refusal.

HMS (`go test`): adopt handler for query string, Origin, media type, duplicate
fields, unknown fields, duplicate/missing discovery cookie, scoped with
`tenant_id` (`400`), unscoped without it (`400`), invalid/foreign auth request,
active command marker (`409`), owner `400/404/409/429/5xx`/redirect/oversize
mapping, recovery cookie set before I/O, discovery cookie cleared only on
success, no internal IDs in the body; discovery `purpose` forwarding and strict
decode; route allowlist, registry and `contractdocs -check`.

Shell (Vitest, `renderWithProviders`): unscoped "Forgot password?" href; unscoped
email → code → single account auto-adopts → ready; several → chooser → adopt;
none → empty wording; scoped page adopts a still-valid proof without showing the
email form; scoped adopt `404` shows the email form; password never stored or
retried. Playwright specs (`account-discovery`, `password-recovery`,
`password-recovery-native`) updated to the new path; run in hosted CI only.

## Rollout

1. tesserix-k8s schema change (additive) with live approval and bootstrap evidence.
2. onboarding-service PR, hosted CI, Kargo promotion, both replicas ready.
3. Helivanta PR (this issue): pin bump, route, shell, tests, contract docs,
   release-capability classification for the new route (baseline), updated
   account-recovery runbook.

Old HMS against the new owner is unaffected (purpose is optional). New HMS
against the old owner would fail adoption with `503`, so the owner deploys
first. Rolling HMS back restores the two-code flow; the owner changes are
additive and need no rollback. Acceptance: the native recovery spec exercises
the unscoped one-code path and the scoped finder path in hosted CI, and the
owner repeats step 11 of the production test.
