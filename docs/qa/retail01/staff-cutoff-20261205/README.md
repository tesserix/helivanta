# Story #1965 — independent Staff cutoff and receipt recovery

Workforce owns Staff, immutable account links, decisions and receipts; IAM owns
membership and current governance sources. Pharmacy owns the employer and outlet.
Canonical input remains `contracts/workforce-independent-identity.json`, with the
accepted sole-owner D3 policy in ADR-0044. No new route, schema, permission,
migration or clinical policy was added in this follow-up. Consulted the independent
identity/Workforce, HTTP, Global API, integration and schema contracts, review gates,
backend standards and organization access model. Original implementation candidate
migrations still require separate live authorization.

Hazard: a retained private decision could be replayed without its required audit,
or stale Staff/membership/link facts could admit a new action. Current source and
exact employer checks fail closed. Corrections preserve original actor, intent and
history. IAM/Workforce access owners review this nonclinical boundary; no account
link or reviewer appointment grants dispensing/professional authority.

## Reproduced defect and correction

`TestSoleOwnerIndependentEmployerLinkRetainsProvisionalReview/pharmacy/extra=`
reproduced the original early decision replay returning **200 with the private
receipt** while its required read-audit trigger failed (expected existing 500).
GET already refused. The early PUT recovery now compares immutable input and
requires `loginLinkReadAudit` in the same guarded transaction before disclosure.
A restored audit path returns the exact original receipt. Existing authority,
actor binding, topology, supplier/hospital behavior and error mapping remain.

The focused seven-topology real PostgreSQL/IAM/OpenFGA race run passed (39.838s).
Expanded exact-employer/revocation/current-Staff source tests passed (100.065s).
Both independent employer kinds prove current source use before Staff inactivation,
automatic link revocation, callback refusal and no revival after reactivation.
The original receipt survives these changes. Implementation branch's own pharmacy,
supplier and existing hospital D3 regression run passed (88.198s).

Scoped vet, contractdocs check, inventory generation/check and 15 inventory-tool
tests passed. Twelve existing review rows/24 source hashes were rechecked without
broadening classifications or dropping outstanding runtime/release obligations.
Consolidation remains 1,382 surfaces/1,218 unclassified; implementation-only branch
has 1,381/1,218 because readiness is a separate layer. Typecheck/lint/format and
secret scan results are recorded with the actual commands in validation-results.

## Native localhost acceptance

Uses previously established separate native owner/reviewer sessions and synthetic
TEST Staff/account records in an independent pharmacy. This is not a new signup,
fresh third-person sign-in or hospital-owned native acceptance claim. No external
evidence-provider overlay, seeded broad grant or production service is used.
The temporary exact-pharmacy reviewer source is explicitly `provisional_active`
under accepted owner governance; it is not an independently approved appointment.

Runtime API/Global API is `3296f6ef325a0e5eb34b55103f12d94d51ff92dd`; shell remains
`b2aa2d59`, identity owner `a9a377b7`. Implementation #2039 source is
`b9f4d4436560be961cd27e968f485fef747c5786`; changed handler and Go tests are identical.
Test-only follow-ups do not imply another application revision.

The native command response is actually dropped after owner processing through a
browser route; the client sees an unknown outcome. Only the task-owned API and
Global API containers are restarted, with the database and identity state retained.
A new browser context recovers the original actor-bound receipt; identical PUT
replays exactly and changed intent conflicts. This proves process restart plus
receipt persistence, not a production failover or identity-provider restart.

Membership removal refuses a new account link while completed-command recovery
remains available. Ordinary-only membership recovery does not revive the old link.
A fresh sole-owner provisional link is revoked atomically when Staff is inactivated;
reactivation leaves it revoked. A new current Staff basis is independently reviewed
by the distinct reviewer. Ending the temporary reviewer source denies that same
session's GET/PUT receipt recovery without disclosing the private reason.

## Failed attempts and recovery

- First native run passed actual response loss/process restart, original recovery,
  membership removal and ordinary recovery, then failed because the test expected
  immediate new-link eligibility after IAM returned 202. The same retained proposal
  later returned 201, with no identity, role or source reset. Added a bounded wait
  for the accepted membership projection, retaining the original UUID and input.
- A resumed run completed the remaining lifecycle/review/source-cutoff steps
  (1 passed/15.0s runner). It does not count as a fresh whole-journey run.
- The first fresh repeat exposed the analogous reviewer routing projection wait:
  the accepted 202 appointment was not immediately routable (403). The harness now
  waits for actual source admission with the same saved grant. This is an explicit
  pending state; no permission or timeout/assertion was weakened to fabricate access.
- A diagnostic script initially could not resolve Playwright through the private
  symlink. An explicit repository module path fixed that tooling invocation; it
  made no business mutation before the corrected probe.

The step ledger retains these failures and later actual observations. Completed
private fixtures are archived; incomplete fixtures keep their original IDs and
intent. Credentials, sessions and MFA material stay in private `.local-qa` and are
never committed or included in screenshots.

## Reproduction prerequisites

Run from the repository root with the private reviewer fixture and retained owner/
reviewer browser states from the earlier acceptance. Execute:

`pnpm exec playwright test --config e2e/playwright.local-staff-cutoff.config.ts --reporter list,json`.

The authorized task-local orchestrator watches the fresh nonce in
`.local-qa/retail01-staff-restart-request.json`, restarts only
`helivanta-local-api-1` and `helivanta-local-global-api-1`, verifies startup, then
writes the same nonce to `.local-qa/retail01-staff-restart-complete.json`. The test
requires this acknowledgement and authenticated upstream readiness before recovery;
it will fail rather than infer a restart. These files contain no credentials.

Required current-head hosted checks still control merge. No production migration,
release activation or clinical/professional authority is established. Domain 01
and original hospital-owned/native wider consumer gates remain #2011/#1989/#169.

## Final native result and screenshots

- Second resumed run: **1 passed /48.6s runner**; the completed original IDs were
  archived privately before the next independent run.
- Full fresh-command journey: **1 passed /49.4s runner**, including actual API/
  Global restart and both pending IAM-source projections.
- Settled screenshot repeat with fresh commands: **1 passed /54.0s runner**.
  Screenshot review first caught account-name fetch placeholders; the harness now
  waits for the actual named link before capture. All three final images were
  visually reviewed and show settled synthetic content with no credentials.
- All nine native stages executed on the final repeat; none were skipped or retried
  by Playwright. Explicit same-command pending-source polls do not create a second
  business intent. The stage ledger retains earlier failed attempts.
- Final ordinary Staff membership and a separately reviewed new link remain as
  intended. Prior links/decisions stay retained. Every temporary QA reviewer grant
  from completed runs was explicitly revoked through owner APIs; same-session
  receipt recovery was then refused. No tenant-admin role was granted.
- Completed test-owned PostgreSQL/FGA/NATS containers were stopped from their
  recorded creation IDs; task-local app services remain running and healthy.

| Observation                                                 | Image                                                                   |
| ----------------------------------------------------------- | ----------------------------------------------------------------------- |
| Current independently reviewed named account                | [Before](screenshots/01-current-reviewed-link.png)                      |
| Staff inactivation; revoked links retained                  | [Inactive](screenshots/02-inactive-staff-retains-revoked-links.png)     |
| Fresh reviewed link after reactivation; old history remains | [Restored](screenshots/03-fresh-reviewed-link-old-history-retained.png) |

[Step ledger](steps.json) · [Commands and actual results](validation-results.json).
Scoped local #1965 cutoff/recovery acceptance is complete; current-head hosted
checks and merge remain pending. This does not complete the wider domain matrix,
independent appointment approval, professional authority or production deployment.

The native runner/config are included in this acceptance PR. Retained native-account
setup prerequisites are linked at [consolidated 012c61a6](https://github.com/tesserix/helivanta/tree/012c61a684c3dc6086ccdbe318c8849fdd1e9990/e2e/local-qa).
