# How Helivanta pharmacy works

[Start here](README.md) · [Walkthrough](owner-reviewer-walkthrough.md) ·
[Evidence and limitations](deployment-and-code-evidence.md)

## 1. The business model in plain language

A **tenant** is a customer's isolated workspace and identity boundary. A tenant
can contain hospitals, pharmacy businesses and outlets. A hospital is an
establishment inside that context; a pharmacy organisation is the business that
owns its pharmacy outlets. An **outlet** is the exact operational stock scope.
The code uses `tenant → pharmacy organisation → outlet` for both models.

| Question                           | Hospital-owned pharmacy                                                                       | Standalone or chain pharmacy                                                                              |
| ---------------------------------- | --------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| Who is the customer?               | The hospital/group's tenant                                                                   | The pharmacy business's own tenant in the separate-customer scenario                                      |
| Who owns pharmacy records?         | PharmaConnect in the hospital tenant                                                          | PharmaConnect in the pharmacy tenant                                                                      |
| Who employs staff?                 | Workforce's hospital establishment                                                            | Workforce's typed pharmacy establishment, referencing the independent/chain pharmacy                      |
| Where is the team organised?       | Hospital Pharmacy department/sub-unit; an outlet has a separately reviewed department binding | Pharmacy employer and its own outlets; do not invent a hospital or copy outlets into hospital departments |
| Where does stock live?             | In each pharmacy outlet's ledger                                                              | In each branch/outlet's ledger                                                                            |
| What does a hospital link mean?    | A separate `owner` affiliation, initially pending validation                                  | A separate serving/partner relationship where supported; supplying a hospital does not transfer ownership |
| Does ownership grant operation?    | No; registration alone gives no outlet operating grant or stocktake assignment                | No; the employer record, login link and branch duty are separate                                          |
| Can branches share all stock/data? | No; exact outlet and hospital/department boundaries still apply                               | No; common ownership is not permission to use another branch's stock or customer data                     |

`hospital_owned`, `independent` and `chain` are actual ownership values.
Organisation and outlet identity are immutable registration facts in the current
registry. A changed registration replay is a conflict, not an update-in-place
mechanism for moving an outlet to another owner.

A new pharmacy signup can create its initial business profile and main outlet
from the supplied organisation/branch information. A hospital owner may register
its pharmacy later through **Pharmacy setup**. Neither path establishes an
approved drug licence, a qualified pharmacist, released stock or a complete
clinical workflow.

## 2. The tree: two relationships, not a single permission hierarchy

```text
Helivanta
├── Hospital customer's tenant A / tenant-owned identity organisation
│   ├── Hospital H
│   │   └── Pharmacy department D → hospital-employed Staff
│   └── Pharmacy organisation P-H [hospital_owned]
│       ├── Owner affiliation to H [declare → independently verify]
│       ├── Outlet H-1 → catalogue, batches, locations, stock and accounts
│       └── Outlet H-2 → its own catalogue, stock and grants
│           Department D ↔ outlet: separate reviewed responsibility binding
└── Independent pharmacy customer's tenant B / its own identity organisation
    └── Pharmacy organisation P-I [independent or chain]
        ├── Typed Workforce pharmacy employer → its own Staff/account links
        ├── Branch I-1 → exact-outlet duties, catalogue, stock and accounts
        └── Branch I-2 → separate duties and stock

P-I supplying H: separate commercial relationship + bilateral source grants
                + current recipient authority + owner-controlled transactions.
                It never makes P-I hospital-owned or grants a hospital login
                membership in tenant B.
```

The ownership diagram is [available as SVG](diagrams/ownership-and-authority.svg).
The nested tree explains business relationships; it does not imply that every
edge is an active database grant. See ADR-0024 and ADR-0054 in the evidence index.

## 3. One owner for each kind of fact

| Fact                                                                                      | Authoritative owner                          | What another module may do                                                                                    |
| ----------------------------------------------------------------------------------------- | -------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| Customer signup, native organisation/account identity and organisation contact/HQ profile | Onboarding identity owner with Zitadel       | Consume authorised current projections; do not create another identity master                                 |
| Tenant membership, role permissions and reviewed scope/duty assignments                   | Shared IAM                                   | Request current scoped authority; a UI flag or submitted ID cannot supply it                                  |
| Staff, reviewed account links, employment/person source and historical independence       | Workforce                                    | Hold the source guard needed by the particular operation; do not copy HR history into Pharmacy                |
| Hospital and department/sub-unit structure/revisions                                      | Organisation                                 | Reference a current department; a department row alone is not a team assignment                               |
| Pharmacy organisations, outlets, private catalogue, lots, ledger and pharmacy accounts    | PharmaConnect                                | Use owner commands and published projections; do not edit stock through another module                        |
| Distributor/warehouse stock                                                               | SupplyConnect                                | Source dispatch stays in SupplyConnect, destination receipt stays in PharmaConnect                            |
| Governed medicine identity/source release                                                 | Drug Master                                  | Add an authorised version-linked outlet product; complete branded-source acceptance is still open             |
| Prescription, encounter and inpatient bill                                                | Clinical/patient and hospital billing owners | Use an authorised source reference; a pharmacy counter sale is not administration or hospital bill settlement |

The browser calls the **Global API**, which routes to the product owner. The
current application deployments include one Go API with modules and a Next.js
Shell; an ownership boundary is not necessarily a separate deployed service.
Audit and outbox records accompany consequential commands. Evidence scanning has
its own worker, and scanning/release must complete before a protected file can
be used. An evidence worker being ready does not prove a particular file passed.

## 4. What has to be true before an action succeeds

```text
Signed, current account and selected tenant
  AND released feature + effective provider dependencies + unexpired pilot if required
  AND route/action permission
  AND current exact employer/hospital/department/outlet source authority
  AND current object version, stock, licence and other action-specific checks
  AND attributable audit and atomic command completion
```

These are different controls:

- A **feature flag** decides whether a reviewed product capability may be exposed.
- A **role/permission** admits a type of action. Existing keys include
  `pharmacy.access.manage`, `pharmacy.stock.receive`, `pharmacy.stock.release`
  and `pharmacy.stocktake.review`.
- A **scope grant** narrows the account to an employer, department or outlet.
  Some legacy pharmacy routes use explicit outlet `reader`/`editor` grants;
  reviewed operating routes use a current duty instead. They are not interchangeable.
- A **Staff/account link** proves the reviewed relationship to the worker; an
  active directory row or job title by itself is insufficient.
- A **professional or regulatory decision** has its own evidence and qualified
  reviewer. A job category of pharmacist is not professional verification.

The current code does not use invented role strings such as
`hospital_pharma_rbac_admin` as a complete authority model. It combines the
registered permission keys with typed sources and scopes. Do not create a new
private role vocabulary when testing.

**Important present limitation:** some older pharmacy endpoints still use broad
role defaults plus outlet grants. Full cashier separation, clinical verification
and every employment cutoff are not established merely because a legacy command
succeeds. R0 role acceptance and #169 remain open. Test the exact route family;
do not describe the target organisation policy as universal implemented enforcement.

### Hospital stocktake worker versus independent stocktake worker

| Model             | Current source required by the reviewed stocktake path                                                                                                   |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Hospital          | Hospital Staff/person/employment source, current department assignment, current department revision and approved binding to this `hospital_owned` outlet |
| Independent/chain | Current pharmacy employer Staff/version, reviewed account link and acknowledged exact-outlet operating duty                                              |

Hospital templates are `pharmacy.department_stocktake_reader.v1`,
`pharmacy.department_stocktake_counter.v1` and
`pharmacy.department_stocktake_reviewer.v1`. The independent equivalents are
`pharmacy.stocktake_reader.v1`, `pharmacy.stocktake_counter.v1` and
`pharmacy.stocktake_reviewer.v1`. Read/count/review remain distinct. The hospital
family additionally consumes `workforce.stocktake_actor.use`.

Use **My stocktakes** at `/pharmacy/working-stocktakes`. It discovers named current
hospital departments or pharmacy duties. Its page is Setup-classified, while new
stocktake work needs the separate `pharmacy_stocktake` capability. Do not use the
broad Stock page or a legacy editor grant to substitute for missing reviewed authority.

## 5. “Reviewer” means a specific responsibility

| Review                               | Maker/operator                                                                   | Reviewer must establish                                                                                          | Expected separation                                                                        |
| ------------------------------------ | -------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| Staff/account link                   | Authorised employer manager proposes a named account for the exact Staff version | Current account-link governance review authority and correct person/employer basis                               | Maker, target and known aliases cannot provide independent approval                        |
| Hospital department/outlet binding   | Current scoped preparer proposes the exact department revision/outlet            | Current binding review permission, Staff source and outlet authority                                             | A second login linked to the same proposing Staff does not make a second reviewer          |
| Outlet licence                       | Authorised editor records declaration and its exact private evidence             | `pharmacy.licence.review`, current scope, released evidence and declared outlet/date applicability               | Author cannot review their own declaration; an accepted decision stays immutable           |
| Stocktake                            | Authorised counter starts, records and submits physical observations             | Exact count review scope, complete snapshot, independent participant history and truthful disposition of surplus | Neither starter nor any historical counter, including known aliases, may approve           |
| Source quality/receiving discrepancy | Receiving worker records actual delivery facts                                   | The exact current source/recipient quality authority in the collaboration contract                               | Do not substitute licence review or stocktake review; full rollout acceptance remains open |
| Clinical prescription/policy         | Authorised clinical source and qualified pharmacist/governance actors            | Prescription/version, person/credential/privilege and supported policy                                           | Full #169 approval/dispensing workflow remains unfinished and release locked               |
| Finance/accounts                     | Authorised accounts actor records original commercial evidence                   | Exact invoice/credit/payment authority, amounts and reconciliation                                               | A physical dispatch, licence approval or stocktake decision is not a financial approval    |

There is no universal Reviewer button that grants all these powers. An owner may
appoint an appropriately authorised reviewer; ownership is not evidence of a
clinical qualification or independence. Use actual separate people wherever the
control requires independence. Two emails for one person are not a substitute.

## 6. Stock: what you physically have versus what you can use

![Stock and financial boundaries](diagrams/stock-and-finance.svg)

1. Identify the product and **unit of issue**, pack conversion, lot and expiry.
   Product identity is not batch identity. A scanned ten-unit pack represents ten
   base units, not one unit or ten packs again.
2. Record receipt into **quarantine**. Physical receipt increases stock but does
   not make it sellable, create a supplier bill or prove invoice correctness.
3. Review the required source, product, schedule/tax, licence and safety evidence.
   A separate permitted release moves eligible quantities to **sellable**.
4. Available stock excludes quarantine, expiry/unsafe lots and live supplier holds.
   Low-stock availability is not full permission to sell; sale checks add further gates.
5. A sale consumes eligible stock; its invoice/tender consequences belong to the
   same supported transaction. FEFO ranks otherwise eligible stock; it cannot make
   quarantined, expired or blocked goods eligible.
6. A customer return creates its own linked credit/refund and sends goods to
   quarantine. A supplier return is a different outward movement against original
   acquisition evidence. Neither is a delete/undo of history.
7. A stocktake freezes book quantities, records physical observations, then posts
   approved differences. Counting and submission do not move stock. Surplus goes
   to quarantine; a stocktake never releases it or creates a payable.

**A balance's `dispensable_units` is not a complete sale preflight.** The sale's
availability/quote checks also consider current outlet, product, tax, classification,
licence and pricing conditions. Missing integration or authority is **unavailable**,
not a zero balance.

## 7. Money, tax and external accounts

| Event                             | What to expect                                                                    | What must not be inferred                                                                |
| --------------------------------- | --------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| Goods receipt                     | An attributable stock receipt in quarantine                                       | Supplier bill, verified invoice tax or payment                                           |
| Supplier bill                     | Original invoice/cost evidence and a payable linked to acquisition evidence       | New physical stock or a second stock master                                              |
| Supplier dispatch/return dispatch | An attributable physical source movement                                          | Supplier payment, actual credit acceptance or refund                                     |
| Supplier credit                   | Retained original credit evidence, matching/allocation and any supported reversal | Silent restoration of dispatched stock                                                   |
| Counter sale                      | A quote followed by a posted invoice and supported stock/tender effects           | A quote is not a sale; a typed UPI reference is not verified payment                     |
| Customer credit                   | Reversal of the original invoice's amounts/tax components with limits/history     | Recalculation using today's tax rate or automatic safe resale                            |
| Tally XML                         | An audited, mapped and balanced accounting export                                 | A successful Tally import, reconciled books, GST filing or bidirectional synchronisation |
| Inpatient medicines               | A clinical/source link and hospital-billing integration where accepted            | Collecting the same charge again at the retail counter                                   |

The owner/authorised tax administrator records the seller's registration and
jurisdiction, invoice profile, and effective product HSN/rate classification.
The engine computes components from those inputs and the supported place of
supply. It does not discover statutory rates from an address, fetch live GST
rates or make an independent tax-applicability decision.

For the supported ordinary Indian counter case, the configured profile chooses
CGST+SGST or CGST+UTGST for the same jurisdiction, and IGST for a different one.
This is all-India software scope, with Maharashtra/Odisha as examples. It is not
complete B2B/SEZ/export/service place-of-supply coverage. Old invoices preserve
their original snapshots; customer credits reverse those original components.
Use a finance-approved synthetic fixture, not a suggested medicine tax rate.

## 8. Independent pharmacy supplying a hospital

This is a third **collaboration journey**, not a third ownership type:

```mermaid
flowchart LR
  S[Source tenant: pharmacy outlet OR Supply warehouse] --> G[Current bilateral relationship and accepted grants]
  G --> O[Reviewed order and source acceptance]
  O --> D[Source owner reserves and dispatches]
  D --> T[Directed shipment evidence / in transit]
  T --> R[Hospital destination owner records actual receipt in quarantine]
  R --> Q[Discrepancy and independent clearance]
  Q --> L[Destination release where all checks pass]
  R -. Separate source-document handoff .-> F[Bill, payable, credit and settlement owners]
```

The pharmacy source and the warehouse source each use their own stock owner.
The destination hospital outlet always needs its own PharmaConnect receipt.
Dispatch, receipt, accepted quantity, discrepancy, release and financial settlement
are distinct facts. A supplier's balance must not be changed by a hospital's direct
SQL or by pretending that both businesses share a tenant.

A source can offer a bounded catalogue/shipment/invoice-view grant to a named
hospital account or hospital-owned group. Hospital acceptance and source
acknowledgement are separate. Effective access still needs current recipient
Staff/account/group membership, exact terms and acknowledged source authority.
A group name or historical approval alone grants nothing. Viewing does not grant
ordering, dispatch, release, patient data or supplier Staff administration.

The source contains significant grant, fulfilment, receiving, discrepancy,
clearance and accounts-handoff components. **The complete cross-tenant workflow
is not released:** `supplier_collaboration` remains locked, and end-to-end
acceptance/financial completion are open. The corresponding checklist rows are
future acceptance requirements, explicitly blocked until those gates are met.

## 9. How to judge what you see today

A page existing in source is not proof it is enabled. Read the current capability
snapshot and use the [deployment evidence](deployment-and-code-evidence.md).
Keep four claims separate: **implemented**, **deployed**, **available to this
account**, and **accepted in this manual run**. An open acceptance issue can
contain substantial merged code. A healthy pod cannot close it.

References: [PharmaConnect contract](../../docs/api/domains/pharmacy.md),
[India pharmacy requirements](../../docs/domain/india/pharmacy-and-supply.md),
[organisation access model](../../docs/domain/organization/access-model.md),
[supplier grants](../../docs/api/supplier-access.md),
[supplier orders](../../docs/api/supplier-orders.md).
This guide activates no legal, clinical, financial or production policy.
