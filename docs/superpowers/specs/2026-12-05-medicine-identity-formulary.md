# Medicine identity and formulary — technical foundation

Epic #1990; stories #159, #476, #619, #1683, #988; closure #2012.
Baseline `d770e492`, 5 December 2026. Status: design and source inventory;
new contracts below are proposed, not registered or approved endpoints.

[Journey, ownership and dataset gate](../../domain/pharmacy/medicine-identity-formulary.md) ·
[Implementation plan](../plans/2026-12-05-medicine-identity-formulary.md)

## Architecture and trust boundaries

Keep the current Go/Gin/GORM modular monolith, PostgreSQL, existing outbox/NATS,
Global API and Next.js/React shared API/UI packages. Add no separate medicine
service, copied catalogue, new cache or orchestration engine merely to organize
the subdomain. Use existing durable workflow infrastructure only where an actual
long-running bounded import needs it.

```mermaid
flowchart LR
  Vendor[Licensed source] --> Stage[Private archive + staging CLI]
  Stage --> Review[Independent release review]
  Review --> Master[Drugmaster published versions]
  UI[Scoped pharmacy UI] --> Global[Global API]
  Global --> Pharmacy[Pharmacy catalogue / formulary / imports]
  Pharmacy --> Boundary[Published stockproduct owner boundary]
  Boundary --> Master
  Pharmacy --> Local[(Pharmacy-owned records + receipts)]
  Master --> Outbox[Reference change outbox]
  Outbox --> Consumers[Owner consumers / reconciliation]
  Consumers --> Check[Fresh source + policy check at command]
```

Vendor input is untrusted. The API application reads published references only;
stager and approver credentials remain independent. An outlet editor cannot
publish global classifications. A source licence is not a professional grant.
SupplyConnect/clinical owners consume published contracts; they never query or
write pharmacy tables directly. A published event is not downstream completion.

Protected assets: medicine/safety integrity, private customer import files and
commercial configuration, tenant isolation and retained decision history.
Threats include malicious uploads, a foreign-tenant caller, a scoped actor trying
to loosen a classification, stale clients and duplicate deliveries. Revalidate
principal, current scope, source version and proposed transition at each boundary.

## Current implementation anchors

| Responsibility                                    | Authoritative source                                                                       |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| Registered master reads/permissions               | `backend/internal/modules/drugmaster/module.go`, `reads.go`                                |
| Strict release input and decisions                | `drugmaster/release.go`, `stage.go`, `decide.go`, `drugmaster.sql`                         |
| Feed fetch/archive                                | `drugmaster/fetch.go`, `docs/drugmaster.md`                                                |
| Current source callback held through commit       | `drugmaster/catalogue.go`, `stock_reference.go`; `backend/pkg/stockproduct/reference.go`   |
| Shared import/reference wire models               | `contracts/stock-products.json` → `scripts/generate-stock-products.mjs` → Go/Zod outputs   |
| Scoped outlet catalogue and immutable source link | `pharmacy/catalogue.go`, `drug_catalogue.go`, `drug_catalogue.sql`                         |
| Local product input schema                        | `contracts/pharmacy.json` and its generator                                                |
| Actual picker and API use                         | `apps/shell/components/pharmacy/drug-catalogue-picker.tsx`, `packages/api/src/pharmacy.ts` |
| Events and runtime registry evidence              | Owner `contract/events.go`, generated `docs/api/reference/`                                |

Verify exact current filenames before editing. Generated models are not edited
by hand. Historical issue SQL/paths and legacy Redis/Keycloak recommendations
are proposals; current sources and accepted ADRs govern implementation.

## Dataset layers

1. **Licensed source layer:** exact archived bytes, source/licence/version,
   stable source codes and checksum. Vendor conversion preserves every required
   field and rejects missing/unsupported facts. The original is review evidence.
2. **Global identity layer:** molecule → formulation version → branded pack
   version. Strength numerator and denominator are exact decimal/unit pairs;
   pack count and issue unit are distinct. Publication is append-only and
   effective-dated; no retroactive overwrite of previous transactions.
3. **Clinical knowledge layer (unfinished #476):** independently versioned,
   attributable allergy-class membership, interaction pairs/severity/notes,
   dosing constraints and substitution groups. Unknown knowledge stays unknown;
   do not provide dose defaults or infer therapeutic interchangeability.
4. **Local use layer:** outlet product and immutable source projection, then
   explicit formulary decisions/commercial configuration. Locally compounded or
   non-drug products follow their reviewed private-item class; they cannot be
   promoted automatically into the global master or represented as reviewed drugs.
5. **Operational layer:** stock, lots, prescriptions, verification and money
   remain in their respective owners. Keep original source/policy versions in
   accepted evidence rather than migrating history to the newest pack.

Existing `ReleaseFile` and `CatalogueProduct` do not contain the complete clinical
knowledge model. Extend canonical sources through reviewed compatible contracts;
do not claim these data arrive through today's feed.

## Proposed search contract

The next additive pack-search slice keeps `q` and the 20-result bound, and accepts
optional `form`, `strength_value`, `strength_unit`, `per_value`, `per_unit` query
fields on the existing outlet medicine-master search. Filter before the SQL limit
against the current effective formulation, never a client-side subset of the
first 20 rows. `form` uses the existing source's closed dose-form vocabulary.
Strength requires a positive exact decimal value and its supported source unit;
denominator value/unit must be supplied together and only with strength. A plain
strength matches an ingredient without a denominator; a concentration query
matches both numerator and denominator exactly. All filters apply to one
ingredient row, not a strength from one ingredient and a denominator from another.
When `q` matches an ingredient rather than the current brand or exact GTIN, its
strength filter must match that same ingredient. A match for ingredient A cannot
be combined with ingredient B's strength to suggest a different medicine meaning.
Decimal spelling such as `500.0` has the same value as `500`; no unit conversion
or therapeutic-equivalence inference is performed. Form may be used alone.
`q` still searches brand/ingredient prefix or exact valid GTIN; filters also apply
to GTIN results. Unknown, repeated, empty, unsupported or incomplete filters are
400 `invalid_request`, valid no-match is an empty list, and existing scope and
unavailable-owner errors remain unchanged. Existing `q`-only callers and barcode
lookup retain their behavior. Search does not grant current supply eligibility.

Use `contracts/stock-products.json` for the generated optional query model and
accepted form/strength/denominator vocabularies. Move existing source vocabulary
values into that canonical input rather than maintaining a second UI list.
Preserve strict owner validation and exact publication/commit admission; search
results remain a selection snapshot. UI fields must make the numerator and
optional denominator explicit, expose validation/retry states, and retain all
structured comparison facts from the pack-identity slice.

Example query, using the existing outlet prefix `O` from the journey document:

```text
GET O/catalogue/drugmaster?q=TEST&form=capsule&strength_value=500.0&strength_unit=mg
GET O/catalogue/drugmaster?q=TEST&form=solution&strength_value=125.5&strength_unit=mg&per_value=5&per_unit=mL
```

Strength and denominator strings use the existing release parser's positive
`numeric(14,6)` precision: one to eight integer digits, optionally one to six
fractional digits. Signs, exponent notation, non-finite values, zero and excess
precision are invalid. Leading/trailing numeric zeros do not change the numeric
value. Unit identifiers are case-sensitive source identifiers; the UI offers the
canonical allowed choices. The two numerator/denominator values are matched as
declared source facts: `125 mg per 5 mL` is not rewritten to `25 mg per 1 mL`.
Each optional query field is omitted when unused, never sent as an empty value.

Successful search retains the existing `{ "data": [CatalogueProduct] }` shape;
valid no-match retains `{ "data": [] }`. New filters do not change required
response fields, issue units, version identifiers or the current-source lock at
import. Filter validation returns existing `400 invalid_request`, current scope
is checked before resolving source data, and unavailable source remains
`503 catalogue_unavailable`. Ordinary missing-permission and invisible-object
rules remain 403/404. The source query and canonical ingredient evidence can be
inspected without accepting or committing an outlet product.

Preserve the existing `q` call and 20-result bound. Add only reviewed explicit
filters for form and strength, with closed supported units and exact decimal
normalization matching the owner. Combination/concentration queries require
unambiguous ingredient/denominator meaning. Fuzzy matching is a candidate aid,
never an automatic identity or clinical equivalence decision.

Display brand, manufacturer, ingredients/strengths, form/route, pack/issue units,
current source dates and versions. Ranking by local membership/stock must use
authorized owner projections; unavailable stock cannot be scored as zero. No
new stock access is implied by catalogue-read permission.

An empty no-match response is distinct from no published release or an unavailable
owner. Any new response metadata or error semantics need actual consumer tests
and canonical Go/Zod models before rollout. Preserve existing clients in mixed
versions. Existing global formulation search and outlet pack search are different
purposes; do not silently replace one with the other.

## Next search slice: explicit similar spellings

Status: source/API implementation is in draft PR #2062; hosted validation, UI
opt-in, representative plans and live activation remain pending.
The #159 slice adds optional `matching=prefix|similar`, with omitted mode
retaining the current prefix behavior. Valid GTINs remain exact lookups in either
mode. Similar-name matching requires at least three normalized ASCII letters;
an invalid numeric barcode must not become a fuzzy medicine-name suggestion.
All existing form/strength/denominator and current-publication constraints remain
in force. The result limit stays 20; similar names never auto-select or bind a
product, substitute a formulation, or authorize supply.

Use source-owned Postgres trigram indexes for the normalized brand and molecule
keys. Prefix matches precede similar-name candidates; a proposed engineering
cutoff of 0.4 and a deterministic name/manufacturer/version tie break need
representative synthetic acceptance and measured plans. This score is a spelling
measure, not clinical equivalence or treatment confidence. Current composition
facts and deliberate selection remain visible, including LASA/combination cases.
Name matching must evaluate the current published brand or ingredient; staged
and historical-only facts must not manufacture a current candidate. When an
ingredient supplies the match, its exact strength/denominator must still belong
to that same ingredient row.

Keep search metadata outside the immutable `CatalogueProduct` facts, with
canonical compatible response-envelope fields for the actual matching mode and
whether the bounded result is truncated. Existing consumers keep the same
`data` items, version identifiers and version-pinned import command. New clients
must not silently downgrade an explicit similar-name request to prefix results,
or mistake unavailable matching infrastructure for an empty successful search.
UI opt-in must explain that similar spellings can appear and still require exact
composition/pack comparison. Local formulary/stock ranking is a separate owner
projection and permission dependency; do not fabricate those ranks or labels.

The existing migration runner already provides session-affine advisory locking,
bounded DDL, concurrent index builds, conflict checks and resumable repair. Extend
its typed descriptors narrowly for non-unique GIN `public.gin_trgm_ops` indexes;
preserve default B-tree behavior and reject arbitrary methods/operator classes,
expressions, predicates, included columns, unique/foreign/wrong-key definitions
and unexpected schema ownership. Inspect the real index method, operator class,
key order/collation and valid/ready state before accepting or repairing a build.
Exercise interruption/resume and session-setting restoration in isolated hosted
Postgres, including existing B-tree cases. Do not introduce a second migration
runner or an ad hoc blocking index build on populated source tables.

Register separate source-owned extension and concurrent-index migrations after
the existing `0003_drugmaster`. `pg_trgm` must live in the expected public schema;
an installation in another schema needs an explicit decision rather than an
automatic move. Keep the migration IDs append-only and preserve source rows,
publication history, classifications and grants. A session-local similarity
threshold, if used for indexable candidates, must be bounded to the owner's read
transaction and proven not to leak to subsequent pooled requests. Record a
forward-recovery/down-path decision; do not automatically remove an extension
that another owner may consume.

Acceptance adds typo/prefix precedence, same-ingredient filtering, exact GTIN,
short/malformed query, source outage, current/staged/historical separation,
stable truncation/order, ambiguous-name deliberate selection, desktop/390px and
actual API/persistence cases. Capture `EXPLAIN (ANALYZE, BUFFERS)` under the runtime
reader on a representative large synthetic published dataset before claiming
latency/index use; a small functional fixture cannot prove that gate.

Production execution of these named future database migrations requires the
specific live-action approval and target/identity preflight from root `AGENTS.md`.
Preparing and testing the change in isolated hosted databases grants no live
GKE/database authority. Licensed source and qualified clinical review remain
separate prerequisites. This slice cannot close #159/#476/#1683/#2012 or replace
the remaining import, configuration, clinical knowledge and formulary work.

### Review implementation and recovery

The canonical `CatalogueSearch` accepts optional `matching`; the compatible
`CatalogueSearchResult` envelope keeps `data` unchanged and adds required
`matching: prefix|similar|gtin` and `truncated: boolean`. The source fetches 21
eligible rows, returns at most 20, and sets truncation from that extra row.
Names are rechecked against the current formulation/product, including default
prefix search. The selected ingredient retains its own strength/denominator.
Similar mode uses prefix candidates plus indexable trigram candidates at 0.4,
then current-fact filtering and prefix-first, spelling-score, brand,
manufacturer and version ordering. Only explicit similar-name reads set the
transaction-local `pg_trgm.similarity_threshold`; GTIN reads remain exact.

Append-only migrations `0004_drugmaster` and `0005_drugmaster` install `pg_trgm`
in public (rejecting an existing installation elsewhere) and build two
non-unique concurrent GIN indexes on the existing normalized product-version
and molecule search keys. The migration runner checks the operator class's
public namespace and membership of the actual `pg_trgm` extension as well as
its method, keys and usability. Unsupported descriptors fail before batch
side effects. Existing B-tree defaults and timeout/lock cleanup remain intact.
These migrations have not been authorized for live production execution.

Recovery is forward-only: restart the same migration runner after resolving an
infrastructure interruption; it adopts valid matching artifacts or repairs an
invalid matching build before recording the marker. An unrelated definition
fails closed for operator review. Application rollback leaves these additive
indexes/extension in place; do not drop or move shared extension objects.
Removing them requires a separately approved, dependency-reviewed recovery
change. No source rows, publication records, grants or clinical policy change.

## Proposed formulary decision contract

Pharmacy owns policy at an explicit verified tenant and narrower outlet/hospital
scope. Resolve the hospital versus outlet policy precedence with the owning
pharmacist before implementing overlapping effective decisions. Source facts
are immutable. Local policy can prefer or restrict use but cannot loosen source
controls, validate a professional, release stock or authorize substitution.

Do not collapse `not_stocked` into `forbidden`: #476 explicitly permits a doctor
to prescribe a non-stocked medicine with a warning. A clinical restriction needs
its own reviewed policy, actor and consumer enforcement. A local inactive product
and globally recalled pack are also distinct states.

The canonical command must bind resource, generated command ID, expected current
version, exact source version(s), effective date, decision and reason. Server
records actor/time, never trusts them from the body. Immutable decision receipts
and history support recovery. Same command/content returns its original outcome;
changed content conflicts. Reauthorize recovery reads; no deleted history.
Reject stale source/policy or ambiguous precedence before effect. Retain
original historical decisions while current commands use current authority.

## Proposed outlet templates (#988)

This continuation defines the owner contract. PR #2085 now registers the two
immutable revision-command routes in source and adds append-only persistence;
its hosted acceptance and authority classification remain pending. History/list
routes below remain proposed. Source registration is not an available capability,
clinical approval or completed #988 journey. Current operating authority, UI,
stock visibility and consumer acceptance remain required before exposure.

PharmaConnect owns a reusable template at verified tenant, pharmacy and outlet
scope. It is an administrative collection of explicit inventory requirements.
A surgery-kit indicator labels its intended organization; it does not recommend
treatment, prescribe, reserve stock, approve substitution or release supply.
Clinical orders, indents and issued transactions retain their own owner records.

### Intent and identity

The canonical input belongs in `contracts/pharmacy.json`, generated into the
existing owner Go and browser Zod contracts. An intent contains:

- Required `expected_version` (0 for creation; safe integer thereafter), name
  (1–100 Unicode scalar values), explicit `state` (`active` or `retired`), explicit boolean
  `surgery_kit`, calendar `effective_from`, reason (5–300 characters), and 1–100
  lines. These are technical request bounds, not clinical quantity limits.
- Each line has `kind: product | generic`, explicit `unit_of_issue` and positive
  integer `quantity_units` up to 1,000,000,000. Quantities are issue units, never
  implicit packs, doses or concentrations. Exactly one identity variant is
  required; references belonging to the other variant are absent or null.
- A product line pins the UUIDv7 outlet `product_id` and its positive expected
  `product_version`. Its unit must match that locked owner revision.
- A generic line pins canonical UUIDv7 `formulation_id` and
  `formulation_version_id` directly. It does not require a branded local SKU or
  prior pack adoption. A free-text name or uncurated local item cannot establish
  this identity. Preserve exact combination strengths, denominators, form and
  route from the canonical version. Its unit is an explicit requirement that
  must match the deliberately selected pack before application; never infer a
  pack or dose conversion from the formulation's name.

Generic expansion must produce an explicitly unresolved formulation requirement.
It cannot silently select a brand or another product. A later deliberate
pack selection must retain the exact formulation and unit meaning and pass the
consumer's current source/clinical/stock gates. Source search similarity is never
evidence of therapeutic equivalence. These consumer checks remain acceptance
requirements even after the input schema passes.

Trim administrative labels and issue-unit text; reject embedded ASCII control
characters. Bound the owning JSON command at 64 KiB, which accommodates the
maximum 100 lines and their explicit Unicode text limits. State is requested
configuration intent, not proof that a template is approved or usable. The
organization's configuration publication/review policy and the consumer's
clinical authority must be verified before activation; the input alone supplies
neither.
Go and browser normalization use the same JavaScript whitespace semantics,
including trimming BOM and retaining NEL. The canonical identity-variant rules
generate both the strict Zod discriminated union and Go presence checks; the
owner additionally validates UUID versions, dates, current references and scope.

### Authority, revisions and recovery

Existing catalogue permissions and current exact-outlet reader/editor access are
the proposed administrative boundary. Current source grants for
`pharmacy.catalogue.write` include pharmacist, pharmacy owner and purchasing;
none establishes professional competence or clinical approval. Verify the actual
Staff/operational source classification before registering a route. Do not add
a private role vocabulary, broad administrator fallback or invented Chief role.

The routes below use the Global API and existing outlet prefix `O`. The PUT
and exact-command GET, bounded history, outlet discovery and retained source
descriptions are registered in source and classified unreleased. Deployment
does not activate their availability or establish workflow acceptance:

| Proposed route                                             | Owner behavior                                                                                                                                                  |
| ---------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `PUT O/catalogue/templates/{template}/revisions/{command}` | UUIDv7 identities, strict intent and optional actor expectations; current editor plus catalogue-write permission; atomic immutable revision and audited receipt |
| `GET O/catalogue/templates/{template}/revisions/{command}` | Reauthorize current scope and recover the original receipt after uncertain delivery                                                                             |
| `GET O/catalogue/templates/{template}/revisions`           | Bounded authorized revision history with actor, reason, effective date and exact item/source snapshots                                                          |
| `GET O/catalogue/templates`                                | Bounded outlet list with configured versus currently effective revision explicit                                                                                |

Lock current outlet authority and template version in the same transaction.
Resolve every anchor inside the same owner scope, reject foreign/missing items
without disclosing them, and reject changed product/source versions before effect.
For current Drugmaster anchors use its published contract and publication guard,
never a cross-module table read. Audit failure rolls back the command.

Require an actual outlet calendar date, reject backdating, and preserve planned
versus effective state. Same command/actor/intent returns its immutable first
receipt; changed content or expected version conflicts. Recovery does not rerun
today's business validation against a previously committed historical receipt,
but still requires current authority. Retirement appends a revision; no history
is deleted. Applying a template must snapshot its exact revision into the owning
draft/indent; later template edits never rewrite issued orders.

### Acceptance and delivery boundary

First establish strict Go/Zod input parity with synthetic fixtures: explicit
false/zero version, positive integer issue quantities, bounded lines, valid
calendar dates, missing fields and rejected authority/clinical/free-text fields.
Then prove actual owner transactions: tenant/outlet/role denials, current Staff
and source checks, duplicate/conflicting commands, concurrent changes, original
receipt recovery, effective dates and rollback on unavailable audit/authority.
The UI must show medicine/generic meaning, exact units, stock unavailable versus
zero, permission/loading/error/conflict/recovery states and actor changes.
Complete real Global API → owner persistence → UI/consumer acceptance, including
desktop/mobile, before claiming template delivery. Private licensing evidence,
discount precedence and bulk-import sign-off remain separate open dependencies.

## Proposed bulk-import contract (#619)

Keep all original #619 CSV/XLSX, mapping reuse, matching, review, non-drug/private
item, commercial/unit, sign-off, commit/retry and reconciliation requirements.
An isolated import has these owner records:

- Batch: tenant/outlet, command identity, private file reference/hash, mapping
  version, source snapshot, state/version and reconciliation counters.
- Row: original position/local code, bounded raw input, explicit item class,
  normalized candidate data, match evidence and exact source versions, validation
  errors, review/version and committed-product/receipt reference.
- Decisions: authorized actor/reason/time, exact row/input/source fingerprint and
  classification concern; retain history and separation of duties.
- Commit receipt: immutable command fingerprint, per-row accepted/rejected/held
  outcomes, owner effects and downstream acknowledgement state.

Lifecycle: uploaded → mapped → validated/review-required → signed-off →
committing → completed/partially-completed, with explicit rejected/cancelled and
recovery outcomes where no accepted effect is erased. Exact names belong in the
canonical contract before implementation. Changing file, mapping, match,
classification decision or source invalidates affected sign-off. Cancelling a
client wait does not undo committed rows.

Validate bounded upload size, ZIP/XLSX expansion/entry count, rows/cells/strings,
encoding, headers, duplicate local codes, precision and unit conversions. Do not
execute macros/formulas or evaluate spreadsheet expressions. Reports escape CSV
formula injection, use private files and reauthorize downloads. Retention is an
owner/source-licence decision, not an invented default.

Match by validated GTIN, then reviewed structured identity, then human-reviewed
fuzzy candidates. A GTIN/pack conflict is not permission to reinterpret pack size.
Chief-pharmacist review binds the canonical classification; a consultant cannot
loosen it. No global publish from a tenant import. Commercial/tax/reorder changes
use owning commands and required review, not direct cross-module writes.

**Batch gate versus row atomicity:** #619 requires no row writes before all
mandatory classification concerns/sign-off are resolved. After that batch-level
gate, each accepted row and its command receipt/event commit atomically, so
partial execution can resume without duplicate products. Per-row invalid data
may be explicitly rejected in the approved preview; held rows cannot silently
be omitted to claim a completed batch. Reconciliation must account for every
source row, including duplicates and excluded rows, without double counting.

Retain a durable batch command identity and row effect identities through restarts.
Use existing owner commands/locks for admission. No vendor network calls or
unbounded work inside a database transaction. Bound background batches and
expose pending/progress/failed counts; retry failed eligible work only. Timeout
after commit recovers the original receipt before any new write. Source or
authority changes during the job stop unsafe remaining writes; they do not erase
previous accepted history. New events use transactional outbox and idempotent
consumer receipts; no stock, cash, charge or prescription is created by import.

Historical issue paths and universal `Idempotency-Key` are not existing API
guarantees. Implement/review exact route names, limits, statuses, permissions,
fingerprint/replay retention and recovery lookup in canonical inputs first.
Use the current `{error,message}` convention and domain conflict codes, not an
unreviewed platform-wide error migration.

## Source changes and downstream safety

Existing source callbacks serialize current-version admission against publication.
Keep that guarantee through the consumer commit. Never replace it with a stale
cache check or event-only block. Verify classification-only changes, recalled or
discontinued packs, future effective versions and response loss after success.

Existing tenant-less events include catalogue/molecule publication, formulation
reclassification and product-status change. Define new consumers only with their
owner and actual use. Revalidate against authoritative current state; duplicate
or out-of-order events cannot undo a newer decision. An unavailable owner means
unavailable/denied consequential action, with a bounded recovery path. Historical
reads continue to explain the original version after current use is blocked.

## Decisions and open review

Chosen: existing modular owners, immutable canonical versions, exact source
references and scoped local policy, strict reviewed imports, hosted validation.
Rejected: a tenant-maintained copy of the global catalogue; brand-only matching;
automatic clinical defaults; silent stock-unit migration; UI-only restrictions;
new services/caches without measured need; replacing all v1 contracts at once.

Open: licensed source and current release, qualified clinical content model,
platform steward authority/custody, hospital/outlet formulary precedence,
private-item curation authority, #988 discount precedence and rule approvals,
data retention/licence limits, supported-model live acceptance and consumer SLOs.
Existing sizing in `docs/drugmaster.md` is planning evidence, not measured load.
#619's 5,000-row validation/commit budgets and 90% matching metric require hosted
measurement and subsequent real licensed customer cohorts; synthetic tests cannot
prove a customer matching ratio.

No production migration, feature activation, credential change, source purchase
or physical/financial/clinical operation is authorized by this specification.

## Proposed local-code adoption continuation (#159/#619)

The current source-adoption command always generates the outlet SKU. Legacy
formulary imports need their local item code bound to the same atomic adoption
and immutable receipt. Add optional `sku` to `CatalogueImport` only; it is a
pharmacy-owned local code, not a global medicine identifier or source fact.
Use the existing SKU normalization/constraint: trim, uppercase, 1–40 characters,
initial ASCII letter/digit, then letters/digits/dot/underscore/hyphen. An omitted
or explicitly null code requests the existing generated `DM-{product-id}` code.
An empty or invalid supplied string is refused rather than silently regenerated.

Compute the effective normalized code before effect and receipt recovery. Same
ID and normalized content returns the original first-revision result, including
its original local code, even after source/commercial changes. Changing the code
or omitting a previously supplied custom code conflicts. Preserve existing
outlet SKU uniqueness and the source's version-pinned identity guard. The current
editor grant and publication lock remain required through the commit. No new
route, permission, migration, stock effect or clinical classification is added.

Expose the optional local code after deliberate pack selection; blank requests
an automatic code and valid explicit codes are visible in the returned product.
Verify the actual API/readback, duplicate/changed commands, invalid codes and
foreign scope, alongside desktop/390px and existing automatic-code behavior.
This continuation supplies an import prerequisite; it does not implement or
close the full CSV/XLSX, reviewed sign-off, resumable commit or reconciliation
story. The backend command is implemented in draft after the hosted 400-versus-200
regression. The optional UI field is implemented after the hosted missing-field
regression, using canonical validation and inline errors before a request. Blank
UI input omits the code; invalid input is not truncated or silently regenerated.
New-head API/component/browser passing evidence remains pending; this is not an
available or activated release capability.

### Retained template history

`GET O/catalogue/templates/{template}/revisions` returns the original
`CatalogueTemplateRevision` receipts in the standard `{data,page}` envelope,
newest first by persisted `(created_at,id)`. Default and maximum page size are
10; a limit-plus-one indexed query determines continuation. The cursor binds
the authenticated actor, route, exact pharmacy/outlet/template and query. Every
page rechecks current catalogue permission and the exact outlet grant in the
same owner transaction; a cursor is never authority. Unknown templates are 404.
Missing/foreign/revoked scope is denied; unavailable reads return the owner
error rather than a fabricated empty history. Receipts retain original labels,
units, actor, reason, dates and version references even after withdrawal or
retirement. Private source-fact arrays are not disclosed by this history API.

This is administrative evidence, with canonical `unreleased` classification.
It does not choose an effective or approved template, select a pack, resolve a
brand, grant professional authority or change any inventory/order. Full outlet
list, approved effective-policy/publication, UI and consumer acceptance remain
required. Hazards: stale authority or a reused cursor could expose another
configuration; current scope and actor/resource cursor binding prevent that.
Synthetic owner tests cover paging, receipt equality, source withdrawal,
foreign/sibling denial, changed actor/template/outlet, invalid limits and grant
revocation between pages. Qualified medicine/source/clinical policy remains
unresolved and inactive (IN-PH-01/02/06); no legal rule is introduced.

### Bounded discovery of requested configurations

`GET O/catalogue/templates` returns the latest recorded canonical receipt for
each template in `{data,page}`, default/maximum 10. These are requested
administrative configurations, including retired/future requests; this endpoint
does not evaluate approved clinical/effective policy. The existing ResourceList
cursor binds actor, pharmacy/outlet and query. Each page holds current outlet
read authority and the expected-account assertion. Source withdrawal preserves
original configuration evidence rather than silently selecting a replacement.

PharmaConnect owns both immutable history and a derived latest-version pointer.
Migration 0083 adds the pointer with an exact tenant/outlet/template/version FK,
forced outlet RLS, the four existing restrictive purpose policies and a stable
creation-time/ID index. An invoker trigger maintains it in the same transaction
as the existing history insert/audit, including older application writers.
Rollback leaves no receipt, pointer or insertion audit. The pointer cannot be
deleted, moved across scope, moved backwards or have its creation anchor changed.
List reads retrieve at most limit+1 pointers and matching indexed source rows;
missing source rows fail unavailable, never partial/empty success. Edits retain
the original creation anchor, so an edited unseen template does not jump above
a saved discovery cursor. Refreshing sees newly created templates.

The migration verifies predecessor seals, retains the existing lock/statement
bounds, and backfills existing source history under explicit table-owner maintenance.
RLS remains enabled. FORCE is suspended only for the already-privileged table
owner inside the DDL transaction and restored before commit; runtime app sessions
remain non-owners and cannot observe a committed bypass or new grant. Original-source triggers serialize mixed-version writes with migration
DDL; latest pointers reference original receipts without copying a second master.
All original source/recovery seals are checked before changes and re-established
after forced RLS has been restored. Startup failure rolls the
migration back; no live imperative migration or source-policy activation is run.

Acceptance covers populated upgrade with the production schema-owner shape,
idempotent migration, no surviving backfill authority, older-writer continuity,
stable paging across an intervening revision, same/cross-scope denial, pointer
immutability and projection-failure/audit rollback with exact retry. Actual
hosted PostgreSQL results and measured large-list plans remain pending. SDK tests
cover discovery without manual IDs and refusal of duplicate/misbound templates.
The feature remains unreleased; publication/effective-policy review and complete
UI/consumer/supported-model acceptance remain open.

### Original requirement descriptions

`GET O/catalogue/templates/{template}/revisions/{command}/sources` returns a
canonical `CatalogueTemplateSnapshot`. It holds the exact recorded revision,
template/outlet and up to 100 ordered `CatalogueTemplateLineSnapshot` entries.
Each entry pairs the unchanged canonical requirement with its original label,
local item code (nullable for generic requirements), dose form, route and literal
composition display. Quantity and issue unit remain the requested inventory
units; displaying a formulation does not convert them into clinical dose units.

PharmaConnect projects only the source JSON retained by the original command.
It does not resolve today's master, select a brand, expose source prices,
private licence fields, contacts or staff fields, or change the stored receipt.
Current account and exact tenant/pharmacy/outlet/object read authority are checked
for every disclosure. A source count/reference/version/unit mismatch, malformed
source or incomplete strength denominator fails unavailable without partial facts.
Unknown/foreign objects remain indistinguishable and revoked scope is denied.
The SDK checks canonical schemas, exact target IDs, ordered requirement equality
and account transitions before a caller can display the descriptions.

This separate additive endpoint preserves original receipt recovery and history
wire contracts. Canonical Go/Zod source models are generated from pharmacy.json.
Its classification is unreleased. Human-readable historical evidence is not
current medicine eligibility, therapeutic substitution or clinical approval;
source licence/retention rights and qualified operating review remain open.

### Template editor recovery references

The account-scoped SDK exposes a strict recovery reference containing only the
original template ID, command ID, expected version and SHA-256 digest of the
canonical normalized input. The digest uses the same normalization as the write
request, including ordered source requirements, quantities, units, state, dates,
reason and expected version. It is a consistency check, never authentication or
authority. Private draft payloads must not be retained in browser storage.

Recovery reads the original command through Global API and verifies the current
outlet, exact template/command, original actor, next version and full intent
digest before acknowledging a save. A general history reader can view another
authorized actor's record; command recovery cannot acknowledge that actor's
record as this user's pending save. Invalid references fail before a request.
An absent receipt does not establish that a pending request cannot commit.

Editor consumers must retain the reference before sending, freeze the original
intent while its outcome is uncertain, scope retained references to the exact
tenant/account/pharmacy/outlet, and discard visible drafts on scope changes.
Re-entry after reload must match the retained digest before retrying the same
command. A replacement, if offered, retains the same template and original
expected version so compare-and-swap protects against both attempts applying.
These SDK checks do not themselves implement storage, the editor journey or
browser acceptance.

### Unreleased template editor

The shell catalogue mounts `pharmacy.template_editor` only under the canonical
parent catalogue and template-reader classifications, verified account context,
catalogue-write permission and the current outlet's writable observation. Both
template panels remain `unreleased`; no live availability value is changed.

The editor offers bounded active local-item lookup with exact local version and
read-only owner issue unit, or published canonical formulation lookup. Generic
choices deduplicate identical formulation/version pairs across packs, display
composition/form/route without adopting a brand, and require the inventory issue
unit explicitly. Quantities have no inferred dose/pack conversion. Source
truncation is explicit. Query changes hide old matches. Existing edits use the
retained original descriptions and references; current masters never silently
replace their source versions. Only a latest observed template revision offers
revision editing, and the owner still enforces compare-and-swap.

Before a write, scoped session storage must retain the exact opaque recovery
reference and canonical intent digest. The submitted intent is cloned and held
only in memory. Uncertain results freeze edits, retain the original command and
offer exact recovery/retry; reload requires digest-matching original re-entry.
An absent receipt does not cancel an in-flight request. Only a definitive first
4xx refusal before any uncertain attempt permits explicit clearing of its
reference. Late responses after unmount do not clear references or notify another
workspace. Scope refusal in a source lookup hides the private workspace.

Hosted owner/Global API persistence and source validation remain independent of
component evidence. Browser, keyboard/mobile and native identity acceptance for
this editor and downstream template application remain unexecuted. No clinical
approval, professional authority, formulary activation, stock issue or prescribing
consumer is established by recording this administrative configuration.

### CSV source extraction foundation for #619

PharmaConnect's internal `catalogueimport` parser extracts untrusted RFC 4180
comma-separated UTF-8 input. The technical bounds are 5 MiB of original bytes,
10,000 data/ignored blank records, 64 columns, 256 bytes per trimmed header and
4,096 decoded bytes per cell. The data-row limit accommodates the original
2,000–6,000 item onboarding range; the separate 5,000-row persistence/performance
acceptance is still required. The parser does not infer a locale delimiter.

Headers must start on the first physical source line and be nonempty, free of
control characters and unique under trimmed case-insensitive comparison. A UTF-8
BOM is accepted only as a file prefix. Values retain source text and a `text`
kind: no numeric, medicine, price, tax, schedule, pack or unit interpretation.
The standard CSV reader normalizes embedded CRLF to LF; the retained SHA-256
binds the exact original file bytes, including BOM and original line endings.
Quoted separators, doubled quotes and multiline values retain their meaning.
Each extracted record retains its original physical starting line; ignored
completely blank records are counted explicitly for later reconciliation.

Ragged rows, formula-like cells and invalid control characters remain visible
as row issues with fixed codes and column positions, without evaluating content
or silently dropping a source record. Size/encoding/header/quoting failures
return no partial source and no private cell/header text in error messages.
Mapping/preview must retain every source row and report explicit exclusions;
a row issue is not permission to match, approve or commit it.

A framing guard checks column, record and encoded-cell budgets before the
standard reader can allocate field tables. A rejected 5 MiB delimiter storm has
a 16 MiB allocation budget; quoted 4,096-byte values remain supported even when
doubled quotes or CRLF use up to 8,194 encoded field bytes. Standard CSV decoding
still owns quoting/record validity. Hosted race tests, boundary cases, fuzzing
and allocation measurement verify this trust boundary independently of service
or database fixtures.

This is an internal source-extraction foundation, with no HTTP registration,
file storage/release, tenant authority, stage/commit effect or public wire DTO.
The eventual caller must authorize/audit private source access in the verified
account and exact outlet, retain the original private file and digest, and use
canonical generated models at the API boundary. XLSX extraction, reusable
mapping, staging, source matching, qualified review/sign-off, per-row commit,
retry/recovery, private reports and downstream reconciliation remain required
under the unchanged full #619 scope. No import availability is activated.

### XLSX source extraction continuation for #619

The internal PharmaConnect parser now adds raw workbook extraction using pinned
Excelize, with no public endpoint or persistence. Preserve numeric lexemes,
leading-zero text, original source positions, exact file digest and explicit sheet
selection when a workbook has more than one sheet. Never evaluate formulas or
adopt cached formula results. Formula cells remain row concerns; formula-derived
headers and empty/unresolved formula expressions are invalid. Invalid control text and spreadsheet error values remain
explicit concerns. No medicine identity, unit, price or schedule is inferred.

Apply the existing 5 MiB original-file, 10,000 data-row, 64-column, 256-byte header
and 4,096-byte cell limits. Workbook technical limits are 128 ZIP entries,
32 MiB total declared expansion and 16 worksheets. Reject duplicate/unsafe ZIP
names, encrypted/symlink parts, macros/binary/embedded/ActiveX parts and external
relationships. Stream-check XML structure and worksheet coordinates before the
library can materialize sparse rows. Malformed/duplicate/out-of-order coordinates,
excessive XML nesting and unsupported bounds return no partial source. These are
supported input limits, not a legal retention or clinical policy.

The hazard is silently changing a medicine code or accepting cached/external
spreadsheet content, and memory exhaustion before validation. Keep a maintained
workbook reader for OOXML text/type interpretation; a small streaming preflight
bounds its inputs. Reject writing a second workbook engine or evaluating formulas.
Regression tests use synthetic hand-built OOXML, including sparse rejected input
with a 16 MiB allocation budget. The original hosted missing-functions failure
and subsequent external-link/header/path/control failures are retained in Actions.
Only actual completed hosted results establish the corresponding checks.

This is source extraction only. Reusable mappings, private authorized uploads,
staging/matching, qualified review, sign-off, per-row commit/recovery and a complete
UI/Global API journey remain required under the unchanged #619 and MI-10–15 scope.
A parser pass does not establish a licensed Indian dataset or domain completion.

### Reusable column mapping continuation for #619

The internal parser's next step binds exact normalized source header names to a
closed set of import fields. A reusable mapping follows header names across
column reordering and rejects missing/renamed headers, repeated headers or target
fields, unknown targets and the absence of a local-code binding. Unmapped columns
remain in the retained original source. Their parsing concerns cannot disappear
when the operator omits a column from the mapped projection.

Map original cell text and its explicit source kind without interpreting medicine
identity, numeric precision, prices, schedules, tax or units. Keep original row
positions, source file SHA-256, selected worksheet and ignored blank-row count.
Copy row concerns so editing a mapped projection cannot mutate retained input.
Hash sorted header/target bindings with an explicit format version; the binding
hash is independent of file column order and is not a sign-off fingerprint. Any
later sign-off must additionally bind exact original file/sheet/source release,
reviewed normalized data and decisions. No tenant, actor, authority or canonical
product identifier can be supplied through a mapping target.

The mapping owner remains PharmaConnect. This pure in-memory step has no upload,
private-file access, persistence, match, catalogue, stock, event or approval
side effect. Its future caller must reauthorize the verified account and exact
outlet and persist mapping versions under owner RLS/audit. Canonical wire models,
staging/validation, private upload/report authorization and the complete mapping
UI remain required before #619 can be accepted. Reject positional reuse because
a reordered customer export would silently map a medicine code to another field.

### Private source object namespace for #619

The existing private attachment store reserves `catalogue_import` records only
under the exact `pharmacy_outlet` owner. An immutable source object key binds the
verified tenant, exact outlet, import batch UUID, source file UUID, server upload
date and version. Use the existing quarantine/release bucket separation and
immutable generations; do not add a stage or customer filename to the key.
Licence, clinical, staff and other attachment key formats remain unchanged and
cannot alias a catalogue source even if the same record UUID is supplied.

Key partitioning is not authorization. The eventual upload and release handlers
must resolve the batch under owner RLS, reauthorize current tenant/outlet scope,
record attributable audit, validate the original source byte/expansion limits,
and hold content until a fresh complete clean malware scan. The existing
PNG/JPEG evidence policy remains unchanged; it does not admit CSV/XLSX. These
storage keys alone expose no upload endpoint and grant no file release authority.

### Catalogue source scan admission for #619

CSV/XLSX source quarantine processing has a dedicated storage admission method,
restricted to the `pharmacy_outlet/catalogue_import` namespace and those two exact
media types. The owning PharmaConnect processor must supply its bounded source
inspector; absence or refusal fails closed. Storage independently caps sources at
5 MiB, reads the exact immutable generation and CRC, and requires a complete clean
malware verdict with current scanner definitions before minting sealed promotion
proof. Validation diagnostics do not become public scanner errors. Promotion keeps
the existing exact source generation/hash, create-only destination and immutable
copy reconciliation. The original image-scanning entry point refuses catalogue
sources, and the source method cannot change licence/clinical evidence policy.

The owner inspector parses bounded CSV syntax and validates XLSX container and
worksheet geometry without selecting a sheet. Workbook sheet choice, selected
cell/header validation and all row concerns remain a separate mapping/staging gate.
Neither a clean scan nor container admission approves medicine identity, formula
values, price/tax, unit conversion, classification or import commit. A formula
concern remains unresolved after file admission. No original source bytes or
protected error text enter an event, log or command receipt.

This storage/protocol boundary is verified with controlled GCS HTTP and scanner
protocol fixtures. It is not a real-cloud upload, real-malware scanner, uploaded
batch endpoint or supported-model browser acceptance. The eventual worker must
still recheck current batch state, source generation and applicable owner authority
in its guarded commit, publish through the transactional outbox, and expose honest
pending/rejected/unavailable states and original-command recovery.

A source inspector receives a separate bounded buffer. If it changes that buffer,
inspection fails instead of scanning changed bytes under the original object's
checksum. The scanner retains the original storage bytes, including when an
inspector retains its argument. The hosted mutation regression first observed a
nil error for a mutating validator at run 47663931483; keep that failure evidence.
This correction must ship before enabling a caller of the new source-scan method.

### Proposed durable import batch contract for #619 — next implementation

The complete workflow remains unfinished. Source intents, private upload/scan,
reusable mapping revisions, retained previews and reasoned row proposals are now
deployed and available through the dedicated Catalogue proposals capability; see
[release evidence](../../deployment/releases/2026-12-07-catalogue-proposals.md).
The current route/payload authority is the [Pharmacy contract](../../api/domains/pharmacy.md),
not the proposed operation list below. Complete all-row validation/matching,
qualified review, sign-off, row effects and reconciliation remain missing. Keep
all #619 and MI-10–15 requirements, including non-drug items and tenant-private
missing medicines. Existing parser/storage/scan/proposal foundations do not
replace this work.

**Owner and authority.** PharmaConnect owns batches, immutable source intents,
mapping profiles/revisions, row staging, review decisions, sign-offs and row-effect
receipts. Drug master remains the sole canonical medicine/version owner; Workforce,
IAM and the professional owner supply current scoped authority. The route prefix
is `/v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports`, entering
through Global API. Verify the account preconditions, tenant, exact parent/outlet
and action on every command/read and again after storage/scanner IO. Out-of-scope
is 404, absent route permission 403, unavailable required authority/audit 503.
A supplied ID/header, management role, release value or source-scan receipt grants
no import, clinical or financial authority. Do not create a module-private access
grant vocabulary or settle open ORG decisions. Reviewed import preparation/read
and qualified review/commit bindings must use IAM's owning assignment contracts;
unavailable professional/policy authority leaves consequential work blocked.

**Proposed operations and recovery.**

- `PUT /:batch` creates an immutable source intent: client UUIDv7 batch/file IDs,
  bounded passive filename, exact CSV/XLSX MIME, original size and SHA-256. Server
  derives tenant/outlet/actor/time. Same actor and intent recover the original
  create result; changed content/actor under the identity conflicts. `GET /:batch`
  and the paginated collection return authorized current progress, without bytes.
- `PUT /:batch/source/content` verifies exact intent bytes, ensures create-only
  quarantine outside locks, then reauthorizes and commits the matching immutable
  generation plus ID-only scan request in one owner/outbox transaction. An unknown
  storage result recovers the same object; it never creates another source.
- The existing dedicated evidence-worker model drains scan requests using the
  new source-only validator/scan admission. It rereads current batch/source/attempt
  before committing a release. A superseded generation cannot inherit a verdict.
  Scanner, storage or audit failure stays pending/unavailable; no accepted scan is
  fabricated. A released source permits authorized source access, not row commit.
- `PUT /:batch/mappings/:command` binds explicit worksheet choice, exact source
  generation/hash, reusable profile revision, bindings and expected batch version.
  Profiles contain headers/formats, never copied file values or medicine facts.
  Same-pharmacy reuse across outlets still needs current source-profile and target
  outlet authority. Another tenant is never an implicit customer/facility scope.
- `PUT /:batch/validations/:command` durably accepts bounded row staging/matching
  through the outbox. Return 202 only after the job intent commits. Expose progress
  and paginated rows; do not present queued work as a finished dry run. Keep one
  active validation/commit generation per batch, bounded worker concurrency/chunks
  and the existing retry/dead-letter/recovery owner. No external IO inside locks.
- `PUT /:batch/rows/:row/decisions/:command` appends attributable corrections and
  qualified classification decisions tied to the exact raw/mapped/source versions.
  Consultants cannot resolve professional classification merely by preparing data.
  Do not invent new statutory schedules, tax rates, credentials or review powers.
- `PUT /:batch/signoffs/:command` binds a full reviewed preview fingerprint:
  file/sheet/mapping, normalized values and exact units/currency, row dispositions,
  master release/version and policy/decision evidence. Changed material invalidates
  affected sign-off. Unresolved mandatory classification concerns block the whole
  batch; invalid rows may be explicitly rejected, never silently omitted.
- `PUT /:batch/commits/:command` rechecks the complete batch gate, then applies
  accepted rows through the same owner commands used for manual catalogue changes.
  Each row, attributable audit, event and original effect receipt commit atomically.
  Persist each row's command identity before execution. Lost response/restart first
  recovers the same receipt; retries never invent replacement command IDs.
- `GET /:batch/reconciliation` reads one authorized snapshot. Paginated row reports
  and private CSV downloads reauthorize and audit disclosure; CSV escaping never
  changes retained original evidence. Client cancellation does not undo work.

**Rows, data meaning and history.** Retain a row for every original data position,
including every repeated local code. Use uniqueness on `(tenant,outlet,batch,row)`;
`UNIQUE(batch,local_code)` would discard one of the duplicate rows that #619 requires
both to be reported/held. Group duplicates under the owner's canonical code
normalization while retaining the original cell text/kind. Numeric spreadsheet
identifiers must not regain guessed leading zeros. Missing values remain unknown.
Mapping a price column never guesses major/minor units, currency, tax or pack
conversion. Require explicit reviewed source formats and exact decimal/integer
conversion; invalid precision/overflow is held. Never parse money as binary floats.

GTIN matching checks current exact pack/formulation and declared pack/unit agreement;
structured matching retains all distinguishing identity fields. Fuzzy similarity
is a human-review candidate, not equivalence or approval. Absent master content
stays unresolved or follows a reviewed tenant-private product/curation command.
Non-drug items need their own supported item-class/HSN/GST behavior, never fabricated
molecules/ingredients to fit a drug shape. No import publishes a global master.
No opening batches/stock, prescription, dispense, invoice, payment or ledger effect
is authorized by creating catalogue items. Preserve exact original source versions.

Before every remaining row effect, recheck current source/policy and the owner's
current actor/outlet authority. A source change, revocation or dependency outage
stops unsafe remaining work and exposes a recoverable state; it does not erase
previous committed rows, receipts or their historical versions. Revalidation and
fresh qualified sign-off are required for changed intent. File/mapping/review and
commit histories are append-only; cancellation never deletes accepted evidence.
Original-source/report retention needs the owner's approved policy, not an invented
legal default. Keep raw filenames, cells, commercial values, private reasons and
credentials out of events, logs and general progress/metric labels.

**UI and acceptance.** Deliver source selection/upload/scan status, worksheet and
mapping/profile reuse, paginated match/concern review, professional review/sign-off,
unknown-result recovery, commit progress and complete reconciliation as one usable
journey. Account/outlet/permission/release changes withdraw private queries, drafts,
File/blob references and late responses. Include clear held/unavailable/conflict
states, exact named products/packs/units, keyboard/focus and narrow-screen behavior.
Do not enable incomplete panels through a broad release flag.

Use real owner persistence/RLS/audit and actual UI → Global API → owner/worker
acknowledgement in hosted synthetic acceptance. Include the 40 accepted/3 invalid
preview, duplicate codes, GTIN-pack conflict, absent/mismatched classification,
non-drug/private products, changed/replayed commands, source/authority changes,
failed audit, response loss and process restart. Measure actual 5,000-row validation
and commit against #619's five/ten-minute budgets; a parser benchmark does not prove
them. The first-five-customer 90% automatch metric, licensed/current Indian source
and supported-model/qualified review evidence remain separate required gates.

### Mapping library implementation status — 2026-12-07

The released proposal preparation now has immutable reusable profile revisions,
account-bound opaque save recovery, bounded heads/history, exact current profile
application and independently authorized same-pharmacy cross-outlet reuse.
Hosted owner run 47759688789 on 77328590 and selector run 47761208472 on e39b83a1
passed. The new revision/retirement editor changes name/state/format and ordered
bindings with a fresh reason, rereads current heads and preserves uncertain
commands. Hosted editor run47762827688 passed on0cf4fc96; the subsequent proposal
release includes this preparation UI. Full mapping-library browser acceptance
remains outstanding.
See the exact evidence in `docs/qa/2026-12-07-catalogue-import-preview.md`.
Reasoned proposals are now released; automatic matching, qualified review/sign-off,
per-row commit/reconciliation, licensed-source acceptance and the full Domain02
journey remain incomplete. The linked release evidence records the specific
approved migration and availability changes.


## Proposed exact concentration identity continuation (#619 / MI-01 / MI-11)

The current `validationSameStrength` admits only one numeric value and unit and
holds every source ingredient with `per_value` or `per_unit`. Extend the retained
identity processor to compare a single ingredient's explicit numerator and
explicit denominator against the exact published version. The import spelling is
`<value> <unit> / <per-value> <per-unit>`; whitespace around the one slash is
optional. Both numeric values use the existing bounded decimal grammar and exact
rational comparison. Both units remain case-sensitive. Decimal representation
may differ; numeric values and each unit must equal the source independently.
Do not divide to a ratio, scale either unit, infer a missing denominator or turn
a combination product into a single-ingredient match. Existing simple strengths
continue to require a source with neither denominator field.

Drug Master retains the sole ingredient/formulation/pack owner; PharmaConnect
only records a private identity result against that published version. This
changes no prescription, classification, clinical rule, stock or professional
authority. Existing tenant/outlet/actor checks, publication admission and review
requirements remain. A mistaken match could hide a different concentration:
unit-case, independent numerator/denominator, different pack, ratio-equivalent,
missing/zero/malformed denominator and combination-product cases must stay held.
Fixtures use named TEST records and supply no treatment or real clinical data.

This is a new identity algorithm, not a silent redefinition of retained v1
receipts. Before implementation ships, advance the validator to
`catalogue-identity-v2`, add canonical Go/Zod read compatibility for retained v1
and new v2 receipts, and append a guarded forward migration for the immutable
chunk snapshot's version constraint. Do not edit an applied migration or rewrite
old outcomes. Original chunk GET recovery must remain byte-equivalent. Existing
v1 processing cannot append a v2 chunk: progress reports `input_changed`, new work
uses a new explicitly versioned validation intent and old evidence is retained.
Verify these transitions with real owner persistence and SDK fixtures before
release. API and shell need compatible validators before activation; migration
and live availability remain separate approved actions.

The first regression drives `resolveValidationWork`, rather than only a parser,
and requires the exact published product version and ingredient data for three
explicit spellings. Ten adverse spellings must retain the existing general identity concern and no
source. The focused hosted immutable-input target now also selects the existing
matching suite. Observe that regression fail before changing implementation;
then add version/migration/recovery contracts and owner/SDK/browser evidence.
The initial test/design commit changes no production implementation or flag and
is not merge-ready. Full concentration, multi-ingredient, professional review,
import effects/reconciliation and Domain 02 acceptance remain open.


### Concentration candidate and first failure evidence

Hosted run 47911052555 on 7a9f531f reproduced all three missing positive matches:
expected `matched`, actual `review_required`. All adverse cases remained held;
the test incorrectly expected a field-specific concern, whereas unresolved GTIN
candidate identity uses the existing general `identity_requires_review` concern.
The assertion now follows that contract and still requires the held status and
absence of a source. No production error/concern behavior was changed.

The candidate compares exact positive decimal quantities for each side of a
single concentration slash, preserving unit case and the unchanged published
source. It advances the algorithm to v2 and expands the canonical wire enum to
read v1/v2. Legacy fixture files remain untouched. A five-case SDK suite was
observed failing only its v2 envelope against the old generated v1-only schema;
with the regenerated schema all five cases pass, including unknown-v3 refusal.

The append-only 0089 migration preserves the deparsed existing snapshot constraint
and substitutes only its v1 version predicate with v1/v2 acceptance. It refuses a
missing/ambiguous/unvalidated predecessor, uses five-second lock and sixty-second
statement limits and never updates stored evidence. It has no automatic down
migration: reverting the matcher image leaves v1/v2 schema compatibility in place;
removing v2 support needs a separately reviewed forward migration after retained
v2 evidence and consumers are accounted for. No production application is implied.

The owner regression installs retained v1 evidence through the existing forced
SQL admission/completion controls. It requires original GET and same-ID PUT replay,
unchanged row outcomes, v1 progress provenance with `input_changed`, refusal of a
v2 continuation, a fresh explicit validation yielding v2 and foreign-tenant denial.
Actual migration/owner/lint/registry and full matching checks remain pending.
Generator parity, five SDK wire tests, gofmt and diff checks passed locally; no
local application, database, Go compilation or container runtime ran.


### Hosted concentration candidate evidence

The missing-match red was 47911052555 on 7a9f531f. Candidate 4a86b502 passed
focused matching/input/release/architecture run 47913360050 and the owner, SDK and
lint jobs of 47913367377. Its actual SQL version test retained v1 row outcomes,
recovered the same GET/PUT receipt, reported v1/input_changed, refused a mixed v2
continuation, accepted a fresh v2 intent and denied a foreign actor. The SDK job
passed 220 cases; actual Go/pnpm cache restoration and job logs were inspected.

The initial registry job generated the 0089 inventory entry but correctly refused
uncommitted output. Its uploaded inventory was copied byte-for-byte in 3d8afcbb;
registry run 47914020115 then passed generation, check and committed parity.
Built-browser run 47914952425 on 3d8afcbb passed both independent and hospital-owned
proposal/identity recovery, retained-row and normal-production-lock assertions.
This fixture still uses its existing simple-strength source; exact concentration
parsing is established by the matcher test, not claimed as a concentration browser
fixture. No production migration or capability change occurred. Full importer,
qualified source/review, clinical consumers and Domains 01/02 remain unfinished.
