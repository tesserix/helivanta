# R0–R2: what shipped and how to test it

Reviewed **29 November 2026** against GitHub issues and `main` revision
`259cc6e6b5c00d34c383e313f7549ca3a1878ab5`.

The three MVPs are **partially complete**. The issue-only totals are **10 closed
and 18 open**. A merged pull request also assigned to R1 is excluded from those
counts. This guide creates a manual test plan; it does not record a new manual
acceptance run.

| MVP                                                                                | What the product is for                                                                                            | Closed / open issues | Practical delivery boundary                                                                                                                                                                                                                     |
| ---------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ | -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [R0 — Pilot foundations](https://github.com/tesserix/helivanta/milestone/16)       | Get the right people into the right workspace, recover access safely, diagnose failures and operate responsibly.   | 2 / 7                | Recovery and safe error reporting shipped. Full role/cashier acceptance, clinical-read audit coverage, monitoring, retention, recovery drills and pilot compliance remain open.                                                                 |
| [R1 — Hospital pharmacy pilot](https://github.com/tesserix/helivanta/milestone/12) | Let a hospital run its own pharmacy with governed medicine identity, safe stock and accountable supply.            | 3 / 9                | Unsafe free-text fulfilment was retired; classification protection and build repairs shipped. Complete drug-source/formulary/opening-stock, licence/image acceptance, pharmacist verification, ward indents and go-live acceptance remain open. |
| [R2 — Standalone pharmacy](https://github.com/tesserix/helivanta/milestone/14)     | Let an independent pharmacy run its branches, shelf counts, reorder warnings, scanning, retail tax and accounting. | 5 / 2                | Low-stock, stocktake, barcode and GST work shipped. Supplier returns include substantial merged components, but #1784 retains unfinished complete acceptance. Tally final import/reconciliation remains open in #1690.                          |

For every issue, implementation limits and linked test IDs, use the
[issue-by-issue review](pilot-mvp-issue-review-2026-11-29.md). For the complete
**51-case checklist**, use [the CSV](pilot-mvp-manual-test-cases.csv). Open it in
Excel/Numbers or a CSV viewer and fill its result/evidence columns.

## What was actually checked for this review

Read-only inspection of the existing GKE context in `asia-south1`, namespace
`helivanta`, found:

- API, Global API, Shell, document worker, emergency worker, pharmacy-evidence
  worker and supply-evidence worker all running the application revision above.
  Each of these seven deployments had **2 ready / 2 desired replicas**.
- The Shell image uses digest
  `sha256:1a477d9089ca777353364319dbb903a5041c9915df156c8e5f010ea3800962f6`;
  the six API-image deployments use
  `sha256:f6a5e3b0433915fdc61fd0597efe1e94548f963a09e62742b8cecc25ac155f24`.
- The API mounts the configured retail-pilot policy. Its configured expiry is
  **26 November 2026, 06:00 UTC**, which is expired on the review date. There is
  one configured allowlisted tenant; its internal ID is deliberately omitted.
- The code's release policy is `2026-11-25.pharmacy-retail-pilot.v1`.

These observations establish the running build and deployment readiness. They
are not a new browser sign-off, effective account-capability check, scanner
hardware test, individual file-release acceptance, alert-delivery test or proof
of a successful Tally import. No data, flags, credentials or live policies were
changed. No local app, database or container was started for this review.

## Why a deployed feature can be missing from your menu

There are five separate checks:

1. You are signed in to the correct tenant account.
2. The feature is released for that account; its provider flag and dependencies
   are available, and any scoped pilot is still valid.
3. Your account has the relevant permission and current scope/source grants.
4. Your named hospital, department, employer, pharmacy and outlet match that work.
5. Domain conditions hold: for example released stock, applicable evidence,
   supported classification, exact current version and independent review.

An owner can manage an organisation without automatically being its operational
counter, stocktake reviewer or qualified clinical approver. A staff record alone
is not a linked active login, a reviewed employment/duty or professional authority.

The current canonical release contract distinguishes:

| Group                      | Capabilities                                                                                                                                   | How to treat it in testing                                                                                                                              |
| -------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Generally release-eligible | Onboarding, team accounts, core Staff, Staff MFA recovery, department teams, pharmacy setup, pharmacy Staff, pharmacy stocktake and low stock. | Still check actual provider/account availability and current actor scope. Eligibility alone does not mean enabled.                                      |
| Pilot-eligible retail      | Catalogue, Stock, prescriptions, customer returns, reports, counter and payables.                                                              | The configured pilot has expired. A new approved, time-bounded GitOps policy and provider/dependency availability are needed before new retail testing. |
| Other release-locked work  | Supplier collaboration, clinical, lab, emergency, billing workspace, advanced scheduling/payroll/Staff and `unreleased`.                       | Keep blocked. Do not turn on unrelated capabilities or broaden permissions to get around a missing prerequisite.                                        |

Platform operators manage reviewed desired flags at
[Console → Feature flags → Helivanta](https://console.tesserix.app), following
[the runbook](../docs/runbooks/feature-flags.md). A provider switch alone cannot extend
an expired pilot, grant outlet access or release a hard-locked clinical feature.
This review does not authorise or perform a new pilot activation.

## The two ownership scenarios

```mermaid
flowchart TD
  HA[Hospital tenant A] --> HD[Hospital pharmacy department]
  HD --> HO[Hospital-owned pharmacy outlet]
  HA --> HS[Hospital staff and reviewed department or outlet work]
  PB[Independent pharmacy tenant B] --> B1[Branch 1]
  PB --> B2[Branch 2]
  PB --> PS[Its own staff and reviewed branch duties]
  PB -. Explicit separate collaboration contract and grants .-> HA
```

For **hospital-owned** work, the hospital owns the pharmacy relationship and
its department/outlet context. For **independent** work, the pharmacy is its own
tenant/employer with its own staff and branches; it does not need a fake hospital.
Selling/supplying to a hospital does not make that hospital the pharmacy's owner.

Cross-tenant collaboration has additional source, recipient and financial
contracts. Do not infer it is complete from being able to create a supplier bill
or a return. The `supplier_collaboration` release remains locked, and #1784
still records complete workflow gaps.

## Set up a safe manual run

Use the Helivanta application URL you already use; paths below are relative.

1. Pick a run label, such as `QA-MVP-20261129-A`. Use only explicitly approved,
   clearly labelled synthetic products, outlets, documents and bookkeeping.
   Preserve existing records and audit history. Do not test on real medicines,
   patient records, clinical supply, statutory filings or real payments.
2. You can start from the existing hospital owner session. If using Yes Hospital,
   confine changes to an approved QA outlet. Do not delete/re-onboard the existing
   tenant or change real registration/stock to make a test easier.
3. Prepare a disposable staff account with a controlled inbox for password/MFA
   recovery. Never use the primary owner for a destructive credential drill.
   Keep the organisation's security policy in force.
4. For stocktake, arrange an actually authorised counter and a distinct authorised
   reviewer. Two aliases/accounts controlled by the same person do not establish
   independence. Required Staff/employment/duty and department bindings must be
   current. If these fixtures are missing, record **BLOCKED**.
5. For the independent scenario, use a separately approved pharmacy tenant and
   two synthetic branches. Use supported onboarding and staffing flows; no direct
   database grants, fabricated employment, licence or identity evidence.
6. Before each action, record the displayed account, tenant, pharmacy/outlet,
   release revision and effective feature availability. Stop when the page shows
   unavailable/unauthorised. Do not treat an inaccessible feature as a failed
   implementation test or a zero-valued business report.

Existing domains have their own source/permission constraints. If the application
cannot provide the required approved fixture, the test is **BLOCKED** until that
prerequisite is supplied through its owning workflow. A one-off seed is not proof
that opening-stock/formulary import works.

## Start with these checks

Run in this order. Full step-by-step procedures and expected results are in the
CSV under the named IDs.

| Order | What you do                                                                                                                                   | Cases                      | What it establishes                                                                                                                                      |
| ----- | --------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1     | Confirm current account, build, availability and outlet; check names and permitted account switching.                                         | PRE-01, PRE-02             | You are testing the intended context and cannot see another synthetic scope.                                                                             |
| 2     | Inspect hospital department/pharmacy ownership and Staff; separately inspect the independent pharmacy employer/branches.                      | SET-01, SET-02             | The two business models have correct ownership and scoped staff.                                                                                         |
| 3     | Recover a disposable user's password; perform authorised lost-authenticator recovery only on the disposable account.                          | R0-REC-01–04               | Account recovery is usable, attributable and bounded.                                                                                                    |
| 4     | Inspect the safe error/reference experience using an approved safe fixture or genuine error.                                                  | R0-ERR-01                  | Users get an understandable message and support reference without raw internals.                                                                         |
| 5     | Configure a QA product's minimum and verify warnings/available units.                                                                         | R2-LOW-01–04               | Reordering decisions use safe availability rather than all physical stock.                                                                               |
| 6     | In My stocktakes, count an approved fixture and have the independent reviewer post it.                                                        | R2-STK-01–06               | Frozen snapshots, independence, quarantine extras and exactly-once evidence work for each ownership model.                                               |
| 7     | After a new approved retail window, scan test barcodes, then test approved synthetic tax invoices/customer credits/reports.                   | R2-BAR-01–04, R2-GST-01–05 | Retail pack identity, stock/tax arithmetic and original-document consequences agree.                                                                     |
| 8     | Follow the supported supplier-return/credit workspace and independently reconcile accounting export/import only when all prerequisites exist. | R2-SUP-01–04, R2-TAL-01–02 | Preparation, physical dispatch, supplier credit, payment and external accounting are separately evidenced. Open issues are not silently marked complete. |

Keep steps 7–8 blocked while the retail pilot is expired. Most owners can begin
with setup/recovery and, where their actual flags/duties are available, low-stock
and reviewed-stocktake testing. Do not broaden release availability during this
manual run.

## Understand the feature and the reason for it

### R0: access, recovery and operational foundations

- **Recovery (#1703):** a lost password/authenticator can lock a clinician out at
  an inconvenient time. The delivered work provides supported recovery and
  clear guidance, with current identity/source checks. Successful recovery must
  restore legitimate access without creating an MFA bypass or leaving old
  credentials silently valid.
- **Safe errors (#1706):** an error page should give a plain next step and a
  support reference. Operators correlate the reference using safe diagnostics.
  Historical acceptance established pod-log correlation/fallback; durable central
  retention and responder alerting are separate open issues #1700/#1701.
- **Roles (#1704):** least privilege lets people perform their actual job. Creating
  a Staff record or granting an administrative role does not prove cashier
  separation, clinical privileges or every domain's operational access is done.
- **Pilot operations (#1700–#1702, #1705, #1707):** monitoring, retention, tested
  recovery, patient-read accountability and legal/contract obligations require
  real operational evidence. None is proved by a healthy deployment or closed
  error-handling issue. Their owner/operator cases are in the checklist.

### R1: hospital pharmacy and medicine safety

- **Classification protection (#1681):** schedule/classification affects permitted
  handling, prescription and record requirements. Tenant users cannot remove an
  authoritative restriction through ordinary declarations/review. The guide
  tests that software boundary; it does not supply a legal classification for
  any medicine or authorise controlled-drug operations.
- **Retiring free-text fulfilment (#1680):** the old action could record a handover
  without a product/batch-backed stock consequence. The delivered retirement
  preserves history and directs supported work to the checked counter flow.
- **The remaining chain:** an approved drug master, customer formulary, valid
  opening stock, applicable licence/prescription evidence, qualified verification
  and correct physical/financial consequences all matter. Individual lookup,
  upload, draft or review-context features do not complete this whole chain.
  #1683/#476/#619/#1684/#1391/#1467/#169 remain open.
- **Ward indents (#1682):** a ward requests medicines, the pharmacy may partially
  issue them, and unused items return with traceable stock/charge effects. A
  retail counter transaction is not completion of that hospital workflow.
- **Go-live (#1716):** training, agreed supported scope and reconciliation with the
  parallel process are required in addition to code delivery.

### R2: independent retail and inventory operations

- **Low stock (#1685):** the warning means available units are **at or below** an
  enabled outlet/product minimum. Quarantine, expired/blocked lots and supplier
  reservations are excluded. At enabled minimum 0, available 0 can warn;
  explicitly disabling the minimum is different. It does not place an order.
- **Stocktake (#1686):** a physical count compares what is on the shelf with a
  frozen book snapshot. A blank entry is not zero. A distinct eligible reviewer
  posts accountable differences; found units go into quarantine. Historical
  counts/receipts remain after scope changes.
- **Barcode (#1688):** a USB/Bluetooth keyboard-wedge scanner types the pack's GTIN.
  The application resolves the exact scoped product/pack. A 10-unit pack should
  add 10 base units, then 20 after a second scan. Unknown codes need controlled
  linking; scans do not create products or post receipts automatically. Camera
  scanning and all supplier-receiving variants are separate scope. PR #1918 is
  merged and included in the observed live image; physical hardware was not
  tested by this review.
- **GST (#1689):** approved seller/product tax facts and place of supply drive the
  components. Cashiers should not manually invent four component values.
  Approved configuration changes need their supported version/review process;
  historical invoices and credits retain original facts. The implementation is
  India-wide, including supported UT behaviour; Maharashtra and Odisha are test
  examples, not a geographic product restriction. Actual rates, classifications
  and place-of-supply decisions require the accountable tax/domain reviewer.
- **Supplier returns (#1687 → #1784):** holding/preparing stock, actually handing it
  to a supplier, expecting a credit, receiving a supplier credit and allocating
  that credit to a bill are different events. A draft cannot mean dispatched;
  dispatch cannot mean paid; a printable commercial note cannot prove supplier
  acceptance or statutory tax treatment. Dispatch/note/credit correction code
  has merged, but complete source-owner/collaboration acceptance remains open.
- **Tally (#1690):** Helivanta creates an outbound accounting file from its own
  scoped records. Actual import, correct original voucher numbering and
  independent ledger reconciliation are additional evidence. The last recorded
  acceptance has licence/numbering blockers. This is not automatic bidirectional
  synchronisation or a claim that Tally itself can be hosted in Linux Kubernetes.

## Two arithmetic examples for the checklist

These are **definitions for separately approved synthetic fixtures**, not instructions to edit
real inventory or assign a tax rate to a medicine.

**Stocktake:** use unexpired stock without reservations/holds or later movements.
Book A=60 and B=40 sellable units. Count A=50 and B=45. After the
independent approved posting, this fixture has **95 total units: 90 sellable and
5 quarantined**, with two attributable nonzero differences (-10 and +5). No cash,
payment, supplier credit or automatic release of the 5 found units follows.

**GST:** if the approved fixture is net INR100 at an approved configured 18% rate,
same-state Maharashtra gives CGST9 + SGST9; Maharashtra-to-Odisha gives IGST18.
Both totals are INR118. Start from an approved quote showing net100/gross118;
if a price field is tax-inclusive, entering gross100 would be a different
fixture and would not yield tax18. A half-net-value eligible customer credit reverses the
original IGST9 in that fixture. Applicable UT treatment must use its own approved
jurisdiction fixture. Product-specific lawful rates are outside this example.

## Record an actual result

Use the CSV's result values consistently:

- **NOT RUN:** prepared case only. All 51 cases start in this state.
- **PASS:** you executed the actual case at the recorded revision/scope and
  observed its complete expected outcome, including retained stock/financial
  effects where applicable.
- **FAIL:** the feature was available, prerequisites were valid, and observed
  behaviour contradicted the contract. Record the reference, steps and impact.
- **BLOCKED:** missing flag/pilot, account/duty, truthful evidence, licensed Tally
  environment or still-open implementation prevents a meaningful execution.
- **NOT APPLICABLE:** the case is outside the agreed pilot scope; state why.
  This does not close the associated issue.

Record tester/time, application revision, named tenant/outlet, actor role,
relevant capability/pilot deadline, original human document/count reference,
expected versus actual result and an operator-verifiable evidence reference.
Keep screenshots private and sanitised: no passwords, tokens, session headers,
real patient data, private email contents or identity-file copies in GitHub.

If a write times out, stop changing the submitted intent. Use the supported
original-command/status recovery and verify its actual effects before another
attempt. A toast, HTTP 200, CI run, valid XML, ready worker or available menu alone
does not establish the entire business workflow passed.

## What this review does not change

No business data was cleaned up, feature enabled, retail window extended,
credential changed, source identity imported, real transaction executed, issue
closed or new application release deployed. The two inventory design files in
the original checkout were preserved. The new guide and CSV are documentation
for your next controlled manual run.
