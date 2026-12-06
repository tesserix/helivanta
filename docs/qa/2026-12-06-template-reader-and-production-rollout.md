# Template reader and production rollout — 2026-12-06

## Verified production revision

- Revision: `d624bfee272d645c20d034d4d44b341edfed4b08`.
- Signed images: run 47636023564; both build/sign jobs completed successfully.
- Deploy selector advanced normally (no force) after both image jobs passed;
  the equivalent Actions step was still queued. Production environment approved
  under the owner's explicit rollout instruction. Release run 47636103795 then
  completed the existing digest/revision/signer verification and advanced
  `release/prod`. No protected key was exposed or replaced.
- Target: project `tesseracthub-480811`, cluster `tesseract-prod-in-gke`, application
  namespace `helivanta`, Kargo project namespace `kargo-helivanta`, stage `prod`.
- Kargo's last promotion succeeded. API generation/observed 313/313, Global API
  132/132 and shell 288/288 each had 2 updated, ready and available replicas of 2.
  All three deployment image specifications match the exact requested revision.
- Migration job created 2026-12-06T11:32:23Z succeeded once on the API image digest
  `7608b6081e15e89a52f1c7185ee43b3970dc22597d907428c2c47194b5ca8f03`.
  Shell digest: `f60f0336c709808486bde408f308a692ff30564928c2b97bc3ae23d8e3ba1f38`.
- Evidence came from workflow/job state, `kubectl get stage`, deployment
  generation/replica/image fields and the migration job. No real tenant records,
  contacts, kubeconfig, tokens or environment values are included here.

This proves that revision's deployment, not the later main revisions, full native
onboarding, professional policy, clinical eligibility or complete domain acceptance.
The repository was verified public and remains public. Feature desired values,
independent review and source-rights/operating approvals were not overridden.

## Template reader

The existing catalogue page now contains a separately classified `pharmacy.templates`
panel bound to canonical `unreleased` availability. It fetches only after matching
current account, parent catalogue availability and current read permission. Its
private queries include tenant/subject/pharmacy/outlet and are removed on unmount.
It supports bounded discovery, version paging, original requirement descriptions
and recorded reasons/accounts/times; it does not calculate clinical eligibility,
select brands or convert issue units into dose units.

Feature-off, transition, mismatched account and permission withdrawal unmount
private data. Refreshing hides previous detail facts; a scope refusal hides the
whole workspace. Recheck obtains a fresh authorized collection and clears old
selection/cache before restoring access. Late old-version or old-outlet responses
cannot replace the current view. Unavailable data is not rendered as an empty
collection. Account labels use the existing privacy-aware account-name component.

All 15 reader cases plus the 9 existing catalogue cases passed (24 total), along
with shell `tsc --noEmit`, scoped ESLint, formatting and diff checks. These were
hermetic local component/static checks on Node 26, not a Next/application build or
live browser run. Hosted Node 24 and enabled-feature browser acceptance remain.
Creation/editing and durable uncertain-command UI recovery are still required.

Copied current API metadata from contractdocs artifact 15985400536, run
47642924897: generation/check succeeded before the stale committed-output diff.
No current route/migration metadata was hand-authored. Dependent Staff inventory
and canonical release checks are rerun locally; these do not prove payload or
runtime authority acceptance. No further API/schema/migration change is introduced
by this UI integration.

## Populated upgrade correction

Hosted owner run 47642924897 / job 146061190296 passed the new source display,
scoped paging, atomic projection/audit rollback and prior-policy drift cases,
but the populated production-owner upgrade returned zero projected rows. The
source's restrictive operating-choice policy includes hms_tenant_visible; an
additional permissive migration-owner policy cannot override it. No cache defect
is inferred and the populated assertion remains unchanged.

Migration 0083 is not part of the verified production revision d624bfee. The
pending reader release 47645941924 was cancelled before production approval so
the known failing upgrade is not promoted. Its un-deployed migration is corrected:
assert the actual existing table-owner privilege, keep RLS enabled, suspend FORCE
only inside the owner DDL transaction while backfilling, then restore FORCE before
seal capture/commit. No runtime policy or grant is added; runtime non-owner reads
remain subject to the same restrictive policies. Table locks isolate this
maintenance from other sessions, and existing statement/lock bounds remain.

The regression now first proves the two preexisting source rows and additionally
checks both final forced-RLS flags and invisibility to an app-role read lacking
outlet-subject authority. Populated backfill, exact source FK, idempotence,
older-writer maintenance and actor/scope rules remain mandatory. Corrected hosted
execution and generated migration-checksum reconciliation remain pending. This
correction changes no production feature desired values or qualified policy.

The existing Medicine identity workflow now supports an explicit template-owner
manual target, retaining real PostgreSQL/race owner cases and the existing reorder
and hospital-integrity regressions while skipping unrelated jobs for that manual
run only. Ordinary PR/full validation is unchanged. No expectation or timeout is
weakened; the original populated-upgrade failure stays in its run history.

## 6 December continuation: XLSX and native startup

`f157b65e` contains the bounded internal XLSX source extractor. Focused hosted
[47659430829](https://github.com/tesserix/helivanta/actions/runs/47659430829)
passed the catalogue-import race tests, rejected-CSV allocation benchmark and CSV
fuzzing. The separate branch validation
[47659391026](https://github.com/tesserix/helivanta/actions/runs/47659391026)
also passed. Regressions first reproduced unsupported external relationships,
formula-derived headers, parent-directory ZIP names, control text, duplicate cell
references and empty expressions with cached values. Sparse maximum-row input
allocated 84,089,696 bytes before the preflight correction; the corrected input
passes a 16 MiB rejection budget. Extraction has no upload, mapping, review,
commit, formulary or clinical effect and does not close #619/#2012.

Release [47658489969](https://github.com/tesserix/helivanta/actions/runs/47658489969)
advanced `release/prod` to `bcdf1e8c`. Promotion
`prod.01m95v45py7xtwjyswp3k1301y.b8b89c4` succeeded; the application migration job
completed and the API, Global API, Shell and worker deployments each subsequently
reported two available replicas. This release predates the XLSX commits. A
successful rollout does not establish the pending Domain01 browser journeys.

Native run [47657699108](https://github.com/tesserix/helivanta/actions/runs/47657699108)
passed onboarding preparation and reached `application_start`. Infrastructure,
identity-origin, local Kubernetes API and identity-owner were healthy.
`identity-provisioner` exited 2 before application startup; neither browser suite
ran. Retain its allowlisted bootstrap/result artifacts as failure evidence.
Both identity runtime containers still mounted the provider-owned seed PAT,
although preparation had correctly changed to the runner-owned retained copy.
Align those read-only mounts; do not chmod or alter the provider-managed file.
This concrete credential correction does not yet explain exit 2. The next retry
adds allowlisted process failure categories and known Go panic function names,
without publishing panic messages, arguments, paths, credentials or raw logs.

Local `node --test scripts/ci/retail-bootstrap-diagnostics.test.mjs` passed 11
checks after its new missing-export regression failed. Local Compose-config tests
could not execute because Docker is absent (`ENOENT`); the hosted runtime-policy
job now executes them before starting the isolated runtime. No local app,
database, container runtime or build was started. Domain01 and Domain02 remain
open for their complete supported-model and recovery acceptance matrices.

## Native provisioner scratch-space retry

The `e722e437` runtime-policy job passed, including the Compose credential mounts.
Native run [47659878880](https://github.com/tesserix/helivanta/actions/runs/47659878880)
then reproduced `identity-provisioner` exit 2. Its retained allowlisted process
summary established `go_panic` and `readonly_filesystem`; no browser journey ran.
The summary did not identify the failed path or an allowlisted stack frame, so it
does not prove the scratch directory was the only cause. Do not call this a
credential failure or a successful recovery test.

The provisioner retains its read-only root filesystem and receives a bounded
16 MiB `/tmp` tmpfs with `nosuid,noexec` for controller scratch/certificate files.
Hosted Compose validation asserts this exact mount. The next retry also recognizes
fixed temporary/local-state path categories and additional fixed Go function
names, without exporting paths, panic messages or arguments. Twelve local Node
diagnostic tests passed, including the new private-path exclusion check. Hosted
runtime and actual native reviewer journeys remain required.

Production promotion of `5c8f21c9` succeeded. The bounded parser and reusable
mapping hosted acceptance run
[47660239035](https://github.com/tesserix/helivanta/actions/runs/47660239035)
passed. Domain01's supported-model/restart/recovery matrix and Domain02's full
private-upload, matching, review, sign-off and resumable commit/reconciliation
remain incomplete. A licensed dataset and accountable content review are also
still required for India medicine-source acceptance.

Hosted policy run 47661823554 rejected the first scratch-space change before
starting containers: the mount had landed on `identity-owner`, while the test
required it on `identity-provisioner`. Correct the service placement and preserve
the assertion. This policy failure is distinct from native startup acceptance.

## Reviewer runner failure and bounded evidence diagnostics

Native run [47662558749](https://github.com/tesserix/helivanta/actions/runs/47662558749)
passed runtime startup at `e1a0543c`. The reviewer-suite step then failed between
15:01:40Z and 15:05:35Z. Retained state showed healthy identity-owner/provisioner
containers and API running; provisioner logs contained a 503 category. These facts
do not identify the failed operation or prove that Playwright launched. The licence
race/restart step did not execute. Preserve the failure and do not label it a
browser assertion failure or successful native acceptance.

The runner now records fixed phases for provider startup/readiness, configuration,
application recreation/readiness and browser launch. Failure diagnostics select
only bounded summaries of the latest owned attempt's provider, Compose and browser
logs. No raw messages, paths, credentials, responses, browser state or selectors
are published. Symlinked, foreign-owned and publicly readable log files are refused.
A browser exit code is retained only from the runner's fixed result marker; it is
separate from successful cleanup and overall native acceptance. New local tests
first failed on the missing summarizer/collector, then all fifteen diagnostic tests
passed. Hosted policy, actual runtime and reviewer execution still need the retry.

Production `a9332c8d` was subsequently observed on API, Global API and Shell with
2/2 available replicas each. Kargo reported Healthy/Ready/Verified and the migration
job succeeded. The repo remains public. Focused import acceptance at run
47664164919 passed, including immutable-validator-byte refusal, private storage and
scan policy checks. Broad CI and complete Domain01/02 acceptance are separate gates.

## Focused template baseline and independent native recovery execution

Focused hosted run [47667168797](https://github.com/tesserix/helivanta/actions/runs/47667168797)
passed all 70 template SDK tests, canonical contract parity and SDK static checks.
The existing 100/101 emoji boundary test passed. The installed Zod 4.6.7 length
checks use code-point length, so no generator or wire-contract change is justified
by the suspected UTF-16 mismatch. The runner restored its pnpm cache successfully.
The local attempt to invoke Vitest in the diagnostic checkout could not run
because the workspace executable was not linked; it is not passing evidence.

The hosted native workflow now also executes the existing RET01-02A committed
signup-response-loss test. Licence recovery and signup recovery run independently
after successful runtime startup, preserving each step's failure status. Signup's
exit category and bounded orchestration summary are reported separately; private
cookies, proof responses, browser logs and screenshots are not added to the public
artifact. RET01-02B–F remain unimplemented/unexecuted. New diagnostic tests first
failed on the absent fields; all 19 focused Node tests then passed. Actual hosted
signup, reviewer and restart acceptance still require completed runs.

Production release [47667691915](https://github.com/tesserix/helivanta/actions/runs/47667691915)
advanced revision `73d41cfe` through the existing gated release workflow. This
workflow result alone does not establish the running cluster revision.

The broader local policy invocation passed 45 tests; five existing Compose-config
checks could not execute because the Docker executable is absent (`ENOENT`). No
local runtime or build was started. These checks remain assigned to hosted CI.

Native retry [47666183395](https://github.com/tesserix/helivanta/actions/runs/47666183395)
passed startup but its reviewer browser exited 1. The safe artifact now establishes
phase `browser` and `browser_timeout`; it does not identify the failed assertion.
Licence recovery did not execute in this older serial workflow. Retained summaries
show API/identity services running and healthy identity-owner/provisioner. Add only
allowlisted repository source coordinates from browser stacks to future summaries:
fixed source names plus bounded line/column numbers, no messages or private paths.
The new test first failed on missing coordinates; all 20 focused tests then passed.
The independent-suite retry is run 47667940976 at revision `7e0d5ae6`.

Read-only production inspection after release 47667691915 still observed application
image revision `a9332c8d` on API/Global API/Shell, each 2/2 ready and available. Kargo
was Healthy/Ready/Verified. Do not describe the workflow-only revision `73d41cfe`
as a newly running application image.

## Catalogue local-code staging

Added internal source staging using `stockproduct.CatalogueSKUPattern` and the same
trim/uppercase rule as `normalizeCatalogueInput`. Original mapped text, cell kinds,
source concerns, worksheet, source-row numbers, blank-row counts and file/mapping
hashes remain available. Missing, invalid and non-text local codes get explicit
holds. Every member of a normalized duplicate-code group is retained and flagged;
no row is overwritten or silently deduplicated. Processing uses two bounded linear
passes. A 5,000-row duplicate fixture checks retention, not end-to-end performance.

Hosted red baseline [47668483561](https://github.com/tesserix/helivanta/actions/runs/47668483561)
failed on the missing `StageSource`/`RowConcern` implementation. The first submitted
fixture revision was superseded/cancelled after correcting it to the existing
source types; it is not the red-baseline evidence. Implementation validation is
[47668668684](https://github.com/tesserix/helivanta/actions/runs/47668668684), pending
when pushed to main under the user's explicit authorization. No local Go build/test
or container runtime was invoked. Ran `gofmt` and `git diff --check`.

The MI-12–MI-15 batch contract is explicitly proposed. Staging does not perform
catalogue matching, medicine/classification approval, qualified sign-off, durable
batch/row persistence, resumable owner commands or UI/API import. Those and #619's
licensed data/reviewer/customer/real performance gates remain outstanding. No
route, migration, registered payload, permission or published schema was changed.

Hosted staging acceptance 47668668684 completed successfully. Its logs show all
new staging boundary/duplicate tests passing, catalogue parser and attachment
race tests passing, allocation evidence passing and a successful bounded fuzz run
(7,533 executions). setup-go restored its cache successfully. These are source
staging checks, not the #619 end-to-end five/ten-minute import budgets.

Post-push monitoring found CI 47666183508's `go-static` failures were four external
importer test packages importing their own module under the denylist and one
existing gofmt issue. Converted only those tests to their owning package and ran
gofmt; kept every test/assertion and the module-isolation policy. No package-level
function collisions were found. Hosted verification of the adjusted test files
remains required.

That run's web job failed on the Staff review's whole-file go.mod fingerprint.
Reviewed the complete delta from be71467b: only Excelize v2.11.1 plus five new
transitive imports; the native identity version and authority handlers do not
change. Updated nine dependency-source pins and recorded this reason, preserving
all classifications, scope and remaining acceptance obligations; regenerated the
inventory. All 15 inventory tests and the exact CI `--check` passed locally. The
stronger `--require-classified` command correctly still fails on 1,224 unclassified
surfaces; no employment-enforcement activation is claimed or attempted.

## Durable import source-intent development branch

Production `719f3a10` was verified at 2/2 ready/available for API, Global API and
Shell, with the migration job successful and Kargo Healthy/Ready/Verified. Native
run 47667940976 passed RET01-02A's real committed-response-loss browser case, but
reviewer and licence-restart suites failed; the overall run remains failed. Its
artifact reports signup recovery separately and does not close RET01-02B–F or the
review/licence acceptance. Runtime-image/source binding and cleanup evidence must
still be assessed before claiming the whole acceptance layer.

`feat/catalogue-import-batch-owner` develops the first durable batch owner. This
branch is not merged/deployed and does not yet provide complete import, source
upload/scan, mapping, validation, sign-off, row effects or reconciliation. The new
`0084_pharmacy_catalogue_import_batches` migration is a candidate only; no live
application of it is authorized or attempted by this work.

The corrected hosted red baseline 47671087748 reached real PostgreSQL and failed
on missing routes (expected 201/503, actual 404). The earlier run 47670650738 failed
on an incorrect test-helper name and is not the feature red baseline. New owner
code creates immutable actor/intent-bound source metadata and an original receipt,
recovers identical commands, audits authorized metadata reads/replays, rejects
rebound file IDs and scopes everything to the verified outlet. It adds no stock,
medicine approval, clinical policy, professional grant or financial effect. Its
schema validates existing authority seals before extending the purpose inventory.

All 17 new SDK contract tests first failed on absent schemas, then passed using
Node 24 after canonical regeneration. Added hosted owner tests for concurrency,
scope, immutable history and failed-audit rollback/refusal, plus HTTP tests for
bounds, Unicode, invalid UTF-8, duplicate keys and supplied authority. These Go
checks remain pending. No local Go build/test, app, database or container runtime
was started. Ran gofmt, canonical generator/check, Prettier and git diff --check.

Owner job 146152958514 in run 47671974212 passed all 25 source HTTP input cases
and six real PostgreSQL owner cases under the race detector: original receipt,
actor/scope conflicts, four concurrent commands, absent processor, failed-audit
rollback/disclosure refusal and immutable/private records. The SDK job correctly
caught ESLint's no-control-regex rule in the new filename blacklist. Replaced it
in the canonical model with the equivalent positive character ranges, preserving
C0/C1 and slash/backslash rejection; all 17 SDK tests, SDK lint, format and full
SDK type/generator checks then passed locally on Node 24.

The next hosted layer additionally exercises real owner persistence through Global
API, stale tenant/subject headers, immutable-command conflict, current reader and
foreign denial; it also checks existing template text normalization, authority
seals and scoped Go lint. The shared JavaScript-compatible trimming implementation
now has a general catalogue name, with unchanged behavior. Source intent PUT is
classified `unreleased`; retained metadata GET is `baseline` with its existing
permission/outlet/audit checks. No capability eligibility, desired provider value,
pilot target, page or professional authority changes. Contract documentation is
regenerated only in hosted Actions; its initial diff is expected and will be
retained before committing the canonical generated reference outputs.

Run 47673017727 passed the SDK's 17 contract tests plus lint/format/type/generator
checks. Its owner job passed the real Global API stale-account, role/scope,
replay/conflict tests and both existing authority-seal regressions, alongside the
owner/HTTP cases. Scoped Go lint found only the known redundant byte-slice type;
the one-line main correction is now incorporated into this branch. Contractdocs
generation and `-check` succeeded; the final committed-diff check failed as expected.
Downloaded its three allowlisted reference files and committed only their generated
2-route/1-migration delta. Release classification generator `--check` then passed.

Inventory regeneration correctly refused whole-file source drift. Inspected the
catalogue.go delta against 719f3a10: only the separate source-handler registration.
Verified module.go's complete delta is only the new embed and migration entry.
Refreshed their existing source pins with those reasons, preserving all existing
classifications and runtime obligations; new import surfaces remain unclassified.
The regenerated ledger reports 1,390 surfaces and 1,226 unclassified. All 15
inventory mechanism tests passed and the exact inventory `--check` passed. This
is not employment, professional-policy, import-role or live-activation acceptance.

## Source upload admission candidate

Hosted red baseline 47680794969 reached the source cases and failed at the absent
upload route (expected 202/400, actual 404), while the earlier intent cases passed.
The development branch now adds the unreleased raw source upload route. It reads
only the declared size plus one byte, binds exact SHA-256 and canonical MIME, and
uses the owner's passive CSV or complete-workbook shape inspection before storage.
Each source uses the catalogue_import namespace and immutable tenant/outlet/batch/
file tuple; the first attempted upload date is retained for object-key recovery.
Confirmed uploaded_at is recorded only after verified storage. Pending/error states
publish no available worksheet list and never imply a clean scan or item creation.

The candidate migration adds source progress, immutable admission receipts and
immutable versioned progress history with forced RLS and purpose boundaries. Existing
batch source bytes and interpretation metadata cannot be overwritten. Source scan
admission and its minimal ID-only outbox event share one transaction. Same-body
concurrent uploads recover one original admission; a failed queue commit can recover
an already stored quarantine object without replacing bytes. Tests additionally
cover grant withdrawal during storage and normal multi-sheet Excelize workbooks.
These new Go checks are pending. Worker processing/subscription, scan retry/release,
preview/mapping, accepted IAM import-duty bindings, review, row commands and UI are
still missing. No new migration or source upload route is on production main.

The two progress fields were added through contracts/pharmacy.json and regenerated.
The SDK first rejected their absence from the canonical schema, then all 17 tests
passed with nullable worksheet names and a bounded monotonic source version. Actual
worksheet names are bounded and validated by the owner parser and database. Ran
canonical generator/check, Prettier, gofmt -s and git diff --check. No local app,
database/container or Go build/test was started. Hosted reference regeneration and
updated source review fingerprints remain necessary before this candidate is ready.

Source upload validation 47686167947 passed owner/HTTP/Global API, existing authority
seal regressions, scoped Go lint and all SDK checks. The implementation's early
compile runs caught a data-only package declaration and the parser's byte-slice
signature; corrected those without local Go builds. Its first real DB run correctly
refused the new state audit without resource IDs; added generated IDs bound to the
immutable batch, preserving generic audit and compound state/admission keys.

All six upload cases passed: one admission/original intent, invalid bytes/formats/
actors before storage, concurrent admission, normal multi-sheet workbook inspection,
recovery of stored bytes after queue rollback, and grant withdrawal during storage.
The generated references were downloaded from its allowlisted artifact. They add
one locked upload route, the new ID-only event and the changed candidate migration
hash. Refreshed only module.go's two source pins after checking its exact additive
publication delta from 1ef3f740. Ledger regeneration and check passed at 1,391 surfaces,
1,227 unclassified; no new role classification/runtime acceptance was claimed.

Contractdocs generation/check passed; its committed-diff failure was expected before
retaining those outputs. No worker or file release has run for this new source
workflow. Candidate 0084 and all new source upload code remain unmerged/undeployed.


## Source import stack integration, 7 December

Integrated current main354f74ea into source candidate90eacb5b in a separate clean
review worktree. Git merged without conflicts; no source/import contract or SQL
was manually changed. Main's licence UX fixes, QA evidence and native recovery
cases are preserved. Existing dirty SDK edits in the preview checkout are untouched.
Import owner run47715140415 on child789257dd passed the source/worker/retry/preview
assertions, source-column IAM/outlet withdrawal, unavailable/changed private bytes,
10,000-row staging and Global API source-intent tests; actual job146289542752
logs were inspected. This is hosted fixture evidence, not a live import or SLO.
The refreshed source and child stack need new focused hosted checks and final
review. Candidate migrations0084/0085 have not been applied or approved for
production; import mutation classification remains unreleased.


### Upload IAM admission regression

Review of catalogue_import_source.go found that the final transaction rechecks
the outlet grant after external quarantine storage, but does not refresh IAM/session
authority as the child preview and source-header paths do. The uploaded bytes are
private; the hazard is admitting their scan after catalogue-write authority was
withdrawn or unavailable. Added a test-only fixture with current permission and
outage changes exactly after quarantine storage. Both cases require refusal, no
scan outbox admission and retained upload-pending state; restoration retries the
same private object once and creates one original admission. No IAM bypass,
production policy, SQL migration or scanner verdict changes accompany this red
regression. Hosted execution is required; no local Go build/test/runtime ran.


Hosted red47717326640/job146296570612 on494f4070 reproduced both upload-IAM
failures: expected403/503, actual202 after quarantine write. The owner step
compiled and reached the actual tests; this is not a cache or loader failure.
Added the existing authn/authz refresh pattern after storage and before the scan
admission transaction. The outlet grant remains rechecked under its existing
lock. A refused request leaves the source upload-pending and the private object
recoverable; no scan admission or fabricated release is returned. The recovery
test keeps counting quarantine writes after authority restoration, so an extra
physical upload cannot be hidden by disabling the injection callback.
No migration/input/event/API schema or professional rule changed. Only gofmt and
diff checks ran locally; hosted validation on the refreshed child includes the
source and preview paths.
