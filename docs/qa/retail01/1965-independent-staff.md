## Current acceptance — 5 December 2026

Scoped local cutoff/recovery acceptance is complete. [Final journal, steps,
commands and three screenshots](staff-cutoff-20261205/README.md) record the
reproduced receipt-audit defect/fix, pharmacy/supplier/hospital D3 regressions,
actual native response loss/process restart, membership and Staff/link cutoffs,
fresh independent review and reviewer-source revocation. Final fresh screenshot
repeat passed all nine stages (54.0s). #2039 implementation is b9f4d443; required
current-head hosted checks/merge remain pending. No production migration,
independently approved reviewer appointment or wider domain closure is claimed.

The earlier evidence and failed attempts below remain historical records; their
pending descriptions are superseded only for the scoped checks in the final journal.

---

# Story #1965 — independent Staff provisional-link acceptance

Implementation: #2039 (`34af50c2`, fixture correction `cd3b4481`, response
compatibility `e02e2ec6`). Parent #1989; matrix #2011 (RET01-05/06/14/20).
This is the acceptance/evidence layer in this story's native GitHub stack.

## Delivered boundary

The accepted sole-owner path extends from hospital Staff to exactly one
independent pharmacy OR supplier employer, with no hospital. The current owner
may prepare another person's account link; their own account and extra
employers/owners remain strict pending. The admitted link is version 2,
provisional_active in the view, with atomic IAM review notice, audit, link and
outbox. Another independent person must still review it. No operating or
clinical permission follows from this admission.

## Evidence actually obtained

`go test -race ./internal/bootstrap -run
'^(TestSoleOwnerIndependentEmployerLinkRetainsProvisionalReview|TestProvisionalLink)' -count=1`
passed against real IAM/Workforce/PostgreSQL/OpenFGA. Both independent employer
kinds, strict topology, replay/changed intent, notice, independent rejection and
existing hospital rules are covered. A separate notice-failure rollback passed
(17s). SDK 37 tests and governance inbox 7 tests passed; canonical generation,
contractdocs/check, source-review inventory and scoped checks passed.

`go test -race -v -failfast -timeout 35m ./internal/globalapi -run
'^TestPreEmploymentPersonReviewPreservesInactiveJoiner$' -count=1` passed locally
(1175.074s). The existing repository 35m budget was retained. A default 10m run
timed out, and an isolated child selection lacked preceding shared setup;
neither failed attempt was counted as passing acceptance.

CI exposed two historical fixture assumptions. IAM's exact migration count now
includes 0066; the Global API upgrade fixture defers Workforce 0126 until after
historical 0094. No historical production migration or assertion was removed.
CI then reproduced a self-review response regression (403 instead of existing
409). The early deny now uses the existing conflict mapping; its transactional
independence guard remains. The unchanged supplier command/recovery test passed
with race detector (17.437s), and both independent provisional employer cases
passed (30.138s). Go vet, source pins/inventory and 15 inventory-tool tests passed.

## Open acceptance

Native distinct-recipient invitation, password/MFA, reviewed Staff link and
first provisional independent reviewer bootstrap were subsequently exercised in
[the reviewer execution journal](reviewer-20261205/README.md). Independent
review of the reviewer appointment and wider cutoff/recovery remain open. Candidate migrations need
separate live approval. Source pinning is not runtime source-cutoff acceptance.

A later hosted Stocktake capacity regression returned 500 at its existing
10-second database deadline. Pharmacy sources in that Staff revision are
identical to #2036, whose capacity checks passed; no assertion, deadline or cache
was changed. The failure remains recorded while its workflow completes and a
retry can be requested. This docs follow-up does not declare all CI green.

Documentation-only: cross-checked implementation and retained logs. No new
application test was needed for this text change; no implementation was merged
or deployed by this task.

## Capacity follow-up

The exact isolated failing capacity test passed locally on `e02e2ec6`, with
unchanged code, assertions and limits (180.286s):
`HELIVANTA_STOCKTAKE_CAPACITY=1 go test -v -count=1 -timeout=15m
./internal/modules/pharmacy -run '^TestStocktakeCapacityAt10000Buckets$'`.
The 10,000-bucket snapshot took 1.16s, pagination p99 15.19ms, and all 500
adjustments posted in 1.125s with HTTP 200. The original hosted deadline failure
is retained. Once its sibling job completed, GitHub accepted the failed-job
retry; that retry is still running. This local result does not assert all hosted
checks passed and no deadline/assertion/cache was modified.
