# Pharmacy: understand the system, then test it

This pack explains **hospital-owned and standalone pharmacies** from the owner's,
worker's and independent reviewer's perspectives. It describes the code and
observed deployment on **29 November 2026**; it is not a statement that every
workflow is released or legally approved.

Read in this order:

1. [Operating model and design](operating-model.md): who owns the pharmacy,
   employs its people, controls stock and reviews each kind of decision.
2. [Owner and reviewer walkthrough](owner-reviewer-walkthrough.md): two practical
   journeys, fixture definitions, expected screens and quantity/money checks.
3. [Detailed manual test cases](manual-test-cases.csv): record results and evidence
   in Excel, Numbers or a CSV viewer. All cases begin **NOT RUN**.
4. [Deployment and code evidence](deployment-and-code-evidence.md): current
   revisions, release restrictions, source references and open acceptance work.

![Hospital-owned and independent pharmacy ownership](diagrams/ownership-and-authority.svg)

Other diagrams: [stock and finance](diagrams/stock-and-finance.svg),
[review and recovery](diagrams/review-and-recovery.svg).
Open the [editable three-page draw.io file](diagrams/pharmacy-operating-model.drawio)
in diagrams.net to inspect or change the diagrams. Dashed arrows identify
additional relationships or unfinished integration acceptance, not automatic access.

The existing [51-case R0–R2 pack](../pilot-mvp-manual-test-cases.csv) and
[28-issue review](../pilot-mvp-issue-review-2026-11-29.md) remain the MVP-wide index.
This pack expands the pharmacy procedures and links back to those case IDs; the
case counts are not additive coverage claims.

The CSV contains **67 template cases**. For a row marked Both, execute it separately
for each ownership model and outlet fixture. Use separate workbook tabs or result
rows identified by Case_ID + Run_ID + Executed_model; one passing model does not
pass the other. Keep completed evidence and real identity/business details in an
authorised private location, not this public repository.

**Current starting point:** setup, Staff, low-stock and reviewed stocktake are
release-eligible, subject to actual account/provider/source checks. Retail
Catalogue/Stock/Counter/Returns/Reports/Payables need a valid pilot, and the
observed pilot expired on **26 November 2026 at 06:00 UTC**. Supplier collaboration
and clinical release remain locked. Prepare the fixtures and record blockers;
do not turn on features or manufacture authority to complete this checklist.
