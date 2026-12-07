# Medicine identity and formulary — implementation and acceptance

Epic #1990; full scope remains #159, #476, #619, #1683, #988 and #2012.
Baseline `d770e492`, 5 December 2026.

[Journey and dataset gate](../../domain/pharmacy/medicine-identity-formulary.md) ·
[Technical contract](../specs/2026-12-05-medicine-identity-formulary.md)

## Delivery order and PR stack

Use a foundation PR followed by cohesive vertical implementation PRs. Base each
dependent branch on the preceding tested branch; keep base/head/CI evidence and
restack onto latest main before integration. Preserve existing unrelated work.
Do not close the epic from merged foundations or close shared stories when only
their subdomain-02 portion has evidence.

| Slice                                 | Canonical issues   | Deliverable and dependencies                                                                                                     | Exit evidence                                                                                                                                        |
| ------------------------------------- | ------------------ | -------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Foundation                            | #1990, #2012       | Journey, owner/data/API boundaries, source acquisition gate and full acceptance matrix                                           | Diagram and links checked; actual source/issue baseline; no runtime claim                                                                            |
| Search and deliberate pack selection  | #159, #1683        | Strength/form and distinguishing fields, exact units, compatible source/SDK/UI contracts; no implicit identity matching          | Handler/real DB, SDK, account/outlet switch, keyboard/mobile and Global API E2E                                                                      |
| Source change and current eligibility | #476, #1683        | Complete stale source, classification/status change handling and owner consumer guards                                           | Concurrent publication, future/same-day versions, recall during command, historical reads and denial/recovery evidence                               |
| Scoped formulary policies             | #159, #476         | Reviewed effective preferred/restricted/not-stocked semantics, history, source binding and owner enforcement                     | Real RLS, wrong scope, stale/concurrent command, duplicate/restart recovery, policy-aware consumer acknowledgement                                   |
| Import preparation                    | #619               | Private bounded CSV/XLSX, reusable mapping, row staging, exact/structured/fuzzy candidate review, non-drug/private items         | Malformed/large file, expansion/formula/CSV hazards, duplicate code, wrong pack/unit, no dry-run effects; full review UI                             |
| Import decisions and commit           | #619               | Qualified classification decisions, sign-off fingerprint, resumable per-row commands/receipts, retry/reconciliation              | No pre-signoff effects, unauthorized reviewer, stale content, concurrent jobs, timeout/restart, no duplicates, 5k-row hosted performance             |
| Clinical knowledge and stewardship    | #476               | Licensed versioned allergy/interaction/dose/substitution knowledge, independently authorized proposal/review, clinical consumers | Qualified content review, empty/unavailable distinction, all molecule pairs, same-person denial, stale-write block and exact prescription references |
| Pharmacy configuration                | #988               | Complete categories, approved discount precedence, templates and indent grouping without changing issued records                 | Finance/pharmacy decisions; overlap/ties/cost/rounding, scope/history and actual consumer behavior                                                   |
| Licensed source and acceptance        | #1683, #476, #2012 | Approved vendor mapping/release, independent custody and supported-model full journey                                            | Exact release/licence/policy, hosted revision, authorized UI/API/persistence/downstream/audit evidence and recovery                                  |

External source/policy decisions run alongside software work. Do not silently
remove clinical knowledge, imports, configuration or licensed-live acceptance
because they require more work than the existing picker.

## Requirement-to-evidence matrix

Initial status for every row below: **Pending**. Existing tests/handlers locate
the proof boundary; they are not reported as executed for this initiative.

| Case  | Requirement / issue                   | Boundary and proof required                                                                                                                                            |
| ----- | ------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| MI-01 | Identity distinction, #159/#1683      | Duplicate brands/manufacturers/strengths/forms/packs/concentrations remain distinguishable through UI → source → persisted reference                                   |
| MI-02 | Search, #159/#2012                    | Brand/ingredient/strength/form/GTIN, valid no-match, missing published release, bad query, bounded response, deliberate confusable pick                                |
| MI-03 | Current import, #1683                 | Exact product/formulation version and price; source fields cannot be supplied/edited; current publication locked through commit                                        |
| MI-04 | Duplicate/recovery, #1683             | Same ID/content replays original after source changes; changed content and second identity conflict; timeout/restart has one effect                                    |
| MI-05 | Governance, #476                      | Unknown/omitted safety flags, unpublished rows, self-approval, tampering and write-role escalation denied; exact reviewed file published                               |
| MI-06 | Historical/current, #159/#476         | Before-first date 404; previous dispensing/prescription retains original versions; same-day and future classification/status changes do not authorize old use          |
| MI-07 | Recall/discontinuation, #159/#476     | Pack stays resolvable for explanation, new unsafe owner commands denied, no stock rewrite, event/reconciliation acknowledgement                                        |
| MI-08 | Formulary, #159/#476                  | Preferred/restricted/not-stocked, exact approved scope/effective date, warning versus clinical restriction, no source loosening                                        |
| MI-09 | Private/non-drug identity, #159/#619  | Compound/non-drug item class reviewed and tenant-private; no cross-tenant search/disclosure or automatic global curation                                               |
| MI-10 | Upload/mapping, #619                  | CSV/XLSX, mapping reuse, malformed/duplicate headers, formulas/macros/ZIP expansion, bounded rows/strings, private reauthorized report                                 |
| MI-11 | Matching/review, #619                 | GTIN/pack disagreement, duplicate local codes, structured/fuzzy ambiguity, absent master, explicit non-drug reclassification                                           |
| MI-12 | Classification gate, #619             | Chief-pharmacist-only decisions, immutable reason/source, no lower control, no batch effects before required sign-off                                                  |
| MI-13 | Dry run, #159/#619                    | 40 accepted/3 invalid preview; no catalogue/stock/event effects; approved accepted rows only, every input row reconciled                                               |
| MI-14 | Commit/retry, #619                    | Same/changed command, lost response, process restart, failed rows only, concurrency, source change, per-row atomic effect/outbox/receipt                               |
| MI-15 | Performance, #619                     | 5k-row hosted real persistence validation/commit budgets; measured logs and limits; real-customer 90% metric separately pending                                        |
| MI-16 | Clinical knowledge, #476              | Allergy memberships, complete molecule-pair interactions, single-molecule empty set, dose/substitution provenance, NTI deliberate approval; no invented clinical facts |
| MI-17 | Prescribing consumer, #476            | Current source re-resolution on write; stale classification refused/audited; exact formulation version persisted, no-stock warning preserved                           |
| MI-18 | Configuration, #988                   | Category/rule/template/group scope and effective revisions; approved eight-level precedence, overlap/ties/invalid costs/rounding, issued records stable                |
| MI-19 | Scope/adversarial, all                | Foreign tenant/wrong outlet/hospital, missing/revoked grant or professional authority; unavailable auth/audit; direct Global API attempts denied                       |
| MI-20 | UI state/accessibility, all           | Loading/empty/denied/unavailable/stale/retry/unknown result, names and units, account/outlet switch and in-flight response, keyboard/focus/narrow screen               |
| MI-21 | Source rights/currentness, #1683/#476 | Approved Indian coverage/licence, archived version, vendor mapping, independent review/custody, freshness/correction and retention evidence                            |
| MI-22 | Supported-model closure, #2012        | Independent/chain and hospital OPD/IPD/satellite/public-private cases as approved; UI → Global API → owner rows/audit → consumer acknowledgement and restart/recovery  |

## Verification workflow

Read root/nested instructions and affected stack/domain/security/testing skills.
For each behavioral slice, add one meaningful failing test, push and observe its
intended hosted failure, implement the complete behavior, then observe the exact
head pass. Keep row isolation, current object authority and failure cases in the
same slice. Do not weaken or skip assertions to make integration pass.

Do not start local applications, databases or container runtimes for validation.
Use focused GitHub Actions against the exact PR head; inspect actual logs and
cache restoration. Required protected checks remain binding. Runtime acceptance,
production rollout/migrations, live data and temporary activation need their
separately applicable authorization; a design PR grants none.

For changed routes/events/migrations run `go run ./cmd/contractdocs` and `-check`
from `backend/` in the hosted workflow, plus the actual changed canonical
generators and drift checks. Use `generate-stock-products.mjs` for existing
reference/import models; do not hand-edit Go/Zod outputs. Run scoped real DB
integration and contract tests, SDK/UI tests, lint/typecheck/build and critical
Global API/browser tests. Broaden to required CI without bypass.

Record per case: canonical requirement/story, PR, exact tested/merged/deployed
revision, source/policy versions, actor/resource scope, command reference,
redacted UI/API evidence, owner rows/audit, downstream acknowledgement, test
commands/results, reviewer and remaining prerequisite. Status is Pass, Fail,
Pending or Blocked with evidence and owner. A successful fixture never changes a
licensed or live case to Pass.

## Current external decisions

- Source/procurement and responsible pharmacist: licensed Indian dataset,
  coverage/retention rights, mapping, current classifications and clinical data.
- Pharmacy/clinical governance and IAM: hospital/outlet policy precedence,
  independent reviewer authority, private-item curation and in-app stewardship.
- Pharmacy/finance: #988 precedence conflicts and commercial/tax applicability.
- Release/acceptance owners: approved environment/revision and supported models,
  current source publication, downstream availability and authorized live evidence.

These keep the full goal open; they do not prevent independent source, contract,
UI, import and synthetic hosted implementation work.

### Mapping library implementation status — 2026-12-07

The unreleased import preparation now has immutable reusable profile revisions,
account-bound opaque save recovery, bounded heads/history, exact current profile
application and independently authorized same-pharmacy cross-outlet reuse.
Hosted owner run 47759688789 on 77328590 and selector run 47761208472 on e39b83a1
passed. The new revision/retirement editor changes name/state/format and ordered
bindings with a fresh reason, rereads current heads and preserves uncertain
commands. Hosted editor run 47762827688 on 0cf4fc96 passed 177 UI and 174 SDK/static
checks; this remains distinct from native importer acceptance.
See the exact evidence in `docs/qa/2026-12-07-catalogue-import-preview.md`.
This does not complete matching/proposals, qualified review/sign-off, per-row
commit/reconciliation, licensed-source acceptance or the full Domain 02 journey.
No availability value or production migration is activated by this source work.
