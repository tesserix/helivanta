# Story #2034 — licence revocation acceptance

Implementation: #2036 (`866547f8`, source-review follow-up `5fe030a6`).
Parent: #1989. Matrix: #2011 (RET01-12; supporting RET01-16/17/20).
This is the acceptance/evidence layer in this story's native GitHub stack.

## Reproduced behavior and correction

A retained effective revocation left licence status reporting in_force and the
retail-specific quote/sale predicate eligible. The general trading predicate
already excluded revocations. Migration 0081 and the status read now consult the
same revocation source under the established per-licence shared locks. The retail
predicate is bounded to 128 candidate declarations. Effective dates use the
outlet-local calendar. No completed stock, sale or review history is rewritten;
another independently eligible licence can still qualify.

## Evidence actually obtained

The regression failed before implementation. Actual PostgreSQL/race tests passed:
`TestRevokedRetailLicenceCannotAuthorizeStatusQuoteOrSale` and
`TestRetailLicenceCheckHoldsTheRevocationSourceLock`. The retained licence suite
passed in 34.253s. It exercises API status/quote/new-sale denial, unchanged physical
stock, alternate eligible licence and a held revocation source lock. Contractdocs,
canonical source review and focused Go vet checks passed in the implementation PR.
All #2036 hosted checks completed without failures (35 success, 7 skipped),
including its isolated capacity checks. Skips are not additional acceptance.

Reproduce these regressions with `go test -race ./internal/modules/pharmacy -run
'^(TestRevokedRetailLicenceCannotAuthorizeStatusQuoteOrSale|TestRetailLicenceCheckHoldsTheRevocationSourceLock)$' -count=1`
from backend with the isolated task container provider configured. This narrow
command is a reproduction instruction; the 34.253s result refers to the retained
larger licence suite, not a new execution of this exact selection in this docs PR.

## Remaining boundaries

Candidate migration approval/deployment, every consequential consumer cutoff,
suspension/resumption and approved state/premise/activity policy remain open.
This evidence does not certify professional authority or a general legal right
to operate. No implementation PR has been merged/deployed by this task.

Documentation-only follow-up: reviewed against the implementation and retained
local/hosted logs. No new application test was needed for this text change.


## Current scoped acceptance — local pass, merge pending

The [current command/native execution journal](revocation-20261205/README.md)
now supplies the previously missing source-command receipt, replay, changed
intent, wrong actor/tenant/outlet, stale account/credential, and audit/authority
failure evidence. Two actual bugs were reproduced and fixed: unaudited PUT
receipt replay and ignored expected-account drift. Real PostgreSQL/IAM/OpenFGA
Global API tests, core retail cutoff/race, wholesale/calendar/scope, vet,
contract/inventory, E2E type/lint and repeated native browser checks passed.

Source implementation #2036 is `380fc70e`; tested API/Global runtime is
`d89ddfea` with byte-identical changed handler/test sources. Reviewed before,
blocked-after and independently approved-alternate screenshots are attached.
All six scoped story criteria have local evidence. Exact-head hosted checks
remain required before merge and closure; no live migration, policy activation
or production deployment is claimed. Wider clinical/suspension/consumer domain
closure remains #2011/#169 and does not become complete with this slice.
