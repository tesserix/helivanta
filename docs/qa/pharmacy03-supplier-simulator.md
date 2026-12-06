# Pharmacy 03 synthetic supplier test profile

Refs #490, #1991 and #2013. On 6 December 2026 the user authorized mock supplier
testing now, with a real distributor connected later. This test-owned counterparty
lets integration development proceed without a vendor contract. It is not a
production supplier, tenant, product API, financial rule or credential provider.

## Running the test counterparty

From the repository root with Node 24:

```sh
node --test --test-timeout=10000 scripts/lib/supplier-simulator.test.mjs
```

The tests mount `createSupplierSimulator` from
`scripts/lib/supplier-simulator.mjs` on an ephemeral loopback HTTP server. Each
test creates its own connection, credential and synthetic order identities and
closes its server. Importing the module opens no listener. Nothing is registered
in the product API, deployed, added to feature flags or sent to a distributor.
There are no external dependencies or real contacts. Do not mount this handler
in an application server or put real orders, identities or credentials into it.

## Reference protocol

The candidate wire source is now `contracts/supplier-exchange.json`; the
simulator reads its profile, model field sets and bounds. Generate/check the
Supply Go and shared Zod models with `node scripts/generate-supplier-exchange.mjs`
and `--check`. The [draft sender and owner bridge](../superpowers/specs/2026-12-06-supplier-transmission.md)
must not be mistaken for an already exposed product endpoint.

`PUT /synthetic/v1/orders/{order_id}` submits one immutable test document.
`GET` on the same path recovers its retained acknowledgement. Both require the
per-instance test bearer credential. The configured connection is authoritative
for this simulator; a document cannot select a different connection. Unknown
scope returns 404, missing/wrong credentials 401, invalid input 400, unsupported
media 415, changed intent 409 and an unavailable counterparty 503. Responses
carry `synthetic: true`, the reference profile and `Cache-Control: no-store`.

The JSON profile is `helivanta-synthetic-supplier.v1`, with exactly these fields:

| Field                       | Reference rule                                                                            |
| --------------------------- | ----------------------------------------------------------------------------------------- |
| `profile`                   | Exact profile name above                                                                  |
| `connection_id`, `order_id` | Canonical lowercase UUIDv4/v7; path order must match                                      |
| `revision`                  | Positive safe integer; a changed revision under the same order conflicts                  |
| `lines`                     | 1–100 unique lines                                                                        |
| Line `id`                   | Canonical lowercase UUIDv4/v7                                                             |
| Line `supplier_sku`         | 1–100 uppercase ASCII letters/digits, dot, underscore or hyphen; starts with letter/digit |
| Line `units`                | Exact integer string, 1–1,000,000,000; no decimals or numeric coercion                    |
| Line `unit_code`            | 1–32 lowercase ASCII letters/digits, underscore or hyphen; starts with letter             |

JSON uses `Content-Type: application/json`. The file profile uses `text/csv`
with UTF-8, LF or CRLF, an optional final newline and this exact header:

```csv
profile,connection_id,order_id,revision,line_id,supplier_sku,units,unit_code
```

Each following row is one line, repeating the same profile, connection, order
and revision. The restricted ASCII field grammars require no CSV quoting;
quoted, embedded-comma, blank-row and mixed-scope documents are invalid. Both
profiles share the same document identity and canonical field values. Line order
is significant; object-key order and insignificant JSON whitespace are not.
Inputs are bounded to 64 KiB. Each simulator instance retains at most 1,000
distinct orders; existing exact replays still recover after that cap.

The acknowledgement returns the original connection/order/revision and, per
line, `line_id`, `accepted_units`, `backordered_units` and `rejected_units` as
exact nonnegative integer strings. Their sum must equal the requested units.
`decideLine` supplies the test scenario; its default accepts the whole line.
An invalid scenario fails without accepting a document. The first accepted
document returns 201; identical retries through either transport return the
original receipt with 200. Conflicting retries preserve the original receipt.

## Failure scenarios and actual evidence

The host test can call `setUnavailable(true)` to refuse before acceptance or
`dropNextResponse()` to close the next new acknowledgement response after the
remote effect. A GET or identical retry then recovers that original effect.
Controls are in-process test handles, not public administration endpoints.

The 19 loopback tests cover exact replay; overlapping, incomplete concurrent
uploads; partial allocation; JSON/CSV shared identity; outage and recovery;
response loss; conflicting content; credentials/scope; malformed/oversized input;
duplicate lines, unsupported fields and invalid unit/count/allocation bounds.
The concurrency test first returned two 201 responses; moving the retained-state
check after body completion produces one 201 and one 200 with identical receipts.
The REST, partial, CSV, outage and response-loss scenarios were also observed red
before implementation. CI runs the same focused suite with a ten-second bound.

## Boundary and remaining integration work

This mock retains its receipts in process memory and loses them when its test
instance ends. It proves remote-protocol behavior within one test lifetime;
it does not prove restart durability. Real owner/outbox/inbox/Temporal persistence
must remain real in integration/restart tests. An acknowledgement is not evidence
of approval, source dispatch, physical delivery, GRN, stock release or payment.

The internal candidate now has a combined real-PostgreSQL/Node test: commit the
original buyer-approved source transmission, send CSV outside transactions, lose
the accepted response, reload the original document, GET the same receipt and
persist separate immutable acknowledgement/audit evidence. It also checks
concurrent identical receipts, conflicting content, source/tenant denial,
observer Staff mismatch, direct SQL line/quantity rejection and atomic rollback.
Run `go test -race -run '^(TestReferenceSupplier|TestSupplierTransmission|TestSupplierReferenceTransmissionStorage|TestSupplierReferenceConnection)' ./internal/modules/supply`
from `backend/` with real test dependencies. No application build is required.
The focused hosted workflow runs that suite and the contract privacy gate.
Private connection-revision tests additionally verify exact tenant/source and
hospital/department isolation, dedicated configuration-purpose restrictions,
protected-field JSON exclusion, canonical loopback destinations, tenant-bound
credential references, historical replay without undoing later disablement,
concurrent identical/conflicting edits and atomic configuration/audit rollback.
These are row-scope tests, not current operating/Staff admission or live sending.
Preparation additionally binds expected connection version and configuration
digest, with an exact-revision composite FK and a SQL check of the latest active
source-scoped configuration. Tests reject stale/disabled/expired/future or foreign
bindings, preserve original command recovery after disablement, and verify that
configuration fields never enter the remote document. The actual Node response-
loss test configures the recorded connection to the test process endpoint before
preparation; the remote identity and commercial units stay unchanged.

Current exact-source Staff/connection admission and guarded preparation
PUT/original-receipt GET are implemented, with owner, native API and browser
acceptance remaining separate evidence. The SDK uses the canonical command/receipt
and explicit original PUT replay; its HTTP doubles do not prove deployed duty
admission. Durable attempts/continuation, process restart, actual dispatch and
the sender UI remain unfinished. Private
configuration now has scoped APIs and a component-tested form/history workspace;
native Staff/browser acceptance remains open. These internal
storage helpers do not authorize their caller or accept external client-posted
acknowledgements. The combined test is not native sign-in or full-domain proof.
Extend the reference scenarios for reviewed catalogue mappings, ASN and invoice/
return documents as those end-to-end vertical flows are implemented. Product
wire models remain owned by canonical `contracts/` inputs, not this fixture.
Never copy supplier SKU/units into a medicine or stock master or bypass mapping,
licence, price/tax, receiving or approval checks to make a synthetic test pass.
Provider-specific mapping and contract tests will adapt a real vendor protocol
to the owner contract; replacing this simulator's URL alone cannot establish
production compatibility. #490 and the full Domain 03 matrix remain open.

## Native preparation through the public procurement journey

The compound-admission job in `.github/workflows/supplier-workflow.yml` executes
`TestPreEmploymentPersonReviewPreservesInactiveJoiner`. Its existing public
hospital buyer approval/source acceptance journey now also calls
`assertPublicReferencePreparation` for both warehouse and pharmacy sources.
These new scenarios require exact-head hosted results before claiming success.
The short supplier-exchange reference job does not execute this larger journey.

The assertions consume the actual incoming order delivered after supported
buyer preparation and independent approval. They activate real reviewed IAM
Staff duties, configure a synthetic connection through the Global API, and check
that configuration cannot prepare, sending cannot disclose private configuration,
and a historical reader cannot prepare. Preparation leaves the incoming source
order unchanged. Immutable receipt validation checks all original commercial
lines and units and excludes private operator/configuration fields. Changed or
duplicate commands conflict; foreign tenant/location/order, graph outage and
revoked duty withhold evidence. Original replay after the separate source
acceptance retains its initial receipt; a new reviewed reader can read that
evidence without gaining sending authority. No supplier HTTP or physical/financial
effect is requested. Browser Staff sign-in, restart recovery, dispatch authority
and the full procurement matrix remain separate required acceptance.
