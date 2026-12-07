# Resumable all-row processing

Continuation of the [validation design](../specs/2026-12-07-catalogue-validation.md)
and the complete Domain02 #619/#2012 workflow. Prepared manifests and bounded identity processing are implemented on the
development candidate. Hosted owner run47861627962 passed the101-row flow and
adverse/SQL controls. SDK/UI orchestration, full normalization/classification,
qualified review and consequences remain unfinished. Do not substitute identity results for
commercial/unit validation, classification, qualified review, sign-off or commit.

## Verified prerequisite

Drug Master's `CatalogueSnapshotSource.WithCatalogueSnapshot` accepts0–100 searches
and holds the publication lock on one retained app-role source frame through its
consumer callback. Zero queries obtains a source stamp. No published feed is
unavailable, not an empty successful catalogue. Nested current-product guards use
the callback context and reuse that source connection; the consumer's own commit
remains a separate ordinary tenant transaction and needs its own pool capacity.

Source stamp is canonical `stockproduct.CatalogueSnapshot`: published release count,
last sequence, India effective date and SHA256 of UTF-8
`drugmaster-catalogue-v1|{last_sequence}|{published_releases}|{effective_date}`.
The SQL publication guard assigns sequence only at publication; published releases
cannot be removed or rewritten. The date comes from the same transaction's
`now() AT TIME ZONE 'Asia/Kolkata'` as catalogue queries. Both publication and
midnight effective-date changes invalidate a processing generation. This proves
published-source consistency, not current legal licence/professional acceptance.

## Implemented identity endpoints and remaining artifacts

Keep the following compiled-unreleased with the existing manifest routes until
the complete workflow is accepted. All requests enter through Global API.

- `PUT .../validations/:validation/chunks/:command`: UUIDv7 key, strict body
  `{expected_offset}`. Current Catalogue Editor plus read permission, exact outlet
  and original actor admission. Produce the next at most100 retained rows in source
  order; no client-selected rows, limit or claimed source versions. Original command
  recovery precedes current source/progress checks after current authorization.
- `GET` at the same chunk path: current read/outlet/actor admission and an audited
  immutable original receipt, including bounded row outcomes. No live source lookup
  is required to recover historical evidence.
- `GET .../validations/:validation/progress`: current counts derived from committed
  chunks, with explicit prepared/processing/review_required/source_changed/
  input_changed/empty states. Processing completion is not import readiness.
- Cursor-paginated `GET .../validations/:validation/rows`: max100, ascending source
  position, bound to this actor/outlet/validation. Preserve actual sparse source rows.

Use a new canonical validation-processing contract and shared emitter. Reference
existing canonical preview concerns/issues and `stockproduct.CatalogueProduct` and
`CatalogueSnapshot`; do not copy their wire definitions. Row outcomes contain row
identity/hash, match method, primary status, original/new concerns, optional exact
owner source and at most20 candidate version IDs with explicit truncation. Do not
copy raw source cells into each outcome or confuse unattempted lookup with no match.

## Command and concurrency

1. Scoped read binds the original manifest/preview and next100 retained rows. Decode
   strict input; authorize both current write and read before returning source-rich
   receipts or querying Drug Master. Check for the original chunk first.
2. Read current row proposals and compute a bounded ordered fingerprint of every
   preview row's latest proposal version. Their writes already serialize on the
   Pharmacy source-state row. First chunk freezes this proposal-root fingerprint;
   later changes require a new validation, rather than mixing proposal generations.
3. Prepare at most one search per row, using GTIN or supported similar/prefix name
   search. Resolve all searches under one source snapshot. Revalidate applicable
   proposed version IDs through nested `WithCatalogueProducts` on that same frame;
   source unavailable is503, not an empty match. Recalled/ineligible proposals are
   held for review. Never let a proposal silently override conflicting valid GTIN.
4. Refresh current session/read/write admission after source I/O. In the consumer
   tenant transaction: command advisory lock; original receipt recovery again;
   manifest row lock; current source/preview/mapping and latest manifest checks;
   expected offset and full proposal fingerprint recheck; same first-chunk source
   snapshot and validator version. Persist receipt/outcomes/audit atomically. Keep
   source publication held through this commit. A failed outer source transaction
   after a consumer commit is uncertain; recover the original receipt before retry.
5. Counts are derived from immutable records. Competing keys at the same offset
   have one winner. Same-key racers recover one receipt. No skipped/duplicate rows,
   fabricated progress, product/stock writes, module events or accepted empty job.

## Matching and remaining review

Validate current retained inputs without rewriting old previews. Invalid GTIN does
not fall through to a different medicine. Exact GTIN must agree with supplied pack
and units. Without it, auto-match only a unique complete structured identity; form,
strength/composition, pack and issue unit must agree. Truncated/ambiguous/fuzzy or
unsupported compound descriptions remain human-review candidates. Preserve all
raw concerns and original parser issues; a row proposal alone does not erase them.

Keep explicit non-drug and tenant-private paths. Identity counts are mutually
exclusive matched/review-held/invalid totals; source/classification/commercial
approval is independent. Final processing state is review_required, never ready.
Qualified review and final sign-off must bind normalized commercial/unit inputs,
source versions, row/proposal fingerprints and all decisions before owner commands
can apply attributable effects. Current local SKU concurrency/alias conflicts and
all financial/classification obligations remain part of that later gate.

## SQL invariants and tests

Expand the still-unapproved/unapplied0088 candidate, not earlier production
migrations, with append-only forced-RLS chunk and row tables. Bind canonical request
hash, exact preview/manifest/row provenance, actor, source/proposal fingerprints,
validator version and exact offsets. Limit one chunk to100 outcomes/4MiB. Parent
manifest/source locks serialize new commands. Row admission must share the chunk's
transaction ID. Deferred completion must prove the exact expected source-row window,
unique rows, row snapshot equality and matched/review/invalid header counts before
commit. Later inserts cannot extend an already committed chunk. Preserve existing
purpose/hospital integrity seals, audits and the scanner's narrow worker grants.

First integration regression is `TestCatalogueImportValidationProcessesEveryRowAcrossRecoveredBoundedChunks`:
101 synthetic rows,100 identity matches and one invalid GTIN; two chunks, original
recovery, stale offset rejection, complete paginated accounting, foreign denial and
zero product/events. Repeated synthetic packs test accounting only, not acceptance
of duplicate business identities. Add source/proposal/authority changes, audit
rollback, direct SQL tamper, races, structured/fuzzy/pack conflicts and restart
cases. Then measure real5000-row budgets and build the UI/SDK/Global API journey.
Licensed provider, qualified reviewer and customer automatch acceptance remain open.


## Current evidence and next work

- Actual source/owner pipeline, original chunk recovery, source/proposal invalidation,
  races, audit rollback and forced SQL window/count completeness passed561f316c.
- Actual matched-row, invalid last-chunk and completed-progress responses are retained
  in API fixtures and pass the generated shared wire schemas. Local API no-emit,
  scoped lint and formatting passed; hosted Node24 contract checks passed47866802064.
- Hosted identity-only5000-row budget run47866802064 passed:50 chunks in118855ms
  (144442ms including setup), below300000ms. Actual logs, cache restoration and
  metrics artifact were inspected. This does not establish full MI-11 or
  customer/clinical acceptance.
- Account-bound SDK preparation/chunk command and recovery, progress and bounded
  row reads now pass38 focused cases (95 with neighboring account/preview/wire
  suites) locally. Hosted Node24 run47870671065 passed217 cases across11 suites,
  generators, lint/format and no-emit; contractdocs47870678220 also passed.
- Next: complete browser orchestration and acceptance, then
  commercial/unit/classification/non-drug/private paths,
  qualified decisions, batch sign-off and atomic effects/reconciliation. Preserve
  all original acceptance criteria and source/reviewer questions.

## Discoverable validation for browser recovery

The UI cannot derive the next validation version from a new browser's empty
session storage. Add one owner read at `GET .../previews/:preview/validations/latest`.
It returns verified tenant/outlet/batch/preview/actor, zero version and null
validation when absent, or the latest immutable preparation receipt and its
version. The original preview actor and current Catalogue Read/outlet authority
remain required even for the empty response. Query selectors are refused.

One bounded owner query orders the existing unique tenant/outlet/preview/version
index descending. No migration, cross-owner read, cache or background scan is
needed. The transaction verifies the parent and records an attributable head
read against that preview before disclosing either state; unavailable audit
refuses the response. This is a discovery snapshot, not a command admission or
current source/progress assertion. Concurrent writes still use expected-version
checks at commit. New preparation, chunks and this read remain compiled-unreleased.

Use canonical Pharmacy JSON to generate the Go/Zod head and bind the SDK response
to the requested preview and original actor. Native owner tests must demonstrate
empty and two accepted versions, exact original receipts, foreign/wrong-actor/
missing-parent refusal, query rejection, audit failure and no catalogue products.
Then the browser can adopt a discovered receipt, retain command references before
writes, recover uncertain results without a new identity and resume bounded work
from the owner's separately verified current progress.

Latest-validation discovery source380bff6e passed the actual owner cases in
47873312618; its singleton architecture classification was then corrected.
Hosted218-case Node24 contract/lint/static checks, updated contractdocs47874154504
and focused preparation/release-lock/pagination guards47874466576 passed. Browser
orchestration remains next after correcting the earlier chunk SQL's duplicated
Drug Master clock rule found by broad main CI47868596876. No domain closure or
production migration is implied.

## Correct source-clock ownership in candidate0088

Broad CI47868596876 proved the chunk admission trigger repeats Drug Master's
India effective-date calculation in Pharmacy. Keep the owner clock and existing
Pharmacy timezone guard unchanged. The consuming transaction should instead
bind the exact `WithCatalogueSnapshot` callback stamp in LOCAL internal admission
metadata and compare the stored `source_snapshot` against that complete stamp.
This includes publication counters, date and fingerprint without recalculating
another owner's calendar. Existing first-chunk snapshot comparisons still reject
new work after the owner day/publication changes; original receipts remain history.

This internal SQL context is set by the server within the retained owner frame;
it is not a browser selector, professional approval, credential or cryptographic
attestation. It does not replace account/outlet/actor permission checks, source
holding, hashes, row windows, immutable outcomes or deferred completion. Missing
or mismatched context must refuse insert, and LOCAL metadata cannot outlive its
transaction. Direct-SQL fixture controls establish their explicit test context
from an actual accepted owner receipt and roll back even unexpected acceptance,
so negative tests cannot poison later cases.

Only the unapproved/unapplied0088 candidate is amended. Recheck its owner/adverse/
SQL tests, original date-ownership guard and migration seals, regenerate the
hosted migration digest, and retain exact source/timing evidence. No deployed
migration or production policy is changed by this correction.


Source admission correction c29bf579 passed the owner job in47877252384, including
original clock ownership, missing/mismatched SQL context, all source-window/row
and source/proposal/recovery cases, routed source API and existing hospital seals.
The fresh5000-row run47877259951 passed152281ms identity-only (175807ms including
setup). Both historical workflow conclusions retain their expected old-registry
drift failure; updated contractdocs47877870784 passed. No test was weakened.
Next: monitor current broad CI and complete browser orchestration, followed by
all normalization/classification/review/sign-off/commit/reconciliation and licensed/
qualified acceptance. Migration0088 and the full domains remain unapproved/incomplete.

## Browser controller implementation

Original preparation and chunk retention/recovery, explicit same-intent retry,
definite-refusal reconciliation, current-head adoption, bounded processing and
account/storage/stop handling now pass24 controller cases locally (52 with adjacent
preview/selection cases), shell no-emit and scoped lint/format. Hosted Node24
run47883948973 passed205 importer UI and218 SDK/contract cases, shell/API static
checks, API generators/lint/format and release parity. Actual logs/cache inspected. The controller is not mounted yet; the next slice must add the canonical
nested panel classification, release/read/write/original-actor gates, progress
and bounded rows, then integration/native browser acceptance. It does not release
validation, approve import or complete normalization/sign-off/effects work.

## Retained-preview identity panel

The canonical `pharmacy.catalogue_identity_validation` panel is attached to retained
previews and stays compiled-unreleased independently of the proposal MVP flag.
Current account, read permission, original actor and resource matching gate mount;
current source/write permission gate actions. It connects status, preparation,
bounded processing, original recovery/retry/refusal reconciliation, interruption
and minimal paged results. Read-only/history use, unavailable status, permission
loss, late data and duplicate results are explicit.21 panel/62 parent-controller
cases and static/parity/inventory checks pass locally. Hosted Node24 run47890262441
passed227 importer UI/218 SDK cases, no-emit/lint/format, generators and parity;
actual logs and cache restoration inspected. Branch image checks47890261889 passed.
Native browser/Global API acceptance remains next, followed by all outstanding
normalization/classification/qualified review/sign-off/effects/reconciliation and
source acceptance. No release/migration/domain completion follows from DOM tests.
The backend correction's broad CI47879229895 passed independently.


Native follow-up can reuse `backend/internal/globalapi/catalogue_proposal_browser_test.go`
and `scripts/verify-catalogue-proposals.mjs`, which use a built shell, signed fixture
sessions, actual owner/Global API and both ownership modes. Preserve the real
compiled lock and distinguish fixture functional checks from release acceptance.
Its existing source has only Code/Label; do not invent medicine classification or
missing local codes to obtain matched outcomes. A future positive identity fixture
must map its declared type and complete source facts explicitly. No provider edits,
broad grants or forced global unreleased availability are authorized by DOM tests.
