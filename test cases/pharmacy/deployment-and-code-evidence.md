# Deployment, implementation and acceptance evidence

[Start here](README.md) · [Operating model](operating-model.md) ·
[Walkthrough](owner-reviewer-walkthrough.md)

## Snapshot and limits of this review

Reviewed repository `main` **`d6dc3606cfe906bd15ac727c40f3f16e0ac32587`**.
Read-only deployment observation: **29 November 2026, 07:23 UTC**.
GCP project `tesseracthub-480811`; existing authenticated GKE context
`gke_tesseracthub-480811_asia-south1_tesseract-prod-in-gke`; namespace `helivanta`.
No live data, flags, credentials, policies or deployment resources were changed.

The observed application revision is
**`259cc6e6b5c00d34c383e313f7549ca3a1878ab5`**, rather than the newest main commit.
The later PR #1923 adds test/documentation changes, including the temporary
identity-refusal E2E helper; it does not add a production pharmacy feature.

| Deployment                           | Ready / desired | Application revision |
| ------------------------------------ | --------------- | -------------------- |
| `helivanta-api`                      | 2 / 2           | `259cc6e6`           |
| `helivanta-global-api`               | 2 / 2           | `259cc6e6`           |
| `helivanta-shell`                    | 2 / 2           | `259cc6e6`           |
| `helivanta-document-worker`          | 2 / 2           | `259cc6e6`           |
| `helivanta-emergency-worker`         | 2 / 2           | `259cc6e6`           |
| `helivanta-pharmacy-evidence-worker` | 2 / 2           | `259cc6e6`           |
| `helivanta-supply-evidence-worker`   | 2 / 2           | `259cc6e6`           |

Observed API image digest:
`sha256:f6a5e3b0433915fdc61fd0597efe1e94548f963a09e62742b8cecc25ac155f24`.
Observed Shell image digest:
`sha256:1a477d9089ca777353364319dbb903a5041c9915df156c8e5f010ea3800962f6`.
ClamAV and OpenFGA each had one ready/desired replica. These are workload readiness
observations, not business, scanner-file, alerting or recovery acceptance.

The API's mounted `helivanta-api-release-pilot-policy` has expiry
**`2026-11-26T06:00:00Z`** and one allowlisted tenant. Its private internal tenant
identifier is deliberately not included. The observed policy is expired.
Effective flags and permissions for an authenticated owner/reviewer were **not**
queried in this review. No new UI or manual business run was performed.

## Source release policy and what can be tested

Canonical policy: **`2026-11-25.pharmacy-retail-pilot.v1`** in
[release-capabilities.json](../../contracts/release-capabilities.json).
Provider desired values are additional controls; eligibility alone does not
establish availability for your account.

| Classification                         | Capabilities                                                                                                                                                          | Current interpretation                                                                                    |
| -------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| Generally eligible                     | `onboarding`, `team_accounts`, `staff_core`, `staff_mfa_recovery`, `department_teams`, `pharmacy_setup`, `pharmacy_staff`, `pharmacy_stocktake`, `pharmacy_low_stock` | Check provider dependencies, current account and exact source grants. No blanket claim of activation.     |
| Pilot eligible, not generally released | `pharmacy_catalogue`, `pharmacy_stock`, `pharmacy_prescriptions`, `pharmacy_returns`, `pharmacy_reports`, `pharmacy_counter`, `pharmacy_payables`                     | New retail work is blocked by the observed expired pilot as well as any provider/actor prerequisites.     |
| Release locked                         | `supplier_collaboration`, `clinical`, `billing_workspace` and unrelated unreleased capabilities                                                                       | A renewed retail pilot does not release these. Complete their own reviewed scope and rollout gates first. |

### Pages with similar names do different work

| Page                                                                                                  | Classification / expected authority                                                                                        |
| ----------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `/pharmacy/setup`                                                                                     | Pharmacy setup; registration/admin does not grant outlet operation                                                         |
| `/pharmacy/staff`                                                                                     | Pharmacy Staff; independent employer editing and read-only hospital Staff source have distinct authority                   |
| `/pharmacy/working-stocktakes`                                                                        | Setup-classified discovery; new reviewed work needs `pharmacy_stocktake` plus exact current hospital or independent source |
| `/pharmacy/stocktake-recovery`                                                                        | Setup-classified retained-work surface; narrowly classified original receipts/cancellation still need current authority    |
| `/pharmacy/low-stock`                                                                                 | Narrow `pharmacy_low_stock`; do not require general Stock or Reports as a workaround                                       |
| `/pharmacy/catalogue`, `/pharmacy/stock`, `/pharmacy/counter`, `/pharmacy/sales`                      | Their respective pilot-eligible retail capabilities; expired pilot blocks new execution                                    |
| `/pharmacy/pharmacies/:pharmacy/operating-locations/:outlet/receiving`                                | Reviewed independent receiving, Stock-gated; current duty, not a hospital employer or legacy editor substitute             |
| `/pharmacy/receiving`, `/pharmacy/supplier-orders`, hospital department supplier-operations deep link | Supplier-collaboration workbenches; currently release locked                                                               |
| `/pharmacy/returns`, `/pharmacy/daily-report`, `/pharmacy/accounts`                                   | Returns/Reports/Payables respectively, with separate permissions and prerequisites                                         |

Seller GST registrations and invoice-profile reads/writes are Setup-classified.
Product tax-classification reads/writes are Catalogue-classified. Licence
declaration, evidence and review use Setup, but licence collection and renewal
listing use Catalogue. Do not infer that a complete licence UI journey is
available merely because its write route is eligible.

Keyboard-wedge barcode support is in the counter and the supported receipt form
inside **Stock**. It does not establish camera scanning or scanner support on
every operating/supplier receiving screen. Hardware execution is not claimed.

## Actual implementation references

These are implementation evidence, not independent proof of deployment activation.
Paths are linked for maintainers; owners should use named UI controls rather than
backend identifiers. Browser business requests go through Global API.

| Concern                                      | Contract/design                                                                                                                             | Current implementation or executable evidence                                                                                                                                                                                                                         |
| -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Pharmacy organisation/outlet and affiliation | [ADR-0024](../../docs/adr/0024-pharmacy-ownership-and-outlet-tenancy.md), [PharmaConnect](../../docs/api/domains/pharmacy.md)               | [registry](../../backend/internal/modules/pharmacy/registry.go), [hospital setup E2E](../../e2e/tests/pharmacy-hospital-setup.spec.ts)                                                                                                                                |
| Typed independent employer                   | [ADR-0054](../../docs/adr/0054-typed-employing-establishments.md), [independent identity](../../docs/api/workforce-independent-identity.md) | [Staff source UI](../../apps/shell/components/pharmacy/staff-source.tsx)                                                                                                                                                                                              |
| Permission/action catalogue                  | [operating assignments](../../contracts/operating-assignments.json), [Staff access](../../contracts/staff-access.json)                      | [Pharmacy permission registration](../../backend/internal/modules/pharmacy/module.go)                                                                                                                                                                                 |
| Hospital department/outlet responsibility    | [binding contract](../../contracts/pharmacy-staff-bindings.json)                                                                            | [binding commands](../../backend/internal/modules/pharmacy/staff_department_binding_commands.go)                                                                                                                                                                      |
| Reviewed independent receiving               | [PharmaConnect receiving](../../docs/api/domains/pharmacy.md#receiving-under-a-reviewed-operating-duty-19-slice-3b-ii)                      | [operating stock](../../backend/internal/modules/pharmacy/operating_stock.go)                                                                                                                                                                                         |
| Both-model reviewed stocktake                | [ADR-0073](../../docs/adr/0073-pharmacy-stocktake.md), [current schema](../../contracts/pharmacy.json)                                      | [hospital source](../../backend/internal/modules/pharmacy/stocktake_hospital.go), [independent commands](../../backend/internal/modules/pharmacy/stocktake_operating_decisions.go), [working UI](../../apps/shell/components/pharmacy/stocktake-worker-workspace.tsx) |
| Low-stock and availability                   | [low-stock guide](../../docs/guides/pharmacy-low-stock.md)                                                                                  | [low-stock E2E](../../e2e/tests/pharmacy-low-stock.spec.ts)                                                                                                                                                                                                           |
| Licence file/review                          | [PharmaConnect licence evidence](../../docs/api/domains/pharmacy.md#outlet-licence-images-independent-review-and-renewal-advice-1391)       | [evidence upload](../../backend/internal/modules/pharmacy/licence_evidence_upload.go), [review database guard](../../backend/internal/modules/pharmacy/licence_evidence_review.sql)                                                                                   |
| Effective tax, invoices and credits          | [interstate/UTGST delivery](../../docs/design/1689-interstate-igst.md)                                                                      | [classification](../../backend/internal/modules/pharmacy/tax_classifications.go), [tax E2E](../../e2e/tests/pharmacy-tax.spec.ts)                                                                                                                                     |
| Supplier effective disclosure                | [supplier access](../../docs/api/supplier-access.md), [orders](../../docs/api/supplier-orders.md)                                           | [fulfilment stock](../../backend/internal/modules/pharmacy/fulfilment_stock.go), [receiving release](../../backend/internal/modules/pharmacy/supplier_receiving_release.go)                                                                                           |
| Supplier return physical dispatch            | [ADR-0075](../../docs/adr/0075-pharmacy-supplier-returns.md)                                                                                | [dispatch](../../backend/internal/modules/pharmacy/supplier_return_dispatch.go), [dispatch E2E](../../e2e/tests/pharmacy-supplier-return-dispatch.spec.ts)                                                                                                            |
| Tally and actual reconciliation              | [Tally acceptance](../../docs/testing/tally-acceptance.md)                                                                                  | [XML owner](../../backend/internal/modules/pharmacy/tally_xml.go), [purchase export E2E](../../e2e/tests/pharmacy-tally-purchases.spec.ts)                                                                                                                            |
| MFA recovery integration test                | [MVP issue review](../pilot-mvp-issue-review-2026-11-29.md)                                                                                 | [native Staff recovery](../../e2e/tests/support/staff-mfa-native.ts), [bounded renewal helper](../../e2e/tests/support/native-session-renewal.ts)                                                                                                                     |

Some older design/contract paragraphs retain historical “candidate/unreleased”
wording or an earlier gate. This review does not infer current availability from
those words alone. The dated runtime snapshot, canonical current classifications,
current issue scope and account-specific admission must be considered together.
In particular, low-stock and reviewed stocktake have their own eligible capabilities;
older descriptions under broad Stock do not authorise a legacy-path workaround.

## Open work that a reviewer must not sign off as complete

Issue states were read from GitHub on 29 November 2026.

| Issue                                                                                                                  | State  | What remains relevant to this test pack                                                                                                                       |
| ---------------------------------------------------------------------------------------------------------------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [#169](https://github.com/tesserix/helivanta/issues/169)                                                               | Open   | Full qualified clinical pharmacist verification, approval and atomic dispensing integration. Merged preparation/policy/source foundations are not completion. |
| [#1682](https://github.com/tesserix/helivanta/issues/1682)                                                             | Open   | Ward indents, issue and ward returns; retail/customer-return code does not substitute.                                                                        |
| [#1683](https://github.com/tesserix/helivanta/issues/1683)                                                             | Open   | Complete approved Indian branded medicine source release acceptance; local import controls do not establish that release.                                     |
| [#1684](https://github.com/tesserix/helivanta/issues/1684)                                                             | Open   | Opening-stock import. A one-off seeded receipt is not import acceptance.                                                                                      |
| [#1391](https://github.com/tesserix/helivanta/issues/1391)                                                             | Open   | Full licence evidence/worker/live acceptance; a ready scanner pod is insufficient.                                                                            |
| [#1467](https://github.com/tesserix/helivanta/issues/1467)                                                             | Open   | Prescription-image enforcement rollout/acceptance.                                                                                                            |
| [#1784](https://github.com/tesserix/helivanta/issues/1784)                                                             | Open   | Complete supplier-return/credit/source-owner acceptance, despite substantial merged dispatch, note and credit components.                                     |
| [#1690](https://github.com/tesserix/helivanta/issues/1690)                                                             | Open   | Actual Tally company import and accountant reconciliation; export implementation does not close the integration.                                              |
| [#1685](https://github.com/tesserix/helivanta/issues/1685), [#1686](https://github.com/tesserix/helivanta/issues/1686) | Closed | Delivered low-stock and reviewed stocktake scopes; still check effective actor/capability/fixture readiness in a new manual run.                              |
| [#1688](https://github.com/tesserix/helivanta/issues/1688), [#1689](https://github.com/tesserix/helivanta/issues/1689) | Closed | Barcode and all-India GST scopes exist in the observed application; new retail execution still needs an active pilot.                                         |

The broader [MVP issue review](../pilot-mvp-issue-review-2026-11-29.md) also records
R0 role/cashier separation, patient-read audit, monitoring, log retention, restore
and compliance obligations. This handbook does not close them.

## What the prior green CI proves

[PR #1923](https://github.com/tesserix/helivanta/pull/1923), merged as `d6dc3606`,
passed [CI run 46222845013](https://github.com/tesserix/helivanta/actions/runs/46222845013):
14 support regressions, 126 E2E tests across three phases, web checks and the
Go static/race/combined-coverage gates. Its E2E uses isolated services and fixtures.
That evidence is not a new live run for these named customer actors, scanner
hardware, a production licence document, complete supplier collaboration or Tally books.

This documentation change runs formatting, relative-link/CSV cross-reference,
SVG/draw.io structure and rendering checks. It creates no application API,
migration, permission, feature activation or new acceptance result. Domain
invariants consulted: IN-PH-01–10, ORG-AU-07 and the applicable organisation access
requirements. India examples are software/fixture explanations; consequential
legal, tax and professional decisions still require current primary-source and
qualified applicability review.
