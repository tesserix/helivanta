# Durable catalogue validation

Domain02 #619/#2012 continues through all-row matching, qualified classification,
commercial/unit normalization, sign-off, atomic row effects and reconciliation.
This specification refines the bulk-import design; a prepared manifest never
stands in for that completed workflow or licensed/qualified content acceptance.

## Owners, hazard and staged delivery

Pharmacy owns the private retained preview, validation identity, row outcomes,
review/sign-off and effect receipts. Drug Master owns published medicine/pack
identity and source versions. IAM and Workforce/professional owners retain current
account, outlet and reviewer authority. Raw source values never become global
medicine facts, and preparation cannot grant professional authority.

Wrong source versions or missing rows can produce wrong medicine/stock identity.
Preserve every original row, including duplicate codes, bind exact immutable
preview/source fingerprints, and require complete accounting before sign-off.
A current qualified review gate remains mandatory before consequential effects.
Unknown source, policy or authority refuses unsafe work rather than returning a
fabricated zero or successful validation.

The first implementation is only the immutable validation preparation command.
It remains compiled-unreleased until the complete processing and UI boundary is
ready. It schedules no worker and returns201, never a queued202. Its immutable
receipt says `prepared`, total retained rows and zero initial processing counts.
Original receipt recovery does not claim current processing progress. A separate
current progress resource will account for actual appended outcomes.

## Preparation command

Global API → Pharmacy:
`PUT /v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/validations/:validation`
accepts a UUIDv7 command identity and exactly `{preview_version,expected_version}`.
Versions use safe-integer bounds; null, duplicate, missing/unknown fields, floats,
invalid UTF-8 and selectors are refused. Server derives tenant, exact outlet,
original preview actor, row count, fingerprints and timestamp. Require current
Catalogue Editor permission, exact outlet grant and original preview actor;
when a preview uses a mapping profile, retain its current source-profile read
check. Other tenants/outlets/actors cannot observe the command.

Lock the original command, recover its identical original receipt before checking
current source/latest-version state, then admit a new command only against the
current available source generation, latest preview and current mapping revision.
Concurrent new commands at one expected validation version have one winner.
Changed body/parent under an existing identity conflicts409. `GET` on the same
resource recovers the original immutable receipt with current read/outlet/actor
admission and attributable read audit. Audit failure rolls back or refuses
receipt disclosure. A later preview/source withdrawal does not erase history.

The receipt composes canonical `CatalogueImportValidationInput`, retains exact
preview/upload fingerprints and original row count, and creates no per-row
outcome, proposal, product, stock, financial entry or outbox job. Add migration0088
with append-only forced tenant/outlet/actor RLS and existing purpose-seal checks;
do not alter earlier migrations. Preparation alone cannot be labelled complete.
Production migration approval is separate from development of this candidate.

## Complete processing requirements retained

Process every row in bounded resumable chunks, with stable command/effect IDs and
explicit pending/progress/unavailable/invalidated states. Current request-authorized
chunks avoid broadening the evidence scanner's deliberately narrow database role.
Closing the browser may pause further requests; accepted receipts survive restart.
Do not imply autonomous processing without a durable authorized job implementation.
A chunk is accepted only with its actual results committed. Lost response recovers
that original chunk before another write; cancellation cannot establish rollback.

Use validated GTIN first, then exact complete structured identity, then fuzzy
human-review candidates. Truncation or multiple matches never establish uniqueness.
A GTIN/pack-unit conflict remains held. Preserve exact owner product/formulation
and publication-source versions. Batch publication changes require revalidation
before sign-off; do not authorize future effects from old lookup snapshots.

Retain distinct non-drug and tenant-private paths; never invent molecules to fit
an unsupported item. Commercial values use exact reviewed units/currency and
owner policy. Every mandatory classification concern requires current qualified
review. Sign-off binds file/sheet/mapping, normalized inputs, exact owner sources,
row dispositions and decisions; changing material invalidates it. All rows must
be counted exactly once as matched/review-held/rejected/accepted as appropriate.
After the whole-batch gate, each accepted row and its receipt/audit/event commit
atomically through the owner command. Retry eligible failed rows only and retain
prior successful history. No import writes opening stock or clinical/financial data.

## Manufacturer evidence and v3 recovery

The candidate `manufacturer` mapping target preserves the original source cell.
It does not equate marketing organisations, manufacturer aliases or site licences.
Only case and surrounding whitespace are ignored when comparing provided text
with the published owner's manufacturer. Complete structured identity requires
explicit manufacturer, brand, single-ingredient generic, form, strength, pack size
and issue unit. Missing manufacturer or generic evidence cannot establish that
match; conflicting manufacturer evidence holds a GTIN or deliberate proposal too.
Exact GTIN and explicit proposals retain the existing provided-evidence rules
rather than requiring every structured field. No clinical or classification
approval follows a match.

Current processing advances to `catalogue-identity-v3`. Read contracts retain v1,
v2 and v3; unknown future algorithms remain rejected. The guarded forward
migration0090 changes only the snapshot version predicate, retains its other
expressions and same-algorithm SQL guard, and uses5s lock/60s statement timeouts.
Both earlier algorithms retain their original receipts and provenance; progress
reports changed input and fresh work needs a new v3 validation. Neither this
change nor the mapping choice activates identity validation or supplies the
unfinished qualified review, licensed content, effect/reconciliation or full
separate non-drug/private paths.

## Acceptance

First prove missing preparation behavior on a hosted real owner fixture. Then
verify replay, changed identity/body, competing versions, original actor/scope,
source/mapping withdrawal, later-preview recovery, strict input and audit rollback.
Inspect forced RLS, immutable SQL and purpose-seal regressions on real Postgres.
Canonical Go/Zod and route/release references must agree; no local runtime/build.

Before releasing the complete workflow, cover40 accepted/3 invalid rows, duplicates,
GTIN-pack conflicts, source/authority changes, all classification/non-drug/private
paths, qualified sign-off, uncertain row commit/restart/reconciliation, actual
5000-row five/ten-minute budgets, and both pharmacy operating models through the
built UI and Global API. Licensed/current provider, qualified reviewer and real
customer automatch evidence remain separate unfulfilled gates.
