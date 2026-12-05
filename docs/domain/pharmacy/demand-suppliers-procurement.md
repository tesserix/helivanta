# 03 — Demand, suppliers and procurement

[Pharmacy atlas](README.md) · [Epic #1991](https://github.com/tesserix/helivanta/issues/1991) · [Closure #2013](https://github.com/tesserix/helivanta/issues/2013)

Source baseline: `64f07008`, 6 December 2026. This is a proposed end-to-end
design grounded in the source listed below. It does not establish deployed,
licensed, financially sanctioned or independently accepted procurement.

[Editable tldraw design](https://www.tldraw.com/f/KQmhYndo8qv7HvqGWyRsO?d=v-100.-100.2200.3500.OV0IPzjmXLeja7LI-lIjU) ·
[Technical specification](../../superpowers/specs/2026-12-06-pharmacy-procurement.md) ·
[Delivery and acceptance plan](../../superpowers/plans/2026-12-06-pharmacy-procurement.md)

The tldraw page contains individual editable cards and arrows for the journey,
ownership, current/proposed APIs and database structure, integration, recovery,
workspace and implementation dependencies. Visually inspected on 6 December 2026.
The specification supplies the detailed decisions behind those cards.

## Review of subdomain 02

The linked **Medicine Identity & Formulary** page correctly distinguishes source
inventory and proposed work from full licensed/clinical/live acceptance. Its
diagram is an image; its adjacent technical handoff has editable shapes. The
[committed source and narrative](medicine-identity-formulary.md) retain source,
publication, pack adoption, import, local governance and downstream authority
as separate acts. Current main includes local medicine item codes in #2069;
the static overview still names its older `d770e492` planning baseline. That
baseline is not evidence of the latest runtime. This review does not close
epic #1990 or its licensed-source, clinical dataset, import and policy gaps.

Procurement must retain exact source product/formulation/pack versions from 02.
Supplier descriptions, fuzzy matches, catalogue imports and an outlet's local
item code cannot establish equivalence or change existing stock units.

## Complete journey

```mermaid
flowchart LR
  D[Demand and shortage evidence] --> S[Eligible supplier and quote comparison]
  S --> R[Requisition with original source lines]
  R --> A[Current approval and spending authority]
  A --> P[Purchase order commitment]
  P --> K[Supplier acknowledgement and line outcomes]
  K --> X[Source dispatch]
  X --> G[04: inspect and receive into quarantine]
  G --> L[05: destination custody ledger]
  G --> F[14: invoice match and payable evidence]
  K --> E[Amendment, backorder or cancellation review]
  E --> A
```

| Stage               | User sees / does                                                                                                        | Evidence and safe recovery                                                                         |
| ------------------- | ----------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| Demand              | Named outlet, product, issue unit, observation window, availability, on-order and policy inputs                         | Missing/stale input suspends a recommendation; zero is a measured value only                       |
| Compare             | Equivalent packs, current supplier/premise, quote/rate validity, MOQ, lead time, exact tax/discount/currency components | Source revision and selection reason retained; changed terms require review                        |
| Requisition         | Department/outlet, requested units, source demand lines, purpose and needed-by date                                     | Draft is not a purchase commitment; allocations prevent duplicate realization                      |
| Approve             | Current approval threshold and independently attributable decision                                                      | Changed input/policy invalidates sanction; owner status does not grant clinical or financial power |
| Order               | Retained PO number/date, sanction date, supplier terms and original source lines                                        | Recover same command after timeout; changed intent conflicts                                       |
| Accept / deliver    | Accepted, rejected, backordered, cancelled, dispatched and outstanding line quantities                                  | Local committed and remote acknowledged states remain distinct; no duplicate dispatch on retry     |
| Receive / reconcile | Challan/ASN, counted/accepted/rejected units, lot/expiry and price evidence                                             | Receiving, stock, invoice and payment owners retain separate records and receipts                  |

Independent/chain retail and hospital OPD/IPD/satellite procurement remain in
scope. Public tender, rate-contract and financial powers require customer/state
applicability decisions; no universal sanction threshold is inferred here.

## Verified foundations and gaps

| Foundation                                                    | Source                                                                                                 | What this proves / does not prove                                                                            |
| ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------ |
| Versioned reorder minima and observed low-stock read          | `backend/internal/modules/pharmacy/reorder_levels.go`, `reorder_levels.sql`; `contracts/pharmacy.json` | Read/configuration foundation with command recovery; no complete forecast or purchase suggestion             |
| Named low-stock UI, minimum editor, original-command recovery | `apps/shell/components/pharmacy/low-stock-panel.tsx`; `packages/api/src/pharmacy-reorder.ts`           | Current user surface; explicitly places no orders                                                            |
| Buyer/seller order command and receipt paths                  | `backend/internal/modules/supply/orders_http.go`, `orders_store.go`, `orders.sql`                      | Hospital/department/outlet buyer scope; does not support a retail buyer by pretending it is a hospital       |
| Strict shared order models                                    | `contracts/supplier-orders.json`; `scripts/generate-supplier-orders.mjs`                               | Up to 100 exact-unit source lines and retained terms; not full priced quote/rate/requisition/backorder scope |
| Current owner contracts                                       | [PharmaConnect](../../api/domains/pharmacy.md), [SupplyConnect](../../api/domains/supply.md)           | Published ownership and remaining integration work, not proof of deployment                                  |

Extend these owners. Do not introduce another stock, supplier, medicine or
financial master, or implement the historical #490 service/GORM proposal merely
because an issue describes it. Existing modular-monolith and contract rules apply.

## Contracts, schema and acceptance

The [technical specification](../../superpowers/specs/2026-12-06-pharmacy-procurement.md)
defines current paths, candidate additions, state/replay rules, owner-local tables,
conservation and hazards. The [plan](../../superpowers/plans/2026-12-06-pharmacy-procurement.md)
retains #1144, #1000, #1001 and #490 rather than replacing their full scope with
another issue. Each vertical implementation includes owner, canonical schema,
SDK, UI, actual persistence tests and recovery before merge.

India acceptance: `IN-PH-01/03/06/07/08/09/10` in
[pharmacy and supply](../india/pharmacy-and-supply.md). Qualified pharmacy,
procurement, finance and compliance reviewers own consequential applicability.
The user subsequently authorized a
[synthetic REST/CSV supplier simulator](../../qa/pharmacy03-supplier-simulator.md)
for development before a real vendor is selected. No actual supplier, credentials,
reviewed spending policy or approved real-vendor transport has been selected.
Those remain real-provider acceptance dependencies; they do not block synthetic
integration work. All unexecuted runtime and supported-model cases remain open.
