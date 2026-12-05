# India pharmacy domain atlas

The shared 1,000-foot reference for Helivanta pharmacy and pharma-supply work.
Read this page and inspect the diagram before designing, implementing or reviewing
an affected pharmacy subdomain. The searchable outline below supports navigation;
the image provides the overall relationships.

![India pharmacy domain atlas: medicine lifecycle, operating models, 16 pharmacy subdomains, six trading areas, India controls and ownership handovers](india-pharmacy-domain-atlas.png)

[Open the full-resolution diagram](india-pharmacy-domain-atlas.png) ·
[Editable tldraw board](https://www.tldraw.com/f/KQmhYndo8qv7HvqGWyRsO)

Snapshot: 5 December 2026. The committed PNG is the repository reference; editing
the live board does not update this snapshot automatically. Update the export and
this outline together when the domain structure changes.

## Scope and status

This is a **proposed capability and learning map**, not proof of implemented,
deployed, licensed or clinically approved behavior. It covers independent/chain
retail pharmacies, hospital OPD/IPD/satellite pharmacy, public/private/contracted
operating profiles and the surrounding India trading ecosystem. Manufacturing and
R&D are outside this map. Specialist compounding, investigational medicines,
online delivery and special-category trade require separately reviewed scope.

Use the current [product ownership](../../api/portfolio.md),
[PharmaConnect contract](../../api/domains/pharmacy.md),
[SupplyConnect contract](../../api/domains/supply.md) and actual source when
establishing existing behavior. For India controls, use
[pharmacy and supply requirements](../india/pharmacy-and-supply.md) (`IN-PH-01`–`10`)
and the [primary-source register](../india/sources.md#medicines-and-supply).
Consequential legal, clinical, tax, classification, pricing and retention rules
need current source verification, applicability and qualified review.

## Lifecycle and subdomains

Plan → source → receive → store → fulfil → reconcile.
Returns, complaints and recalls feed back through isolation, accountable review,
physical disposition and financial reconciliation.

| ID  | Pharmacy subdomain                    | Focus                                                                            |
| --- | ------------------------------------- | -------------------------------------------------------------------------------- |
| 01  | Organization and operating authority  | Tenant, pharmacy, exact outlet/premise, licence and responsible professional     |
| 02  | Medicine identity and formulary       | Ingredient, strength, form, route, product/pack version and exact units          |
| 03  | Demand, suppliers and procurement     | Forecast, approved supplier, quotation/tender, indent, approval and PO           |
| 04  | Receiving and quality admission       | Delivery/PO match, batch/expiry, partial receipt, inspection and GRN             |
| 05  | Inventory and custody ledger          | Location/batch balances, reservation, eligible availability and postings         |
| 06  | Replenishment and transfers           | Dispatch, in-transit custody, destination receipt and discrepancies              |
| 07  | Storage and cold chain                | Storage conditions, excursions, holds and documented disposition                 |
| 08  | Stocktake and inventory control       | Snapshot, count/recount, reviewed variance and adjustment                        |
| 09  | Patient and prescription intake       | Patient reference, original source/version, authenticity and line balances       |
| 10  | Pharmacist clinical verification      | Current authority, clinical context, concerns and prescriber clarification       |
| 11  | Dispensing and patient handover       | Eligible lot, checks, partial supply, labels, counselling and recipient evidence |
| 12  | Hospital and ward medication supply   | Patient/ward indents, issue/receipt/return and nursing handover                  |
| 13  | Counter sale and patient charges      | Price components, invoice, tender and attributable encounter charge              |
| 14  | Payables and financial reconciliation | PO/GRN/invoice match, credits, supplier dues, costs and settlement               |
| 15  | Returns, recalls and disposal         | Lot traceability, blocked supply, quarantine, physical disposition and credit    |
| 16  | Quality, safety and assurance         | Incidents, near misses, ADR escalation, complaints, registers and audit          |

## Trading ecosystem

Manufacturer/importer → super-stockist → distributor/wholesaler → pharmacy →
patient. Direct supply and multiple suppliers are also valid paths. Use the
[India procurement network requirements](../../requirements/pharmaconnect-india.md)
for the fuller commercial scope and actor journeys.

| ID  | Trading area                      | Focus                                                                                 |
| --- | --------------------------------- | ------------------------------------------------------------------------------------- |
| T1  | Trading parties and relationships | Legal entity, branch/depot/premise, licence review and approved relationship          |
| T2  | Seller catalogue and offers       | Canonical product references, private seller listings, schemes/MOQ and quote versions |
| T3  | Commercial order management       | Buyer PO, seller acceptance, revisions, backorders and explicit approvals             |
| T4  | Seller warehouse and dispatch     | Seller-owned stock, reservation, pick/pack and source dispatch                        |
| T5  | Logistics and custody             | Shipment/manifest, courier, recipient, condition and proof of delivery                |
| T6  | Seller finance and disputes       | Seller invoice, credit, receivables, allocations, claims and settlement               |

## Boundaries to preserve

- The [drug master](../../drugmaster.md) owns canonical coded medicine and product
  versions. Seller listings and outlet catalogue use do not create another master.
- The patient/clinical owner retains patient identity, encounters and authorized
  prescriptions. PharmaConnect owns outlet stock and dispensing; nursing/clinical
  owns administration. Prescription, dispense and administration are distinct facts.
- SupplyConnect/source sellers and destination pharmacies post their own stock.
  Link dispatch and receipt evidence; never write another owner's balance.
- GRN, supplier invoice and payment are distinct evidence. Hospital billing,
  pharmacy payables and seller financial records retain their respective owners.
- Physical stock is not necessarily usable. Quarantine, recall, expiry, storage
  restrictions and current eligibility constrain supply; FEFO cannot override them.
- Affiliation is not authority. Use current exact-scope grants and accountable
  professional decisions from the [organization access model](../organization/README.md).
- Schedule H/H1/X and NDPS controls are distinct. Licence/professional scope,
  effective pricing/tax policy and patient-data protections apply across journeys.
  Missing safety or integration information remains explicitly unavailable.

## Deep-dive sequence for agents

### 01 — Retail organization and operating authority

The first deep dive prioritizes independent retail pharmacy: owner onboarding,
business and outlet setup, Staff accounts, licence evidence and independent
review, current operating authority, and renewal/suspension/recovery. It maps the
user journey, existing and proposed APIs, integration owners and acceptance gaps.

![Retail pharmacy domain 01: organization and operating authority journey, API plan, integrations, recovery and acceptance](retail-pharmacy-01-organization-operating-authority.png)

[Open the full-resolution journey](retail-pharmacy-01-organization-operating-authority.png) ·
[Editable tldraw page](https://www.tldraw.com/f/KQmhYndo8qv7HvqGWyRsO?d=v-120.-100.3340.5200.UO8GNZs-ilVov0cxUSQgo) ·
[Planning epic #1989](https://github.com/tesserix/helivanta/issues/1989) ·
[Acceptance matrix #2011](https://github.com/tesserix/helivanta/issues/2011)

Snapshot: 5 December 2026. This is a planning reference; proposed endpoints,
current-policy decisions and unfinished acceptance remain explicitly identified.
The image does not establish implemented, released or professional authority.

### 02 — Medicine identity and formulary

The [subdomain journey and dataset contract](medicine-identity-formulary.md)
maps licensed source acquisition, independent publication, deliberate pack
selection, outlet adoption, bulk import, local formulary governance and current
consumer validation. It distinguishes existing APIs from proposed contracts and
retains the complete linked story scope under
[epic #1990](https://github.com/tesserix/helivanta/issues/1990) and
[acceptance #2012](https://github.com/tesserix/helivanta/issues/2012).

![Medicine identity and formulary journey, owner boundaries, dataset and API contracts, stories and acceptance gates](medicine-identity-formulary.svg)

[Open the full-resolution diagram](medicine-identity-formulary.svg) ·
[tldraw page](https://www.tldraw.com/f/KQmhYndo8qv7HvqGWyRsO?d=v0.0.1468.857.Jl4ooTUMg0btLbXNkP2vu) ·
[Technical specification](../../superpowers/specs/2026-12-05-medicine-identity-formulary.md) ·
[Implementation plan and 22-case matrix](../../superpowers/plans/2026-12-05-medicine-identity-formulary.md)

### 03 — Demand, suppliers and procurement

The [end-to-end journey and source review](demand-suppliers-procurement.md)
connects demand, eligible supplier/quote selection, requisition/approval, purchase
commitment, delivery, receiving and financial reconciliation. The
[editable tldraw page](https://www.tldraw.com/f/KQmhYndo8qv7HvqGWyRsO?d=v-100.-100.2200.3500.OV0IPzjmXLeja7LI-lIjU)
contains the current/proposed API and database map. The
[technical specification](../../superpowers/specs/2026-12-06-pharmacy-procurement.md)
and [dependent delivery / acceptance plan](../../superpowers/plans/2026-12-06-pharmacy-procurement.md)
retain epic #1991, closure #2013 and canonical implementation stories #1144,
#1000, #1001 and #490. This is a proposed design; retail buyer scope, complete
procurement functionality and actual supported-model acceptance remain open.

Snapshot: 5 December 2026; source baseline `d770e492`. This foundation does not
establish completed software, a licensed/current Indian dataset, clinical policy
approval or supported-model live acceptance. Those cases remain open.

### Subsequent exploration

Start with 01–02 (scope and medicine identity), then 03–08 (sourcing and stock),
09–12 (prescription, review and supply), and 13–16 (money, reversals and assurance).
Bring in T1–T6 when the journey crosses a trading-party boundary. These are domain
boundaries, not a requirement to create separate services.

For the selected slice, record accountable actors, canonical records/owners,
authorized scope, legal states, original evidence, adverse cases and recovery.
Consult the applicable domain skills and contracts. Verify handlers, schemas,
migrations and relevant issues before describing a capability as existing. Keep
unresolved policy decisions visible and inactive; the diagram grants no authority.
