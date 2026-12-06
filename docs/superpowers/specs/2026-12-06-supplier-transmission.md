# Supplier transmission and retained acknowledgement

Candidate implementation under #490 / #1991 / #2013, 6 December 2026. Depends on
the [synthetic supplier profile](../../qa/pharmacy03-supplier-simulator.md) and
the [full procurement design](2026-12-06-pharmacy-procurement.md). No production
activation or full-domain completion is implied by this design.

## Current source and first integration boundary

`supplierorder.Decide` records independent buyer approval as `offered` and sends
an `approved` directed exchange. The seller owner receives it as `incoming`.
Its own independently attributable decision changes that state to `accepted`.
`order_authority.go` requires the exact source product, organization, location
and current operating duty, or hospital/department Staff authority. The current
model represents platform-linked bilateral parties. It must not be coerced into
a non-platform supplier, retail buyer or implicit financial authorization.

The first reference-profile bridge will transmit that already buyer-approved
source document to a synthetic supplier back-office counterparty and retain its
acknowledgement for the supplier operator's review. The original buyer source
epoch, input digest, exact product versions, line IDs and units remain bound.
A remote acknowledgement does not impersonate a seller Staff member, call
`supplierorder.Apply` with a fabricated signatory, accept an order, dispatch
stock or change the buyer's commitment. Supplier review and physical/financial
commands retain their existing owners and current authority checks.

Independent retail buyer scope, externally registered vendors without a platform
identity, full priced quotes/requisitions, amendments/backorders and supplier
catalogue/ASN/invoice/return documents remain required by the complete Domain 03
plan. This first supported source boundary does not remove that scope.

## Canonical reference protocol and sender

`contracts/supplier-exchange.json` owns the candidate reference JSON/CSV order
document and acknowledgement models. Its profile, field sets and bounds are also
read by the simulator; generated Go/Zod outputs are not edited independently.
The current sender supports only the synthetic protocol at an explicit loopback
IP and port. It rejects hostnames, non-loopback destinations, URL credentials,
paths, queries/fragments and redirects. It obtains the test credential through
an injected source on each operation, bounds request/response work to five
seconds and 64 KiB, and reuses the strict bounded trade decoder.

Both JSON and CSV retain one original order/connection/revision/line identity.
Every response must identify itself as synthetic, match the entire original
scope and revision, contain each line exactly once and conserve its exact units
across accepted, backordered and rejected quantities. Unknown/duplicate JSON
keys, malformed/unbounded values and partial/foreign receipts are refused. A
PUT's unavailable response remains uncertain; the client performs no automatic
resubmission. GET recovery distinguishes an absent receipt from unavailable or
conflicting evidence. This client does not claim to authorize its caller.

The Go sender tests exercise both wire formats and actual interoperability with
the Node simulator, including response loss after acceptance, original-receipt
recovery, cross-profile replay and changed-intent conflict. These are protocol
tests, not database, actor, deployed UI or restart acceptance.

## Internal preparation storage checkpoint

The candidate now freezes original buyer-approved seller order evidence into an
append-only, forced-RLS Supply record with exact source, actor/Staff and immutable
command input. A source lock checks the original version, buyer epoch, digest,
expiry, line identities and exact units before insertion. Unique tenant/order/
buyer-approval epoch identity prevents duplicate transmissions through new
command UUIDs or a different connection. The selected connection remains frozen
as evidence; it is not a second business identity for the same approval.
Preparation and a minimal opaque-resource audit commit or roll back together.
No supplier HTTP request occurs in this transaction.

The synthetic SKU is deliberately `TEST-` plus the uppercase original product UUID.
It is a fixture mapping, not an approved distributor mapping or pack conversion.
The internal preparation helper binds evidence; it does not establish current
actor, trading-consent or configuration authority. The safe connection-choice GET is now registered (see the
[HTTP contract](../../api/supplier-exchange.md)); private configuration has guarded GET/PUT/revision routes.
Guarded preparation PUT/original-receipt GET are now implemented in source; dispatch
commands, worker and sender UI remain unfinished. Attempt/continuation/restart recovery remains unfinished. This checkpoint
must not be merged as a working end-to-end supplier integration.

Focused real-Postgres/NATS race tests cover source/actor preservation, wrong tenant
and source frames, altered lines/digests/versions, duplicate business identity,
immutable history, generated JSON-null rejection and atomic audit rollback.
A historical decoder verifies the complete original fingerprint and exact source
scope. Transaction-local command preparation serializes by original order and
recovers matching original input/actor evidence before checking a later order
version. Changed actor or intent conflicts; a fresh command UUID cannot duplicate
the same buyer approval through any connection. Tests include simultaneous identical commands and
simultaneous different commands across the same or different connections, plus recovery after
an independent seller acceptance. Only the explicit seller-decision test changes
the source order; transmission preparation/recovery does not approve, receive or
move stock. Disclosure audit and current authorization remain API obligations.

### Approval identity correction

The first storage checkpoint deduplicated only tenant/order/connection. Hosted
regressions at `ca51f57d` in run `47614833859` demonstrated that the owner helper
and direct insertion both allowed a second transmission for the same buyer
approval through another connection. The correction keeps original-command
recovery first, then loads the locked owner order and checks its current buyer
epoch independently of connection selection.

Forward migration `0026_supply_reference_approval_identity` adds the unique
tenant/order/buyer-epoch constraint before removing the superseded connection
key. It does not rewrite or delete evidence and preserves migrations 0022–0025.
Conflicting legacy rows make the transaction and migration-ledger insertion
fail; they are retained for explicit review. Tests exercise upgrade with an
existing original record, legacy duplicate refusal, direct database insertion,
concurrent connections and original receipt recovery. Independent test scenarios
now use separately buyer-approved source orders instead of repeating one order
through multiple connections.

This is a forward-only correction for the unreleased reference tables. The DDL
uses a five-second lock deadline and a sixty-second statement deadline; it is
not a validated large-table or live rollout. A deployment with populated tables
needs a reviewed concurrent unique-index plan and actual capacity evidence.
Restoring the old connection key after later approval epochs could conflict with
retained history, so rollback must not delete those records. New approval epochs
still require the owner's approved state; this guard alone does not implement
amendment, cancellation, resend or external dispatch workflows.

## Internal acknowledgement evidence checkpoint

The candidate retains the first canonical synthetic acknowledgement separately
from the source order in an append-only Supply table, with a composite reference
to the original transmission, its intent digest, current observer subject/Staff,
observation time and evidence digest. Read scope derives from the parent source
under forced RLS. The database validates the complete remote identity, every
original line exactly once and exact conservation of accepted/backordered/rejected
units. It writes a minimal opaque-resource audit atomically with the evidence.

Canonical normalization orders receipt lines by the original frozen document;
it does not change quantities or mutate the received response. Identical receipts
recover the first retained evidence. Different conserved content conflicts and
leaves the first evidence intact; an invalid, partial or foreign receipt is not
stored. No source approval, stock, receiving or financial command is performed.

Real-Postgres tests cover isolation, observer Staff mismatch, concurrent identical receipts,
atomic audit rollback, immutable history and direct SQL rejection
of foreign lines, wrong revision, missing synthetic mode, JSON nulls and invalid
units. A combined real Node supplier + PostgreSQL test prepares and commits an
original transmission, sends CSV outside transactions, loses the accepted
response, reloads the transmission in another transaction, recovers via GET and
retains the original acknowledgement/audit in a separate transaction. It does
not establish process restart, durable attempt/continuation authority or UI/API
acceptance. No external client is permitted to submit arbitrary acknowledgements;
only an owner-admitted adapter response may enter this internal storage helper.
The contract privacy ledger explicitly classifies each reference field. Local
operator subject and rationale stay protected and absent from the supplier
payload; Staff references remain private owner metadata. No event publication
or additional disclosure route is registered by those classifications.

## Candidate private connection configuration

Supply's append-only `supply_supplier_reference_connections` revisions bind a
synthetic connection ID to the exact tenant, source product/organization/location
and optional hospital/department. Configuration reads and writes require a
separate server-side exchange-purpose frame in addition to the source frame;
an ordinary order context does not disclose these private rows. Transmission
purpose cannot append connection revisions. This database frame is not evidence
of current Staff admission; an owner route must establish that independently.

A revision retains its TEST-labelled name, synthetic profile, normalized loopback
IP/port, tenant/connection-bound `synthetic-test/{tenant}/{connection}` credential
reference, effective interval, status, operator and rationale. It stores no token
and opens no listener or external connection. Endpoint, credential reference,
rationale, operator and fingerprint are excluded from incidental JSON encoding;
public connection choices must use a separate canonical projection.

Identical revision commands recover their original evidence before checking a
later configuration state; recovery of an earlier active receipt does not undo a
later disabled revision. Operative reads always select the latest revision.
Changed intent or stale edits conflict. New revisions preserve immutable source identity and
history; the latest disabled revision cannot be replaced by a stale edit. A
minimal configuration audit commits atomically. Configuration supplies no buyer
approval, pharmacy eligibility, professional authority or release availability.

Each new transmission now binds the selected current connection version and
configuration digest to its immutable command fingerprint. A composite foreign
key retains that exact connection revision. The owner and database check the
entire source tuple, current revision, digest, active status and effective
interval; connection changes and preparation share one transaction lock. A
stale held snapshot is refused by SQL even after its application checks passed.
Historical command recovery happens before current-connection eligibility and
returns the original evidence without changing the latest connection state.
The supplier document keeps its original order/connection/buyer-epoch identity;
private endpoint, credential and configuration-operator details stay local.

Checking current authority and eligibility again before an actual external
effect, hospital configuration/transmission duties, private credential resolution and
durable attempt continuation remain required. The existing transport reference remains loopback-only; this
configuration is not a production distributor adapter or an end-to-end exchange.

## Candidate independent-source duties

`contracts/operating-assignments.json` now defines separate synthetic supplier
reference reader, sender and configurator duties for supplier premises and
independent pharmacy outlets. Each uses the existing current Staff/employer,
exact operating-location, independent review and acknowledged assignment model.
No existing duty gains these permissions and no assignment is created by the
template migration. Hospital-owned pharmacy department templates and transmission HTTP handlers
remain unfinished; private configuration handlers now use the distinct duties.

| Duty         | Permitted purpose                                                          | Explicitly excluded                                                     |
| ------------ | -------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| Reader       | Safe connection choices, retained transmission evidence, source order read | Preparation, private configuration and order acceptance                 |
| Sender       | Reader purposes plus preparing the immutable transmission intent           | Private configuration and order acceptance                              |
| Configurator | Safe connection choices and private configuration read/edit                | Transmission preparation/evidence and commercial order reads/acceptance |

The owning Supply module declares `supply.supplier_connection.select`, `.read`
and `.configure`, and `supply.supplier_transmission.read` and `.prepare`.
The existing platform reconciler also declares coarse tenant-admin permission
tuples; those tuples must never replace current exact-source duty admission.
The safe connection-choice GET now uses the select permission through current
exact-source operating duty admission. Private configuration GET/PUT/revision routes now use read/configure permissions;
preparation PUT and original-receipt GET now use prepare/read duties respectively.
Dispatch and attempt/acknowledgement views remain unfinished.

All six new duty templates are classified under the existing release-locked
`supplier_collaboration` capability. Its value and release eligibility are
unchanged. Template availability does not authorize a source operation, approve
an order, dispatch stock or establish financial authority.

Append-only IAM migration `0067_iam_supplier_reference_templates` expands only
the operating-template function and its captured integrity fingerprint. Migration
0055 retains its previous SQL bytes through `operating_templates_v5.sql`.
Prior authority tampering must refuse the new migration without retaining its
definitions. Catalogue tests verify duty separation and no inherited acceptance;
real migration/integrity tests are required in hosted validation. These checks
do not establish native Staff assignment, revocation or usable UI/API acceptance.

## Candidate independent-source operation admission

The internal `referenceSupplier` boundary now requests the specific reference
permission from the existing IAM operating authorizer for the verified principal,
employer kind, organization and exact premise/outlet. Ordinary order/stock
permissions are refused. Hospital/department scopes are refused until their
distinct department templates and binding admission are implemented.

The returned grant must match the complete requested source and permission and
carry a valid duty, acknowledged snapshot/epoch and reviewed Staff/link reference.
Owner work must consume the same still-active guarded transaction. A detached,
expired or mismatched callback is refused before opening owner storage; an
authorization denial/outage is propagated without executing the action.

Connection operations enter a dedicated `reference_connection` source frame:
private connection rows are purpose-scoped, while ordinary commercial orders are
invisible. Transmission operations use `seller_read`, preserving the original
source order without conferring acceptance or other order writes. Own connection,
transmission and acknowledgement writes additionally require the exact exchange
write purpose. The prospective reference migrations no longer require an ordinary
seller-write frame for those independent evidence writes. All inherited order,
hospital, exchange and partner frames are cleared for the callback and restored
when it returns, including on a refused action.

Hermetic admission tests reproduced the missing permission/scope boundary and a
detached callback that attempted to open unguarded storage; both now pass with
the race detector. The controlled-authorizer PostgreSQL test checks the actual
RLS purpose, shared backend transaction, frame restoration, valid reference
configuration/preparation/acknowledgement and refusal of a valid source-order
acceptance. It also refuses foreign or incomplete returned grants. That test is
hosted validation work; its controlled adapter does not establish native IAM,
Staff onboarding or real caller revocation acceptance.

The safe connection-choice GET calls this boundary and commits its source read
audit before disclosure. Private configuration GET/PUT/revision and preparation
PUT/original-receipt GET also call it; no dispatch command or worker does yet. Current trading consent, licence/product eligibility, release
policy and the final dispatch boundary remain separate obligations. A private connection read must use the
configuration projection; a connection-choice response must exclude its private
fields. Durable continuation must not reuse an expired browser principal.

## Guarded preparation API implementation

The exact independent-source order family now registers
`PUT .../supplier-orders/{order}/transmissions/{command}` and `GET` of that resource.
They refresh the authenticated session, verify expected account headers and use
current prepare/read duties inside the existing owner transaction boundary.
Canonical resource IDs are UUIDv7; no query parameters or hospital routes are
accepted by this slice. Release classification remains locked `supplier_collaboration`.

`SupplierReferencePreparationInput` requires explicit synthetic opt-in around the
unchanged canonical immutable intent. The server derives Staff and clock values,
retains the original order/connection/actor/input identity and commits opaque
preparation and disclosure audits. New intent returns 201; matching original
intent returns 200 even after later disablement or source acceptance. Another
command for the same buyer approval or changed original intent returns 409.

The six-field `SupplierReferencePreparationReceipt` discloses only command ID,
synthetic marker, frozen source/connection versions, original canonical document
and recorded time. It excludes operator/Staff, local reason, endpoint, credentials
and internal hashes. It contains no current dispatch or acknowledgement status.
The retained validator is shared with storage decoding; source/fingerprint failure
withdraws the projection. Audit write/read refusal returns unavailable and rolls
back a new command or withholds existing data.

Hermetic route/input/projection tests are separate from PostgreSQL owner tests.
The owner HTTP scenarios cover supplier and independent-pharmacy source models,
current duties, stale input, changed/duplicate commands, historical replay,
foreign scope, revocation, outage and write/read-audit rollback using controlled
current-authority adapters. These fixtures do not establish native Staff or
Global API/browser acceptance. The canonical SDK PUT/GET now validates the exact
command/order receipt, original PUT versions/connection, private extra fields,
duplicate lines and supported UUIDs. It uses expected-account headers, no-store,
cancellation and explicit original-command recovery without automatic retries.
SDK HTTP doubles establish client behavior, not native owner admission.

The existing compound public-order journey now additionally exercises synthetic
preparation for both independent warehouse and pharmacy sources. It creates and
independently approves the hospital purchase order through the actual Global API,
then uses the received owner order rather than inserting purchase-order records.
Separate reviewed Staff configurator/sender/reader duties are activated through
IAM. Assertions cover purpose separation, immutable safe receipts, changed and
duplicate commands, foreign tenant/location/order, graph outage, revocation and
historical recovery after the separate source acceptance. These new assertions
must pass on the exact hosted head before native API acceptance is claimed.
They remain distinct from browser sign-in or release activation. The selector is
the existing `TestPreEmploymentPersonReviewPreservesInactiveJoiner` in the supplier
workflow's compound-admission job, not the short reference-choice test suite.
Sender UI, actual dispatch and durable attempts remain required; preparation
does not schedule or perform an external effect.

## Owner persistence and remaining commands

Supply remains the transmission/document owner. Existing candidate records and
remaining owner-local work retain these invariants:

| Record                   | Retained authority and invariant                                                                                                                                          |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Connection revisions     | Exact source tuple, reference profile, approved configuration identity and private credential reference; no user-supplied arbitrary URL                                   |
| Mapping revisions        | Exact canonical source product/version and issue unit to reviewed supplier SKU; no source master creation or inferred pack conversion                                     |
| Transmission command     | UUIDv7 and actor/Staff, connection/mapping revisions, original buyer-approved order identity/epoch/digest, immutable normalized external document and command fingerprint |
| Attempt history          | Original transmission identity, bounded attempt number, started/completed observations and safe outcome; no token or raw transport error                                  |
| Acknowledgement evidence | Exact retained canonical receipt and observation, bound to the original transmission; incompatible later evidence is held for review                                      |

Use composite source/tenant keys and forced RLS on every new owner table, scoped
read audits, immutable command/attempt evidence and unique business identity to
prevent a new UUID from duplicating an order transmission. Never expire the
deduplication key before its supported replay lifetime. Retention and approved
replay windows remain an explicit activation decision.

Preparation paths extend the current exact source workplace order family,
with `.../supplier-orders/{order}/transmissions/{command}` for preparation/read.
A bounded retained-attempt/acknowledgement view remains proposed. Canonical HTTP
input, current source-scoped duties and release classifications must remain
aligned as those commands are added. Do not reuse broad directory
ownership, supplier acceptance or a client-supplied tenant as export authority.
Assignments use existing reviewed Staff/operating mechanisms; new permissions do
not imply an automatic assignment or new statutory/financial power.

In one short transaction, authorize the exact current actor/source, lock the
order and selected connection/mapping revisions, reject an ineligible or changed
order, persist the immutable transmission/audit/outbox and return its durable
receipt. HTTP must occur after that transaction. Existing identical commands
recover their original input/receipt under current read authority; changed actor,
scope or intent conflicts. Do not hold a database or authorization row lock while
calling the supplier.

## Recovery and visible workflow still to implement

| State              | Meaning and permitted recovery                                                                        |
| ------------------ | ----------------------------------------------------------------------------------------------------- |
| Prepared / pending | Durable accepted transmission intent; remote effect is not established                                |
| Sending            | Bounded attempt against the frozen identity; unavailable is not a rejection                           |
| Uncertain          | Response may have been lost after acceptance; recover original remote identity before another send    |
| Acknowledged       | Exact receipt retained; supplier Staff review still required for the existing order command           |
| Needs review       | Conflicting receipt, stale scope/mapping/order or definitive invalid response; no silent substitution |
| Suspended          | Current source, actor or connection authority unavailable/revoked; do not send anew                   |

The durable workflow must carry opaque owner record references in Temporal
history and load private payloads in activities. Current continuation authority
must be explicit; a stored expired browser principal is not a service credential.
Recheck eligibility before a new external effect. A cancellation/revocation after
dispatch begins cannot erase that effect; retain uncertainty and reconcile or
compensate through the appropriate command. Bound retries/waits, expose stuck
age and owner-controlled replay, and retain the same business identity after
restart. No automatic retry from a fresh random external order identity.

The real UI will show named source/connection/product, original order/version,
explicit synthetic mode, pending/uncertain/unavailable/acknowledged states and
separate per-line quantities. Recovery uses the same command; editing scope or
switching account clears evidence. Keyboard/focus/mobile behavior and empty,
denied and failed loads require tests through the Global API and owner database.

## Hazard and validation boundary

The main hazard is treating an external test receipt as business approval or
physical/financial completion. Separate receipt evidence, current human/owner
commands and exact source-line references prevent that. Foreign tenant/source,
revoked actor, changed mapping, concurrent preparation, lost response, restart,
duplicate/out-of-order reply, audit/authority outage and credential failure need
real owner integration tests. Do not mark #490, any full-domain matrix case or
this vertical integration complete from the passing protocol subset.

A real distributor later needs its reviewed schema, identity/credential and
egress configuration, signature/replay controls and provider conformance tests.
The loopback reference client's URL restriction is deliberate; loosening it or
changing the URL alone cannot create a production adapter.

## Private configuration HTTP slice

The next guarded slice extends the exact independent-source connection family:
`PUT .../supplier-reference-connections/{connection}`, `GET` of that resource,
and `GET .../{connection}/revisions/{version}`. Connection IDs are UUIDv7;
revision paths are canonical positive safe integers. Queries are refused.
PUT requires the current configure duty; both GETs require private read duty.
The configurator already has both; readers/senders with only select permission
cannot disclose configuration. Hospital scopes remain refused.

Canonical input requires explicit synthetic mode, expected version (zero for
creation), TEST-labelled name, loopback endpoint, active/disabled status,
effective interval and operator reason. The server derives the tenant/connection
credential reference; clients cannot supply tokens, credential references,
source/actor IDs or fingerprints. The configuration response includes ID,
synthetic mode, fixed profile, name, version, status, endpoint and effective/
recorded times. It excludes credential reference, reason, actor and fingerprint.
This private response is never reused for ordinary connection choices.

The immutable command key is verified tenant + exact source + connection ID +
expected version. Its existing owner fingerprint binds the next revision,
normalized endpoint/input and current actor/Staff; recording time is excluded.
An identical PUT returns the original revision with 200, including after later
disablement; a new revision returns 201. Changed input/actor or stale edits
return 409 without changing history. Exact revision GET permits inspection;
only replaying the identical PUT establishes its original command outcome.
A revision GET is not proof that another actor's command was yours.

Current admission and RLS precede every lookup/write. Insertion's existing
configuration audit is atomic; every disclosed response additionally commits a
minimal configuration read audit. Audit/authority/storage/corrupt evidence fails
closed with 503, source/duty denial is opaque404, and invalid input is400. Safe
errors disclose no endpoint/credential/provider detail. Reads are no-store.
Configuration performs no network call or credential resolution, grants no
transmission/order approval authority and leaves release availability unchanged.

## Private configuration index

The configurator UI also needs `GET .../supplier-reference-configurations` at the
same exact independent-source workplace. Unlike safe choices, it requires the
current private read duty and returns each connection's latest retained revision,
including disabled, expired and future-effective configuration. It is not a
selectable-connection or dispatch-eligibility response. Reuse the canonical
ten-field private configuration projection; no second connection model.

Use bounded limit1–50 and actor/source-bound sealed pagination, ordered by
latest revision recording instant/ID descending. A newer revision hides older
ones even when disabled/future. Every page commits a minimal private source read
audit before disclosure; any corrupt row, audit or current-authority failure
withdraws the page. Endpoints remain absent from ordinary choice responses.
Readers/senders with select permission cannot enumerate this private index.
There is no count/snapshot promise across requests; current authority and
configuration are rechecked by commands. Release classification stays locked.

## Current named workplace context

`GET .../supplier-reference-workplace` requires the current exact-source
connection-selection duty before reading labels through the published
`CurrentOperatingLocationGuard`. Supply's guarded owner reader now also returns
its existing legal organization name, premise name/code and timezone; its tenant,
owned-organization, active-premise, country and share-lock predicates are unchanged.
The Pharmacy reader already supplies its owner labels. No copied directory master
or extra administrator permission is introduced.

The canonical ten-field projection contains source product, organization/location
IDs, owner-provided names/code/timezone, owner revisions and observation time.
It excludes Staff identity, contacts, ownership evidence and connection credentials.
The caller receives it only after a minimal source read audit commits in the same
current guarded owner context. Empty/foreign labels, invalid timezone, source,
audit or authority outage fail closed; IDs are never substituted for missing names.
These labels identify the workplace, not a trading/licence or dispatch grant.
The API and UI remain release-locked; native Staff/browser acceptance is separate.

## Configuration workspace implementation

The source-scoped `supplier-connections` page now consumes the named workplace,
private index, immutable revision GET and configuration PUT contracts through the
shared scoped query/mutation hooks. It supports disabled-first creation, editing,
UTC intervals, required attribution reason, bounded immutable history, pagination
and explicit original-save recovery. Historical revisions are read-only and do
not replace the latest index after recovery. Canonical input validation and
server-enforced exact-source duty remain separate controls.

Private read failure withdraws fields without fabricating an empty state; access
rechecks preserve a retained uncertain save. Context changes clear old drafts and
isolate late responses. Capability withdrawal unmounts the private workspace.
Component tests cover these behaviors using actual SDK clients and synthetic
responses. The focused hosted workflow builds the Shell and checks affected
components; live native Staff/browser acceptance and the remaining transmission,
worker/continuation and restart contract are not established by these tests.
