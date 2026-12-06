# Medicine template owner commands — draft acceptance

Epic #1990, story #988, native stack #2081, PR #2085. The source owner is
PharmaConnect at verified tenant/pharmacy/outlet scope. Inputs and receipts are
canonical `contracts/pharmacy.json`, generated to Go and browser Zod. Business
clients use the Global API; no direct client-to-product integration is added.

## Observed red

Run 47594671831, job 145908766129, head 516ceac1: all four owner cases
failed at the actual HTTP boundary with 404 (expected 200 for creation/recovery
or 503 for unavailable canonical generic source). Logs inspected; this was
missing implementation, not a cache or compiler failure.

## Implemented command boundary, acceptance pending

- PUT `O/catalogue/templates/{template}/revisions/{command}` normalizes and
  validates the existing strict 64 KiB input; both path IDs must be UUIDv7.
- Route catalogue permission plus the current exact-outlet editor grant is
  rechecked/locked in the guarded owner transaction. Readers recover receipts;
  sibling/foreign outlets and tenants do not gain access. Existing grants are
  administrative configuration authority, not professional/clinical approval.
- A scoped template lock serializes versions. The command identity, original
  actor and normalized request digest are immutable. Identical delivery recovers
  the original receipt before current item/source validation; changed content,
  actor or expected version conflicts.
- New commands lock exact active local item/version/unit references. Adopted
  items retain their current published source guard. Generic lines resolve exact
  canonical formulation/version facts without adopting or selecting a brand.
  Publication exclusion belongs to the owner command through commit.
- Migration 0082 stores immutable receipts, source snapshots and actor evidence,
  with tenant/outlet forced RLS, uniqueness, bounds, identity checks and audit
  insertion in the same transaction. No live migration was executed.
- New routes remain unclassified in the Staff source ledger. The 18 existing
  reviewed surfaces with catalogue/module source pins were checked against the
  additive two-route/migration diff; their authority and remaining obligations
  are unchanged. No new operating or clinical acceptance is inferred.

## Verification

Locally ran gofmt, canonical pharmacy generation/check, contractdocs generation
and check, Staff inventory generation/check, and git diff --check. No local
behavioral tests, builds, apps, databases or containers. Hosted owner, source,
contract and protected tests for the implementation commit are required next.

The four current owner tests cover recovery after withdrawal, current scope and
actor/content/version conflicts, concurrent identical commands, and fail-closed
unavailable generic sources. Further source-backed owner composition, audit
rollback/immutability checks, effective history/list UX, source-authority review
and browser/Global API journeys remain required; these tests alone do not prove
complete template delivery. Administrative requested state `active` confers no
review/publication, clinical, stock reservation, supply or substitution authority.
No orders/indents are changed and no patient/stay data is copied into templates.
The full stories/epic remain open, including licensed data/qualified review and
the unresolved discount-precedence decision.

## Hosted regression diagnosis and correction

At `df806fd0`, focused run 47616804151 / job 145978680694 passed
three owner cases and failed the concurrent-command persisted count (expected
1, observed 0). All four actual requests returned 200. The count used only a
tenant frame; forced outlet RLS correctly hid it. Use the existing `catalogueTx`
fixture with the original editor and exact pharmacy/outlet for persistence proof.

The same migration omitted the restricted operating-choice and hospital-choice
policies required on every pharmacy tenant table. Full hosted tests rejected
`pharmacy_operating_choice_support()` and the hospital integrity checks. Add
the four existing restrictive policies and extend the reviewed seals only after
checking their predecessor definitions, including the source-recovery seal.
Retain the pre-existing tamper/restoration and reorder tests in focused CI.

Hosted web job 145978682168 failed canonical release validation because the two
new template routes were unclassified. Both are now explicitly `unreleased` in
the canonical input and regenerated manifest; no availability is activated.
Actual logs confirm successful Node and Go cache restoration. No cache changes,
assertion weakening or production changes were used. Local validation is limited
to generation/check, gofmt and diff checking; corrected hosted results are pending.

## Corrected owner and integrity evidence

At rebased head `2db585f3`, run 47634034094 / job 146032954464 passed
all four owner cases plus the existing reorder concurrency/history test and
hospital integrity tamper/restoration matrix. Actual logs and successful Go
cache restoration were inspected. Pack-selection, contract and full catalogue
source jobs also passed; broader protected checks were still pending.

Contractdocs generation and `-check` succeeded in job 146032954544, then the
committed-output comparison found only migration 0082's changed SQL checksum.
The generated `inventory.json` was copied from that run's artifact
15980584833 (medicine-contractdocs-e37e5247d330cea38d02e11d3cdbff63a95630a0),
then the dependent Staff inventory regenerated and checked. No generated hash
was manually calculated or substituted. This metadata correction needs its
own current-head checks; earlier green does not prove later revisions.

## Calendar guard regression — test-first, not yet accepted

The specification requires an actual outlet calendar date and refusal of new
backdated revisions. The current command validates calendar syntax only. The
new HTTP regression pins the existing module clock to 2026-12-06 20:00 UTC,
when the seeded Asia/Kolkata outlet is already on December 7. It requires a
December 6 command to return 400 with no revision or insertion audit, permits
December 7, and recovers that exact committed result after advancing the clock
while refusing a new backdated command. This administrative history protection
confers no publication, dispensing or professional authority. The owner requested immediate merge/deployment and CI monitoring afterward.
The fix now compares new revisions against outletLocalDate inside the guarded
command, after original-command recovery and before any new insert. The pending
red run was not awaited; no local test/runtime was run and hosted acceptance
remains required.

## Bounded retained revision history

The owner now has an unreleased history route returning original canonical
receipts, with a 10-row maximum and indexed persisted-time/ID continuation.
Current outlet authorization is held for the read; the existing shared
ResourceListRoute binds every cursor to actor and all path/query scope.
Tests cover exact two-page receipts after withdrawal, separate templates,
wrong scope/actor cursors, foreign/sibling/permission denials, unknown templates,
limit overflow and grant revocation before continuation.

Following the owner's immediate-merge instruction, no hosted red or green was
awaited and no local behavioral test/build/runtime was run. Gofmt, release
manifest generation, Staff source re-review/inventory generation/check and diff
checks ran. Release `--check` correctly rejected the still-stale registered
contract inventory for the new route; hosted contractdocs generation/check and
artifact reconciliation remain pending, along with actual owner/static checks.
Twenty-one existing catalogue.go pins were rechecked against the single
additive route; the new surface remains unclassified. No runtime authority or
complete template/domain acceptance is asserted.

## Account-bound template client

The SDK now records explicit retained command IDs, recovers original receipts
and reads bounded original history through the same-origin Global API. It uses
the canonical generated input/receipt schemas and current account preconditions,
normalizes only selected UUID identity fields and verifies every acknowledged
intent field, outlet/template/command, expected version and original writer.
A reader may recover another writer's authorized receipt. Unknown outcomes are
returned without automatic mutation retries or command-ID replacement.

Twenty initial SDK cases passed. Two additional product/generic cases reproduced
false receipt rejection when Go emits null unused variant fields; normalization
now treats allowed null/absent unused references equivalently. All 22 SDK cases
plus the existing 20 contract cases pass. API generator/typecheck, an additional
tsc --noEmit, scoped ESLint, formatting and diff checks passed. These hermetic
local checks used Node 26; hosted Node 24 and actual Global API acceptance remain
separate. The initial SDK test setup failed on shared-workspace symlink resolution;
an isolated frozen install without dependency scripts fixed that environment,
then the intended missing-module red was observed before implementation.

The SDK exposed a missing server account assertion: the general Pharmacy scope
checks expected tenant but not subject. Only template routes now additionally
reject supplied wrong/empty/repeated/comma-joined expected subjects before any
owner read/effect, retaining existing no-header callers. A new real owner HTTP
case covers all three route forms and checks that refused commands retain only
the original revision; execution is pending hosted validation. No authorization
is inferred from headers. Publication, effective-policy/list UI, qualified
source/operating review and full domain acceptance remain open and unreleased.

## Bounded discovery and same-transaction projection

The server and client now discover latest requested configurations without
manual UUID entry. Migration 0083 derives one latest-version pointer per template
from immutable receipts and maintains it through the source insert trigger, so
older writers and audit/projection failures remain atomic. Cursor anchors retain
original creation time/ID while replies return latest original receipts.

44 SDK/contract cases and SDK tsc --noEmit passed. Added real owner cases for
stable paging under an intervening edit, scope/limit/cursor denial, immutable
pointers, populated production-owner upgrade/idempotence, transient policy
removal and synthetic projection-failure rollback/retry. These PostgreSQL cases
are not executed locally; current-main hosted execution is pending. Generation,
source-pin review and diff evidence is recorded at commit. Existing registered
inventory is already awaiting hosted generation for history; the new route and
migration require a fresh generated inventory as well. No list performance,
clinical authority, publication or full-domain acceptance is claimed.

Generated history inventory reconciliation: inspected job 146042140347; generator
and check succeeded, followed by the expected committed-output comparison.
Downloaded artifact 15983427755 from run 47636917259 and copied its canonical
inventory/README (no manual hash or route construction). Dependent Staff
inventory regeneration/check passes at 1386 surfaces/1222 unclassified. Release
--check now names only the new collection route as unregistered. The collection
route and migration 0083 still need current-main generated artifacts; this is
not a final registry-parity or owner-behavior pass. The new migration tests also
require rejection of preexisting source-policy drift without creating the head
table or any backfill grant.

## Original requirement descriptions

The retained-description endpoint/SDK now supplies readable evidence from the
original command's stored sources, without reloading changed current items.
The two canonical generated output models minimize display facts and retain
exact requirement identity/versions/quantity/issue unit. Prices, private licence
fields and staff/contact fields are excluded. Generic strength/denominator
strings are retained literally; no brand or dose conversion is inferred.

Seven SDK cases first failed on the absent reader, then all 51 SDK/contract
cases passed with implementation. Scoped ESLint and SDK tsc --noEmit passed.
Added owner HTTP evidence for original labels after later withdrawal, scope and
revocation denial, plus pure Go source projection cases for data minimization,
exact generic precision/denominator and version/malformed-source refusal. Those
Go cases are pending hosted execution. No local applications, databases,
containers or application builds were started. Current main native diagnostics
and signed-image publication remain separately monitored.

Inspected contractdocs job 146054381323: generation/check succeeded and the
committed-output comparison found the new discovery/migration metadata. Copied
its generated inventory/README from artifact 15984371611, run 47640760226.
Dependent inventory generation/check now reports 1387 surfaces/1223 unclassified.
The new source route/output models still need current-head generated inventory;
no final registry or backend acceptance is claimed. Existing source pins were
rechecked against append-only read DTOs and one additional unreleased read route.
This is not full template UI, clinical/operating review or domain completion.
