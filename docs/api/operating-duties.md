# Independent stock operating duties

Unreleased implementation candidate; no production activation or full supplier-workflow completion is claimed. See [ADR 0064](../adr/0064-independent-operating-assignments.md) and [independent Staff identity](workforce-independent-identity.md).

Shared IAM owns the duty, immutable decisions, graph snapshot and acknowledgement. Workforce owns current Staff/account identity and employer access. The physical products own the outlet/premise and all stock records. Supplier IDs are never exposed as hospital IDs.

## Current candidate routes

Paths are relative to `/v1/iam/operating-duties/{duty}`. IDs are UUIDv7. Expected tenant and subject headers must each match the authenticated principal exactly. Responses are private, uncached and attributable.

| Method | Path                  | Behaviour                                                                            |
| ------ | --------------------- | ------------------------------------------------------------------------------------ |
| PUT    | empty                 | prepare an immutable duty for one exact current Staff/link and physical source       |
| GET    | empty                 | current lifecycle record; lifecycle activation is not a reusable authorization proof |
| GET    | `/proposal-receipt`   | maker-bound original preparation receipt, retained after later state/expiry changes  |
| PUT    | `/commands/{command}` | independently approve/reject, maker-withdraw, or revoke using expected version       |
| GET    | `/commands/{command}` | actor-bound immutable decision recovery                                              |

[operating-assignments.json](../../contracts/operating-assignments.json) owns the strict DTOs and initial templates. Run `node scripts/generate-operating-assignments.mjs` and `--check`. Shared identity descriptors derive from the Workforce canonical inputs. The generator also produces the database template-permission function; clients cannot supply arbitrary permissions.

The Staff-private directory is `GET /v1/iam/operating-employers/{kind}/{employer}/staff/{staff}/duties`. It requires the same current read and private employer-reader authority. It accepts only one `limit` and optional signed `cursor`, orders by descending `(created_at,id)`, and audits the disclosure. Staff and employer identifiers filter owner data; they never supply authority. SDK pages request at most 25 rows and reject duplicate, foreign-owner or inconsistent continuation results. Duty and retained decision payloads include `owner_tenant_id` for explicit workspace verification.

### Current worker stocktake locations

The implementation candidate `GET /v1/iam/me/pharmacy-stocktake-locations`
discovers only the current principal's acknowledged pharmacy stocktake duties.
It requires expected tenant/subject headers, accepts only one `limit` (1–20) and
optional opaque cursor, and scans immutable `(created_at,id)` oldest first.
Candidates are filtered through exact-duty current read admission; empty filtered
pages preserve continuation. Cursors are sealed to the tenant, account and route.
Owner-management permissions, affiliations and supplied identifiers do not create
a worker choice. Missing/mismatched account headers return `409 session_changed`;
malformed filters/cursors return 400, credential cutoff 401 and unavailable
graph/source/audit or inconsistent metadata 503 without partial names.

`OperatingDutyLocationChoice` is defined in the canonical operating-assignment
input. Generated `StocktakeDutyLocationChoice` aliases preserve existing SDK/Go
names and the unchanged stocktake wire contract. Pharmacy supplies current employer/outlet names, code, country and
timezone through its guarded source reference; IAM does not join or persist a
second Pharmacy master. Each choice identifies its exact duty, template label,
assigned permissions, snapshot/epoch and expiry. Assigned permissions are a
display hint; every action independently rechecks its current authority. Invalid
names or timezone are unavailable data, never replaced with IDs.

This is a baseline continuation so a current read duty can locate retained work
when new stocktakes are withdrawn. It does not enable a page, grant a duty, expose
hospital-owned pharmacies as independent employers or release `pharmacy_stocktake`.
The worker-discovery and named stock-choice acceptance remains tracked in
[#1686](https://github.com/tesserix/helivanta/issues/1686) and the
[worker discovery design](../superpowers/specs/2026-11-23-stocktake-worker-discovery.md).

### Current worker receiving locations

The unreleased `GET /v1/iam/me/pharmacy-receiving-locations` directory uses the
same bounded, audited current-source discovery, restricted to
`pharmacy.inventory_receiver.v1` and exact-duty `pharmacy.stock.read` admission.
The stocktake directory remains restricted to stocktake templates and its current
read permission. Both use the canonical `OperatingDutyLocationChoice` descriptor;
no alternate master or tenant-wide worker permission is created.

The unreleased `/pharmacy/working-receiving` page names each current employer,
outlet and duty, linking only to its existing exact-outlet receiving route.
Its dashboard shortcut requires the same canonical destination availability and
current account-bound directory. Loading, account transition and failed refresh
hide old names and links. An empty filtered page retains continuation. Directory
reads and outlet choice create no stock movement. See the
[design and acceptance boundaries](../superpowers/specs/2026-12-07-receiving-worker-discovery.md).
Full native personal-worker re-login/two-outlet acceptance remains pending.

Initial templates include `supply.inventory_receiver.v1` and
`pharmacy.inventory_receiver.v1`. Both permit own-source quarantined
receiving/history and the published stock-reference purpose. They do not authorize
release, dispensing, dispatch, hospital/patient access or financial approval.
Pharmacy receiving has its own exact-outlet product consumer, with real owner
receipt/replay/isolation coverage; this does not establish native worker or full
supplier-workflow acceptance.

Preparation/revocation requires an actual IAM owner/admin or pharmacy-owner membership with the corresponding permission. Compliance can review; auditors can read. TenantAdmin is implicit. Current employer-manager access is additionally mandatory for new decisions, and reader/manager access for retained reads. The IAM membership and employer access rows remain locked through the command, so deletion cannot race a completed authorization check. Structural employer registration remains a separate TenantAdmin bootstrap action.

The target must have uninterrupted current IAM membership and a current active, independently reviewed Staff/account link under the typed employer. Preparation binds exact Staff/link, organization and premise/outlet versions. A separate reviewer approves that immutable basis; raw maker/target identity and known historically approved aliases cannot satisfy independent review. The original proposal remains immutable when withdrawn, rejected or revoked.

## Projection and current use

Approval responds `approved_pending_activation` and commits the snapshot, history, immutable command receipt, audit and outbox together. External graph publication runs after commit. Partial or unavailable projection leaves the duty ineffective and retries the same immutable key. Acknowledgement rechecks current membership, source and Staff basis under the owner command. A changed basis or expiry revokes the pending revision; a delayed acknowledgement cannot undo explicit revocation.

`active` means the exact projection was acknowledged. Each product action must still call the current operating authorizer. That check combines the graph with the exact current duty/epoch/acknowledgement, time interval, uninterrupted membership, current source and current Staff/link revision. The current credential-revocation watermark is checked under the existing credential lock through commit. Ordinary sign-out invalidates the old session; it does not erase a still-valid business duty.

The callback receives only a typed scope, permission, duty/snapshot/epoch and Staff/link reference. Private IAM and Workforce database purposes are restored before product work. No scoped permission enters tenant-wide resolution. Source/identity/graph failure denies the action; unavailable integrations are not represented as an empty or zero-valued stock report.

## Product consumption and limits

SupplyConnect receipt recording, bounded receipt reads, scoped barcode lookup and identity reconciliation accept this current operating scope in addition to their existing administrative observation path. The scope is rechecked for every request, including GET recovery. The stock owner sets only an exact receipt-purpose database context; it does not grant access to unrelated party, bin, delivery or directory APIs. Original intake remains quarantine with zero available units after product identity matching.

The drug-master command-bound reference holds the publisher's source lock through the consumer transaction's commit. Its system read cannot release the only publication lock before the stock write commits. Reconciliation preserves the observed receipt and canonical published pack/unit basis; it does not make stock sellable.

The independent Staff editor now lists scoped duties and supports approval, rejection, maker withdrawal and revocation. Supplier preparation chooses an actual current warehouse/depot and a reviewed account, binding their current versions. The SDK validates exact preparation/decision receipts; ambiguous saves freeze intent and recover using GET, while an explicit rejected original write allows refresh. Read refusal hides private results. These are component-test and real-owner API results, not completed OIDC/browser acceptance for a receiver-only account.

This candidate still needs receiver-only navigation and browser acceptance, pharmacy product consumption, qualified quality release/balances/reservations/dispatch, bilateral supplier grants, hospital receiving/discrepancies and financial composition. Current licence, professional and exact Maharashtra/Odisha policy checks remain necessary at the applicable commitment boundaries. These administrative/identity records are not those checks.

Candidate IAM migration: `0038_iam_operating_duties`; candidate source migrations remain unreleased. Prepare and verify the final public-repository release, exact migrations and Kargo image promotion before seeking the required named production approval.

### Stock-quality duty expansion

The additive `supply.stock_quality_reviewer.v1` template permits source-scoped
`supply.operations.read`, `supply.stock.review` and
`drugmaster.stock_reference.read`. It follows the same independent Staff/link,
review, projection acknowledgement and current eligibility gates as receiving
duties. It does not inherit receiving or dispatch permissions. See
[the stock review contract](supply-stock.md#independent-stock-quality-review-candidate--8-november-2026).
The original template SQL is retained in `operating_templates_v1.sql`; future
catalogue expansions apply through additive migrations rather than rewriting
migration 0038.

The next order candidate adds `supply.order_acceptor.v1` and
`pharmacy.order_acceptor.v1`, permitting source-scoped
`supply.supplier_order.accept` and `.read` only. They grant no receiving, quality
review, reservation, dispatch or financial authority. IAM 0043 applies the
expanded function; `operating_templates_v2.sql` retains the exact published 0041
function bytes. See [the supplier order candidate](supplier-orders.md).

## Staff preparation workbench

The Staff editor prepares duties for both independent pharmacy employers and
supplier employers. The operator selects from the canonical catalogue filtered
by employer kind, including receiving, order acceptance and physical fulfilment;
warehouse quality review is a separate template. No arbitrary permission list is
accepted. The exact active reviewed account/Staff versions and selected current
outlet or warehouse/depot are submitted to the existing IAM owner API. Pharmacy
structural organization/outlet versions are immutable version 1, as enforced by
PharmaConnect's current operating-location guard; regulatory eligibility is a
separate product-owned check at use.

Source and reviewed-account pages retain their server cursors and expected
workspace headers. Refused reads hide preparation. Role maximum validity is
checked before submission as well as by IAM. Ambiguous proposal responses freeze
the original command and recover its immutable receipt. Preparation and approval
never substitute for acknowledged activation or current authorization. New preparation and approval for inactive
Staff require an active current directory record and a fresh independently
reviewed account basis; reactivation does not revive old duties. Hospital Staff
use the separate reviewed employment, account-link, department posting and
pharmacy-relationship workflows. See
[the preparation design](../superpowers/specs/2026-11-09-pharmacy-staff-preparation.md).

## Native operating-access governance source candidate

The separate canonical `iam.operating_access_reviewer.v1` bundle contains only
`iam.governance.operating.manage` and `iam.governance.operating.review`. Each
grant names one independent pharmacy or supplier employer. Tenant, hospital,
department, outlet and premise scopes are rejected. Existing account-link,
hospital assignment and operating-duty templates keep their permissions.

IAM's closed `WithGovernanceSource` mapping recognizes these two capabilities
and uses its current native-owner or exact-grant authority, credential watermark,
membership incarnation, validity and canonical employer topology. Revoked or
absent source denies; dependency failure is unavailable. This grants no stock,
clinical, financial or operating permission and creates no Workforce manager or
Staff row. Existing operating-duty routes retain their legacy administrative and employer
checks. Separate native routes below use the current operating governance source
while retaining all current Staff/link, location, membership and independent
decision checks. Source support alone does not establish complete Staff and
pharmacy acceptance.

The canonical Go/Zod template enum expands additively; clients must refresh it and
reject unknown keys. The source-only increment needed no schema migration; native consumption below
adds IAM0050. The
existing IAM governance ledger keeps immutable versioned keys and source facts;
rollback stops issuance/consumption of the new template and retains history.
Database source cases for both employer kinds, current owners/delegates, wrong
scope/purpose, source revocation and missing topology are acceptance gates.

## Native operating-duty administration candidate

### Native workspace consumer

The candidate `/workforce/operating-access` page is linked from Staff access for
operating-governance users. It selects an authorised employer and a qualified,
independently reviewed Staff/account choice before showing native duties. Native
preparation uses only the qualified location projection and its exact structural
versions; a missing or mismatched Staff/account basis refuses preparation without
reading legacy directories or catalogues. Existing legacy callers keep their
original consumers and use the same canonical proposal/decision forms.

The page holds its original tenant/account while a command is unconfirmed.
Employer/Staff navigation is frozen, changed access hides cached private labels,
and receipt recovery sends GET only with the original ID/input/context headers.
An account switch cannot rewrite that intent or repeat the original PUT. A denied
receipt remains unconfirmed; an explicit receipt recheck for restored access does
not create another command. Ordinary session-ended behavior still requires sign-in.
Server source and maker/target/independent-person checks remain authoritative.
Activation is shown separately from recorded approval.

Native UI and legacy-preservation component tests and Playwright discovery/denial
checks accompany this consumer. Local test collection/build is not browser or
production acceptance. Historical/ineligible-target duties, whole Staff/recipient/
posting journeys, both pharmacy ownership models and live deployment verification
remain separate open gates.

### Qualified physical source choices

`GET /v1/iam/operating-governance-employers/:kind/:employer/location-choices`
uses current operating-manage governance for the exact typed Workforce employer.
IAM composes the product-owned location interface; each product retains all SQL
and current structural facts. No legacy catalogue permission is required or
substituted. Expected tenant/account headers must match the refreshed principal.
Hidden/ungranted employers return `404`; missing coarse permission is `403`;
stale context is `409`; source, owner, support or audit failure is `503` with no
partial successful page. Read refusal never falls back to a product catalogue.

The canonical `operating-assignments.json.OperatingLocationChoice` contains owner
tenant, employer kind/ID, location ID, code/name, country and exact structural
employer/location versions. It excludes addresses, contacts, private source proof,
licences, stock and financial data. Source proof remains callback-only. Each read
produces immutable, column-name-only platform audit identifying the actor and
physical resource; field values are not added to that audit contract. Duty commands
continue retaining their own exact versions and private original-source proof.

Current choices match the existing structural guard: Indian independent/chain
pharmacy outlets, or active Indian warehouse/depot premises of an owned Indian
supplier organisation. Pharmacy structural versions remain one; supplier versions
come from the current locked owner records. An inactive premise disappears, and
a later structural change produces its new version. This metadata does not
certify licences, professional eligibility, trading consent, stock suitability or
authority for a physical act; those checks remain at consequential commands.

Only single-valued `country=IN` (default), `limit` and `cursor` are accepted.
Twenty-row pages order by descending owner location `(created_at,id)`; sealed
anchors bind tenant, account, employer, kind and country. Source/session deadlines
bound the five-second read. Product owners hold shared structural locks and batch
audit before release. The dispatcher rejects foreign, duplicate, malformed,
unsupported or incorrectly ordered owner results. The SDK validates exact returned
scope, continuation and metadata, propagates cancellation and has no cached authority,
automatic retries or legacy fallback.

Candidate pharmacy0047/supply0018 add read-only purposes and retained read-policy
extensions, while fencing unrelated product reads, stock/master writes and deletion
under selection. Installed fingerprints, forced RLS, privileges and existing page
indexes fail closed if missing or changed. Context is restored before returning
to IAM. These are unapplied migration candidates; real owner/source/paging/fault
acceptance and native UI adoption remain required before workflow completion.

### Qualified Staff choices

`GET /v1/workforce/operating-governance-employers/:kind/:employer/staff-choices`
is the separate native Workforce selector. It requires current operating-manage
authority for that exact pharmacy/supplier employer and exactly matching expected
tenant/account headers. Missing coarse permission is `403`; an absent, foreign or
ungranted employer is `404`; stale workspace is `409`; unavailable source, audit
or installed support is `503`. Native failure never falls back to a legacy directory.

The strict generated `staff-access.json.OperatingGovernanceStaffChoice` projection
contains only `staff_id`, `display_name`, `staff_version`, `subject`, `link_id`
and `link_version`. Staff must be active and have an active independently reviewed
link with a matching independent Staff revision. Canonical existing Staff UUIDs
are retained, including v4; link and employer IDs use their existing v7 rules.
Target membership and identity-owner eligibility are checked again by the duty
command; the selector does not certify them or grant operating authority.

Only single-valued `status=active` (the default), `limit` and `cursor` queries are
accepted. Pages cap at twenty, ordered by descending Staff `(created_at,id)`.
Opaque cursors bind current tenant, account, employer, kind and active filter.
Each bounded read holds current source authority and shared Staff/link locks
through attributable read audit. Audit failure rolls back the disclosure. SDK
keys include the whole employer/account scope; results are uncached, cancellable,
strictly validated and have no automatic retry or legacy fallback.

Candidate WF0116 adds read-only source-purpose RLS and immutable-source audit
checks. It retains existing policies when the new purpose is absent, and closes
unrelated Workforce reads, all master writes and deletion during selection.
Function/policy fingerprints, forced RLS, runtime privileges and active-link
uniqueness support are checked before disclosure. This migration is unapplied;
real database/source/paging/rollback acceptance remains required. Qualified
product-location choice acceptance and native preparation/review UI remain unfinished.

### Qualified employer choices

Employer discovery uses `GET /v1/workforce/operating-authority-scopes` through
the Global API. Workforce owns the employer identity/name; IAM owns the current
nonclinical owner or exact `iam.operating_access_reviewer.v1` grant. Each returned
row contains only `employer_kind`, `employer_id`, `name`, `can_manage` and
`can_review`, generated from `staff-access.json.OperatingGovernanceEmployerScope`.
Only pharmacy/supplier employers with at least one currently authorised capability
are disclosed; no source grant, Staff, contact or product stock data is returned.

Exactly one expected-tenant and expected-subject header must match the refreshed
principal (`409 session_changed` otherwise). Missing coarse operating governance
permission returns `403`; absent root-specific authority filters that root out;
unavailable identity, source, database or audit returns `503`, without a partial
successful page. This read never grants access or creates a legacy manager.
Each disclosed capability is rechecked and audited inside the source callback.

The sealed list scans at most twenty candidates per page, descending by
`(created_at,id)`, with at most four simultaneous source checks and a five-second
overall source budget bounded by session expiry. An empty visible page can have
`has_more:true`; follow its opaque cursor. Cursors bind tenant, subject and route.
SDK requests cap pages at twenty, propagate cancellation, reject duplicates,
unknown fields, rows without authority and inconsistent continuation metadata.
Query keys include tenant/account; results have zero stale/retention time and no
automatic retries. Names are for selection, never reusable authority. Staff and
location preparation projections and native UI adoption remain separate gates.

All client traffic uses the Global API, with these IAM-owned destinations:

| Method | Path after `/v1/iam`                                                           | Authority                                                           |
| ------ | ------------------------------------------------------------------------------ | ------------------------------------------------------------------- |
| PUT    | `/operating-governance-employers/:kind/:employer/duties/:id`                   | native operating manage                                             |
| GET    | `/operating-governance-employers/:kind/:employer/duties/:id`                   | native operating manage                                             |
| GET    | `/operating-governance-employers/:kind/:employer/duties/:id/proposal-receipt`  | native operating manage, original maker/source                      |
| PUT    | `/operating-governance-employers/:kind/:employer/duties/:id/commands/:command` | native review for approve/reject; native manage for withdraw/revoke |
| GET    | `/operating-governance-employers/:kind/:employer/duties/:id/commands/:command` | native operating manage, original actor/source                      |
| GET    | `/operating-governance-employers/:kind/:employer/staff/:staff/duties`          | native operating manage, bounded staff page                         |

`kind` is exactly `pharmacy` or `supplier`; IDs are canonical v7 UUIDs. Existing
canonical OperatingDuty input, decision, view and receipt models are reused.
Non-list commands reject query filters. The verified tenant and path employer
must match every selected resource and body. Current IAM owner/grant authority
is held throughout the transaction. Workforce verifies the source in that
current guarded context and reads only the independent employer root; it creates
no legacy manager, Staff, login link or location. Target identity/current reviewed
link, membership incarnation, location evidence and independent maker/target
exclusions remain in the existing duty engine. The source provides no stock or
professional clinical authority by itself.

Additive IAM0050 adds a private immutable administration marker and forced-RLS
source/decision records. Canonical insertion/receipt triggers emit those records;
a deferred completeness constraint prevents partial attribution. It is checked
while the command purpose remains active, before a successful API response.
Actor, employer, capability, membership epoch, credential watermark, validity,
owner membership ID or exact grant ID/version are verified on native writes.
Receipt replay requires that same current authority identity, not a replacement
grant or recreated owner membership. Preparation and command source proof never
appears in public duty views. `404` hides absent/wrong scope, administration mode
or original source; missing coarse admission is `403`; stale inputs/transitions
remain `409`; current source/dependency/integrity failure is `503`.

Existing legacy duties retain their original API and receipt semantics. Native
commands cannot adopt legacy rows, and legacy human commands cannot change a
native row. The canonical projection worker still acknowledges valid approvals
or revokes an invalid target using its service-bound path. Native projection and
target operating-authority consumption verify the installed source support;
source expiry/revocation cuts off future administrative commands and replay,
while completed target duties retain their own current identity, location,
validity and explicit revocation checks.

The migration verifies the preceding assignment integrity before adding purpose
policies, then refreshes that checked baseline. Native support pins policy,
function and trigger definitions, enabled state, forced tenant RLS and protected
TRUNCATE privileges. Purpose-scoped membership reads select only actor/target;
unrelated IAM writes stay denied. A selected duty/version index bounds source
receipt validation. Failed attribution, audit or outbox work rolls back with the
canonical mutation. No new infrastructure is introduced. Native UI/SDK adoption,
remote acceptance of the new API/migration and the full both-model live Staff and
pharmacy journeys remain required. This candidate has not been deployed.

### SDK administration context

`OperatingDutyStaffScope.administration` is an explicit client context: absent or
`"legacy"` retains the existing duty routes; `"governance"` selects the employer-bound
native routes for preparation, reads, decision commands and GET-only recovery.
Unknown values, empty strings and explicit `null` fail before a request. The mode
is part of the query key and is never added to canonical command bodies. A denied
native command or receipt does not retry through legacy authority. The client
continues to bind responses to verified tenant/actor expectations, exact employer,
Staff, request ID and retained intent. Mode selection is routing context, not
server authority. Qualified discovery and native UI adoption remain outstanding.

## Candidate retained employer-duty inbox

`GET /v1/iam/operating-governance-employers/:kind/:employer/duty-inbox` returns
canonical `OperatingDuty` heads through Global API under refreshed
`iam.governance.operating.manage`, held current IAM owner/exact employer reviewer
source and the Workforce employer-owner gate. It includes native duties for
changed, inactive or unlinked Staff and closed physical locations; it does not
claim current target eligibility. Legacy duties remain excluded. No target Staff
actor, identity lookup, copied master or new permission template is introduced.

The default and maximum limit are 20. Only one limit/cursor and optional fixed
`status=all` are accepted. The sealed cursor binds tenant, account, employer ID,
kind and fixed status. Scan at most 21 heads using IAM0051's concurrent
`iam_operating_employer_inbox` index on tenant/kind/employer/native marker and
descending creation/ID. Each successful page commits
`iam.operating.employer_inbox.read` against the logical `iam_operating_employers`
resource and employer ID before disclosure. Responses are no-store. Missing
coarse authority is 403, hidden source/employer 404, changed credentials 401,
malformed input/cursor 400 and unavailable owner/records/audit 503. In particular,
a read-audit constraint failure is unavailable, not a business conflict or empty
success. Retain the existing five-second authority budget.

The native employer page offers **Manage existing duties** independently of
current reviewed-Staff choices. Retained records use canonical revoke and maker
withdrawal commands and exact GET recovery. New preparation and independent
approval stay in the current reviewed-Staff flow. History is labelled explicitly;
old identifiers and reasons are not fresh identity/location verification.
Refused reads hide cached details. Pending commands freeze navigation/page
changes; dirty forms use the leave guard. Acknowledged decisions invalidate both
current Staff and retained employer queries.

The candidate adds actual-owner bootstrap assertions for sealed paging/account/
employer/kind isolation, read-audit rollback, source cutoff and revocation after a
Staff revision invalidates its old link. Native browser checks now navigate to
retained version-4 revoked heads for both models without fallback or extra writes.
Local unit/SDK tests and compilation do not prove those new runtime assertions
pass. The index and route remain unreleased; full lifecycle, effective product
access and deployed acceptance remain separate gates.
