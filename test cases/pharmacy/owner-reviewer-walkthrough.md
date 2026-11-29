# Test as the owner, then as the independent reviewer

[Start here](README.md) · [Operating model](operating-model.md) ·
[Fill in the detailed checklist](manual-test-cases.csv)

This is a **manual acceptance runbook**, not a record of an executed run. All
fixtures below are definitions to prepare through separately authorised workflows.
Their existence, release availability and legal/professional authority have not
been checked for your signed-in account.

## Before the first click

Record a run label, date/time, running revision, account name/role, tenant,
hospital or pharmacy employer, outlet and effective capability result. Keep
credentials and private personal/commercial documents out of screenshots and
public GitHub evidence. Use the actual application URL; paths below are relative.

For the existing hospital account, use an explicitly approved QA outlet and keep
its existing records. Do not delete or recreate the existing hospital tenant, its users or native
identity organisation. A fresh signup scenario needs its own approved disposable
customer/inbox; do not reuse the real owner's identity to force a duplicate.

Prepare these actors. A person may hold more than one compatible responsibility,
but never supply both sides of a required independent decision.

| Actor label  | What they do                                                        | Required context                                                                                     |
| ------------ | ------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| Owner O      | Customer/organisation setup, appoints authorised managers/reviewers | Current customer account and the exact administrative permissions                                    |
| Manager M    | Creates Staff source records and proposes account/duty links        | Current employer management and the relevant preparation authority                                   |
| Counter C    | Records physical counts                                             | Exact reviewed stocktake count source, not just outlet editor                                        |
| Reviewer R   | Reviews a particular submitted decision                             | The exact review assignment, a genuinely distinct person and no disqualifying participation          |
| Receiver S   | Receives actual dummy goods                                         | Current supported receipt authority for that outlet; no implicit release permission                  |
| Pharmacist P | Qualified pharmacy review/release or supported sale activity        | Applicable current permissions, outlet scope and qualified/regulatory evidence; #169 is not complete |
| Finance F    | Records original bills/credits and reconciles accounts              | Separate accounts/tax/export authority and approved source documents                                 |
| Operator V   | Verifies runtime, flags, hosted APIs and retained audit evidence    | Existing platform access; cannot fabricate tenant clinical or physical authority                     |

The reviewer for an account link need not be the stocktake reviewer. Before each
review, identify **which review**, the exact resource/version and the current
maker/target/history exclusions. Do not grant every reviewer an Owner role.

## If sign-in reaches MFA but still refuses the code

The current API deliberately equalises wrong-password and wrong-TOTP credential
refusals, so the MFA screen can show the same generic email/password message.
A preceding successful password step is separate from the later factor result.
Confirm the selected tenant account, use the authenticator entry enrolled for
that exact account and check automatic device time. A pre-cleanup or different
account's entry can generate valid-looking codes that do not match this account.
Start a fresh challenge and use a newly generated code; do not repeatedly guess,
delete factors or reset the primary owner as a test. If the current factor is
unavailable, use the supported identity-verified recovery process. Do not share
passwords, OTPs, setup secrets or private setup links in evidence.

## Current execution order

1. Run **PH-READY-01–05**: establish the account, build and effective release state.
2. Run setup and Staff checks that are actually available (**PH-SET**, **PH-STAFF**).
3. Run narrow low-stock and My stocktakes checks using prepared, authorised stock
   fixtures (**PH-COUNT**). General Stock need not be enabled for these narrow pages.
4. Keep retail receipt/release, catalogue, counter, product-tax calculation,
   customer-return, reports and payables tests blocked while the observed retail
   pilot remains expired. Seller GST registration and invoice-profile setup use
   Setup, so inspect their actual availability separately.
5. Keep supplier collaboration, full clinical verification and ward workflows
   blocked at their open scope/release gates. Record the required evidence rather
   than claiming that a hidden screen passed.

Platform availability changes require the reviewed operator runbook. Owners do
not enable their own product release switches. No activation or pilot renewal is
performed by this documentation task.

## Scenario A — hospital owner runs its own pharmacy

Business example: **QA Hospital H** employs the team, runs Pharmacy department D,
and owns pharmacy organisation P-H with outlets H-1 and H-2.

| Step | Owner/manager action                                                                                                                                                                       | Reviewer/worker check and expected outcome                                                                                                                                                                                                                                  | Cases                     |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------- |
| A1   | For an authorised fresh customer, use `/signup`, select the hospital context and supply organisation contact, HQ and main-branch details. Otherwise inspect the existing customer profile. | Verification/password setup leads to the correct tenant account. Reusing a consumed verification link does not verify twice or resend mail. Readable organisation/account names appear. Do not claim a new signup was tested from an existing session.                      | PH-SET-01, PH-SET-02      |
| A2   | Open `/pharmacy/setup`. Enter **Pharmacy code**, **Pharmacy name**, choose **Hospital-owned pharmacy**, then **Register pharmacy**.                                                        | A pharmacy organisation exists in this tenant. Initial organisation state can be `draft`; this is not clinical readiness. A replay with different immutable identity is a conflict.                                                                                         | PH-SET-03                 |
| A3   | Select **Owning hospital** and **Declare hospital affiliation**. Register the required outlet with a unique code/name, India country and `Asia/Kolkata` timezone.                          | The declaration starts `pending_validation`; a new outlet starts `pending_review`. Expect **Not verified · No access granted** for the pending relationship and no automatic outlet operating access.                                                                       | PH-SET-04                 |
| A4   | Arrange the supported hospital-side affiliation review separately. Manage the Pharmacy department/sub-units through `/settings/organization`.                                              | A verified affiliation still does not grant stock, prescription or patient access. A structure revision is not a staff posting.                                                                                                                                             | PH-SET-05, PH-SET-07      |
| A5   | Manage hospital Staff in `/workforce`, including reviewed person/employment/account source. The hospital area of `/pharmacy/staff` is a read-only shared Staff source.                     | Staff belong to Hospital H. Do not register P-H as an independent pharmacy employer. A job title, active row or owner account does not establish an outlet duty.                                                                                                            | PH-SET-08, PH-STAFF-01–03 |
| A6   | Prepare the required department/outlet responsibility binding and action-specific assignment through the supported scoped panels.                                                          | Independent review must match the exact current department revision, Staff basis, outlet and purpose. A stale/replaced department or missing binding must not appear as a valid stocktake working location. If no current authorised preparation path exists, mark blocked. | PH-SET-07, PH-STAFF-05    |
| A7   | Have Counter C and Reviewer R independently open `/pharmacy/working-stocktakes`.                                                                                                           | **My stocktakes** shows their current named hospital department and approved outlet choices only. Counter can count/submit; reviewer can review only when independent of every participant. Owner title alone does not add a working location.                              | PH-COUNT-04–09            |
| A8   | After an approved retail window and the relevant evidence are available, prepare catalogue, licence, tax, quarantine receipt, release and supported counter activity.                      | Each step has its own authority and retained outcome. Licence scan pending is not approval; receipt is not release; quote is not sale; a retail sale is not an inpatient hospital-bill payment.                                                                             | PH-GOV, PH-STOCK, PH-SALE |

**Hospital-specific reviewer questions:** Is this really Hospital H's employed
person? Is department D current? Is the binding to outlet H-1 approved/current?
Did anyone use H-2, another hospital or an independent employer's duty by mistake?
Did the reviewer themselves start or count this stocktake? If a source cannot be
proved, stop instead of widening the account's permissions.

## Scenario B — standalone pharmacy owns branches and staff

Business example: **QA Pharmacy I** has its own tenant, pharmacy organisation P-I
and branches I-1/I-2. It may supply hospitals commercially, but they do not employ
or own its staff by that fact.

| Step | Owner/manager action                                                                                                                                                | Reviewer/worker check and expected outcome                                                                                                                                                                                                                             | Cases                              |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------- |
| B1   | Use an authorised fresh pharmacy signup or inspect the prepared pharmacy customer. Record contact/HQ/main-branch information.                                       | The pharmacy has its own customer/identity organisation. No invented hospital or hospital patient record is needed. A shared email address does not merge tenant accounts.                                                                                             | PH-SET-01, PH-READY-05             |
| B2   | In `/pharmacy/setup`, inspect/register the `independent` or `chain` pharmacy and add I-1/I-2.                                                                       | Each outlet has its own exact stock scope. A main outlet created from onboarding remains pending review; additional outlet creation grants nobody operational access.                                                                                                  | PH-SET-03, PH-SET-06               |
| B3   | Register/select the eligible pharmacy employer through the Workforce/Pharmacy Staff flow, then open `/pharmacy/staff`.                                              | **Pharmacy employer Staff** uses the typed pharmacy employer. It is not a hospital employer and does not create hospital departments.                                                                                                                                  | PH-SET-06, PH-SET-08               |
| B4   | Create the staff account through supported account setup and a separate private Staff source record. Propose the reviewed account link for the exact Staff version. | The independently authorised reviewer verifies the right account/person/employer. Maker, target and known aliases cannot approve the link. An account invitation alone grants no operational duty.                                                                     | PH-STAFF-01–03                     |
| B5   | Prepare/review a duty for I-1 only: receiver, stocktake counter, stocktake reader or stocktake reviewer as required.                                                | Duty purpose, effective interval, account/Staff basis and exact outlet are current. A receiver can use supported quarantine receiving; that duty cannot release stock, edit catalogue or approve a stocktake. I-2 remains inaccessible without its own current source. | PH-STAFF-04–06, PH-STOCK-04        |
| B6   | Open **My stocktakes**, select the named reviewed pharmacy duty, then the outlet work.                                                                              | Independent routes use the pharmacy employer, reviewed link and exact-outlet duty. Do not submit hospital IDs or borrow a hospital department assignment.                                                                                                              | PH-COUNT-04–09                     |
| B7   | End a disposable account's link/duty or inactivate its Staff source through an authorised test action, then retry the original work.                                | Current operations stop according to the owning source contract. Reactivation/relinking does not silently restore an old source basis. Retained command reads still require current authorisation.                                                                     | PH-STAFF-06–08                     |
| B8   | Run the same release-authorised stock, counter, tax and accounts checks separately at each branch.                                                                  | Branch I-1's catalogue, stock, sale and ledger never become I-2's balance because the employer is shared. Missing data is not a fabricated zero.                                                                                                                       | PH-STOCK-06, PH-SALE, PH-COL-06–09 |

**Standalone reviewer questions:** Is P-I an eligible independent/chain employer?
Is the exact Staff/account link current? Does the duty name this branch and this
action? Did a branch change or Staff edit invalidate the original basis? Are
hospital or supplier identities being passed into the wrong route family?

## Shared quantity fixtures: what the reviewer should calculate

These are separately approved synthetic fixture definitions using non-medical
dummy units. Record the actual unit of issue and use separate fixture products
for each example. Do not adjust real medicine stock to make the arithmetic fit.

| Fixture    | Preparation                                                                                                              | Expected observation                                                                                                                                                                       |
| ---------- | ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Q-RECEIVE  | One pack contains 10 base units; physically receive 10 packs                                                             | 100 base units in quarantine; 0 sellable from this receipt; no payable/payment merely from receiving                                                                                       |
| Q-RELEASE  | Release the eligible 100 units to a sellable location through the authorised path                                        | Physical remains 100; quarantine 0, sellable 100; linked negative/positive movements, no duplicate receipt                                                                                 |
| Q-SALE     | From that 100, sell 6 base units, then accept a supported customer return of 2                                           | After sale: sellable 94. After return: physical 96 = sellable 94 + quarantine 2; financial reversal links to the original sale; no automatic resale of those 2                             |
| Q-COUNT    | Separate no-reservation/no-later-movement fixture: two sellable buckets have frozen books A=60, B=40; observe A=50, B=45 | Submit changes no stock. Independent posting removes shortage 10 from A and puts surplus 5 in quarantine: physical 95 = sellable 90 + quarantine 5                                         |
| Q-LOW      | An active product has minimum 10 base units; approved availability is 10, then 9                                         | Both are low: comparison is at-or-below. An enabled minimum 0 warns at availability 0. Disable explicitly; zero is not disabled                                                            |
| Q-SUPPLIER | Separate acquired quarantine stock of 10 units, original receipt retained; supplier-return intent is 3                   | Preparation alone does not dispatch. Supported dispatch leaves physical 7 and a separate supplier-return movement of −3; it does not settle a payable or recreate stock on credit reversal |

Count every frozen bucket, including any zero-balance quarantine bucket.
Do not apply Q-COUNT's expected totals when reservations, safety conditions or
later movements differ. Observation commands can conflict when movement counts
change; approval applies an accepted difference to current balances and must
respect current overdraft/reservation guards. There is no permission to falsify
a count or attest a physical transfer that did not happen.

## The stocktake: maker and reviewer take turns

1. **C chooses a current location** in My stocktakes. Confirm hospital/department
   or independent employer/duty and exact outlet. Use the reviewed route family.
2. **C starts the count** with the approved quarantine destination and genuine
   reason. **Freeze book and start count** creates a sealed snapshot. It is not
   a stock adjustment. Expect status `counting`.
3. **C records every physical bucket**, including zero. Blank means not counted.
   Use **Record count / Save physical count** where shown; keep the actual unit.
   Check the frozen book, current count progress and expected version.
4. **C submits** only after every required bucket has an observation. Expect
   `submitted` / **Awaiting independent review**. Do not expect stock or money to change.
5. **R opens the current record** in their own authorised context. Verify the
   complete count, every participant, source currency/units and positive differences.
   A starter or historical counter cannot become independent by changing login.
6. **R rejects or approves** the exact version with a reason. For Q-COUNT, approval
   requires actual movement of surplus units to quarantine and the matching
   disposition attestation. If the transfer did not happen, do not approve it.
7. **R verifies the posted result**: Q-COUNT totals, original snapshot retained,
   linked correction movements and retained decision. Replaying the original
   decision recovers its result without posting again. Terminal states are retained.
8. **R checks the register download** only while the required read capability,
   current source and export authority are available. The SDK verifies the
   outlet/count/version, row count and SHA-256 before offering the file.

If a command outcome is uncertain, use **Check original count result** or the
supported original-decision recovery. Reload does not authorise a fresh command.
The recovery page `/pharmacy/stocktake-recovery` retains narrow, authorised
continuations when new work is disabled; it cannot start, count or approve new work.
Do not use broad legacy Stock access to bypass a missing reviewed assignment.

## Tax fixture: owner inputs, automatic calculation, reviewer reconciliation

Use only a finance-approved synthetic classification. **18% here is arithmetic,
not a recommended medicine rate.** Tax rates, exemptions and applicability need
current qualified review and effective dates.

For an approved fixture with **net INR 100.00 and gross INR 118.00**, the supported
ordinary supply case should reconcile as follows:

| Place-of-supply relationship                       | CGST | SGST |  IGST | UTGST |  Gross |
| -------------------------------------------------- | ---: | ---: | ----: | ----: | -----: |
| Same SGST jurisdiction                             | 9.00 | 9.00 |  0.00 |  0.00 | 118.00 |
| Different jurisdictions, e.g. Maharashtra → Odisha | 0.00 | 0.00 | 18.00 |  0.00 | 118.00 |
| Same configured UTGST jurisdiction                 | 9.00 | 0.00 |  0.00 |  9.00 | 118.00 |

The counter prices from gross/MRP. Entering **gross 100** will not create this
net-100/tax-18 example. Use the quote as the preflight; verify supported place of
supply, profile, classification, rounding. For a two-unit fixture, use one product line with quantity 2 and
approved gross unit price INR 59.00. Returning one unit on the interstate
example reverses net 50 + IGST 9 = gross 59 from the **original invoice** even if
today's rate differs. It must not reverse CGST/SGST instead.

Owner inputs are seller GSTIN/jurisdiction, invoice legal details and effective
product tax classification. Components are computed; they are not four arbitrary
editable totals. HQ/contact data is not a substitute for outlet tax registration
or invoice details. Check invoice, print, credit note, reports, CSV and XML for
agreement only where those features are released and the test is authorised.

## Scenario C — independent supplier serves a hospital

Run this only after separately reviewed release and acceptance readiness.
Today it is **blocked**, not a hidden ownership shortcut.

| Stage                  | Source-side expectation                                                                                                            | Hospital/reviewer expectation                                                                                                                  |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| Relationship and grant | Source organisation/location and commercial terms are current; offer names an exact account or hospital group and a closed purpose | Hospital independently accepts the recipient basis; source acknowledgement plus current Staff/group eligibility is needed for effective access |
| Order                  | Accepted source product/version/unit and bounded quantities                                                                        | Exact hospital/outlet order is independently reviewed; a viewer cannot order or approve                                                        |
| Fulfilment             | Source stock owner reserves and dispatches actual quantities; test both Pharma outlet and Supply warehouse origins                 | Shipment retains source/lineage; receipt does not claim all ordered units arrived                                                              |
| Receiving              | Source dispatch remains immutable                                                                                                  | Count actual delivery, record shortages/damage/overage and retain original receipt/corrections; received goods stay quarantined                |
| Clearance/release      | Source replies add reconciliation evidence, not a buyer stock edit                                                                 | An exact current independent quality reviewer resolves the supported issue; release is a separate guarded physical action                      |
| Finance                | Supplier invoice/credit evidence remains with the accountable source                                                               | Receipt-backed bill/payable, payments, allocation and reconciliation remain separate; no duplicate charge or stock from replay                 |

For Q-SUPPLIER's illustrative **INR 40.00 bill and separately evidenced INR 12.00
credit**, recognition and allocation are separate from dispatch. If that exact
credit is valid and allocated, outstanding becomes INR 28.00. A supported
allocation/credit reversal restores the relevant financial balance without
restoring physically dispatched goods. This defines a finance-reviewed test
fixture; it does not prove #1784's full integration or a supplier's legal tax credit.

Tally needs a real authorised test company and accountant reconciliation. A valid
XML download alone is not a passing import. Do not change financial dates to
bypass Educational Mode, erase existing books or duplicate imports to obtain green results.

## How to record a result and decide readiness

- **PASS:** the authorised steps ran on the recorded revision, and all stated
  UI, data, isolation and evidence expectations were observed.
- **FAIL:** a prerequisite was satisfied but an expected result differed. Record
  the exact action, safe error/reference and observed stock/money consequence.
- **BLOCKED:** required release, pilot, role/source, fixture, professional evidence
  or integration is unavailable. Name the prerequisite and owner. Do not mark pass.
- **NOT RUN:** no execution/evidence yet. Reading code or seeing a screenshot is not execution.

Owner sign-off confirms the business context, people, setup and observed workflow.
Reviewer sign-off separately confirms current authority, independence, exact
versions, stock/financial reconciliation, exceptions and retained evidence.
Neither sign-off certifies statutory compliance or closes an unfinished issue.
