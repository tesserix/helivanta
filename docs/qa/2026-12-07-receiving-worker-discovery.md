# Receiving worker discovery candidate

Related: #2011 RET01-21. See the
[specification](../superpowers/specs/2026-12-07-receiving-worker-discovery.md).
Domains 01/02 and full native worker acceptance remain incomplete.

## Test-first evidence

- SDK missing export: `/private/tmp/receiving-directory-sdk-red.log`.
  The receiving reader plus existing stocktake reader subsequently passed 34 tests.
- Missing UI/shortcut modules:
  `/private/tmp/receiving-directory-ui-red.log` and
  `/private/tmp/receiving-shortcut-red.log`.
- Missing canonical page/panel enforcement:
  `/private/tmp/receiving-directory-panel-red.log`: one intended failure, five
  existing directory tests passed. Adding the actual availability gates yields ten
  passing new directory/shortcut tests, including unavailable release suppression.
- Real owner route RED on `063ceff4`:
  [47768146500](https://github.com/tesserix/helivanta/actions/runs/47768146500).
  All four new `TestReceivingWorker*` cases reached the absent route and failed
  their required response (actual 404). Existing stocktake current-duty discovery
  remained passing. Logs: `/private/tmp/receiving-directory-owner-red.log`.
  This is a test candidate branch, not a release.

## Local checks actually run

Node/Vitest/jsdom and no-emit validation only, without local applications,
containers or Go builds/tests:

- API scoped Vitest: receiving directory, stocktake directory, receiving owner SDK,
  and release capabilities: 60 passing tests.
- Shell scoped Vitest: receiving directory/shortcut, stocktake directory/shortcut,
  receiving duty and dashboard release/navigation: 48 passing tests before the
  additional panel-lock case; new directory/shortcut cases now 10 passing tests.
- `pnpm --filter @helivanta/api type-check` and shell `type-check` passed before the
  explicit panel-gate addition; repeat for the final candidate in hosted CI.
- Scoped ESLint, Prettier, `git diff --check`, operating-assignment generator check,
  and release manifest tests (14 cases) passed at their recorded stage.
- The release generator correctly refused verification while the registered API
  inventory lacked the new route. Regenerate through hosted `contractdocs`,
  retrieve the artifact and commit the resulting inventory before claiming the
  canonical route references current. Do not hand-edit generated references.

## Pending evidence

The functional owner implementation generalizes the existing bounded/audited
current-duty directory with fixed task templates and permissions, without new
schema migrations or grant vocabulary. Focused hosted owner, stocktake,
receiving-effect, architecture, schema, SDK/UI and static checks are required on
the exact final candidate. Record results and logs here when inspected.

The API, page and nested directory panel remain canonically `unreleased`.
Synthetic component fixtures exercise UI behavior only. Full personal worker
re-login and two-outlet native receipt/recovery acceptance is still pending, as
are the other Domain 01/02 and licensed drug-source/qualified reviewer gates.

## Initial functional candidate compilation correction

[47770763917](https://github.com/tesserix/helivanta/actions/runs/47770763917)
on aae33718 stopped at hosted contract generation: the renamed query/text helpers
still had two call sites in `hospital_work_scopes.go`. They are updated to the
same generalized helpers, preserving their behavior. Focused validation now also
includes the hospital scope-picker Global API test and the two IAM hospital
purpose/dependency-error tests. This failed candidate supplies no owner/runtime
acceptance. Logs: `/private/tmp/receiving-directory-owner-aae33718.log`.

## Corrected candidate and hosted generated references

[47771305576](https://github.com/tesserix/helivanta/actions/runs/47771305576)
on 7919b3a8 successfully regenerated and checked the actual registered contracts.
The exported `receiving-worker-contract-references` artifact was retrieved while
owner tests continued, into `/private/tmp/receiving-worker-contracts-7919b3a8`.
Only the intended new receiving route changes the generated README/inventory;
event payload references are unchanged. The artifact, not a hand edit, supplies
the committed references. Both canonical operating-assignment and release
generator `--check` commands now pass with that inventory.

The owner current-duty/receiving-effects/hospital regression tests and the web
job are still running at this checkpoint. The main push is authorized while
checks remain pending; it is not passing evidence or a production rollout.
Final shell no-emit typecheck and scoped ESLint also passed after panel gating.

## Hosted web/static GREEN

The `receiving-worker-web` job of run 47771305576 on 7919b3a8 passed. Actual
completed logs were inspected and saved to
`/private/tmp/receiving-directory-web-7919b3a8-green.log`: 60 SDK tests/four files,
49 UI tests/seven files, both API/shell no-emit typechecks, scoped ESLint,
operating-assignment and release generator checks, and 14 canonical release
manifest tests. The Node pnpm cache restored successfully; Go caching was disabled
in this web job. No cache defect is inferred. The actual owner/race job is still
pending, so these results do not establish current-duty runtime acceptance.

Main advanced normally from 3414d5bb to 3308b070 under the user's direct-main
fast-track authorization while required checks were pending. Repository
visibility remains PUBLIC. Image run 47771751707 and main CI 47771751714 were
triggered. No production release or flag activation followed from that push.

## Owner regression assertion correction

Run 47771305576 passed the new two-outlet/current-Staff/graph/revocation and exact
account/bounded-query cases, including exact-duty disclosure audits and zero
stock effects, plus the hospital picker and all existing stocktake current-duty
regressions. The remaining new case passed audit-failure withholding and returned
the correct HTTP 401 on credential revocation, then failed because the assertion
expected `session_changed` instead of the established `credentials_revoked`.
Correct only that expected code; retain the 401 and private-response checks.
No authorization behavior changes. Completed logs:
`/private/tmp/receiving-directory-owner-7919b3a8-failed.log`.
The job's later hospital IAM, receiving-effects and architecture steps were
skipped after this failure; do not promote those to passing.

## Current Staff source-review inventory

Monitoring main CI 47766462521 on 3414d5bb found the web job stopped at the Staff
source inventory, after all 15 inventory regression tests passed. Its existing
review pinned backend/go.mod before the new identity-owner version. The current
receiving slice additionally changes the directory registration helper in IAM.
This is source-review drift, not a cache or runtime authorization failure.

Re-established exact reviewed file bases by SHA-256 against Git history:

- IAM operating_duties.go at 6581f6d6: only the directory registration-call rename.
  Administrative transaction and employer-access bodies are unchanged.
- backend/go.mod at dd264c3d: only the owner replacement pin 5d42f58382dc →
  e6819635b2c3. Complete owner diff has five files: tagged local Staff wiring,
  bounded account-denial logging, proof-progress retry wakeups and their tests.
  Native MFA/recovery/provider authority packages are byte-identical. Keep the
  nine reviewed MFA classifications and their remaining obligations.
- Pharmacy module.go at 7ac401cd: only mapping-schema embed and migration 0086
  registration. Purchase-tax routes/export authority are unchanged; this review
  grants no migration approval or legal acceptance.

Re-reviewed the 23 affected source-review rows and classified the receiving and
stocktake current-duty directories explicitly. Pinned source paths cover scan/
filtering, exact-duty consumption, current Staff/link/source basis, canonical
permissions and guarded private employer/outlet names. Existing classifications
and remaining runtime obligations are retained, not mass-promoted.

Regenerated `staff-operational-access-inventory.json` from its reviewed input;
`--check` now passes: 1,405 registered surfaces, 1,239 still unclassified. No runtime
acceptance is asserted. All 15 ledger regression tests pass. The focused web job
now includes that existing regression suite and drift check, so future pin or
source changes cannot hide behind narrower SDK/UI checks. No inventory checker,
authorization rule or classification gate is relaxed.

## Functional hosted GREEN

[47772621362](https://github.com/tesserix/helivanta/actions/runs/47772621362)
on 236c106c passed both focused jobs. Actual completed logs and restored cache
evidence were inspected:

- Real Global API/current-duty/race discovery, including all four receiving
  directory tests, hospital scope separation and existing stocktake discovery,
  query-plan, cutoff, reservation and replay regressions: 251.940s.
- Hospital current-purpose/private dependency-error IAM regressions: 1.116s.
- Existing receiving effects, exact-scope denials, duplicate command recovery,
  basis withdrawal, expiry and audit-failure rollback: 65.662s.
- Bounded-collection and declared-permission architecture checks: 0.045s.
- Registered contract generation/check; 60 SDK tests, 49 UI tests, API/shell
  no-emit checks, scoped lint, canonical generators and 14 release tests passed.
- Go and Node caches restored successfully. No local runtime or Go compilation
  supplied these results.

Logs: `/private/tmp/receiving-directory-owner-236c106c-green.log` and
`/private/tmp/receiving-directory-web-236c106c-green.log`.

Subsequent main commit 8c7833b9 changes the source-review documents/generated
ledger and adds the existing Staff-inventory check to the focused workflow; the
functional owner/SDK/UI code is unchanged from the tested revision. Its image
pipeline [47773503667](https://github.com/tesserix/helivanta/actions/runs/47773503667)
passed and advanced deploy. The source-review drift check and its 15 regression
tests pass locally; broad CI remains queued behind the earlier active run.

These results complete the narrower unreleased directory implementation, not
RET01-21 native acceptance or Domains 01/02. Personal-worker native MFA/re-login,
two-outlet UI/Global API work, qualified domain and supported-model acceptance,
licensed medicine source/reviewer decisions and production release remain open.
Production release 47750025073 on 782d7e3 still waits at its named approval gate;
no production rollout or availability activation is claimed.
