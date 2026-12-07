# Retained catalogue preview candidate

This development stack builds on source candidate PR #2098. The candidate adds
retained preview routes and append-only migration 0085. Neither migration 0084
nor 0085 is approved for production; no importer availability is enabled.

The canonical additions in `contracts/pharmacy.json` define source-versioned
column bindings, an immutable staged receipt and paginated row payloads. Raw
cell text/kind, physical source-row number, parser issues and mapping concerns
are separate from clinical identity, professional review and stock commands.
The receipt only permits `staged`; it cannot advertise approval or stock readiness.
Rows retain invalid local-code candidates up to the parser's cell bound so that
rejected values are not silently truncated or invented. Source input remains
bounded to 64 columns, 10,000 rows and the existing 5 MiB admission.

Hosted run 47695063219 proved the missing route: expected 201, actual 404. The
new SDK contract tests failed before generation, then all 20 preview/existing
import contract tests and API no-emit typecheck passed after canonical generation.
Hosted run 47696828846 reproduced permissive Go decoding of duplicate/unknown
properties, absent/null expected revisions, missing local-code binding, unsafe
revision, controls and oversized input. All strict decoder cases pass in 47697322226 on 8cd76629; the overall owner job
retains the expected 404 for the still-missing preview handler. The first fixture-only attempts failed
to compile; corrected them before using the actual 404 as behavioral red evidence.

Persistence must read the admitted released generation through existing
`attachments.GCS.ReadReleased`, check size/hash/inspector version, stage with the
catalogue owner's parser/mapping rules, then reauthorize and check source version
again before atomic admission. Retain actor-bound command input/receipt and every
row; duplicates recover the original outcome, while changed body/actor, stale
preview/source version and lost grants fail closed. Rows use the standard scoped
cursor page envelope. Preserve original source receipts and all older previews.
No medicine, formulary, stock or financial records may change in this stage.

Hosted run 47700361945 on 464c0410 proves the first real owner/database happy
path: clean released-source provenance, immutable retained receipt, recovery and
bounded rows, with the original source revision unchanged. The run failed only
generated documentation parity; copied the exact hosted artifact and regenerated
release capability outputs. CSV retains an empty sheet selector; XLSX requires an
exact scanned worksheet name. Parser date cells and malformed unmapped-row
concerns are preserved without an invented empty-cell kind.

Run 47701595644 on 68fbab9a reproduced a live IAM withdrawal during the released
file read: expected 403, actual 201. Candidate 5fcefd53 refreshes the original
credential/current membership and catalogue-write permission after parsing and
before the final transaction. The database transaction still checks current
outlet access and source version. Test-only successor 7d5c7de1 adds simultaneous
identical commands, replay after a newer preview, changed intent and stale version.
Focused run 47702517931 is fully green: contracts, lint, generated documentation,
real owner/Global API tests, event privacy, bounded routes and existing authority
seals all pass.
The cancelled predecessor 47702431763 was superseded by the same fix plus those
additional assertions; it is not recorded as passing validation.

Candidate 7e4c38a1 adds private-read scope refusal, audit outage rollback/recovery,
10,000-row near-limit CSV persistence and bounded cursor pages, and a controlled
cross-batch command-ID race. Expanded run 47703058350 on 92e5e9d6 passes private-read denials and audit outage
rollback/recovery, but exposes three failures: same-command replay returned 409,
cross-batch command-ID reuse returned 503, and near-limit source processing failed
before staging. The first two are command races: the initial prior lookup and
source-version lookup could straddle a concurrent commit, and different batches
did not serialize their shared command ID. Candidate ccc55ee1 locks the scoped
command ID in both short transactions and checks the original receipt before
source state. The latter failure is test-server metadata: the GCS protocol omitted
Content-Length for large responses, causing the vendor reader to reject an
unknown-size object. The fixture now supplies the exact length, preserving all
production read-integrity checks and the unchanged 10,000-row assertion.

Hosted run 47703618160 on ccc55ee1 is fully green, including both unchanged race
assertions, direct SQL bare/foreign tenant reads, immutable parent/rows, forbidden
later row append and deferred incomplete-parent rollback. The 5,120,011-byte CSV
persisted all 10,000 rows in 17.838654699 seconds; the complete maximum-input test
(including setup and two bounded cursor pages) took 22.23 seconds. This is one
hosted fixture measurement, not a production capacity/SLO claim. Setup logs prove
successful Go cache restoration; no cache change was needed.

The next test adds current outlet-grant withdrawal during the released-source
read, restoration/retry of the original command, a distinct authorized actor's
replay conflict and reader-write refusal. Hosted run 47704304570 on 47c6a4eb passes the full focused suite, including this
case. The
cross-batch test now drains all concurrent responses before asserting outcomes,
so failure cannot race fixture teardown; business assertions are unchanged.
The migration keeps immutable parent/row history, same-transaction row admission,
forced outlet RLS and deferred exact row/blocking counts. Existing purpose and
hospital authority seals must continue passing.

SDK recording/recovery/bounded-row functions now use the existing account-bound
Global API helper, verify exact command/receipt bindings and preserve uncertain
failures without retries. Initial module resolution failed; executable stubs then
reproduced three behavioral failures before implementation. All 40 focused SDK
contract/client tests, SDK no-emit typecheck and scoped ESLint pass locally. Hosted
SDK checks are included in run 47703618160; no local Go test/build/runtime ran.

Mapping reuse, UI, matching/proposals, independent qualified
review and row commit/reconciliation remain unfinished. No medicine, formulary,
stock or financial effect is claimed by staged receipts. A new production preview
migration needs its own concrete review and named approval; approval of source
migration 0084 would not authorize 0085. Import duties and independent qualified
review authority remain IAM-owned acceptance gates.

Broader PR web/pack-selection checks on 47c6a4eb failed the existing source-review
fingerprint, not their business assertions. The module.go diff only embeds and
registers candidate migration 0085; the two purchase-tax source classifications
still pin unchanged permission declarations/handlers. Re-reviewed those two
records, retaining all remaining authority/runtime obligations and leaving new
preview/import duties unclassified. Regenerate the bounded source ledger after
this narrow update; its check must pass before broader checks resume.

The next source SDK continuation adds original intent recording, authorized
progress recovery, exact-media Blob upload and explicit scan-attempt retry. A
binary request test first reproduced an omitted body in the JSON-only account
helper; four source-client behavioral assertions also failed before implementation.
All 24 source-client and four transport cases now pass, and the entire SDK suite
passes 2,274 tests. Current-account headers, transition cancellation, unchanged JSON
encoding and uncertain-error propagation are retained. Client metadata is not
source authority: the owner still verifies actual size/hash and passive content.
The SDK never creates a replacement command or automatically repeats private bytes.
Hosted exact-head checks remain required; no local build/runtime was started.

The human-readable PharmaConnect contract now distinguishes implemented retained
preview routes/receipts/errors from the still-proposed matching/review/commit
stages. Source/header selection, mapping profiles and complete importer UI remain
unfinished; a source file's availability never implies medicine approval.

The mapping UI needs authorized column choices before creating a preview. Its
next candidate boundary is a source-version-pinned `GET .../source/columns` with
explicit `source_version` and `sheet_name`. Pharmacy owns parsing: read the exact
admitted released generation, return only up to 64 normalized header names with
physical column positions, bind batch/outlet/file/hash/parser version and the
selected sheet, then refresh current read authority/outlet scope and audit before
release. CSV uses an empty sheet name; XLSX requires its explicit scanned name.
Do not send sample cell contents, storage URLs or a guessed mapping. The projection
is computed from the immutable source; no copied source master or new migration
is needed. This endpoint is not implemented or classified by this checkpoint.
The first real owner HTTP assertion is now prepared; hosted red evidence must
precede implementation. Future UI/header selection remains unverified.

Hosted source-SDK continuation 47706135289 on de431799 is fully green, including
source/preview/Global API regressions, generated contracts and existing authority
seals. The new column projection's real HTTP assertion in 47706807027 on 687d3795
reproduces expected 200/actual 404. Candidate implementation reuses available-source
and private-byte validation with staging, refreshes current read authority after
I/O, rechecks source/outlet scope and audits before disclosure. No migration is
added. The descriptor/selection contracts are canonical-generated; two schema
assertions and two SDK happy paths first failed before implementation. All 42
focused source/transport/column-schema/client cases pass, along with no-emit
TypeScript and scoped ESLint. Exact-head owner validation, generated route inventory
and unreleased classification remain pending; column discovery is not yet accepted.

Source inspection caught that the first read-helper refactor (4518c8f9) omitted
the existing binding conversion before staging. Restore that conversion unchanged
before relying on hosted results. The full SDK suite now passes 2,288 tests; Go
owner validation remains hosted-only and pending on the corrected head.

The header candidate's hosted SDK job on bf89313d rejected three generated
negative control-character regexes under no-control-regex. Express the same
permitted characters with positive printable/Unicode ranges in the canonical
input and regenerate, rather than disabling lint or editing generated code.
The corrected owner run remains live; no Go test result is inferred from this
SDK lint finding. Generated-file lint is now part of the local scoped check.

Hosted owner job 146273486391 in 47710056211 on bf89313d passes source-column
reading and all existing source/preview/Global API/authority-seal gates. Its
contractdocs artifact supplies the exact new route inventory; generated parity
was the expected failure until those outputs were retained. The new read is
explicitly unreleased, and the source ledger retains 1,397 surfaces with 1,233
unclassified. No new import-duty or professional classification is inferred.
The printable-range canonical correction passes generated-file lint and the 14
column schema/client tests. New owner cases for malformed/pending/stale selectors,
foreign and second authorized outlet isolation, read-permission and grant loss,
post-read audit outage, unavailable/same-size-changed released bytes and exact
Unicode worksheet selection are prepared for the next focused run. They have not
yet executed; storage corruption uses the same byte length and unchanged headers
so the test exercises whole-file SHA provenance rather than only a size mismatch.

The expanded source-column candidate 2314d839 did not execute owner assertions:
run 47712070136's owner, template-input, template-revision and lint jobs all
reported the same compile error at catalogue_import_columns_test.go:88. JSON
progress exposes `source_version` as `any`; subtracting one needs its decoded
float64 assertion. This true one-line test correction leaves all selectors,
expected statuses and production source unchanged. Hosted logs are the red
evidence; no local Go compilation/test/build or runtime was started. Retrying
the focused catalogue-import-owner workflow is required before accepting these
new denial/race/storage assertions. Existing uncommitted SDK edits were preserved
and excluded from this correction.

## Refreshed stacked review

Merged parent494f4070/current main354f74ea into child789257dd in a separate
clean review checkout without conflicts. The original preview checkout's two
uncommitted SDK files remain untouched and are not part of this integration.
Reviewed retained source/preview routes, immutable source and preview schemas,
worker scope/expiry/outbox boundaries and source/header reauthorization. Hosted
owner run47715140415 on789257dd passed, including actual private storage, current
IAM/outlet withdrawal, audit rollback, replay/races, bounded rows and Global API.
The stack still needs the new upload-IAM regression/fix: current source admission
checks outlet authority after storage but lacks IAM refresh. Parent hosted
run47717326640 is exercising that red regression. Neither migration0084 nor0085
has production approval, and this review neither enables import mutations nor
completes mapping reuse, matching, independent review/sign-off or row commit.

Inherited parent6594e2e2 after hosted red47717326640 proved upload admission
returned202 when current IAM required403/503. The parent now refreshes session and
write permission after private storage; the recovery regression continues counting
physical writes after restoration. Only the API prose conflicted: retained the
entire preview contract and placed the source reauthorization paragraph in the
source-upload section. No source/input/event/schema was manually regenerated,
and the underlying migration bytes remain unchanged. Focused hosted owner checks
on this integrated child are the required green evidence before accepting the fix.

## Merged owner evidence and later lint correction

PR2098 merged at255cb87f and PR2099 at5674cfe2; both are confirmed merged in
GitHub. The source stack base was fast-forwarded to the existing main commit
so the already-integrated child is recorded as merged without rewriting history.
Owner job146299798133 passed both post-storage IAM regression cases in its
actual logs, plus the source/preview/Global API/privacy/authority-seal checks.
Registry and hosted SDK contract checks passed. On integrated main,80 selected
API contract/client/account-scope tests and SDK no-emit TypeScript passed locally.

Later lint job146299798187 failed depguard because the new external source test
imported its own owner package without that boundary's established test fixture
arrangement. Moved the unchanged resolver fixture beside the existing source
harness, which already imports its owner package with the established own-module
annotation. Source tests now obtain it through their fixture and introduce no
owner-package import or new depguard exception. Assertions and production behavior
are unchanged. Hosted revalidation is required; only gofmt/diff checks ran locally.
Existing dirty SDK edits in the original preview checkout remain uncommitted and
untouched. Production remains354f74ea; migrations0084/0085 have not been applied.

## Local source fingerprint preparation

Recovered the relevant unfinished file-preparation helper/test patch from the
old preview checkout into main without modifying that checkout's working files.
The four added cases first failed on missing preparePharmacyCatalogueSourceInput.
The helper now validates canonical UUID/name/MIME/size before private file I/O,
requires the complete declared byte length, hashes exact content with WebCrypto,
honors cancellation before/during read/hash and replaces private read/digest
errors with safe messages. It sends no network request and does not confer server
scan, import, professional or clinical authority. A further digest-cancellation
case uses a stable AbortError reason after an initial test compared the reason
before the asynchronous abort executed.

On integrated main85 selected source/preview/contract/account-scope SDK tests
passed, with SDK no-emit TypeScript, scoped ESLint, formatting, pharmacy generator
parity and diff checks. No local app/browser/database/container/image build ran.
UI integration and native/server acceptance remain separate work. Hosted run
47720247982 on b7100f98 is now fully green: owner, lint, SDK contract and registry
checks, including the unchanged post-storage IAM admission/recovery regressions.
Specific production approval for migrations0084/0085 was requested asynchronously
against signed b7100f98; no approval response or production migration is recorded.

The first post-helper dispatch47722772280 selected parser/input checks, whose
condition excludes the SDK contract job. Cancelled that redundant dispatch and
exposed the existing catalogue-import-contract job as an explicit standalone
workflow-dispatch choice. Push/PR behavior, permissions, job contents and all
existing targets are unchanged. The corrected hosted target validates the new
SDK helper without restarting unchanged owner/database acceptance.

## Source-history discovery, test-first candidate

Modern CataloguePanel has no durable import-history UI; current source routes
recover only a known batch ID. The proposed collection read is the next required
UI foundation. PharmaConnect remains the data owner. Reuse the published batch
source DTO and existing verified tenant/actor/parent/outlet read authority through
Global API, ResourceListRoute actor/resource-bound cursors (max100) and the current
created_at/id history index. No SQL migration, guessed permission or professional
policy is needed. Only cursor/limit query parameters are supported. Read current
source progress, not the immutable initial upload-pending snapshot; audit every
returned source in the same owner transaction and fail503 if required audit/IAM
is unavailable. Storage/body/row/mapping content is outside this read.

Added hosted test-first HTTP cases for empty/nonempty collections, nonoverlapping
limit2 continuation, current scan state/version, cursor account/outlet binding,
invalid limits/filters, current scope/permission/withdrawal and audit outage. The
endpoint is not implemented or registered yet; red execution is expected. No local
Go compilation/test/runtime, app, database or container was started; only gofmt
and diff checks ran. Full upload/mapping/review/commit UI remains incomplete.

Source-history red run47724299855/job146318886112 reached every new HTTP test
and returned404 instead of the expected collection/denial/audit states. No other
owner regression failed. Implemented the existing ResourceListRoute contract,
max100/actor/resource-bound cursors, explicit cursor/limit query support and the
locked current outlet read. Keyset-selected origins and their current states are
batched; source-read audits for the bounded selection (including cursor lookahead)
are inserted in the same transaction. Missing/mismatched source state or failed
audit aborts before the response. The existing source-progress DTO/composer and
created_at/id index are reused. No SQL migration, permission or write authority
was introduced. Read classification matches the existing baseline source receipt.

Regenerated canonical release bindings with the Node generator; hosted Go
contractdocs generation/check and its retained artifact are required next. Only
gofmt, Node generation and diff checks ran locally; no local Go build/test or
runtime was started. Owner, Global API and SDK collection consumption must be
verified before calling source-history discovery complete.

Hosted run47726650187 reached a compiler error before source-history assertions:
catalogue_import_list.go called ApplyKeyset with a column-argument signature
that this repository exposes only through its separate column helper. The
existing two-argument ApplyKeyset already uses created_at/id, so corrected that
one call to match the existing preview-row list. Lint, owner and contractdocs
shared this same compilation failure; the SDK contract job passed. No scope,
audit, cursor bound or existing assertion changed. Only gofmt/diff checks ran
locally; the next focused hosted run supplies runtime evidence and registry output.

## History runtime and SDK collection reader

Run47727069246 compiled the handler and passed scope/permission withdrawal and
audit/IAM outage cases. The pagination/current-state case failed only on a test
assumption: fresh upload admission actually recorded source_version3, not2. The
test now captures the real admission version (requiring it to exceed1) and checks
the list against that exact value. It still requires scan_pending and rejects a
frozen initial snapshot. Cursor account/outlet denial uses the same page size to
isolate binding from other query differences. Lint and SDK checks passed.

Downloaded and installed deterministic registry artifacts generated by job
146327698336 from the same Go route implementation: ran both contractdocs and
contractdocs-check in hosted CI; only the committed-output parity step failed
because the new generated files were not yet committed. No Go generator/build
was executed locally. The refreshed release manifest check passes against these
registered routes. No event payload or published business wire model was invented.

Added readPharmacyCatalogueSources using the canonical source DTO and the common
Page envelope. It requests50 records with bounded opaque cursors and captured
tenant/subject scope, rejects foreign outlets, repeated source/file IDs, oversized
or inconsistent pages and repeated cursors. Invalid responses produce a fixed
recovery message without private error prose; unavailable data stays an error,
not an empty page. Four client cases first failed on the missing reader. The
late account-switch assertion was corrected to the existing AbortError contract,
rather than assuming human-facing error wording. All89 selected API contract/
source/preview/account tests and SDK no-emit TypeScript/scoped ESLint pass.
Pharmacy canonical generator parity and diff checks passed. UI history/selection
and Global API collection proof remain incomplete. Original dirty SDK worktree
files are untouched. Production migration approval is still pending.

## Hosted history acceptance and workspace reader

Run47728422079 on61514de2 passed the real owner source-history, Global API,
privacy/route, existing authority-seal, SDK, lint and committed contractdocs gates.
This includes current source-version, pagination, cursor binding, permission/scope
withdrawal and unavailable audit/IAM assertions. Signed image run47728421143 also
passed. Production remains354f74ea pending the separately requested migration
approval for0084/0085; these checks do not constitute production acceptance.

Added the read-only Catalogue import history panel inside the existing catalogue
workspace, using the published SDK collection, actor-inclusive query keys and
current permission/release gates. The panel is baseline recovery within the
existing gated Catalogue workspace; no importer mutation is enabled. It renders
bounded source filename/status/size/timezone information, distinguishes loading,
empty and unavailable states, hides stale rows on read failure and aborts a prior
account query. Repeated source/file identities across pages fail explicitly.
Shared RequestFailure/RefreshButton preserve refusal semantics and safe errors.

The initial UI static checks caught an unsupported permissions error property,
a refetch/event signature mismatch and hand-rolled retry controls. Corrected
these to the existing permission API and shared controls. The three focused UI
suites pass75 tests; shell no-emit TypeScript, scoped ESLint, Prettier, canonical
release generation check and diff checks pass. Added a focused hosted
catalogue-import-ui target and PR path coverage. No local app/build/browser,
Go compilation, database or container runtime was started. Hosted UI validation
and actual browser acceptance remain unexecuted at this commit.

Focused UI run47730317248 on4fb8f498 passed75 tests, shell typecheck and
scoped lint, then failed release generator parity for the Go manifest. The new
job did not select the repository Go version although generation invokes gofmt;
local Go1.27.4 parity passed. Added the same go-version-file setup used by the
existing contract jobs (without an unused build cache). Hosted rerun must confirm
this diagnosis; generated outputs and canonical bindings are unchanged.

The Go-version correction is confirmed by green focused run47730593294 on
a8baadf2:75 UI tests, shell typecheck/lint and canonical release parity pass.

## Gated source-header inspection UI

The missing inspector module first failed test resolution. After implementing
CSV inspection, its rendered-header test passed. The history selection test then
failed on the missing Inspect button before integration. Available sources now
open the separately unreleased inspector. XLSX requires an explicit scanned
worksheet; CSV uses its canonical empty selector. Account/source-version/sheet
query keys and cancellation prevent late results from replacing current headers.
No mapping is guessed and no write is exposed. Refused refreshes hide cached
headers and offer no retry; other failures use safe prose and explicit recovery.
The retained history now reuses shared LoadMore as specified by frontend standards.

All82 focused UI tests across four files pass, including exact CSV selection,
XLSX change/cancellation, source-version cancellation, permission/release/pending
refusal, cached-header withdrawal, explicit outage retry and header text escaping.
Shell no-emit TypeScript, scoped ESLint, formatting, release generator parity and
diff checks pass. The first typecheck caught incomplete synthetic source fields;
completed them from the canonical DTO rather than weakening its type. Hosted
validation for this inspector commit and actual browser acceptance remain pending.
The existing native run47725896310 has completed runtime startup and is executing
reviewer journeys; it has not yet established the seven recovery outcomes.

## Global API collection acceptance extension

Extended the existing actual owner/Global API HTTP test to read an empty source
history, create the immutable original source, then read the same published
receipt through the standard cursor envelope. It also requires foreign-tenant
404, expected-account409, oversized limit400 and unsupported-filter400 through
the gateway. This adds integration evidence for the already-implemented read;
no production handler, source contract or migration changed. Only gofmt/diff
validation ran locally. The focused hosted owner run must execute these new
assertions before they are accepted.

Focused inspector run47730939994 on0d874d28 passed82 UI tests and all static
checks. Global API extension run47731099868 on1ef69c9d passed actual owner and
HTTP gateway acceptance, contractdocs parity, SDK and lint jobs.

## Original-source preparation, binary upload and recovery UI

Added gated source preparation and upload controls to the existing Catalogue
workspace. It retains the parent writable condition plus live account/read/write
and release checks. File and source format are explicit; immutable preparation
and exact binary upload are separate operator actions. No capability is enabled.
Read-back uses the actual owner and no status is fabricated. Previous receipt
status is hidden on failure; admitted sources remain in history for scan recovery.

Test-first SDK recovery, hook and component suites initially failed on missing
exports/modules. Added original batch/file IDs plus canonical intent fingerprint
as a strict, opaque recovery marker. Storage is account/outlet scoped and holds
no file data/name/raw digest. Retention failure prevents any command. Lost intent
and upload responses preserve the original marker; recovery is GET-only, changed
files cannot replay, and repeated clicks serialize. Exact original replay uses
the same identity. Confirmed admission removes only an unchanged marker. Pending
or malformed references cannot silently be replaced. Account transitions abort
hashing, reads and commands, including a fully cancelled transition; explicit
later work can continue after the old operation settles. SDK recovery also aborts
if the transition occurs during post-response fingerprint verification.

All93 focused UI tests across six files and99 SDK tests across seven files pass.
The tests cover original-command replay, uncertain binary-upload read-back,
changed-input refusal, unavailable storage, other-account reference isolation,
malformed references, transition cancellation and safe error prose in addition
to history/header tests. Shell/API no-emit typechecks (including canonical API
generator parity), scoped lint, formatting, release parity and diff checks pass.
A hook-dependency lint warning was corrected by capturing primitive scope values.
No local build/application/browser, Go test/compilation, database or container
runtime was started. Hosted UI/SDK checks on6892f600 and live/browser use
remain pending. Neither Domain01 nor Domain02 is complete.

A local documentation write in6892f600 replaced this QA record with the API
specification. Restored the exact parent QA record and appended the intended
new evidence. The API specification and application code are unchanged by this
correction. Native run47725896310 is still executing its seven recovery cases.

## Latest-preview recovery read — design and missing-route assertion

The next mapper slice needs the server's latest admitted preview after reload;
assuming revision zero would conflict with retained earlier work. PharmaConnect
remains the sole owner. Add a bounded GET at the batch's `/previews/latest`, with
existing catalogue-read authority, verified tenant/outlet scope and baseline
recovery classification inside the Catalogue workspace. Return the bound batch
and outlet plus a nullable immutable preview receipt. Null means the verified
parent has no preview; missing/unauthorized parent remains404 and dependency/audit
failure remains unavailable. Reject all query selectors. Disclose no row cells,
private storage paths or inferred approval. Audit the source read and any
selected preview in the same transaction before disclosure.

The existing unique tenant/outlet/batch/preview-version index supports one
ordered descending read with limit one. No migration, cache, new service or
preview-history scan is needed. This is a current metadata snapshot, not a write
authority token: staging still atomically checks its existing expected preview
revision and pinned source version, including concurrent supersession. The SDK
must validate outer scope even when preview is null, and nested preview lineage
when present. UI mapping/profile/review/commit work remains separate.

Added a real owner test for an empty parent, two successively staged versions,
latest recovery without row data, preserved first receipt, scope denials and
rejected selectors. Only gofmt/diff validation ran locally; the missing-route
behavioral red is pending hosted execution before handler implementation.

Hosted run47732498997/job146344888549 on58593f4d proves the missing latest route:
`TestCatalogueImportPreviewLatestRecoversCurrentRevision` expected200, actual404.
The first SDK assertion likewise failed on the missing exported reader. Added
canonical scope-bound nullable head model/generated outputs, the account-bound
SDK reader and the owner handler only after these behavioral reds. SDK rejects
wrong empty-head scope, wrong nested lineage, unknown private fields, unavailable
or absent requests and late switched-account replies. All107 selected SDK tests
across seven files pass; API no-emit typecheck/generator parity, scoped lint,
gofmt and diff checks pass. Release parity requires the hosted route index;
its initial local check failed on the newly unregistered route.

Expanded owner assertions require immutable first receipts after later staging,
source-file independence, no-store, missing-parent404, valid ungranted/foreign
scope denial and rejected selectors. The initial test token named outsider was
not in the harness; corrected it to the existing authenticated sibling token,
preserving the intended404 object-scope assertion. Added final-audit fault and
recovery for empty/populated heads, including rollback of the earlier source
audit when the preview audit fails. These Go additions await hosted execution;
no Go compilation/tests/database ran locally. Also corrected a synthetic UI
pending-source fixture to the canonical initial scan attempt1.

Copied the exact deterministic contractdocs output from run47733255294 on
400da078 (local artifact directory `/private/tmp/helivanta-contractdocs-400da078`).
The hosted generation/check steps succeeded; committed-output parity failed as
expected for the new route. Canonical release generation and check now pass
against the copied registry, without running the Go generator locally. The
handler's actual owner/audit assertions and the next committed parity rerun
remain subject to their hosted outcomes.

Run47733255294/job146347275957 passes both new latest-preview owner tests,
including nullable head, two revisions and transactional final-audit failure
recovery. The owner job failed only the centralized unpaginated-GET registry:
the new singleton read was not declared there. Added it with its one-receipt,
limit-one revision lookup justification; the route's source rows remain
separately cursor-paginated. No collection handler or pagination gate is relaxed.
The same run's contractdocs failure was committed-output parity, now corrected
by the exact hosted registry in e3a5e1c4. A full focused rerun remains required.

Focused run47734287064 on550d3c2c is fully green: the actual latest-preview owner
and Global API regression job, singleton-route architecture gate, committed
contractdocs parity,107 SDK tests and lint all pass. This completes hosted
validation of this bounded read, not mapper/profile/review/row-commit or live
importer acceptance.

## Retained-preview workspace reader

The new reader first failed test resolution. Its initial null-head state passed,
then the explicit row-disclosure assertion failed on the missing Show retained
rows control. After implementation, the source-history integration assertion
failed until the reader was wired into available-source inspection. The
canonical nested panel is unreleased; no capability value or professional
policy is changed. It uses the published owner/Global API head and paged-row
SDK, without introducing a second model or an application write.

Hazard/acceptance: raw imported medicine-like text, a stale source or an empty
unavailable response must not be mistaken for validated medicines or stock.
The UI labels this as staged data, preserves original text/types and physical
row coordinates, exposes recorded parser/mapping concerns and uses the owner's
counts. It verifies immutable file/hash lineage and marks a prior preparation
revision as retained history. Current account/read/release gates precede reads;
failed reads remove cached content. Private values are only requested after
explicit disclosure, query state is actor/resource bound with immediate cache
collection, and changing account/source cancels old reads and closes rows.
Duplicate/ambiguous rows or inconsistent complete totals are unavailable, not
silently filtered. This neither grants import review authority nor changes stock.

All108 focused UI tests across seven files pass. Fifteen reader cases cover
verified empty versus unavailable, explicit safe text rendering, lineage refusal,
refused cached refresh, overlapping cursor pages, incomplete/ambiguous mappings,
old-source history, old-source/old-account response cancellation and permission/
release gating. The source-history integration test checks the selected owner
scope. Shell no-emit typecheck, scoped lint, formatting, canonical release parity
and diff checks pass. The hosted focused workflow includes this reader's path,
tests and lint. No local app/build/browser, Go compilation/tests, database or
container runtime ran. Hosted validation on this new commit and actual browser
acceptance remain unexecuted; mapping/profile/matching/review/row effects remain
unfinished. Native run47735155638 is still confirmed in runtime startup.

Focused UI run47736219469 on c36792ad passed108 UI tests,107 SDK tests and all
static/release parity checks for the retained-preview reader.

## Shared mapping vocabulary before the staging UI

Hosted baseline47736518415 on c36792ad passes the parser/attachments race suite,
wide-record allocation measurement and CSV framing fuzz target before refactoring
the owner recognizer. Inspected its actual MapSource callers (staging and their
adverse fixtures), then verified the new canonical values equal the exact old
switch's19 ordered strings before removing that handwritten function. Its
replacement is the same generated private switch, with no new runtime import or
server decision. The dictionary also produces selectable labels and a typed SDK
schema. Malformed/ambiguous metadata cannot generate either consumer; the first
unit attempt failed on the missing generator module, then both metadata tests
passed. No codegen framework or dependency was added.

A staging-client regression first resolved an unsupported-field receipt rather
than rejecting it. Added preflight against the generated schema before network
I/O; the same assertion now rejects with safe correction prose and sends no
request. This changes only client-side early refusal of targets the owner already
refuses; historical receipt schemas remain unchanged. All108 selected SDK tests,
API no-emit typecheck/canonical parity, scoped lint, formatting, Go formatting and
diff checks pass. The SDK/input focused workflow now checks both consumers and
runs the metadata tests, with repository Go selected for deterministic formatting.
Only Node/Vitest/type/format tools ran locally: no Go compilation/test/build,
application, database, browser or container runtime. Hosted post-refactor parser
acceptance remains pending. This is shared vocabulary for the unfinished mapping
and staging workflow, not completed medicine review, reusable profiles or row
commits. Native run47735155638 has completed startup and is in reviewer journeys.

## Exact preview-command recovery SDK

Post-refactor parser run47737350036 on167b8a7b passed. Added an opaque preview
recovery reference containing only original batch/preview IDs, versions and a
SHA-256 digest of the exact source identity and ordered command. It stores no
worksheet, header, mapping targets, filename or raw source fingerprint. Recovery
GETs the original ID, verifies actor/source/version/command lineage and does not
write or replace an unresolved command with the latest preview. Absent/unavailable
originals remain unresolved. Exact reconstructed inputs can be checked before an
explicit replay; changed bindings or source identity refuse without network I/O.
Account transitions cancel even post-response digest verification. Private crypto
failure details are replaced with safe correction prose.

The focused SDK suites pass120 tests, including40 preview-client cases. API
no-emit typecheck/generator parity, scoped ESLint, Prettier and diff checks pass.
This extends the previously reproduced recovery behavior; no local application,
build, Go compilation/test, database, browser or container runtime ran. Hosted
validation for this commit is pending. The mapping/staging UI remains unfinished;
this SDK does not establish medicine approval, review, stock or live acceptance.

Recovery SDK run47738880611 on543f84be passed120 tests, canonical parity,
TypeScript and lint. Inspected actual logs: pnpm cache restored successfully;
repository Go1.27.4 was selected with Go build caching disabled as configured.

## Mapping admission parity

Verified the owner's strict input decoder rejects missing local_code, duplicate
headers and duplicate targets. Three client regressions initially accepted fake
receipts for those invalid inputs; after correcting the parameterized test
fixture shape, each failed because the promise resolved. The client now refuses
these inputs before network I/O with safe correction prose. Historical receipt
and recovery schemas remain unchanged. All123 focused SDK tests pass. This is
client admission parity with existing owner behavior, not source-header membership
verification or a completed mapping UI. No local runtime or build was started.

## Explicit mapping and retained preview staging UI

Added the release-locked mapper within inspected source columns. Current parent
writable state and account/read/write availability are checked before the command
workspace mounts. Operators explicitly map or ignore every header; positional
form fields safely preserve names such as **proto**.private as text. Canonical
field choices and the shared SDK admission helper enforce local-code/uniqueness
before retaining or sending a command. No unit conversion or inferred mapping.

The expected version comes from the shared latest-preview query. Unavailable or
misbound heads refuse new staging; exact replays keep their original expectation.
The command controller uses a non-retrying TanStack mutation, a same-turn lock,
bounded account-transition cancellation and the existing SDK's exact recovery.
Only an opaque fingerprint/reference enters account/outlet/batch session storage.
Retention precedes PUT. Confirming GET of the original receipt clears only the
unchanged marker, refreshes retained rows' head and reports inert staging counts.
New-preview preparation is explicit and rereads the head. Draft changes, source
selection and worksheet changes use the existing navigation guard. Pending
commands cannot be discarded. Malformed or uncertain references remain retained.

Initial controller/component tests failed on the missing modules. A new invalid
mapping test then showed an invalid command could retain its marker before the
record helper refused it; extracted the same SDK admission function for creation,
record and form preflight, after which it refuses before retention/network. Fixed
an accidentally removed pharmacyKey import found by reader tests/typecheck.
The worksheet guard test initially requested alertdialog, but the existing shared
confirmation exposes dialog; it now asserts the real dialog's discard semantics,
kept draft and absence of the next read until explicit discard. Reused the shared
form-select control for refs, blur and field errors. No local app/browser/build,
Go compilation/test, database, container runtime or capability activation ran.
Hosted UI validation for this commit and actual browser acceptance remain pending.
Reusable profiles, matching, professional review, commits/reconciliation and
known-refusal correction remain unfinished.

Final local verification:124 UI tests across nine files,123 SDK tests across seven
files and14 release-policy tests pass. Shell/API no-emit typechecks, canonical
SDK/release generation parity, scoped lint, Prettier and diff checks pass. CI now
includes the mapper/controller tests and all new UI/query paths. Preceding SDK
run47739123425 on356bb582 passed123 tests with successful pnpm cache restoration.

Focused hosted UI run47740657849 on6c774e73 passed124 UI tests,123 SDK tests,
Shell/API type/static checks and canonical release/SDK generation parity. Both
pnpm caches restored successfully in the inspected logs. No live deployment,
capability activation or browser acceptance is implied by this hosted result.

## Characterize explicit conflict before offering correction

Inspected preview PUT's two advisory-lock transactions: each resolves an existing
same-command receipt before checking source/head admission. Original successful
commands therefore replay their immutable receipt even after later previews.
Source-state SQL increments source_version on every update and preserves upload
identity/worksheet metadata; preview versions and snapshots are retained. An
explicit catalogue_import_conflict from this PUT is distinct from a lost response
or unavailable read. Permission/audit/dependency failures are not this signal.

Added a real owner characterization: hold an original after its source read,
commit a different preview at the same expected head, obtain409 for a second exact
original while the first is still held, release the first and require it also to
refuse. GET and row GET of the original remain404 after another corrected preview
commits, and the exact old original still refuses. This protects the concurrency
reason for eventually allowing an explicit correction after a known refusal.
No local Go compilation/test ran; gofmt/diff checks pass. Hosted owner validation
is pending, and client refusal/correction behavior is unchanged in this commit.

## Explicit refusal correction

Hosted owner run47742393982 on f4cc20f5 passed the held-original conflict race,
all importer/source/preview owner tests, Global API regressions, architecture,
registry parity, scoped lint and123 SDK tests. Inspected the actual race PASS
and Go/pnpm/lint cache restoration logs before relying on the refusal semantics.

The client initially had no refused state or correction control; new controller
and component regressions failed on those missing behaviors. It now classifies
only an original PUT's exact409/catalogue_import_conflict, retaining a strict
local disposition envelope without source/header/binding text. Pending legacy
references still recover. Missing/malformed references block work. Frozen refused
mappings can be reset only by an explicit action after fresh head and current
source checks; a changed/unavailable source or replaced marker keeps the pointer.
Reset sends no command, and creating a corrected preview is a separate action.
A read conflict, lost response,503, unrelated409 or403 cannot acquire this reset
path. A late refusal from a cancelled account cannot mark another operation.

All136 UI tests across nine files pass, including27 mapper/controller cases.
Shell no-emit typecheck, scoped ESLint, Prettier and diff checks pass. No SDK,
server endpoint, database schema, feature eligibility or provider value changed.
No local application/browser, Go build/test, database or container runtime ran.
Hosted UI validation of this client commit and actual browser acceptance remain
pending; profiles, matching, professional review and row effects are unfinished.
Native run47741857343 on1b2d2343 remains live in its existing runtime startup;
its complete hosted runtime-policy job is green. Do not restart that run merely
because an observation or job-log request cannot retrieve in-progress output.

Hosted UI run47743247401 on b788a985 passed136 UI tests,123 SDK tests and all
static/canonical generation checks. Both pnpm caches restored successfully.

## Reusable mapping owner continuation — initial red

Added the first #619 owner-profile contract test: an exact ordered CSV mapping
gets one immutable scoped revision, same-actor replay returns that original,
reader GET is auditable, and one owner row persists. The planned artifact has no
file contents or medicine/classification facts and uses current outlet access.
The new route is intentionally absent before implementation. No local Go test or
build was run; gofmt/diff checks pass. Focused hosted red evidence and the owner
implementation follow; no reusable-profile availability is claimed.

## Reusable mapping owner candidate

Hosted red run 47743890442 on d36777f6 failed at the intended first create:
expected 201, actual 404. Commit b9c977b6 adds five unreleased scoped routes,
strict canonical input and immutable revisions with auditable recovery, current
heads and bounded history. Migration 0086 adds forced outlet RLS, actor binding,
monotonic heads and existing pharmacy purpose seals. It has not been applied to
production; migration approval remains pending.

Local focused SDK validation passed 124 tests across seven files and both mapping
generator tests. API lint, formatting, no-emit typecheck, canonical generators,
gofmt and diff checks passed. Hosted run 47747534861 passed the SDK/static job;
the owner suite remains in progress. Its lint job found the missing depguard
exception for the owning module's own parser package, now corrected consistently
with existing source/preview imports. Its contract documentation job generated
and checked the inventory, uploaded the artifact, then failed because generated
files were not committed. The actual artifact is copied in this change; release
manifest parity now passes. Generated reference formatting remains generator-owned.

Additional owner characterization covers competing commands, concurrent exact
replay, every read refusing disclosure on audit failure, failed writes preserving
the old head, and cursor traversal remaining stable across a newer revision of
an older profile. These Go/database tests await hosted execution. SDK profile
clients, UI save/select/apply, row matching/review/commit and live acceptance
remain unfinished. No local Go compilation, application, database or container
runtime was started.

## Account-bound reusable mapping SDK

The client first failed because its implementation was absent, then the exact
record, original/head reads and bounded page assertions passed incrementally.
Adverse cases cover unrelated acknowledgments, origin/profile/command mismatch,
invalid/duplicate bindings and heads, foreign history, malformed/non-progressing
pages, account-transition cancellation and uncertain writes without automatic
replay. Regressions demonstrated control-bearing headers being sent before
rejection and invalid timestamps being accepted; both now reject. Source and
profile commands share the same canonical binding validation.

Local focused SDK suite: 158 tests passed across eight files. Affected mapper and
controller suites: 27 tests passed across two files. API lint, no-emit typecheck,
formatting, diff and release parity checks passed. Focused hosted workflow now
includes the profile client suite. These are client boundary/component results,
not browser or production acceptance. The SDK retains no mapping or file values
in local storage. UI save/select/apply and provenance remain follow-on work.

Run 47747534861 passed real owner and Global API source/mapping assertions, then
failed architecture classification of the exact command GET as an unpaginated
collection. Commit 89682691 identifies that bounded immutable receipt as a
singleton; actual history remains paginated. The corrected hosted run
47748321598 is in progress, with lint, SDK/static and committed contract-doc jobs
already successful; its extended owner suite remains pending.

## Confirmed hosted owner and SDK evidence

Run 47748321598 on 89682691 completed successfully. Inspected actual PASS logs
for original profile/replay, competing commands and exact replay, audit-failure
non-disclosure/rollback, stable head paging, retirement/history, Global API,
collection pagination and existing reorder/hospital authority seals. All focused
lint, SDK/static and committed contract-doc jobs passed.

Run 47749089512 on 5682d9b8 completed successfully: 158 SDK tests and 136 UI tests
plus static/canonical checks passed. Actual logs show both pnpm caches restored.

SDK recovery first failed on its missing function. It now creates a strict
opaque reference (profile/revision IDs, expected version, SHA-256 intent digest),
verifies reconstructed exact input and reads only that immutable revision.
Changed name/reason/state/version/header order, poisoned markers and another
actor's receipt fail verification. Unavailable originals perform no writes.
Account transitions withdraw receipts even during WebCrypto digest verification.
No file values, bindings, administrative names or private reasons enter the
reference; caller-controlled private draft retention is not implemented.

Local focused SDK suite: 168 tests / eight files passed. API lint, no-emit
typecheck, formatting and diff checks passed. New recovery helpers await hosted
validation. UI save/select/apply and retained source-profile provenance remain
unfinished; no clinical/stock action or general release is enabled.

## New-profile save and current-library UI candidate

Hosted SDK recovery run 47749867960 on b4adcda2 passed all 168 tests and static
checks; inspected the actual test and restored pnpm-cache logs.

The explicit source mapper now passes exact ordered chosen bindings and the
verified source's declared CSV/XLSX media type into an independently classified
unreleased library panel. New active profiles require an administrative name and
reason. The panel lists bounded current revisions, labels retired profiles and
shows original bindings/reasons without exposing raw record IDs. Unavailable
reads remain errors rather than empty collections. Applying profiles, retaining
source-profile provenance and history/edit/retirement controls remain unfinished.

The save-controller and component first failed on their missing modules before
implementation. The controller stores only the opaque account/outlet-scoped
reference before PUT, confirms through exact original GET, retains uncertain
outcomes and explicitly replays only the same reconstructed input and IDs.
Poisoned references, replaced storage markers, late account results and a stale
handler called twice cannot publish an unrelated receipt or create another save.
Private names/reasons/headers remain out of the browser recovery marker.
Confirmed saves refresh the library and release the unsaved-work guard; they do
not reset source bindings or stage a preview. Permission/release withdrawal
unmounts private queries, drafts and the pending controller.

Local validation passed 147 component/controller tests across 11 affected files,
Shell/API no-emit typechecks, scoped ESLint, Prettier, release-manifest parity
and diff checks. The new tests cover create, paging and retained binding display,
read failures, release/permission withdrawal, lost responses, remount recovery,
exact replay, poisoned/replaced markers, account transition and repeated handlers.
Initial lint found a noncanonical radius and hand-written loaded-data refresh;
both now use the existing shape scale and RefreshButton. No lint rule was waived.
No local application, browser, database, Go compilation or container runtime ran.
Hosted validation and actual browser acceptance of this UI commit remain pending.
No feature value or production deployment was changed.

## Original mapping revision history UI

Run 47751512603 on fadb097d completed successfully: all 147 UI tests and 168 SDK
tests plus canonical/static checks passed. Actual logs show both pnpm caches
restored. This confirms the save-and-current-library slice, not browser acceptance.

The new history action first failed because no such control existed. It now opens
a separately classified unreleased reader under current account/outlet catalogue
read authority. Bounded cursor pages retain each revision's original name, reason,
format, active/retired state and exact ordered bindings. Shared revision details
serve current heads and history without exposing raw resource/actor identifiers.
History does not apply a profile or change source bindings. Failed reads hide
cached revisions and offer RequestFailure; loaded-data refresh uses RefreshButton.
Opening history focuses its heading, and closing restores the initiating button.

All 147 affected UI tests / 11 files pass, including retained old-name disclosure,
exact profile lookup, failed-history non-disclosure and focus restoration. Scoped
ESLint, Shell no-emit typecheck, Prettier, release parity and diff checks pass.
The canonical panel classification was regenerated; no release value changed.
Hosted validation and browser acceptance of this history commit remain pending.
Saved-revision application/provenance and edit/retirement commands in the UI are
still unfinished. No production migration or deployment was executed.

## Saved-profile provenance owner continuation

Hosted red run 47752695873 on c3c788ab failed at the intended profile-bound preview
create: expected 201, actual 400 invalid_request. Actual failure logs were read;
the existing profile, source and preview regressions continued to pass.

The new optional canonical reference retains exact outlet/profile/revision IDs
and version. New preview admission checks the current active same-outlet head,
immutable revision, source MIME and ordered bindings before source IO and again
under a final shared head lock. Current catalogue-read permission is refreshed
beside write authority; no new role vocabulary is introduced. Each profile read
is audited in the guarded owner transaction. Original preview replay precedes
current-profile checks and preserves accepted history after retirement.

Custom serialization omits absent provenance to preserve legacy Go command bytes
and manual receipts; nullable input means manual mapping. New Go assertions pin
those exact bytes and strict nested references. Other owner cases cover missing/
foreign references, stale revisions, changed MIME/targets/order, retirement during
a held private source read, and final read-audit failure with no receipt/row effect
and exact-command retry after audit recovery. These Go/database cases await CI.

Client regressions first accepted a different profile acknowledgment and lost the
profile reference from preview recovery. They now check opaque provenance and
bind it into the original fingerprint. A frozen v1 manual fingerprint remains
valid, including null-profile normalization. The initial stricter recovery parse
changed an established verification error; normalization is now separated from
new-command binding validation, preserving the existing recovery behavior.

Local SDK tests: 172 / eight files pass. API lint, no-emit typecheck, formatting,
canonical generation, gofmt and diff checks pass. The affected preview mapper,
controller and reader suites pass 42 tests. No local Go build/test, browser,
application, database or container runtime ran. Hosted validation of the owner
implementation is pending. No new migration, route or release value is introduced.
UI application and independently authorized cross-outlet reuse remain unfinished.

Hosted provenance run 47754442082 on 66f3a177 completed successfully: strict manual
wire-byte compatibility, original reference retention after retirement, all seven
reference-mismatch cases, held-source/profile-retirement race and final-audit
rollback/retry tests passed. Actual logs also confirm 172 SDK tests, current
Global API/architecture/authority-seal regressions, canonical docs and scoped lint
passed, with Go/pnpm caches restored. UI application and cross-outlet reuse remain
unfinished; these checks do not activate any release value or live acceptance.

## Same-outlet saved mapping selection UI

The selection controller first failed on its missing module, the library failed
on its missing Use action, and the mapper failed because no profile application
callback or field population existed. Selection now rereads the exact current
head before applying the displayed revision. Changed identity/version/bindings,
inactive state, MIME mismatch, missing/reordered/repeated source headers and
unavailable reads cannot apply. Account transitions and a preview becoming locked
withdraw late selections. No selection starts a preview or profile write.

The mapper fills only the selected profile's exact targets using positional form
paths. Extra source columns remain blank and need an explicit target or ignore.
Staging retains the chosen opaque revision reference. Changing saved bindings
blocks staging until explicit manual detachment, which preserves current fields.
Pending previews keep their original profile metadata from the recovery marker,
including after reload; they cannot select a replacement profile. Refused reset
and preparing another confirmed preview clear the old selection. The same owner
profile/reference remains authoritative at staging; there is no clinical or stock
approval in a header selection.

All 162 affected UI/controller tests pass across 12 files, including fresh head
selection, context cancellation, explicit ignored columns, profile-bound staging,
marker reconstruction after reload and manual detachment. Shell no-emit typecheck,
scoped ESLint, formatting, release parity and diff checks pass. Focused hosted CI
now includes the selection controller. No endpoint, schema, release value or live
runtime changed in this UI slice. Hosted validation and actual browser acceptance
remain pending; cross-outlet reuse and editing/retiring profiles are unfinished.

Hosted selection run 47757574481 on 872331fd succeeded. Inspected logs confirm
162 UI/controller tests across 12 files and 172 SDK tests across eight files,
static/release checks and restored pnpm caches in both jobs. This is hosted
component/contract evidence; actual browser acceptance remains pending.

## Independently scoped origin profile admission candidate

The SDK regression first failed at the same-outlet pre-send guard (one failure,
47 passing tests). It now retains the origin reference while keeping the command
path and receipt outlet bound to the target. Exact recovery and write
acknowledgments reject a substituted origin. All 48 preview-client tests pass
locally. The owner regression is hosted in run 47759008366 on d58ae668;
inspected logs confirm expected 201 versus actual 404 after successful origin setup.

The owner uses the existing outlet-access guard and same verified pharmacy ID,
temporarily exposes only the origin profile under RLS, and always restores target
editor scope. It checks before source IO and after IO under both grant/profile
locks. Tests cover origin reader plus target editor, denied origin write and
target-reader stage, original recovery after origin revocation, refusal of new
commands and revocation during held source IO. No new grant vocabulary, migration,
route, release value or clinical/stock action is introduced. The cross-outlet UI
selector, browser acceptance and production acceptance remain unfinished.

Hosted cross-outlet run 47759688789 on 77328590 succeeded. Actual logs confirm
both independent-origin/target and held-source origin-revocation tests passed,
along with the real Global API, architecture and authority-seal regressions,
scoped lint, generated contract docs and 173 SDK tests. Go/pnpm caches restored.
Local scoped SDK lint, no-emit typecheck, formatting, gofmt and diff checks also
passed. The origin selector and live/browser acceptance remain unfinished.

## Cross-outlet library selector candidate

The SDK origin test first failed because the read function was absent, and the
component test failed because no mapping-library outlet selector existed. The
SDK now reads the existing pharmacy registry collection with expected account
headers and limit 50, validates the canonical name/code fields and parent/ID
scope, rejects duplicate outlets and non-progressing cursors, and projects away
unused registry fields. A realistic complete registry row first exposed strict
schema rejection; the projection now explicitly strips unused fields.

The selector defaults to the current outlet and shows bounded registry names and
codes. Choosing another outlet remounts the read-only library browser and uses
that outlet for head/history reads and fresh revision verification. New-profile
saves stay at the target outlet; choosing a library never saves, stages or grants
access. Failed origin-list refresh hides cached remote mappings and offers an
explicit return to the current outlet. The SDK retains independent target and
origin provenance already proven by the owner tests.

Focused local tests pass (32 UI/controller tests and 92 SDK tests), along with
Shell/API no-emit typechecks, scoped ESLint, formatting, release parity and diff
checks. All 163 affected UI/controller tests across 12 files and 174 SDK tests across
eight files pass locally. Hosted validation remains pending. No route,
migration or availability value changes; editing/retirement and actual browser
and production acceptance remain unfinished.

Hosted selector run 47761208472 on e39b83a1 succeeded. Inspected logs confirm
163 UI/controller tests and 174 SDK tests plus static/release checks, with pnpm
caches restored. This does not establish browser or production acceptance.

## Mapping revision and retirement editor candidate

The profile-specific controller regression first failed on missing revision-save
behavior. The form first failed on its missing component, and library integration
failed on its missing Revise action. The new unreleased editor rereads the current
head under current account/outlet read authority before enabling changes. Only
the current target outlet offers revision controls; cross-outlet libraries remain
read-only. Name/state/format and ordered bindings are explicit editable values,
a fresh reason is required, and duplicate or unsupported targets refuse a save.
Retirement/reactivation append immutable history and do not change earlier
previews. Opening focuses the heading; closing restores its control. Scope moves
honor the registered unsaved/in-flight guard.

Revision commands retain only the profile/command IDs, expected version and
intent digest under an account/outlet/profile-specific marker, separate from
new-profile saves. Exact original GET recovery and reconstructed replay preserve
unknown writes. Only the owner's explicit write conflict permits a later explicit
reset after a successful current-head refresh. The owner command/profile locks
serialize that refusal behind any earlier same-command attempt. No unavailable
read, changed/replaced marker, account transition or unknown response clears the
original. Reload loses in-memory refusal proof and requires recovery or exact
replay again; there is no persisted client assertion of server refusal.

All 177 affected UI/controller tests across 13 files pass locally. Shell no-emit
typecheck, scoped ESLint, formatting, 14 release-contract tests, generated release
parity and diff checks pass. Hosted and browser acceptance remain pending. The new
nested panel is classified unreleased in canonical input and regenerated; no
provider release value, route, migration or live service is changed.

Hosted editor run 47762827688 on 0cf4fc96 succeeded. Inspected logs confirm
177 UI/controller tests across 13 files, 174 SDK tests and static/release checks,
with pnpm caches restored in both jobs. The source mapping library now supports
create, bounded browse/history, current selection, cross-outlet reuse and immutable
revision/retirement controls. Real browser, production and full importer/domain
acceptance remain outstanding.
