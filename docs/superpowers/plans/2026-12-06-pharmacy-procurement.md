# Pharmacy 03 — dependent delivery and acceptance

Epic #1991; closure #2013; source baseline `64f07008`, 6 December 2026.
[Design](../specs/2026-12-06-pharmacy-procurement.md) ·
[Journey / tldraw](../../domain/pharmacy/demand-suppliers-procurement.md).

## Dependency sequence

Keep canonical stories and original acceptance; these layers decompose delivery,
not redefine completion. Each application layer contains owner persistence,
canonical schemas/generation, SDK, UI and meaningful tests for its claimed outcome.
Use native GitHub stacks with explicit predecessor PRs; rebase/update the next
layer after merging its dependency, then validate its actual new head.

| Layer | Canonical work               | Complete outcome / dependencies                                                                                                                                                                                         |
| ----- | ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A     | #1991 / #2013                | Editable tldraw, source review, technical contract/schema design, full acceptance matrix; no runtime claim                                                                                                              |
| B     | #1144                        | Reproducible demand evidence and reviewed policy UI/API; existing minimum warnings remain explicitly distinct from executable purchase suggestions                                                                      |
| C     | #1000                        | Eligible supplier/quote/rate comparison, exact units/terms/revisions and selection history; current relationship/medicine owners required                                                                               |
| D     | #1001                        | Requisition draft/submission/sanction, retained source lines and concurrent allocation; consumes B/C references without copying their masters                                                                           |
| E     | #1001 + existing order owner | Approved order realization, retail buyer scope evolution, line amendments/partial acceptance/backorders/cancellations and recovery; D before commitment                                                                 |
| F     | #490                         | Explicit first vendors, REST plus file profiles, mapped catalogues, signed durable document exchange, ASN and exception UI; E and receiving/finance owner contracts                                                     |
| G     | #1144                        | Full constraint-aware suggestions and draft creation using current stock/on-order, lead time, MOQ, expiry/storage, budget/credit; B–E integrated; optional auto-ordering remains separately gated within original scope |
| H     | #2013                        | Supported-model UI → Global API → owner → downstream receipts, adverse/restart evidence, qualified applicability and approved release observations                                                                      |

Do not merge an implementation whose exposed UI depends on an absent endpoint or
whose safe behavior requires an unmerged consumer. A documentation layer may merge
separately because it labels all proposed behavior. No broad admin grants, hidden
fixtures, feature-lock bypass or fabricated supplier responses establish acceptance.

## First development step

Candidate consumption-evidence vertical slice under #1144 adds the scoped read,
canonical Go/Zod models, exact historical aggregation and reporting-gated UI
described in the technical specification. Source contains real owner/Global API
tests, account/period/error recovery tests and a hosted built-browser scenario.
No release value or migration changes. This is recorded sales/returns/dispatch
evidence; complete policy, on-order/supplier inputs, suggestions and purchasing
remain in the dependency sequence. All full-domain matrix cases below stay
pending until their complete criterion, current revision and actual runtime
evidence are recorded; this slice cannot close them by itself.

Audit the current minimum-warning journey against #1144 before adding another
policy or suggestion resource. Preserve the observed stock time, exact issue units,
original-command recovery and account/outlet reset. Identify a complete bounded
behavior with its public test first, run red, implement, run green and keep all
purchase recommendations explicitly dependent on the missing procurement inputs.
Then build policy/evidence and supplier/quote slices in order above. Do not mistake
a read-only minimum difference for #1144 completion.

The user authorized supplier mocks on 6 December to unblock development under
#490. The [synthetic REST/CSV simulator](../../qa/pharmacy03-supplier-simulator.md)
is the test counterparty for that work, with reference acknowledgement, partial
allocation, duplicate/conflict and uncertain-response cases. It does not replace
the real UI/Global API, authorization, database, stock, receiving or finance owners.
Connect it to the approved-order workflow and extend it for catalogue/ASN/invoice/
return documents as those vertical integrations are built. Named vendor contracts
and credentials remain required for real-provider acceptance, not for continuing
synthetic development. Matrix cases retain their full owner and recovery criteria.

The [supplier transmission design](../specs/2026-12-06-supplier-transmission.md)
records the next owner bridge and its recovery/authority boundaries. Its current
draft shares canonical reference wire models between the simulator and Go sender
and tests actual cross-language JSON/CSV recovery. Persistent commands,
authorization, worker continuation and the UI remain required before that
vertical integration can merge or be described as usable procurement.

For Go/React/SQL changes load matching stack skills, risk-based-testing and the
affected backend/frontend standards. Read current release capability/runbook
before changing classification or testing enabled business surfaces. Regenerate
canonical inputs and `contractdocs` when routes/models/migrations/events change.

## Acceptance matrix

Every case starts **pending**. Code presence, a screenshot of the diagram, a passing
schema validator or a closed legacy issue does not change that state. Record PR,
exact source/runtime tuple, actual UI/API/persisted outcome and consumer receipt.

| Case   | Scenario / required evidence                                                                              | Owner story   |
| ------ | --------------------------------------------------------------------------------------------------------- | ------------- |
| P03-01 | Configured minimum, measured available stock and unit/time shown through actual UI/Global API             | #1144         |
| P03-02 | No minimum versus zero minimum, zero consumption versus missing source remain distinct                    | #1144         |
| P03-03 | Policy/window/lead-time/safety/min-max provenance reproduces the suggestion                               | #1144         |
| P03-04 | Unsafe/expired/quarantined/held units and current outgoing reservations excluded once                     | #1144         |
| P03-05 | Eligible incoming commitments reduce need; cancelled/stale/unacknowledged commitments explicit            | #1144 / #1001 |
| P03-06 | Pack/MOQ rounding, boundary/overflow, storage/spend/expiry constraint refusal                             | #1144         |
| P03-07 | Missing/stale stock, consumption, supplier, credit or policy suspends executable recommendation           | #1144         |
| P03-08 | Equivalent item/unit/tax/currency quote comparison; ambiguous pack cannot be selected                     | #1000         |
| P03-09 | Quote/rate validity against intended purchase date; revised terms require confirmation                    | #1000         |
| P03-10 | Retained selection/reason, date/item/serial/requisition filters and rate-contract report fields reconcile | #1000         |
| P03-11 | Department/outlet/source requisition and partial-realization quantities conserved                         | #1001         |
| P03-12 | Approval threshold/current actor/separation; revoked or stale policy cannot sanction                      | #1001         |
| P03-13 | Concurrent runs and allocations create no repeated commitment                                             | #1144 / #1001 |
| P03-14 | Independent retail buyer is explicitly supported; hospital scope cannot be forged/borrowed                | #1001         |
| P03-15 | Identical retry returns original; changed intent conflicts and original persisted state remains           | #1001         |
| P03-16 | Response lost after commit, restart then original receipt/history recovered                               | #1001         |
| P03-17 | Partial accept/backorder/amendment/cancel after dispatch preserves line conservation and approvals        | #1001         |
| P03-18 | Ordered/received/outstanding, PO/sanction/GRN/invoice dates and reports reconcile with owners             | #1001         |
| P03-19 | Same-tenant wrong outlet/premise, foreign tenant, revoked Staff/role denied without disclosure            | all           |
| P03-20 | Authorization, audit or required owner dependency outage denies safely; recovery visible                  | all           |
| P03-21 | Real named UI, loading/empty/failed/stale/unknown/recovered, account switch, keyboard/focus/mobile        | all           |
| P03-22 | Explicit supported retail/chain/hospital/public profiles and current qualified India applicability        | #2013         |
| P03-23 | REST and file supplier profiles: reviewed SKU mapping, schema/signature/timestamp and identity            | #490          |
| P03-24 | Duplicate/changed/reordered inbound document and manual/electronic race do not duplicate effects          | #490          |
| P03-25 | ASN partial/short/damaged/expired/cold-chain declaration → actual quarantined/rejected receipt            | #490          |
| P03-26 | Three-way match exception, invoice amount/tax/price, return/credit and no automatic payment               | #490          |
| P03-27 | Supplier outage, durable retry, DLQ/replay, restart and acknowledgement reconciliation                    | #490          |
| P03-28 | Auto-order default off; full opt-in allowlist/caps/threshold/revocation/dedup before optional activation  | #1144         |
| P03-29 | Licensed medicine versions/current supplier/premise authority rechecked at commitment                     | all           |
| P03-30 | Exact merged source checks, running release/classification, owner and consumer outcomes linked            | #2013         |

## Validation and merge gates

User requested continued localhost acceptance and committing/pushing/merging.
Reuse the existing localhost system when available; identify its actual running
revision before claiming it tests a new commit. Current repository instructions
still require focused hosted checks and protected checks before merge. Do not
start Colima, replace a shared runtime, migrate production or activate policy
to get a passing test. Preserve unrelated worktree changes and synthetic audit
history. Local authorization does not grant real supplier/financial actions.

Available focused baseline: `.github/workflows/low-stock.yml` covers owner/race,
Global API, 10,000-product capacity, SDK/UI/type/build and built-browser journeys;
extend only as new behavior needs. Procurement/order/adapter layers need equivalent
owner and actual consumer checks for their changed boundaries. Inspect job logs
and cache restoration before attributing failures. TDD red must fail for the
intended behavior, not missing infrastructure.

Documentation layer: validate relative links, formatting/diff, Mermaid/schema
terminology against actual source and visually inspect the tldraw result. No
application tests are invented for prose. Do not mark pending matrix rows passed.

Before each merge: inspect diff, required current-head checks and unresolved
reviews/dependencies; verify repository remains public. Never bypass protected
checks. Final acceptance additionally records release/flags, qualified decisions,
runtime revision, actual persistence/audit reconciliation, downstream acknowledgments
and unexecuted cases. Full goal remains open until the entire requested outcome
is evidenced.
