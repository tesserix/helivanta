# Schema sources, ownership and data dictionary

The candidate synthetic supplier transport wire models are owned by
[`contracts/supplier-exchange.json`](../../contracts/supplier-exchange.json).
Run `node scripts/generate-supplier-exchange.mjs` (or `--check`) for the Supply
Go and shared Zod outputs plus the reference-transmission SQL shape and acknowledgement-conservation bounds. The reference simulator reads the same profile,
field sets and bounds. The sender is under development; these types do not
authorize disclosure or implement a real vendor protocol. The registered, unreleased
[safe connection-choice GET](supplier-exchange.md) uses the canonical
`SupplierReferenceConnectionChoice` projection and current exact-source duty admission.
See the [transmission design](../superpowers/specs/2026-12-06-supplier-transmission.md).
Private reference-connection revisions are owned by Supply's
[`supplier_reference_connections.sql`](../../backend/internal/modules/supply/supplier_reference_connections.sql).
The internal persistence record is not a wire model; endpoint and tenant-bound
test credential references must stay private. The choice projection excludes those fields; the canonical private configuration input/response is separately guarded by
current read/configure duties. Transmission command APIs remain unimplemented.


The unreleased IAM manual-person identity contracts are owned by
[`contracts/manual-person-identity.json`](../../contracts/manual-person-identity.json).
Generate with `node scripts/generate-manual-person-identity.mjs`; append `--check`
to verify the Go/Zod outputs. The generator also emits SQL bounds for the
operator-only source import. Models and internal transitions confer no clinical
authority or application-role source access.
See [the implementation boundary](manual-person-identity.md).

The draft pharmacist-verification command contract is
[`contracts/pharmacy-verification.json`](../../contracts/pharmacy-verification.json).
Run `node scripts/generate-pharmacy-verification.mjs` (or `--check`) to generate
Go models/rules and browser Zod models. Decision inputs remain draft: no decision
API, clinical role, evidence authority or dispensing gate is registered. The same
source now owns recorded-prescription response models and the explicitly
unreleased [review-source context](domains/pharmacy.md#recorded-prescription-review-source-169-unreleased-candidate).
That context grants no clinical authority and does not supply a final reviewed-state hash.
See the [scope and delivery record](../design/pharmacist-verification.md#slice-1--draft-command-intent-contract)
for its authority boundaries and outstanding release gates.

[Contract index](README.md) · keep one authoritative definition per concern

The current-person review candidate uses
[`contracts/workforce-person-reviews.json`](../../contracts/workforce-person-reviews.json)
and `node scripts/generate-workforce-person-reviews.mjs` (also supports `--check`).
It generates owner `person_review_types.go` and API `person-review-contract.ts`;
edit the canonical input, not those outputs. Input pointers distinguish omitted
or null account-subject fields from an explicitly empty subject for a non-digital
worker. Human findings/independence and legal transitions additionally require the
owner guards documented in [Workforce](workforce.md). The shared emitter now
honors canonical array minima; its existing Staff template permission list also
retains its declared minimum of one. All 17 dependent generator checks passed.

## Source hierarchy today

| Concern                                           | Authority                                                                                   | What it does not prove                                                          |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| Registered HTTP method/path/permission/pagination | Actual `bootstrap.Modules` + `platform.Router` declarations                                 | Request/response field conformance or runtime enablement                        |
| HTTP payload and business validation              | Owning Go handler/input/response projection, plus canonical JSON generator input where used | A database row or TypeScript interface alone is not the HTTP contract           |
| Storage columns/constraints/RLS                   | Registered SQL migrations in declared order, including embedded SQL                         | A `CREATE TABLE` list is not the final schema after later alterations           |
| Event subject/payload                             | Module `/contract/events.go`, producer and consumer validation                              | Generated structural JSON Schema does not impose semantic validation at runtime |
| Selected shared Go/Zod models                     | Existing `contracts/*.json` plus the matching generator                                     | These files use custom dialects, not standard JSON Schema/OpenAPI               |
| Reviewed current clinical HTTP description        | `contracts/api/clinical.openapi.json`                                                       | This is a limited descriptive pilot; current handlers are not generated from it |
| Planned product/schema                            | Explicit proposal in a domain specification                                                 | Not deployable or approved until owner/consumer/security review                 |

The proposed OpenAPI-first direction in #4 needs a migration decision. Preserve existing JSON-driven generation until a reviewed replacement can generate equivalent Go/Zod validation. A second handwritten model for the same operational API would create drift. The new clinical pilot covers handlers without an existing canonical generated HTTP model.

## Existing canonical inputs

| Input under `contracts/`            | Scope / generator                                                                                                                                                                                                      |
| ----------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `organization-identity.json`        | Organization identity bindings; `generate-organization-identity.mjs`                                                                                                                                                   |
| `country-profiles.json`             | Country/tax vocabulary; `generate-country-profiles.mjs`                                                                                                                                                                |
| `trading-policy.json`               | Reviewed policy requirements/access/versions; `generate-trading-policy.mjs`                                                                                                                                            |
| `pharmacy.json`                     | Organization/outlet, catalogue, inventory, safety and accounts inputs; `generate-pharmacy-contract.mjs`                                                                                                                |
| `catalogue-import-selections.json`  | Proposed private row-selection/recovery DTOs; `generate-catalogue-import-selections.mjs`. Composes the existing canonical stock-product source type; server persistence/UI remain under development.                   |
| `catalogue-import-validation.json` | Bounded immutable identity chunks, row evidence and progress DTOs; `generate-catalogue-import-validation.mjs`. Composes canonical Pharmacy concerns/issues and stock-product/snapshot types; compiled-unreleased. |
| `supply.json`                       | Parties, licences, premises, access and operations inputs; `generate-supply-contract.mjs`                                                                                                                              |
| `emergency-dispatch.json`           | Dispatch/receiving models, commands, states and capabilities; `generate-emergency-dispatch.mjs`                                                                                                                        |
| `workforce-enrollment.json`         | Staff enrollment; `generate-workforce-enrollment.mjs`                                                                                                                                                                  |
| `workforce-directory.json`          | Basic directory account/version projection metadata; `generate-workforce-directory.mjs`                                                                                                                                |
| `workforce-roster-config.json`      | Versioned roster definition; `generate-workforce-roster-config.mjs`                                                                                                                                                    |
| `workforce-documents.json`          | Private staff file models; `generate-workforce-documents.mjs`                                                                                                                                                          |
| `workforce-leave.json`              | Leave policies/requests/ledger and reviewer scope discovery; `generate-workforce-leave.mjs`                                                                                                                            |
| `workforce-duty.json`               | Duty exchanges; `generate-workforce-duty.mjs`                                                                                                                                                                          |
| `workforce-overtime.json`           | Overtime configuration and decisions; `generate-workforce-overtime.mjs`                                                                                                                                                |
| `workforce-attendance.json`         | Punches/corrections/periods/timesheets; `generate-workforce-attendance.mjs`                                                                                                                                            |
| `workforce-payroll.json`            | Payroll configuration and review inputs; `generate-workforce-payroll.mjs`                                                                                                                                              |
| `workforce-credentials.json`        | Credential reviews/reminders; `generate-workforce-credentials.mjs`                                                                                                                                                     |
| `workforce-benefits.json`           | Dependents/benefits proposals and decisions; `generate-workforce-benefits.mjs`                                                                                                                                         |
| `workforce-login-links.json`        | Reviewed staff/account binding commands and history; `generate-workforce-login-links.mjs`                                                                                                                              |
| `workforce-identity-checks.json`    | Workforce identity source/projection, employment generation, draft commands/receipts and scoped permission identifiers; `generate-workforce-identity.mjs` generates shared Go/Zod models                               |
| `workforce-employment-periods.json` | Private appointment/contract draft source, commands and immutable revisions; `generate-workforce-employment-periods.mjs` generates Go/Zod models                                                                       |
| `workforce-employment-reviews.json` | Scoped immutable employment submissions, independent decisions/endings, current capabilities and source/evidence receipts; `generate-workforce-employment-reviews.mjs` generates Go/Zod models                         |
| `workforce-establishments.json`     | Standalone pharmacy employer registration (ADR-0054); `generate-workforce-establishments.mjs` generates Go/Zod models and supports `--check`                                                                           |
| `staff-governance.json`             | Candidate IAM governance grant/review/owner-notice models and fixed nonclinical source templates; `generate-staff-governance.mjs` and `--check`. Runtime source admission is specified in `staff-governance.md`.       |
| `staff-access.json`                 | IAM assignment proposals, decisions/history, owner verification/projection events and governed hospital/employer/Staff choices; `generate-staff-access.mjs` generates IAM/Workforce Go, shared Zod and owner events    |
| `partner-groups.json`               | Hospital-published partner groups, direct Staff membership/candidate/decision models and identifier-only source/change events; `generate-partner-groups.mjs` generates IAM Go, shared Zod and owner event declarations |

`organization-structure.json` owns the unreleased hospital-registration HTTP
models and organization/Workforce reference events. Run
`node scripts/generate-organization-structure.mjs` and its `--check` mode for the
Go and Zod outputs. The non-null `exists` boolean must be explicitly present on
the wire; the consumer rejects omission, null and non-boolean values. Canonical models also cover versioned hospital heads, department commands and
retained snapshots, and the identifier-only department revision event. Workforce
effective postings use their separate owner contract below.

`workforce-postings.json` owns the local preparation, proposal/review, retained cutoff,
current department-team observation and paired transfer models, and identifier-only
posting events. Run
`node scripts/generate-workforce-postings.mjs` and `--check` for Go/Zod outputs.
The generator also supplies the shared microsecond instant comparison and draft
validation used by SDK receipts. See the [candidate contract](workforce-postings.md)
for exact scope, retry, source binding, implemented local consumer gates and remaining
review/release boundaries.

Staff access definitions live in `staff-access.json.template_migrations`, an
ordered canonical history. Each entry records its IAM migration ID, safe generated
SQL filename, normalized public-definition digest, exact SQL digest and introduced
versioned templates. The generator validates the complete history before writing
outputs, preserves migration 0014 byte-for-byte and flattens definitions for the
existing Go/Zod/UI artifacts. New keys require an additive catalog entry and a
separately registered/reviewed forward migration; generation alone neither wires
the migration nor activates a product workflow. Never edit old definitions or
regenerate old SQL from the latest authority. See the
[history design](../superpowers/specs/2026-10-31-staff-template-migration-history.md).

Also inspect module-local catalogues such as `backend/internal/modules/emergency/contract/intake.json`; the top-level directory is not the complete schema universe. Existing generators often encode additional checks such as date ordering, normalization, safe integer bounds and scope constraints. Reusing field names while dropping those checks is a breaking validation change.

Staff access `template_catalogs` pins each public discovery projection to explicit
template keys and a normalized definition digest. `legacy-v1` remains the three
definitions introduced by migration 0014; `hr-intake-v1` is an explicit additive
four-definition projection. `employment-v1` separately pins the five definitions
through IAM 0021, with an employment-review-only permission bundle. Appending a template does not expand an old closed
catalog. The generator validates both histories before writes and emits Go/TS
selectors from these canonical inputs; source declarations alone do not enable
the required owner/SDK/UI workflow.

Enrollment `request_context_projection` metadata also owns the opt-in query,
version and response acknowledgment. Its generated optional body marker is
required by the owner for projected PUTs and rejected without that query; the
strict decoder in older owners rejects it before writes. SDK parsing preserves
legacy inputs that omit the marker.

`workforce-enrollment.json` field tuples are `[name, typeOrLimit, optional?]`.
The optional input flag preserves omitted properties through SDK parsing rather
than synthesizing empty-string clears. Its `profile_masters` tuples are
`[category, profileField, rejectNull, selectionOnly]`; the generator validates
complete unique reference coverage and produces Go bindings, null/selection
rules and TypeScript selector metadata. These canonical mapping records are not
HTTP request fields. Its `profile_masters_projection` metadata declares query,
version and response-marker names; Go/TypeScript constants and the default
legacy response projection are generated from the same canonical input. New
optional fields are included only in the opted-in response. Existing validation
exceptions stay explicit in the owner.

## Storage dictionary

The [generated reference](reference/README.md) groups every registered module's table declarations by migration, including HR's large versioned model. [Machine inventory](reference/inventory.json) includes migration SQL hashes, typed concurrent-index definitions (table, ordered keys and direction), grants and directed-write tables. The SQL hash covers SQL only; index metadata is a separate canonical inventory field. Read the module's `Migrations()` and its embedded `.sql` files to reconstruct the actual schema, including later constraints/policies/triggers/views. Shared tenantdb, event and audit migrations follow the actual `bootstrap.PlatformMigrations()` order; migrator bookkeeping is identified separately.

Storage invariants are local to the owner. Tenant UUIDs and hospital/outlet/premise/base/facility relationships must be checked under the relevant principal. References across product boundaries are logical owner references; a future database split must not depend on cross-database foreign keys or shared write credentials. Do not add a second patient/stock/financial master to make a consumer join easier.

Use exact money, quantity precision, unit conversions, calendar dates, UTC instants and effective versions defined by the owner. UUIDv7 is required by several newer domains but not all legacy IDs. Private file references need exact object generation/checksum and authorized release state; file name or URL is not authority. A reported clinical fact and a verified/signed result must remain different schema concepts.

## Consumer review checklist

For every resource, specify names/types, bounds, required versus missing/null/empty, enum evolution, units/currency, timestamp versus local date, ID scope/version, optimistic token, sensitive fields, response projection and source owner. For commands, add legal state transition, replay and conflicting-key behavior. For history, document correction/retention and stable ordering. For reports, define numerator/denominator, time window, exclusions, missing-data state and freshness.

Validate synthetic examples against the selected standard schema with formats enabled. Reconcile examples with real handler tests; spec validity alone cannot establish semantic or authorization correctness. A future schema registry/CI gate must test both producer and actual consumer compatibility under #710. No production data or secrets belong in schemas or examples.

Staff directory canonical input also owns the explicit HR intake projection and
HR scope capability response. `node scripts/generate-workforce-directory.mjs`
and its `--check` emit the shared Go/Zod contract; do not hand-copy capabilities.

The shared department handoff models and owner events extend `contracts/organization-structure.json`; `node scripts/generate-organization-structure.mjs` now also emits Workforce `department_link_types.go`. SDK receipt and history checks add exact identity/version and observation-state invariants. See [the owner contract](workforce-department-links.md).

The unreleased Pharmacy department relationship contract is canonical in
[pharmacy-staff-bindings.json](../../contracts/pharmacy-staff-bindings.json).
Run `node scripts/generate-pharmacy-staff-bindings.mjs` and its
`--check` mode. It generates owner Go models, the identifier-only
relationship event and SDK Zod models. Paired replacement identity/version and
approval-only attestation are validated by the generator and owner. These models
do not authorize dispensing or establish professional acceptance.

The unreleased own Staff-actor hospital choice contract is canonical in
`contracts/workforce-staff-actors.json`. Generate and verify the Go/Zod metadata
with `node scripts/generate-workforce-staff-actors.mjs` and `--check`. Its only
fields are hospital ID and current hospital name; it grants no Staff directory
or operating access. Pharmacy outlet-choice metadata belongs to the existing
`pharmacy-staff-bindings.json` contract and generator.

## Independent supplier workflow candidate

- `contracts/stock-products.json` → `node scripts/generate-stock-products.mjs`: published owner stock-reference models.
- `contracts/supply-stock.json` → `node scripts/generate-supply-stock.mjs`: quarantined physical receipts and append-only identity observations.
- `contracts/workforce-establishments.json` → `node scripts/generate-workforce-establishments.mjs`: typed pharmacy/supplier employer and private directory models, with supplier fields derived from the existing canonical directory definition.
- `contracts/workforce-independent-identity.json` → `node scripts/generate-workforce-independent-identity.mjs`: reviewed independent identity envelopes; common account-link fields/statuses derive from the hospital-neutral definitions in `workforce-login-links.json`.

All commands support `--check`. These candidates do not complete or activate supplier collaboration; see [the current identity boundary](workforce-independent-identity.md) and [stock contract](supply-stock.md).

- `contracts/operating-assignments.json` → `node scripts/generate-operating-assignments.mjs`: typed independent operating duties, immutable decisions, structural source choices and closed receiving templates. Generates Go/Zod and the matching SQL permission function; supports `--check`.

- `contracts/supplier-trade.json` → `node scripts/generate-supplier-trade.mjs`: shared source/consent wire models, pharmacy scope input validation and the directed relationship contract. Categories derive from trading-policy; supports `--check`.

Supplier access is separately canonical in `contracts/supplier-access.json` (Shared IAM consent and closed record permissions). Run `node scripts/generate-supplier-access.mjs` and `--check`; it emits `backend/pkg/supplieraccess/types_generated.go`, the data-only IAM event DTO and `packages/api/src/supplier-access-contract.ts`. Hospital capability templates remain in the immutable `contracts/staff-access.json` migration history and use `generate-staff-access.mjs`.

Operating-duty template expansions preserve the original SQL in
`backend/internal/modules/iam/operating_templates_v1.sql`; the generator's
current `CREATE OR REPLACE` function applies through additive IAM migration 0041.
Supply-stock quality and inspection models remain in `supply-stock.json` and its
existing generator. Do not edit generated Go/Zod models or the v1 SQL snapshot.

Supplier-order models and source product-version shapes are canonical in
`contracts/supplier-orders.json`; `scripts/generate-supplier-orders.mjs` emits
core Go/Zod models and the SupplyConnect data-only event DTOs. The schema
collector consumes the generated local event structs, not imported aliases.
Private local Staff/department references are absent from the directed event.
The current operating-duty SQL applies through IAM 0043; the exact prior 0041
bytes are retained as `operating_templates_v2.sql`.

Pharmacy's acquisition-finance projection and immutable bill receipt metadata are
canonical in `contracts/pharmacy-accounts.json`; run
`node scripts/generate-pharmacy-accounts.mjs` and `--check`. The generator emits
owner Go and strict SDK Zod models. Existing bill input fields remain canonical
in `contracts/pharmacy.json`; the SDK composes those inputs with generated receipt
metadata rather than creating another payable model. See the supplier acquisition
handoff in [PharmaConnect](domains/pharmacy.md).

The additive `CatalogueTemplateInput` and `CatalogueTemplateLineInput` models in
`contracts/pharmacy.json` describe the proposed outlet-template intent in the
[medicine implementation specification](../superpowers/specs/2026-12-05-medicine-identity-formulary.md#proposed-outlet-templates-988).
Their presence does not register a template API or establish approval or current
product/source authority. The owner's JSON decoder adds strict calendar-date,
UUIDv7, text normalization and control-character checks before generated binding
validation. Publication, persistence, replay and UI/consumer acceptance remain
separate implementation gates.
Canonical `variants` metadata generates the product-versus-formulation Zod
discriminated union and the corresponding Go presence checks. Generic identity
does not require a local branded product; non-applicable references are null or
absent, and conflicting identity values are rejected.

## Staff identity owner consumer contracts

Staff initiation and recipient setup consume onboarding-service staffcontract Go
models and its generated Zod package directly. Its checked dependency pins are in
backend/go.mod and packages/api/package.json. The identity owner's staff-contracts
generator is canonical; HMS does not maintain another JSON/Go/Zod copy. See
[protected initiation](staff-account-initiation.md) and
[recipient setup](staff-recipient-setup.md) for validation and acceptance limits.

`release-capabilities.json` owns release groups, dependency/eligibility policy,
API/page/panel classification and public/account-bound snapshot models. Its
generator emits `backend/internal/release/manifest_generated.go` and
`packages/api/src/release-capabilities-contract.ts`; use
`node scripts/generate-release-capabilities.mjs --check` for drift and registry
coverage. The release wire model uses explicit `enum_from: capabilities.key` and
`count_from: capabilities` directives. The generator resolves those from the
canonical catalogue, so adding a flag updates the exact Go/TypeScript vocabulary
and snapshot bounds without copying a second key list or item count. Keep those
directives rather than writing static enum/bound values. See
[release capability admission](release-capabilities.md).

## Shell operational diagnostics

The [frontend error report](frontend-errors.md) uses the canonical Zod schema in
`apps/shell/lib/frontend-errors-contract.ts`, shared by browser and collector.
It is not a backend registry route or a duplicate product wire model.

### Shared supplier shipment projection fields

`contracts/supplier-access.json` owns `PartnerShipmentOrder`, `PartnerShipment`,
`PartnerShipmentSource` and the minimal hospital-local `SupplierShipmentGrantCandidate`.
A field may declare `field_from: [contract, model, member]` to inherit an existing
concrete source-owned definition. `generate-supplier-access.mjs` resolves only the
closed supplier-access/orders/fulfilment/trade inputs before emitting either Go or Zod;
unknown or chained references fail before output writes. The projection owns its
explicit field set, while order references, agreement hashes and physical field
bounds retain their source definitions. Current organisation and premise name
bounds come from the separate supplier-trade presentation model; this does not
add metadata to the v1 machine fact-check reference. Edit the canonical inputs and run
`node scripts/generate-supplier-access.mjs` and `--check`; never hand-edit the Go
or TypeScript output. This development projection remains subject to ADR-0076's
current-authority, owner/RLS, UI and release acceptance gates.

Pharmacist-verification inputs, review context and administrative policy draft
contracts are canonical in `contracts/pharmacy-verification.json`. Run
`node scripts/generate-pharmacy-verification.mjs` and `--check`; outputs include
Go, Zod and the generated SQL policy-input predicate. The maximum draft interval
is a representation bound, not a clinical policy. See the
[unreleased preparation contract](pharmacy-verification-policies.md).

### Catalogue import mapping vocabulary

`contracts/catalogue-import-fields.json` is PharmaConnect's canonical set of
supported source-to-field targets and UI labels. Run
`node scripts/generate-catalogue-import-fields.mjs` and `--check`. It emits the
private `catalogueimport/fields_generated.go` recognizer and SDK
`pharmacy-catalogue-import-fields-contract.ts` choices/schema. The initial19
values exactly preserve the former owner switch; labels disclose minor currency
units and GST basis points without converting or validating imported values.

The SDK's staging command preflights targets against this vocabulary before
network I/O. Existing wire inputs/retained receipts still use their published
string field representation; historical reads are not reinterpreted or rejected
against today's choice list. Vocabulary changes need owner/consumer review;
this is a repository contract, not an operator-defined medicine or tax policy.
API typecheck and the focused medicine SDK job verify generation. The input
target runs parser/race/fuzz acceptance alongside vocabulary/SDK checks.
