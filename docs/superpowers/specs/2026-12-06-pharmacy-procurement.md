# Pharmacy 03 — procurement technical design

Status: proposed; source baseline `64f07008`, 6 December 2026.
Epic #1991; canonical stories #1144, #1000, #1001, #490; closure #2013.
[Journey and tldraw](../../domain/pharmacy/demand-suppliers-procurement.md) ·
[Delivery plan](../plans/2026-12-06-pharmacy-procurement.md).

## Ownership and scope

All business UI calls enter Global API. PharmaConnect owns outlet stock, reorder
configuration and demand observations. SupplyConnect owns supplier/premise and
trade references plus the existing bilateral PO commitment documents. Drugmaster
owns immutable coded medicine versions. IAM/Workforce own current actor, employment,
assignment and exact object scope. Receiving, supplier invoices, pharmacy payables,
hospital charges and payments remain their existing owners' separate acts.

The boundary is verified tenant + legal organization + exact outlet/premise.
Hospital requests additionally retain hospital and requesting department. A
retail pharmacy cannot borrow a hospital context; current `orders.sql` requires
`hospital_id` and buyer department. Retail buyer scope requires additive contract,
authority, storage and consumer work, with mixed-version acceptance before use.
Do not loosen the existing hospital policy to admit a new buyer kind.

Protected assets are supplier prices/credit terms, demand and stock information,
staff identity and purchase authority. Cross-tenant callers, same-tenant wrong
outlet users and revoked insiders must not read them or commit orders. Global
API routing, a suggested supplier, an affiliation and supplied IDs convey no
authority. Current authorization and read audit failures deny protected access.

## Actual current contracts

`O = /v1/pharmacy/pharmacies/{pharmacy}/outlets/{outlet}`.
`B = /v1/supply/hospitals/{hospital}/departments/{department}/outlets/{outlet}`.
All are backend paths routed through Global API; source registration is not
deployment evidence.

| Method / path                                                               | Existing semantics                                                                                                                       |
| --------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `GET O/stock/low-products` and `/overview`                                  | Eligible owner availability at observation instant versus configured minimum; active products only; paginated list and separate overview |
| `GET O/catalogue/reorder-products` and `/{id}`                              | Bounded current product selection / exact selected product                                                                               |
| `GET O/catalogue/products/{id}/reorder-level`                               | Latest immutable level or explicit null if unconfigured                                                                                  |
| `PUT/GET O/catalogue/products/{id}/reorder-levels/{command}`                | UUIDv7 original-command identity, product and expected-level versions; same actor/content recovery, changed command conflicts            |
| `PUT/GET B/purchase-orders/{order}`                                         | Prepare/read hospital buyer document; current Staff, department, relationship and product checks                                         |
| `GET B/purchase-orders/{order}/proposal-receipt`                            | Original preparer's immutable proposal receipt                                                                                           |
| `PUT/GET B/purchase-orders/{order}/commands/{command}`                      | Transition / recover original command                                                                                                    |
| `GET /v1/supply/supplier-orders/{order}` and `PUT/GET …/commands/{command}` | Seller-scoped order and command receipt                                                                                                  |

Sources: pharmacy `reorderRoutes`, `lowStockSource`, `putReorderLevel`; supply
`purchaseOrderRoutes`, `purchaseOrderPrincipal`, `purchaseOrderError` and
`orders_store.go`. Reorder source uses owner stock eligibility, not a copied
quantity. It does not include on-order, MOQ, budget, forecasting or a supplier
quote. Do not present the difference from minimum as a purchase recommendation.

Reorder writes require catalogue-write plus stock-read and editor outlet scope.
Current supply order routes use `authz.Public` registration only because handlers
perform current principal/scoped authorization; they are not anonymous APIs.
Expected tenant and subject headers are preconditions, never authenticated claims.
Supply order failures distinguish 400 invalid, 401 revoked credential, 403 current
authority missing, 404 invisible/ineligible source, 409 changed context/order and
503 unverifiable authority/source. Preserve actual error vocabulary when extending.

## Candidate additions and wire rules

These are proposed resource families, not registered routes. Implementation must
finalize canonical schema, permission/classification and consumer checks before
exposure; this design alone must not be used as an SDK contract.

| Proposed family                                                  | Owner / schema input                                | Required command and read semantics                                                                                                                            |
| ---------------------------------------------------------------- | --------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `O/replenishment-policies/{product}/commands/{command}`          | Pharmacy; additive pharmacy-owned canonical input   | Immutable min/max/safety/lead-time/window versions; expected policy + exact product version; latest/history/command reads                                      |
| `PUT/GET O/replenishment-runs/{run}`                             | Pharmacy                                            | Retained input versions, observation time/window, freshness and deterministic result; no PO submission or silent substitute                                    |
| Supplier quote/rate revisions, comparison and selection receipts | Supply; extend its canonical contracts              | Exact seller/premise, product/unit/currency, component prices, validity and available/MOQ constraints; immutable revision and explicit selected-source reason  |
| Scoped requisitions, source lines and decision commands          | Supply; shared procurement schema owned there       | Separate draft/submission/sanction; current authority/threshold policy; retained source allocations; no duplicate realization                                  |
| Retail buyer order resources                                     | Existing order owner; evolve `supplier-orders.json` | Explicit discriminated retail versus hospital buyer context; no fake department/hospital; old hospital wire behavior preserved                                 |
| Order line outcome/amendment resources                           | Existing order owner and schema                     | Expected order/line version, quote revision, quantity conservation; seller and buyer acknowledgements separate                                                 |
| Supplier connection/document resources                           | Integration owner selected under #490               | Exact connection-to-tenant mapping, private secret reference, transport/schema version, external document key, signature/replay protection and durable receipt |

New retained commands use canonical UUIDv7, verified actor, exact resource scope,
expected version and normalized input fingerprint. Return the original receipt
for same actor/content even after subsequent changes, subject to current read
authority; conflicting identity reuse is 409. GET original receipt recovers a
timeout. Retention must cover command/business history and the approved replay
window; do not expire deduplication earlier than supported retries. Latest state
and original receipt are distinct reads. Lists have bounded opaque keyset cursors
bound to actor/scope/filter and no-store replies. Target initial page cap: 50,
to be validated against the canonical pagination API, not a new unbounded list.

Use canonical exact integer issue units, immutable pack conversion and checked
integer arithmetic. Existing order lines allow 1..1,000,000,000 units and at most
100 lines; preserve those bounds unless a reviewed evolution changes them.
Money uses currency plus exact minor units and explicit tax/discount components;
no float conversion or assumed GST/HSN/rate. Nullable/unavailable provenance must
not become zero. Store instants in UTC; evaluate business/quote/expiry dates in
the specified outlet/premise timezone and retain the policy/effective version.

## Replenishment and duplicate demand

### First consumption-evidence slice (#1144)

Add a read-only product observation at
`GET O/catalogue/reorder-products/{id}/consumption?from=YYYY-MM-DD&through=YYYY-MM-DD`.
Both dates are required, occur once and delimit 1–90 inclusive outlet-local
calendar days; unknown query keys and future end dates are rejected. The 90-day
limit bounds interactive work, not a forecasting or retention policy. The owner
converts local midnight boundaries using the current outlet timezone, caps the
open current day at its observation instant, and returns those exact UTC bounds.

The canonical response in `contracts/pharmacy.json` reuses `ReorderProduct` as
`product` (outlet/product IDs, version, name/SKU/status and issue unit), plus requested dates,
timezone, observation instant, effective `[window_start_at,window_end_at)` and
exact nonnegative integer-string `sale_units`, `customer_return_units` and
`supplier_dispatch_units`. `movement_count` counts only these source kinds.
Totals derive from immutable outlet movement rows joined to the selected
product's own batches. They do not copy stock, expose patients or create an order.
Returns remain separate because returned units enter quarantine. Recorded sales
are not clinical consumption, and absent unrecorded integrations cannot be
represented as measured zero consumption.

Keep the API and nested low-stock-page panel under `pharmacy_reports`; reporting
depends on Stock/Low stock through the existing capability graph. No release
value or policy changes. Current stock-read and exact outlet authority are
required; disclosure audit commits before returning any result. The panel
unmounts on unavailable/transitioning account-bound capability, clears results
on product/window changes, and shows explicit empty/error/retry states. SDK
validation binds product, scope, dates, timezone and effective bounds, and keeps
quantities exact. This is evidence for a purchaser, not an executable suggestion.

No new table or index is planned without query evidence: existing movement
outlet/time and batch indexes plus the product-batch index bound the read. The
query has a 10-second request and 8-second SQL budget. Test real PostgreSQL
aggregation, inclusive local dates/exclusive UTC end, exact quantities, foreign
scope, malformed windows, audit failure and product/unit provenance; exercise
the real Global API and rendered release/error/recovery behavior. The proposed
policy, supplier/on-order and approval slices above remain required.

An approved policy defines consumption window, lead time, safety stock, min/max,
preferred suppliers and the freshness allowed per input. No numerical defaults
or model are activated by this document. Reproducible deterministic demand is
the first implementation; AI forecasting remains optional/advisory under #1144.

For a reviewed min/max policy, trigger only when projected eligible availability
falls below its reviewed threshold. Compute nonnegative target need minus current
eligible availability minus still-eligible open commitments, then round upward
to an allowed pack multiple and MOQ. Each result retains original arithmetic,
units, rule version and source versions. An arithmetic overflow or missing pack,
consumption, lead-time, on-order, supplier, credit or policy input blocks executable
recommendations. A zero-consumption observation differs from no observation.

Avoid subtracting the same reservation twice: availability already excludes the
owner's current outbound holds; incoming commitments count only their outstanding
eligible units. Recheck current commitment/source allocations atomically before
creating a draft. Two runs may show the same observed need, but a unique retained
allocation key plus locking/expected versions prevents committing the same source
need twice. A run ID alone does not deduplicate two independent runs.

Pack rounding must also satisfy spend, storage, lead-time and expiry-risk limits.
If it cannot, show blocked/review-needed with the binding constraint, not a
smaller silent order. Draft creation never commits an order. Automatic ordering
stays off; its full opt-in allowlist, spend cap, threshold, revocation, idempotency
and concurrent-run scope remains required under #1144 before it can be enabled.

## State and line accounting

Existing order states are `pending_review`, `offered`, `incoming`, `accepted`,
`rejected`, `cancelled`, `cancellation_requested`; do not silently add semantics
to those v1 values. Proposed requisition and amendment state machines are separate:

```mermaid
stateDiagram-v2
  [*] --> Draft
  Draft --> Submitted: exact source and terms sealed
  Submitted --> Approved: current sanctioned authority
  Submitted --> Rejected: retained reason
  Approved --> Allocated: atomic source-line allocation
  Approved --> NeedsReview: policy or quote changed
  Allocated --> PartiallyRealized: some ordered units
  PartiallyRealized --> Realized: all authorized units allocated
  Draft --> Withdrawn
  Submitted --> Withdrawn
```

Order amendments bind the previous order/line version and become effective only
after the required counterparty/approval decisions. Preserve already dispatched
or received facts. Backorder records outstanding obligation and expected delivery;
it is not a fresh order or a stock balance. Cancellation cannot erase completed
physical postings. Reject/short/excess/free quantities are distinct evidence.

Per requisition line: requested units = retained allocated units + unallocated
units, with amendments/cancellations explicitly revising authorized demand.
Per effective order line: ordered units = cancelled unfulfilled units + received
against-order units + still-unreceived units. Dispatch/in-transit and accepted
versus rejected receipt are subsidiary dimensions; do not add them again to that
sum. Excess delivery requires explicit amendment or discrepancy handling. Returns
and replacements link new facts; they never rewrite original received quantities.

## Database design and ownership

Existing tables are authoritative today:

- `pharmacy_reorder_levels`: PK `(tenant_id,outlet_id,product_id,version)`,
  unique `(tenant_id,outlet_id,id)`, composite product FK, nullable minimum
  (disabled), expected/current product versions, issue unit, actor and time.
  Forced RLS, immutable history, audited reads/writes; current stock is derived.
- `supply_purchase_orders`: PK `(tenant_id,id)`, bilateral origin identity,
  buyer/seller scope, current version/body, retained proposal input/receipt and
  actors/timestamps. Current hospital ID is mandatory. Exact body/scalar checks,
  scoped forced RLS and buyer document-number uniqueness apply.
- `supply_purchase_order_commands`: PK `(tenant_id,id)` with order FK,
  actor/Staff identity, exact input and immutable receipt.
- `supply_purchase_order_history`: PK `(tenant_id,order_id,version)`, immutable
  source-event/actor snapshot and composite order FK.

Proposed additive owner-local records (names are design names, not migrations):

| Owner / table                                     | Keys and essential facts                                                                                                                                       | Invariant                                                                                          |
| ------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| Pharmacy `pharmacy_replenishment_policy_versions` | `(tenant,outlet,product,version)`; command, product/pack version, min/max/safety/lead-time/window, rule and actor                                              | Exact units; valid policy ranges; append-only; composite outlet/product FK                         |
| Pharmacy `pharmacy_replenishment_runs`            | `(tenant,outlet,run)`; actor, policy versions, window/as-of, input fingerprint, completion/blocked reason                                                      | Same command recovers; blocked source never yields executable order                                |
| Pharmacy `pharmacy_replenishment_run_lines`       | `(tenant,outlet,run,line)`; product versions, observation/reference versions, available/on-order/need/rounded units, constraint reasons                        | Bounded lines, checked arithmetic and exact historical explanation; not a second stock ledger      |
| Supply `supply_quote_versions` / lines            | `(tenant,quote,version)` plus exact supplier/relationship/premise and source line; validity, prices/currency, pack/MOQ, terms                                  | Retained immutable revisions; equivalent-unit comparisons only; private scope                      |
| Supply `supply_requisition_versions` / lines      | `(tenant,requisition,version)` and line; discriminated buyer scope, demand reference, quantity, dates/reason                                                   | Approved version binds exact lines; scope FKs and no duplicate source line                         |
| Supply `supply_procurement_decisions`             | `(tenant,command)`; object/version, actor/Staff, policy/spend authority version, decision and receipt                                                          | Append-only; separation where approved policy requires it; no invented committee powers            |
| Supply `supply_requisition_allocations`           | `(tenant,requisition,line,allocation)`; target PO/line, active allocated units, retained command                                                               | Lock source line and enforce total allocation ≤ currently sanctioned units; no cross-module writes |
| Supply `supply_order_line_outcomes` / amendments  | `(tenant,order,line,outcome)`; prior version, accepted/backordered/cancelled/delivery facts and source receipt                                                 | Conservation and optimistic version guards; original dispatch/receipt history retained             |
| Adapter connection / documents                    | `(tenant,connection,document-kind,external-reference)` unique; secret reference, transport/schema, payload file generation, fingerprint and processing receipt | Duplicate same bytes recover; changed bytes conflict; protected file release and mapped sender     |

Every new owner table needs forced tenant/resource RLS, UUIDv7 constraints,
owner-local composite FKs, bounded indexes for actual queries, append-only command
and decision history, audit and transactional outbox. Source owner references
across modules remain published logical references, not shared-table FKs or joins.
Do not implement all proposed tables before the corresponding vertical behavior.

```mermaid
erDiagram
  OUTLET ||--o{ POLICY_VERSION : configures
  POLICY_VERSION ||--o{ RUN_LINE : explains
  DEMAND_RUN ||--o{ RUN_LINE : contains
  QUOTE_VERSION ||--o{ QUOTE_LINE : prices
  REQUISITION_VERSION ||--o{ REQUISITION_LINE : requests
  REQUISITION_LINE ||--o{ ALLOCATION : realizes
  PURCHASE_ORDER ||--o{ ORDER_COMMAND : recovers
  PURCHASE_ORDER ||--o{ ORDER_HISTORY : retains
  PURCHASE_ORDER ||--o{ LINE_OUTCOME : reconciles
```

This ER view expresses domain relationships; across owners they are logical
references resolved through contracts, not cross-module database access.

## Integration and failure recovery

Keep the current modular monolith; no new runtime service is needed to draw a
domain boundary. Product-local writes, audit and outbox commit in one transaction.
Do not call an external supplier while holding database locks. Directed consumers
commit deduplication and their local effect atomically, then acknowledge. A delayed
or out-of-order reply must not overwrite a newer authority/version epoch. Show
pending acknowledgement and reconcile through the owner; HTTP 202/event publication
does not establish a supplier commitment, GRN, stock posting or financial match.

Supplier transport work under #490 retains both REST/JSON and defined file-based
profiles. On 6 December the user authorized a synthetic supplier contract and tests
so development can proceed before a distributor is selected. The
[test simulator](../../qa/pharmacy03-supplier-simulator.md) supplies explicitly
synthetic REST/JSON and CSV upload profiles; these are reference test protocols,
not invented specifications for a real vendor. Build the integration against these
profiles while retaining real owner authorization, persistence and downstream
effects. A real adapter still needs the selected vendor's reviewed specification,
credentials and contract-conformance acceptance before connection or activation.
Durable transmission/wait/escalation uses the existing Temporal
infrastructure with stable document identity, bounded retry and visible stuck/DLQ
states. Authorized replay retains original business identity. Connections use
secret references, signed callbacks and explicit source-to-tenant mapping; remote
tenant fields and URLs do not establish authority or arbitrary egress access.

Receiving verifies expected/physical quantities and exact lot/expiry at its owner;
supplier-provided data never automatically releases stock. A suspected expired or
damaged delivery needs retained rejection/quarantine evidence rather than deleting
the source document. A manual fallback, if supported, retains the same source keys
so late electronic delivery cannot duplicate receipt or stock.

Planning performance targets reuse Global API budgets (read p99 ≤500 ms, command
acceptance p99 ≤800 ms) as unmeasured targets. Bound 100-line transactions, pagination,
query timeouts and owner fanout; measure end-to-end before claiming capacity. Keep
commercial payloads/credentials out of logs and events. Observe command outcomes,
pending-ACK age, source freshness, duplicate/conflict counts and reconciliation
backlog by safe identifiers, with named procurement/integration recovery owners.

## Hazards, alternatives and review decisions

| Hazard                                           | Prevention / safe outcome                                             | Accountable review                      |
| ------------------------------------------------ | --------------------------------------------------------------------- | --------------------------------------- |
| Wrong pack or ambiguous source                   | Exact immutable source/issue units; no automatic substitution         | Pharmacist + catalogue owner            |
| Stale stock or double-counted incoming order     | Observation provenance, commitment conservation and atomic allocation | Inventory + procurement                 |
| Revoked buyer/supplier or credit/spend authority | Recheck at consequential command; unavailable denies/review           | IAM/Workforce + procurement/finance     |
| Duplicate order after timeout/restart            | Original UUID/fingerprint and retained receipt; no fresh identity     | Order owner                             |
| Receipt treated as invoice/payment               | Independent owner records and reconciled source line                  | Receiving + finance                     |
| Invented legal/tender/controlled-drug rule       | Explicit inactive applicability decision; current primary source      | Qualified pharmacist/compliance/finance |

Rejected: another inventory/master service (duplicate authority); direct
client-to-product traffic (breaks Global API boundary); a retail "hospital" shim
(incorrect scope); auto-ordering from a low-stock number (missing inputs and
authority); rewriting old v1 order states (breaks existing consumers); one enormous
backend-only foundation PR (no usable vertical outcome).

Open decisions: exact reviewed demand/freshness policy and spend limits; retail
buyer contract/authority evolution; quote/tax/credit source and approval authority;
public tender/customer jurisdiction; actual adapter vendors and payloads; required
evidence retention/replay windows; licensed medicine source and supported models.
These block the affected activation/acceptance, not safe read-only design or work
on an independently complete existing-scope slice. No production rollout,
migration, release flag change, physical dispatch or financial action is authorized
by this specification.
