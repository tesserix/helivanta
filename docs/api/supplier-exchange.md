# Synthetic supplier exchange — unreleased

Supply owns synthetic connection revisions, transmission intent and retained
acknowledgement evidence. This candidate implements a loopback reference
protocol, not a named distributor contract. It does not complete #490 or activate
`supplier_collaboration`. The [transmission design](../superpowers/specs/2026-12-06-supplier-transmission.md)
records the remaining dispatch command, durable recovery and sender UI work.

## Internal transmission approval identity

Transmission preparation records intent without contacting a supplier. Its business key is
verified tenant + owner order + buyer-approval epoch, independently of the chosen
connection or command UUID. The retained connection revision and digest still
bind the private transport configuration. A matching original command/actor/input
recovers its original record before later source-state checks; another command
for the same approval conflicts even through another connection.

Migration 0026 adds the same unique key in Supply's database without rewriting
existing evidence. Conflicting legacy rows refuse the migration and preserve
history for explicit review. This constraint does not authorize another buyer
epoch, approve an amendment or dispatch to a supplier. External transmission
commands, dispatch authority and durable continuation remain unfinished.

## Reference-table purpose protection

Forward migration `0027_supply_reference_purpose_protection` adds restrictive
read/write and delete policies to all three reference evidence tables for the
existing operating-location-choice and shared-shipment purposes. Those purposes
cannot disclose private connection configuration or transmission evidence. The
normal reference-exchange scope, actor checks and immutable evidence remain intact.

The migration first verifies both existing policy-integrity checks. Prior policy
or function drift refuses installation rather than approving a changed authority
boundary. It then extends those checks to include the new restrictive policies;
later tampering continues to fail closed. No existing policy or owner record is
rewritten. Five-second lock and sixty-second statement limits bound application.
There is no automatic down migration; older application images remain compatible
with the added restrictions.

Missing purpose coverage makes existing owner reads unavailable; weakening the
support check could expose private evidence. Regression acceptance therefore
requires both existing purpose-support checks to succeed, exact restrictive
policy coverage, predecessor-drift refusal without partial installation, later
policy-drift denial and the real shared-shipment/current-Staff regression suites.
Hosted results are recorded in the candidate PR; this migration does not release
supplier exchange or establish production acceptance.

## Preparation command and original receipt

`PUT /v1/supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/transmissions/:transmission`
records synthetic intent under current exact-source
`supply.supplier_transmission.prepare` duty. `GET` of the same resource requires
current `supply.supplier_transmission.read` duty. Both authenticate and verify the
expected account before path/body processing, require canonical UUIDv7 resource
IDs and reject query parameters. Hospital routes are not exposed by this slice.
Both routes retain locked `supplier_collaboration`; no release value is enabled.

Canonical input `SupplierReferencePreparationInput` explicitly opts into synthetic
preparation and reuses the immutable `SupplierReferenceTransmissionInput`:

```json
{
  "synthetic": true,
  "intent": {
    "expected_order_version": 1,
    "connection_id": "019a55c0-1111-7111-8111-111111111114",
    "expected_connection_version": 1,
    "reason": "TEST review original supplier intent"
  }
}
```

Unknown/duplicate fields, null or missing input, false synthetic mode, invalid
versions, unbounded/control-containing rationale and caller-supplied actor,
endpoint or credential fields are rejected. The persisted v1 intent format is
unchanged. Actor/Staff and current time come from the guarded server transaction
and database clock. The owner locks the order and connection, checks the original
approved version/epoch/lines and selected connection, then commits immutable intent
and opaque audit evidence. No HTTP, worker dispatch or source-order acceptance
occurs in that transaction.

New intent returns 201. Matching original ID/actor/input returns the same receipt
with 200 before later order/connection eligibility checks; it never reactivates a
connection or changes the order. Changed actor/intent, stale source/connection or
another command for the same buyer approval returns 409
`supplier_reference_transmission_changed`. A later disablement or seller acceptance
does not erase the original receipt. `GET` may disclose that historical intent
under current read authority without implying current eligibility or an attempt.

`SupplierReferencePreparationReceipt` contains only `id`, explicit `synthetic`,
`source_order_version`, `connection_version`, the canonical original `document`
and `recorded_at`. The document retains profile, connection/order/buyer epoch and
exact synthetic line SKU/units. Operator/Staff, rationale, private configuration,
credentials and internal hashes are excluded. There is no current dispatch or
acknowledgement status in this immutable receipt.

Each successful read, command response and replay commits a minimal
`supplier_reference_transmission_read` audit. Insert/disclosure audit failure
returns 503 and rolls back a new intent or withdraws an existing response;
absence/denied scope is opaque 404 and unavailable current authority is 503.
Native Global API/Staff/browser acceptance for these new routes is not
established by SDK, component or schema checks. External send/recovery commands,
attempt history and durable continuation remain separate unfinished work.

The API package exports `prepareSupplierReferenceTransmission` and
`getSupplierReferencePreparation`. Both use the Global API with expected-account
headers, no-store and cancellation. They validate canonical, strict six-field
receipts and the requested command/order identity, refuse duplicate line IDs and
unsupported evidence UUIDs, and withhold malformed/private response bodies.
PUT additionally requires the original source/connection versions and connection
ID in the returned receipt. The document revision is the buyer-approval epoch,
not the source-order version. GET reads retained evidence; it does not verify that
the current caller originally prepared it or that a supplied intent was committed.
Only identical original PUT replay recovers that command under the server's
current actor/Staff checks. There are no automatic retries or generated replacement
command IDs. Cancellation, malformed success and response loss can leave the
outcome uncertain; callers must retain the original command/input for explicit
recovery. These SDK tests use synthetic HTTP responses, not deployed admission.

## Current preparation access

`GET /v1/supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/transmission-preparation-access`
checks the current exact-source `supply.supplier_transmission.prepare` operating
duty and the visibility of the selected order. It accepts no query parameters.
Authentication and expected-account preconditions run before path processing.
Hospital/department sources remain unsupported. A successful read commits an
opaque `supplier_reference_preparation_access_read` audit and returns `204` with
no payload and `Cache-Control: private, no-store`.

This is a UI observation of the sender's current duty, not an eligibility
reservation or a dispatch permit. It neither prepares a transmission nor checks
a selected connection, changes an order, contacts a supplier or grants authority.
The preparation PUT independently rechecks duty, order and connection. Readers,
configurators, foreign scope and missing orders receive opaque `404`; changed
expected account is `409`, revoked credentials `401`, and unavailable authority,
storage or audit is `503`. Query/path validation uses the existing `400` contract.

The SDK's `checkSupplierReferencePreparationAccess` uses the Global API,
expected-account headers, cancellation and no-store. It accepts only `204`,
distinguishes denial from unavailable authority and never retries automatically.
A payload such as `{"can_prepare":true}` cannot substitute for this response.
The sender UI and durable dispatch remain separate unfinished work.

## Safe connection choices

`GET /v1/supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-connections`

Clients use the Global API at `/api/v1/supply/...`. The verified account and
current exact-source `supply.supplier_connection.select` operating duty are
required. Supported source products are independent supplier (`supply`) premises
and independent pharmacy (`pharmacy`) outlets. Hospital/department scope is
refused pending its distinct authority contract. Tenant administrator membership
alone is insufficient. Reader, sender and configurator duties have separate
purposes; this selection permission confers no configuration, sending, order
acceptance, stock or financial authority.

The route is classified under the existing release-locked
`supplier_collaboration` capability. Registration does not establish deployed
availability or authorize activation.

The only accepted queries are `limit` (1–50, default 50) and `cursor`. Cursors
are opaque, sealed to the authenticated actor and source path, and must be
returned unchanged. Each response has `data` and `page` (`has_more`,
`next_cursor`, null when exhausted). A successful empty page means no currently
eligible connections; an unavailable source is an error, never an empty success.
Responses use `Cache-Control: no-store`.

Each data row uses canonical `SupplierReferenceConnectionChoice` from
[`contracts/supplier-exchange.json`](../../contracts/supplier-exchange.json):

| Field         | Meaning                                         |
| ------------- | ----------------------------------------------- |
| `id`          | Original source-bound connection UUID           |
| `synthetic`   | Always `true`                                   |
| `profile`     | Fixed synthetic reference profile               |
| `name`        | TEST-labelled connection name                   |
| `version`     | Selected immutable revision                     |
| `valid_from`  | Inclusive effective instant                     |
| `expires_at`  | Exclusive expiry instant                        |
| `recorded_at` | Revision recording instant and pagination key   |
| `observed_at` | Server instant at which eligibility was checked |

Only a connection's latest revision can be eligible. A latest disabled,
future-effective or expired revision hides that connection; an older active
revision never becomes selectable again. Pagination orders by descending
`recorded_at`, then `id`. This is a current view, not a snapshot held across
requests. A selected revision is not a reservation: preparation and dispatch
must independently recheck current eligibility and authority.

Endpoint, credential reference, configuration operator, rationale, fingerprint
and commercial order data are absent. Supply validates each retained record
before projecting it; one corrupt record fails the page. A minimal source read
audit must commit in the same guarded owner transaction before disclosure.
Authority and audit failures fail closed.

| Status | Contract                                                                   |
| ------ | -------------------------------------------------------------------------- |
| 200    | Bounded, audited page, including a genuine empty page                      |
| 400    | Invalid/unknown query, limit, path or cursor/context binding               |
| 401    | Missing authentication or revoked scoped credential                        |
| 404    | Source missing, unsupported or current scoped duty denied; opaque response |
| 409    | Expected account/subject context changed; reopen the workspace             |
| 503    | Current authority, owner storage, audit or retained evidence unavailable   |

The API package exports `listSupplierReferenceConnections`, validates both
request bounds and the strict canonical response, propagates cancellation and
expected-account headers, and rejects private extra fields, duplicate IDs,
invalid continuation and ineffective observations. It preserves unavailable
errors separately from empty results.

## Evidence and remaining acceptance

Hermetic Go tests cover safe projection, effective-time boundaries, denied and
unauthenticated requests. SDK tests cover request context, strict responses and
unavailable/empty distinction. Hosted owner tests exercise real PostgreSQL
paging, immutable latest-revision behavior, source/tenant isolation and atomic
read-audit refusal. A separate Global API test uses actual IAM, Workforce and
OpenFGA owners for reviewed duty activation, revocation and authority outage.
These hosted tests must pass on the exact proposed head before relying on them.
Synthetic token fixtures and controlled owner tests do not establish browser
Staff sign-in, production vendor compatibility or the complete workflow.

Configuration browser acceptance, native acceptance of preparation/read APIs,
current dispatch eligibility, private credential resolution, durable attempts/restart
recovery, hospital duties and the sender UI remain unfinished. Acknowledgement
never approves an order, moves stock, creates receiving evidence or completes finance.

## Private connection configuration

The exact independent-source family above additionally registers:

- `PUT .../supplier-reference-connections/{connection}`: current `supply.supplier_connection.configure` duty.
- `GET .../supplier-reference-connections/{connection}`: latest retained revision, current `supply.supplier_connection.read` duty.
- `GET .../supplier-reference-connections/{connection}/revisions/{revision}`: exact retained revision, same private read duty.

Connection IDs are canonical UUIDv7. Revision paths are canonical positive
integers up to 9,007,199,254,740,991. Query strings are refused. Both source models
use exact current IAM admission; ordinary reader/sender selection permission
cannot read the endpoint or configure a connection. Hospital scope remains
refused. All three routes retain `supplier_collaboration` release classification
without activating it.

`SupplierReferenceConnectionInput` is canonical in `supplier-exchange.json`:
`synthetic:true`, `expected_version` (0 for creation, maximum
9,007,199,254,740,990), TEST-labelled `name`, `endpoint`, `status` (`active` or
`disabled`), `reason`, `valid_from` and `expires_at`. Name is 6–100 characters,
reason 1–500; surrounding whitespace/control characters are refused. The endpoint
accepts only normalized HTTP loopback IP with explicit port (1–65535), no
hostname, URL credentials, non-root path, query, fragment or redirect. An
optional root slash is normalized away. Effective instants
are RFC3339, retained at UTC microsecond precision; expiry must follow start.
A new active revision must not already be expired. No network call occurs.

The server derives the credential reference from verified tenant and connection
ID. Unknown/duplicate fields, client-supplied credentials/actor/scope and bodies
over 64 KiB are refused. The configuration response is a separate ten-field
`SupplierReferenceConnectionConfiguration`: `id`, `synthetic`, `profile`, `name`,
`version`, `status`, `endpoint`, `valid_from`, `expires_at`, `recorded_at`.
Credential reference, operator, reason and fingerprint are absent. This private
response must never replace the safe connection-choice projection.

The durable command key is verified tenant + source + connection ID + expected
version. Its fingerprint binds normalized next-revision input and current
subject/Staff, excluding recording time. A new revision returns201. An identical
PUT recovers the original revision with200, even after a later disablement;
it does not change the latest revision. Changed input/actor or stale expected
version returns409 `supplier_reference_changed`. Exact revision GET allows
inspection but does not establish that another actor's command was yours;
replay the original PUT to recover its outcome.

Insertion's configuration audit is atomic. Every successful read or PUT response
additionally commits a minimal `supplier_reference_connection_read` audit before
disclosing the endpoint. Audit failure rolls back a new revision and returns503;
no retained record or private fields are returned. Dependency failure likewise
fails closed. Missing/invisible source or private duty returns404, invalid body/
query400, missing/revoked authentication401, expected account mismatch409.
Responses are no-store. Configuration supplies no transmission, order, stock,
receiving or financial authority.

New hosted tests cover both owner source frames, immutable replay after
disablement, source/duty privacy, and audit rollback. The Global API native-owner
test covers supplier configurator review, authority outage/revocation and denied
private access after replacing it with a reader duty. Until those tests pass on
the exact head, these scenarios are unverified. Pharmacy native duty/browser,
UI, dispatch and recovery acceptance remain open.

The API package now exports `getSupplierReferenceConfiguration` (latest or exact
revision) and `configureSupplierReferenceConnection`. Both use the Global API,
expected-account headers, no-store and cancellation. They parse strict canonical
responses, reject credential/provenance extras, foreign IDs/revisions and invalid
loopback endpoints, and sanitize malformed response errors. PUT sends the exact
original input and requires its next revision in the receipt; retries remain an
explicit caller action. The SDK response is retained evidence, not proof of
current connection eligibility or a completed transmission.

## Private configuration management index

`GET /v1/supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-configurations`

This separate collection requires current `supply.supplier_connection.read` duty
at the exact independent supplier premise or pharmacy outlet. It returns the
latest retained revision for each connection, including disabled, expired and
future-effective configurations. They remain manageable without becoming
selectable or eligible for dispatch. Ordinary safe connection choices retain
their separate select permission and active/effective filter. Hospital scopes
remain refused; tenant administrator membership or selection duty alone cannot
disclose this index.

Each data row reuses the ten-field private configuration projection above.
Endpoint disclosure requires the same current private read authority; credential
reference, rationale, operator and fingerprint stay absent. A corrupt row fails
the whole page. The index never returns older revisions in place of a later
disabled/future revision.

Only `limit` (1–50, default50) and opaque `cursor` are accepted. Pages use
`{data, page:{has_more,next_cursor}}`, descending latest `recorded_at`/`id`
keyset order, and actor/source-bound sealed cursors. The view can move between
requests; it is not a snapshot or a reservation. A successful empty page means
no retained configuration in the currently authorized source; unavailable
identity, duty, storage or audit returns503 rather than empty success.

Every page commits a minimal `supplier_reference_configurations_read` source audit
before disclosure, including empty pages. Audit failure withdraws the entire
response. Headers, errors, strict queries, no-store, source isolation and release
classification follow the private configuration contract. The index performs no
write, network or supplier effect and activates no release capability.

`listSupplierReferenceConfigurations` uses the Global API, expected-account
headers and cancellation, validates bounded strict pages and each canonical
private configuration, and refuses duplicate IDs, invalid endpoints, private
extras and malformed continuations without exposing raw response data. Both-source
owner tests cover latest disabled/future/expired revisions, sealed continuation,
foreign scope and disclosure-audit failure. The native-owner Global API supplier
test covers current configurator admission, revocation and selection-only reader
denial. These index tests require exact-head hosted evidence before acceptance;
configuration browser acceptance and pharmacy native Staff proof remain open.

## Current workplace display context

`GET /v1/supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-workplace`

Current `supply.supplier_connection.select` operating duty is required for the
exact independent employer/location. The owner reader resolves current names
through the existing published operating-location contract, under the same
active guarded transaction. It does not grant broad directory access or rely on
client-supplied labels. Hospital scope remains refused. Query strings are refused.

Canonical `SupplierReferenceWorkplace` returns `source_product`,
`source_organization_id`, `source_location_id`, `organization_name`,
`location_name`, `location_code`, `time_zone`, `organization_version`,
`location_version` and `observed_at`. Names/code/timezone come from the current
source owner. They are not new directory masters or a claimed synthetic identity.
Organization/location versions describe that observation, not current trading,
licence, professional or dispatch eligibility. No Staff, contact, ownership,
credential, endpoint or operator-rationale fields are disclosed.

A minimal `supplier_reference_workplace_read` audit must commit before response.
Invalid/empty source labels or timezone, foreign source evidence, missing owner
reader, authority outage, storage or audit failure withdraw all names. No UUID or
invented-label fallback is permitted. Standard private reference errors and
no-store apply; no pagination envelope is used because this is one exact source.
The route retains locked `supplier_collaboration` classification and activates
nothing.

`getSupplierReferenceWorkplace` uses the Global API with expected-account headers
and cancellation. It validates the strict canonical response against all requested
source IDs/product, safe nonempty labels and a supported IANA timezone. It preserves
owner denial/unavailability and sanitizes malformed response errors. Both-source
controlled-owner tests cover disclosure, source/authority/label failures and atomic
audit refusal; the real-owner Global API supplier test verifies current names,
revocation and selection-only reader access. Exact-head hosted evidence is required
before relying on these new scenarios. Pharmacy native Staff/browser acceptance remains unfinished.

## Private configuration workspace

The source-scoped Shell page
`/suppliers/stock-owners/:product/organizations/:organization/locations/:location/supplier-connections`
verifies the current account, resolves owner-provided workplace names and loads
the private management index. It supports new disabled configurations, revision
editing and bounded read-only history. The page and its
`supplier.reference_configuration` panel use locked `supplier_collaboration`.
The existing source fulfilment page retains its `unreleased` classification;
its connection link additionally requires private read/configure permissions and
the destination capability. A link grants no operating duty.

The form uses the canonical input contract, explicit UTC dates and an operator
reason. Unchanged source timestamps retain their original precision. Pending
saves freeze the original connection ID and input; uncertain responses offer
only an explicit replay of that original save. A later conflict after an
uncertain response does not prove the first attempt failed. Recovery refetches
the latest index and never inserts an old active receipt as current state.
An initial definitive stale-version refusal retains the draft but requires a
fresh revision selection before another edit.

Current workplace, private list or history read failures withdraw private fields;
they never become an empty list. Access restoration can recover the retained
original save. Account/source changes reset drafts and isolate late responses;
capability withdrawal removes the panel. Drafts are held in component memory,
not browser storage. Navigation warns about unsaved work and that leaving an
uncertain save does not cancel a possible committed revision. Browser restart
recovery and transmission continuation remain separate unfinished work.

Component tests exercise real SDK requests with synthetic HTTP responses; these
prove rendered states and request intent, not deployed duty admission or browser
sign-in. The focused supplier-exchange workflow now includes supplier component
tests, Shell type/lint checks and a hosted production build. Native Staff/browser,
dispatch, durable transmission and real-vendor acceptance remain open.
