# Durable catalogue-import row selections

Domain 02 (#619, #2012), continuing the medicine-identity/formulary specification.
A selection is a maker's retained proposal, never classification approval,
batch sign-off, a catalogue product, stock or a clinical instruction. The full
importer, qualified review and licensed-source acceptance remain required.

## Owners and admission

Pharmacy owns private upload batches, immutable previews/rows and append-only
row-selection revisions. Drug Master owns published pack/formulation identity,
source/licence provenance and current eligibility. Reuse
`stockproduct.CatalogueSource.WithCatalogueProduct` and the canonical
`stockproduct.CatalogueProduct` wire model; do not copy or independently redefine
that payload. Existing catalogue editors may prepare a proposal only against
their own actor-bound preview in a currently authorized outlet. That grants no
review, global publication, dispensing or professional authority.

Every command refreshes expected account/tenant and current outlet editor
admission before source resolution, then holds the published source callback
through final owner transaction/reauthorization. Recheck the exact current
preview version, upload source version/generation/release and mapping-profile
head/authority using existing preparation guards. A profile from another outlet
requires its independent current read scope, restoring target scope before the
write. Source/authority/audit failure cannot save a proposal.

## Wire contract and recovery

Add a canonical generated selection input: `preview_version`, `expected_version`,
`version_id`, `formulation_version_id` and a deliberate reason: trimmed,
at least five Unicode code points, at most 300 UTF-8 bytes and no control
characters. Both the canonical SDK schema and owner decoder enforce these bounds
before retention or source resolution. IDs and
versions name exact published identities; a client-supplied source object is not
authority. A selection receipt binds tenant, outlet, batch, preview, source row,
actor, command ID, version, canonical row/upload fingerprints, original input,
server time and the exact canonical source snapshot, with state `proposed` only.
Keep raw staged cells in their existing immutable owner record.

Bounded Global API surfaces:

- PUT/GET `/v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/rows/:row/selections/:command`.
- GET the same row's `selections/latest` for a nullable current head.
- GET the same row's `selections` for bounded keyset history (20 maximum).

Source IDs, snapshot, receipt version and hashes are server-derived. Selection
versions append under the existing upload-source/row serialization and unique
row/version constraints. Same command and normalized input returns the original
receipt, including after its source changes. Changed input or an occupied
expected version conflicts; a foreign private row/actor is not disclosed.
Recover an accepted original receipt before testing today's eligibility for a
new write. GET history/receipt still requires current account/outlet read
admission and original preview actor. No deletion or overwrite removes history.

Opaque browser recovery retains command identity, the four opaque source/preview
version references and scope/input fingerprints, excluding reason, raw cells and
source contents. These reference fields let reload retry the original intent
even when current search no longer returns that source; matching reason re-entry
and the original command fingerprint are still required. Bind it to account/tenant and exact
outlet/batch/preview/row. Unknown write outcomes are held; only explicit recovery
or an exact original retry may proceed. Abort never establishes non-commit.
Current source/preview changes stop new selection revisions without erasing
already accepted evidence. The later review/commit gate must bind exact current
input/source fingerprints and cannot treat `proposed` as approval.

## Persistence and UI

Use the existing Pharmacy database and one append-only selection table with
forced tenant/outlet/actor scope, original-row foreign key, immutable audit and
current-source/preview admission checks. Append migration 0087 without modifying
older migrations or weakening the existing operating/hospital purpose seals.
No queue, new service, event, stock movement, product or financial write is
needed for a bounded single-row proposal. No unbounded network call occurs
inside a database transaction. Preserve the established catalogue/Drug Master
error vocabulary; publication and private-source failures stay explicit.

The staged-row UI shows named published candidates and exact formulation, pack
and provenance, retained proposal history and reason. Selecting a pack records a
proposal only. Keep raw errors/concerns visible and do not assert that a selection
resolves them or supplies pharmacist sign-off. Source reads use Global API and
current outlet/account binding. Refresh, account/outlet change and unavailable
source remove stale choices. Preserve pending/unknown commands across reload,
with recovery and matching re-entry, and hold navigation while needed.

## Evidence and remaining scope

Observe missing SDK/route behavior before implementation. Test real owner
persistence: same/changed command, concurrent same/different commands and versions,
restart/lost response, source/preview/mapping changes during admission, current
publication and outlet/actor cutoff, wrong tenant/outlet/row/actor, failed audit
and no catalogue/stock/event effect. Test SDK strict canonical source conformance,
account transitions, opaque recovery, original retry, cursor boundaries and
malformed/foreign responses. Test rendered proposals/history and held outcomes.
Run hosted owner/Global API/architecture/schema checks and relevant UI/static
checks, regenerate actual contracts and source-review inventory, and inspect logs.

This slice introduces no reviewer eligibility or legal/clinical policy. Existing
GTIN/structured/fuzzy search can help the maker choose a candidate; automatic
matching policy, private/non-drug items, commercial/unit normalization, qualified
classification review, all-row sign-off, atomic per-row commit/reconciliation,
5k-row budgets and real matching metrics remain separate unfinished requirements.
Production migration and release still require named approval. Synthetic source
fixtures do not establish source rights or qualified content acceptance.

## Dedicated proposal availability

The user requested production availability after release22912881 deployed the
proposal implementation. Introduce `pharmacy_catalogue_proposals`, dependent only
on `pharmacy_setup`, for private source preparation, mapping, staged rows and
reasoned proposals. The separate `/pharmacy/catalogue-proposals` workspace reuses
current named pharmacy/outlet selection and the existing read/Editor permissions.
Catalogue and Stock remain ineligible; no product-adoption, classification approval
or stock command is reclassified by this change. Page, dashboard/navigation and
nested panels use the canonical release binding. Off/loading/error/account changes
withhold new controls and requests while retained browser references survive.

Pack lookup for this workflow uses GET on the exact preview row's `candidates`
resource, with current outlet read and original preview actor admission plus an
audit before the existing canonical published search. It returns at most20 ranked
candidates with explicit truncation; the maker refines the query. It has no
product/stock effects and does not authorize a proposal by itself. The SDK sends
expected-account headers through Global API. Original selection GET/head/history
become baseline continuations with unchanged current resource/actor admission;
new candidate search and writes require the proposal feature. The broader existing
medicine catalogue search retains its existing release binding.

No database migration or new service is required. The generated release contract and the
chart-owned reviewed catalogue must agree. The normal reconciler creates the
missing provider definition disabled, preserving every existing value. The
user-authorized enable uses the audited Console command after the compatible
application/catalogue deployment. Source rights, qualified review and full importer
completion remain separate; unavailable published data is explicit.
