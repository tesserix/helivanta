# Independent native suite evidence — 2026-12-07

Goal remains full Domain 01/02 delivery; neither domain is complete.

Native runs [47667940976](https://github.com/tesserix/helivanta/actions/runs/47667940976)
and [47668122285](https://github.com/tesserix/helivanta/actions/runs/47668122285)
both passed the existing RET01-02A committed-signup-response-loss browser case.
Both failed the reviewer regression and licence restart suites. Their overall
acceptance remains failed. RET01-02B–F and the full current-account, independent
review and supported-model matrices remain open. Candidate and actual runtime
image/source metadata, private cleanup and earlier-attempt failures must stay
separate; a passing signup does not establish full native acceptance.

The second run exposed that the collector retained only the newest private browser
attempt, which was the successful signup. Its known source coordinate was the
signup test declaration, not either failed suite's assertion. Read bounded browser
summaries from every retained attempt (at most 64) in chronological order, while
preserving the latest dependency summaries and per-suite exit results. Strip terminal
formatting before extracting only known source names and bounded line/column
numbers. Export no raw logs, selectors, messages, absolute paths, cookies or proof
values. Existing owner-only file/mode and no-symlink checks apply to every read.

Two regressions first failed on the absent earlier-browser summaries and coloured
coordinates. After correction all 22 focused diagnostic/evidence tests passed.
Ran Prettier and git diff --check; no local app, Go build/test, database or container
runtime was started.

Main CI [47669079388](https://github.com/tesserix/helivanta/actions/runs/47669079388)
reported one remaining gofmt issue in csv_test.go. The installed Go version is
1.27.4, matching hosted CI. Plain gofmt produced no diff; gofmt -s identified one
redundant byte-slice literal type. Applied that true one-line formatting correction
with gofmt -s, preserving the test bytes and assertion. Hosted lint remains the
verification gate; no cache problem is inferred from this formatter diagnostic.

## Located Staff invitation mismatch

Run [47673631033](https://github.com/tesserix/helivanta/actions/runs/47673631033)
confirmed the new collector retains all three browser attempts. Reviewer and
licence setup both stopped at `support/retail-reviewer.ts:86` (recipientLink's
Mailpit poll), called at line 242. Signup recovery passed for the third time.
The published coordinates reveal no invitation ticket or provider code.

Inspected the exact pinned identity-owner source at
`onboarding-service/apps/api` revision `6efe75c7cc57`. Its `signupmail.SendStaff`
constructs `https://helivanta.app/staff/accept#...`; the isolated local SMTP transport
retains that text. Our local reader only matched the localhost origin, explaining
why a normal Staff delivery could not be consumed by either native suite.

The isolated QA reader now accepts only that exact production origin or the exact
local origin, requires the Staff acceptance path and fragment, and rejects userinfo,
query parameters, other ports/hosts/paths and unbounded/absent mail text. It routes
the known link to the local UI while preserving the issued fragment byte-for-byte.
Native ticket/code verification, password setup, ordinary enrollment, MFA, reviewer
appointment and authorization assertions still execute through their existing paths.
No provider proof is manufactured, decoded/re-encoded or logged; no production mail
code, policy, dependency pin, role or permission was changed.

The new unit test first failed on the missing adapter. All three adapter tests and
22 existing evidence/diagnostic tests then passed on Node 24. Ran Prettier and git
diff --check. Local root and package-scoped tsc/lint attempts could not execute
because this checkout has no installed e2e tooling; the hosted workflow's existing
candidate TypeScript/lint step remains required. No local app/database/container or
Go build/test was started. Native reviewer/licence acceptance remains unverified
until a completed retry proves its assertions.

Release [47674313726](https://github.com/tesserix/helivanta/actions/runs/47674313726)
advanced `8c7fe101`. Warehouse discovery found freight
`ecd41dff94544dd2d654593c74763d071f9e9f90`; all API, Global API and Shell images now
reference `8c7fe101`, each with desired/updated/ready/available 2. Kargo reports
Healthy/Ready/Verified and the migration job succeeded. This release contains no
candidate `0084_pharmacy_catalogue_import_batches` migration, which stays only on
the separate durable import development branch.

## Form unavailable after consuming the correct mail origin

Run 47677188789 advanced past the Mailpit poll. Both reviewer and licence setup
now stop at the existing New password visibility assertion (retail-reviewer.ts:243).
Signup recovery passed again. The invitation-origin correction is useful evidence,
not proof of completed Staff setup or reviewer/licence acceptance.

The actual candidate Staff page already combines email verification and password
setup. Its form depends on both parsed fragment shape and the owner status receipt.
Add observation-only diagnostics before opening that page: known receipt state and
HTTP status, plus booleans for the exact four-field fragment, UUIDv7 invitation,
43-character ticket and bounded provider code. The failed form assertion still
throws normally. The observer changes no requests, proofs, cookies or permissions.
Sanitize again when collecting the marker; unknown values become unknown and no
recipient, ID, ticket, code, body or private error is exported.

Two new diagnostic tests first failed on the missing helper. All 28 focused Node
tests then passed on Node 24, including private-field rejection through the final
collector. Ran Prettier and git diff --check. Hosted candidate TypeScript/lint and
the next native run remain required; no local application, database, container or
Go build/test was started.

## Bind mail consumption to the admitted delivery

Run 47682175578 reported valid four-field fragment, UUIDv7 invitation, ticket and
provider-code shapes, but Staff recipient status returned HTTP 404 in both failed
suites. The form remains unavailable; signup still passes. This is not evidence
that the recipient proof or the reviewer/licence workflow has succeeded.

The helper previously accepted the first Staff link for an address without binding
it to the delivery request just admitted by the owner. The SDK's existing private
invitation call already treats that delivery UUID as the expected invitation ID.
Carry that same UUID into mail selection, including the existing second-reviewer
caller, and select only its exact invitation. Reject absent/malformed expected IDs;
preserve ticket/code/phase fragment bytes. A new counterexample first failed because
an older invitation could be selected, then all 29 focused tests passed. This
strengthens the ordinary mail flow; it creates no proof, receipt, role or cookie.
The next native run must establish whether this resolves the observed 404 or
whether the owner lookup has another cause. No authentication assertion was removed.

## Owner fixture route correction

Run 47686621212 still returned 404 for valid, delivery-bound Staff links. Tracing
both private clients proves they use the same local owner and database. The pinned
owner's `localCustomerHandler` excludes all Staff recipient actions, and its
fallback explicitly returns 404. The request never reaches the invitation lookup.

The upstream #72 fix already defines the four exact recipient actions with the
existing customer-workload verification, synthetic Staff contacts and local mail
origin. The pinned branch had omitted those changes. Upstream regression run
47690198547 reproduced `status returned 404 want 204` and the absent synthetic
contact guard. Integrated those existing changes on top of the pinned fixture;
owner revision `5d42f58382dc` is under hosted validation in 47690346755. Helivanta
now pins that revision. No production schema or authority policy changes are part
of this correction. Native reviewer/licence acceptance remains pending its rerun.

Read-only rollout verification confirms main `0c396600` on API, Global API and
Shell, each with 2 updated/ready/available replicas and observed generations equal
to desired. Kargo reports Healthy/Ready/Verified. Repository visibility is PUBLIC.

## Runtime source binding

The native collector previously accepted a complete run with absent or mismatched
service revision labels; a new regression reproduced `passed` instead of
`incomplete`. The old standard OCI revision label could be inherited from a base
image and was not a reliable label for the local candidate.

The source snapshot now records its Git revision privately. A dirty source has an
explicit `-dirty` suffix and cannot satisfy exact-commit acceptance. The build
launcher and later E2E launcher use that snapshot stamp, not an unrelated newer
checkout revision. Local API, identity-owner and Shell build labels stamp the
snapshot revision; Global API uses the same API image. The API linker commit is
also set. Runtime observation reads the dedicated local source label, and the
collector requires all four services to match the candidate before reporting a
complete pass. This does not reinterpret earlier runtime labels as source proof.

The missing/mismatched-label and absent snapshot-reader regressions first failed.
All 13 focused source snapshot, runtime-policy and evidence Node tests then passed.
Updated hosted Compose configuration assertions check label/linker propagation;
those configuration checks, hosted TypeScript/lint and native acceptance remain
required. No local app, database, container runtime or Go build/test was started.

## Broader source/contract checks

PR #2098's medicine run 47691607672 passes the source worker/retry/expiry/race,
Global API and pharmacy authority-seal checks on aef7e37a. Its pack-selection job
stopped at the authority source ledger because all nine MFA route reviews still
pinned the pre-dd264c3d go.mod bytes. Verified each old hash matches that exact
pre-pin file. The sole module change is 6efe75c7cc57 to 5d42f58382dc; the upstream
diff adds the already reviewed local Staff routing/contact guard, mail origin,
tests and QA note. Staff client, MFA recovery provider, authentication, store and
service sources remain unchanged. Re-reviewed those dependency references and
regenerated the inventory without changing classifications or remaining gates.
All 15 inventory-script tests and generation/check passed locally.

Interstate run 47691607626 retained one stale test message assertion: the shared
pharmacy principal now returns `session_changed` with the current account refresh
instruction before the Tally handler runs. Align the expected text with that
actual shared contract; retain 409, error-code, no-created-map, no-preview-binding
and subsequent valid-session assertions. Focused hosted tax/ledger validation
remains required. No live finance action or local Go test was performed.

## Recipient routing verified; next native failures

Native run 47690558911 on dd264c3d completed runtime startup and advanced beyond
the former Staff setup 404. Both later reviewer journeys still failed; signup
lost-response recovery passed. Sanitized browser source coordinates identify the
shared seeded picker at retail-reviewer.spec.ts:668 and the expected-tenant race
assertion at retail-licence-recovery.spec.ts:208. No raw browser logs, recipient
proofs, sessions or identity values were exported.

Tracing the latter reveals `reviewPharmacyLicence` sent neither expected-account
header. New SDK and UI assertions reproduced the missing header. The command now
requires PharmacyActorScope, validates the expected account before a request and
uses the shared pharmacyActorHeaders helper. The licence UI supplies its explicit
current subject. This preserves backend tenant/outlet authorization and the native
race assertions. Ten SDK tests and six licence-panel tests pass after the fix;
API, Shell and E2E no-emit typechecks, changed API/Shell ESLint and full E2E lint
passed. The first attempted root ESLint invocation was unavailable; reran through
the E2E package's installed lint command. No local application/build was started.

The seeded picker expected `TEST Retail Integration`, a name never created by
its setup. It now creates an explicitly synthetic independent organization and
employer through the signed-in account's ordinary scoped Global API endpoints,
selects that exact verified name, and checks that account identity and permissions
remain unchanged. It does not submit an appointment. The fixed fixture and native
race still require hosted execution. Neither this correction nor a partial native
run closes the full Domain 01 acceptance matrix.

## Current-account race passes; scoped discovery fixture correction

Hosted native run 47694316384 on e6a649fc proves the licence race/restart journey:
review responses 200/409, the same retained decision after API/Global API restart,
and exact candidate revision labels. Signup recovery also passes. Reviewer
regression remains failed; the sanitized source coordinate is now
retail-reviewer.spec.ts:689 (disabled Pharmacy picker). Both organization and
employer registration completed before that line.

The list handler explicitly requires a Workforce access row. Employer registration
in `establishments.go` creates the establishment but does not grant directory
access. Correct the seeded fixture through its ordinary scoped access endpoint:
first prove the new employer is undiscoverable, grant the current test account
reader access to that one synthetic employer, verify the bounded discovery page,
and then exercise the picker. Remove the temporary reader grant in `finally` and
verify it is undiscoverable again. No IAM role, release flag, backend access policy
or reviewer appointment is changed. E2E no-emit typecheck and full E2E lint pass;
the next hosted run must prove this fixture correction and complete cleanup.

Read-only production verification confirms e6a649fc on API, Global API and Shell,
all with 2 updated/ready/available replicas and observed generations matching.
Kargo is Healthy/Ready/Verified. Migration 0084 remains outside production pending
its explicit named approval.

## Complete native continuation on main 744974c6

[Hosted run 47697841281](https://github.com/tesserix/helivanta/actions/runs/47697841281)
passed on `744974c689437d25ea5f2426f4bda23f2f04d3f1`: both native
reviewer regressions, licence competing decisions/committed-response loss/restart,
and signup committed-response-loss recovery. Cleanup is verified. This is one
attempt with zero case retries. All four runtime service source labels match the
candidate. The workflow's startup, lint, no-emit typechecks and policy checks pass.
No local build, application, database or container runtime was started for this
continuation. Execution used the isolated hosted native profile.

The licence responses are 200/409 and the same approved decision survives actual
API/Global API restart. API assertions compare actor, reason, time and original
private evidence bytes; current professional source remains explicitly unknown.
The three sanitized screenshots were visually inspected: the maker shows clean
scan/independent review required; both reviewers show the original approved TEST
licence after restart. Some retained actor/reason fields are below the visible
card, so screenshot-only evidence does not establish those exact values.

Retained [result and runtime revisions](retail01/licence-recovery-20261207/result.json):

- [Maker clean evidence](retail01/licence-recovery-20261207/maker-clean-evidence-and-independent-review-required.png)
- [Reviewer one after restart](retail01/licence-recovery-20261207/reviewer-1-original-decision-after-restart.png)
- [Reviewer two after restart](retail01/licence-recovery-20261207/reviewer-2-original-decision-after-restart.png)

Commands observed in this continuation: `gh run view 47697841281 --repo
 tesserix/helivanta --json conclusion,headSha`, hosted artifact download and
sanitized result inspection. Earlier failed attempts and corrections remain
above. Signed-image run 47697841504 also passes for this revision. Main CI
47697841535 is still running and production release 47698646735 remains queued;
this record does not claim the candidate is deployed or all required checks pass.
Story #2058 stays open until its remaining acceptance gates are satisfied.
Signup #2071 case A passes; B–F and the wider #2011/Domain 01 matrix remain open.
Synthetic scanner/storage/native infrastructure is not statutory verification or
production integration evidence. Domain 02 migration 0084 remains unapproved.

## Native email-proof response-loss candidate (#2071 B)

The next case independently drops the real successful `/verify-email` response,
including its rotated receipt and parked setup session. It checks the unchanged
original browser receipt, then uses ordinary unscoped `/login`, the applicant's
known native password and personal MFA enrollment. It does not install intercepted
cookies, session state or a consumed code. The legitimate original delivery's
owner ID is retained only for comparison with current IAM/workspace and the
normal UI-created outlet/readiness result, never passed as browser authority.
Exactly one initial signup/proof and zero `/new` requests are required.

The existing personal MFA/business profile/outlet helper is shared after proof
completion. Existing callers still verify their actual ready signup receipt;
the response-loss case compares ordinary current IAM plus pharmacy workspace
context against the original owner binding. Product authorization is unchanged.

`pnpm --dir e2e exec tsc --noEmit` and `pnpm --dir e2e lint` pass. Native B has
not executed at this checkpoint; no application fix is claimed. The forthcoming
hosted run must regress both reviewers, licence race/restart and signup A alongside
B with zero case retries. Cases C–F and the whole-domain matrix remain open.

## fb33de9b native continuation: signup assertions fail

[Run 47704784028](https://github.com/tesserix/helivanta/actions/runs/47704784028)
on `fb33de9bfc12a52bbd3be55545a838fdfe012783` passes runtime setup, both
native reviewer regressions and licence race/committed-loss/restart. Candidate
revision labels match across all four services; licence responses remain 200/409
and retain the original decision (rejected in this run). Signup recovery fails with two browser
assertion timeouts. The public artifact contains coordinates/error classes, not
controls/page state sufficient to establish a product cause. Neither signup A nor
new B is accepted on this run; earlier 744974c6 A evidence remains recorded above.
No assertion, identity/MFA requirement or timeout is relaxed.

The next candidate adds source-byte matching for the actual three signup test
files, allowlisted workflow checkpoints, static UI-state classes and method/status
categories. It retains no URLs, headers, cookies, credentials, emails, code/secret,
page text or form values. The sanitizer rejects unknown fields and keeps summaries
bounded across repeated polling. Both source-match failure and earlier failed
phases survive later checkpoints. The two new sanitizer tests first failed on
missing metadata before implementation. The next native run is diagnostic evidence,
not a claim of signup recovery success or a preemptive application fix.

A direct protocol test caught that the first diagnostic selector recognized the
old `RET01-02:` prefix instead of actual case `RET01-02A:`. It reproduced null
instead of signup_loss, then passes after correcting that prefix. Case B selection
is unchanged. The already-running 47709457739 remains live; its B checkpoints can
still be used. Do not restart that process solely to obtain A diagnostics. The
next necessary native candidate will include both corrected case selectors.

## Diagnostic helper discovery correction

Run 47709457739 on 5a23c425 stopped while loading the new helper, before reviewer,
licence or signup assertions executed. Local static Playwright discovery (no
browser/app/database/container started) reproduced `Cannot use import.meta outside
a module`. Resolve the Git root through read-only Git discovery instead of
import.meta in the CommonJS-transformed test helper. The next workflow discovers
all three native suites before spending time building its isolated runtime.
No product signup/MFA policy or existing assertions are changed by this correction.

## Dependency-free policy selector

Run [47713598923](https://github.com/tesserix/helivanta/actions/runs/47713598923)
on `8c169e2a` stopped at runtime-policy: the selector regression imported the
Playwright diagnostic module before the dependency-install job. Its actual log
reports `ERR_MODULE_NOT_FOUND` for `@playwright/test`. No runtime or browser
assertions executed.

Extracted the unchanged title selector into a dependency-free TypeScript module
used by both the observer and policy test. Source matching includes that module.
The redirected regression first failed on the absent module; after extraction
27 diagnostic/evidence tests passed on Node 24.11.1. E2E TypeScript no-emit,
ESLint and static discovery of both signup recovery cases pass. No local app,
build, database, browser or container was started. Hosted native acceptance and
Domain 01/02 completion remain pending.

## Native receipt-isolation candidate (#2071 F)

The next independent case creates two fresh synthetic pharmacy owners through
normal signup, local email, personal MFA, business profile and explicitly granted
outlets. Each valid private receipt is queried with the other owner's selector:
only `not_started` may be returned, foreign outlet readiness must be hidden, the
receipt binding must remain unchanged and each original ready workspace/current
IAM identity must still be recoverable. A third unproved browser cannot read
either private outcome or enter either outlet. No receipts, cookies or proofs
are copied between contexts; there are no seeded roles or intercepted successes.
The hazard is cross-owner disclosure or adoption; server denials and unchanged
current identity are the acceptance evidence. Professional authority is unchanged.

The diagnostic case-selector assertion first failed with null, and the sanitizer
assertion failed on missing case metadata after correcting its missing test import.
Both pass after adding the fixed case name under the existing strict event shapes.
All 28 focused diagnostic/evidence tests, E2E TypeScript no-emit, E2E and scoped
script ESLint, formatting and three-case static discovery pass. Root-level ESLint
was unavailable; the scripts workspace command passed. These are static/unit
results, not execution of the new native case. No local runtime, application build,
database, browser or container was started.

Native run 47713834820 remains live on `4597c813`; it must finish without being
restarted just to include this candidate. Its policy job passes and isolated runtime
preparation is in progress. The next hosted run will exercise F alongside A/B,
the existing reviewers and licence race/restart. C–E and the complete domain
matrices remain open.

Production release [47713855172](https://github.com/tesserix/helivanta/actions/runs/47713855172)
advanced `4597c813` after signed image publication. Cancelled only superseded
queued release 47698646735, which had no runner; then approved the existing
production environment for the user-requested release. Kargo promotion
`prod.01m96sv7mpc1vcp04hjy0kpaxe.0c43346` succeeded, the migration job succeeded
and API/Global API/Shell reached two updated/ready/available replicas. Stage
health returned Healthy. The brief startup/readiness failures during rollout
resolved without imperative changes or restarts. Repository remains public.
No candidate Domain 02 migration is included in this release.

## Used email-link candidate (#2071 D, email half)

A separate fresh native owner completes ordinary email/password/MFA and outlet
setup, then reopens that actual consumed delivery. The UI must recover the same
workspace without a new signup, replacement receipt command or repeated email
proof. A fresh unproved browser opens the same spent delivery and submits its
proof only to establish the supported refusal: HTTP400 `signup_refused`, expired/used
UI state, unchanged unproved receipt, no authenticated session and no private owner
status. The original owner's current identity, ready pharmacy and granted outlet
remain intact. Link fragments must be cleared from both pages. No successful
response, cookie or credential is installed by interception.

The diagnostic selector and strict event-projection regressions first failed on
missing `used_email_link` metadata. After implementation 29 diagnostic/evidence
tests pass on Node24.11.1; E2E no-emit TypeScript, E2E/scoped scripts ESLint,
formatting/diff checks and four-case discovery pass. An overly broad editing
replacement briefly made the existing F selector return a bitwise expression;
its regression and typecheck caught that error and pass after correction. Source
review also aligned the native refusal assertion with respond.Error's existing
`error` field. No product behavior or existing assertion was weakened. Native D
has not executed. No local runtime/browser/build/database/container was started.

Four independent cases retain their existing seven-minute per-case bounds and
zero retries. The hosted signup step now allows30 minutes for all four rather
than18 minutes for the earlier pair; the job ceiling is125 minutes so configured
runtime/reviewer/licence/signup and cleanup budgets fit. This is additional case
coverage, not an extension of any existing case/assertion timeout. Existing live
run47713834820 and queued F candidate47714949239 remain their own source tuples.
The password-link half of D, C/E and the wider domain matrices remain open.

## Split password-proof response-loss candidate (#2071 C)

The independent candidate starts a normal native UI signup, verifies the delivered
email through the existing Global API without optional password, then uses the
UI's existing Send password link action. This is a legitimate split-proof API
precondition, not a newly exposed email-only UI action, seeded identity or changed
product policy. The received password delivery must match that original owner.
The browser submits the real password proof; observation forwards it once to its
exact local endpoint, drains the committed response and drops it without installing
the rotated receipt or parked session. Ordinary personal sign-in/MFA must reach
the original pharmacy/outlet with one signup, one password proof and no `/new`.

Mail lookup now scans at most32 recipient-matched messages and selects the explicit
phase/owner instead of assuming the first message is the email proof. The pure
parser accepts only the fixed isolated origin/path, no credentials/query/extra or
duplicate fields, bounded unambiguous text and the verification consumer's existing
owner/code limits. It preserves opaque proof bytes and includes its source hash in
the runtime comparison. Password selection requires the owner. No provider URL or
production proof is rewritten. The helper caller graph includes onboarding, retail
readiness/evidence and reviewer journeys; hosted reviewer regression remains required.

New parser import/selector regressions failed before implementation. All33 focused
parser/diagnostic/evidence tests now pass on Node24.11.1; E2E no-emit TypeScript,
E2E/scoped script ESLint, formatting/diff checks and five-case discovery pass. The
new pure parser tests are included in the dependency-free hosted policy job. No
local runtime/build/database/browser/container was started. Native C has not yet
executed. The shared workflow allows37 minutes for five existing seven-minute
case bounds plus collection, with a130-minute total job ceiling; individual
timeouts, assertions and zero retries are unchanged. D password and E remain open.

Import owner run47715140415 on789257dd completed successfully after the one-line
JSON numeric-type correction; actual job logs and remaining migration approval
are still required before accepting/merging the Domain02 candidates.

## Executed native result4597c813 and ordinary-signin observation

Run47713834820 finished failed at signup recovery. Its runtime stamps all match
4597c813. Reviewer regression passed; licence review race retained200/409 with
the original decision after API/gateway restart. The public browser projection
records A through completed, with200 proof/IAM/profile/outlet/readiness and native
MFA/dashboard/scope phases. B records a committed lost email proof, unchanged
browser binding and ordinary credential submission, then times out on the MFA
choice: visible state remains credentials, at retail-owner.ts:101 and the B caller.
This is not a loader/cache failure. B and the full matrix remain unaccepted.
Downloaded allowlisted evidence is in
`/private/tmp/helivanta-native-47713834820-evidence/`; canonical run/artifact IDs
are47713834820/16015705719. The artifact reports cleanup incomplete, so no claim
of full acceptance or cleanup recovery follows from this run.

The observer previously categorized provider POSTs but omitted Helivanta's own
login-password/request APIs. Added only their static stage/method/status labels:
no auth request IDs, credentials, headers, response bodies or error prose. The
existing projection regression first failed on absent categories and now accepts
only matching methods and exact event shapes; an otherwise valid event with
private error text remains rejected. The application and signup assertions are
unchanged. Next native execution must reveal whether ordinary sign-in refused,
failed a dependency, or returned an accepted200 the UI could not advance from.

## Used password-link candidate (#2071 D, password half)

Added a separate fresh native owner for the consumed password-delivery case.
It uses the same real split email-proof/password-link preparation as C, extracted
into prepareNativeRetailPassword without changing C's request/receipt-loss or
assertions. The ordinary UI accepts the fresh password proof and completes native
MFA/outlet setup. Reopening that spent password link in the original browser must
recover the same dashboard without another proof; a fresh unproved browser must
receive400 signup_refused for its one deliberate spent-proof refusal attempt,
retain no authenticated session/private outcome and preserve its own receipt.
The original current IAM identity, ready tenant and exact outlet remain intact.
No reset, replacement signup, intercepted success or copied session is used.

Diagnostic selector/event-shape regressions first failed on missing
used_password_link metadata. All34 parser/diagnostic/evidence tests, E2E no-emit
TypeScript, E2E/scoped script ESLint, formatting/diff checks and six-case static
discovery pass. Native D-password and the extracted preparation have not executed.
No local runtime/browser/build/database/container was started. Six existing
seven-minute case ceilings now fit a44-minute signup step and140-minute job
ceiling; no assertion/case deadline or zero-retry policy was changed. E remains
open, and pending native acceptance must still resolve B's ordinary sign-in.

Production release47717387248 for354f74ea completed; live API, Global API and
Shell all report the354f74ea image with two updated/ready replicas. Stage is
Healthy. The source/preview candidate branches remain separate from production.

## Provisioner interruption candidate (#2071 E)

Added the seventh independent native case: pause only this checkout's running
identity-provisioner before its fresh signup command. Pending/unavailable owner
reads may not become Ready or create a personal session while it is paused.
Resume the exact original controller, retain the private receipt, consume the
actual delivery, complete normal password/MFA and verify the original pharmacy
and outlet with one signup and no replacement command.503 is an explicitly
bounded unavailable response, not success; recovery must still reach the original
owner. Native E has not executed.

The controller adapter uses the selected Unix daemon, coherent candidate stamps,
exact real checkout/Compose directory/project/service and one container ID. It
records only the original ID/image/source/start state in a mode0600 task-owned
.local-qa/provisioner-pause.json before mutation. Normal completion, assertion
failure and a pause command that partly succeeded restore the same captured
controller. Uncertain restoration preserves the capture. The always-run hosted
restorer runs before evidence collection, can resume/restart only the captured
controller on its original image, and refuses replacements, stale source, unsafe
captures and ambiguous ownership. The capture/logs are outside public artifacts.
Both services building the shared local onboarding image now receive the same
candidate build label; production Compose/Kubernetes is unaffected.

Eight pure controller/adapter tests cover restoration and failures without a
Docker daemon. The inherited-context regression used a temporary fake Docker
executable and first failed because context was inherited; the adapter now clears
DOCKER_CONTEXT for its command environment so the explicitly selected Unix socket
remains authoritative. No global Docker context is modified. The seven state
machine tests began red on the missing helper; E selector/projection assertions
failed on missing metadata before implementation. All43 focused policy/controller/
parser/diagnostic/evidence tests pass on Node24.11.1, as do E2E no-emit TypeScript,
E2E/scoped script ESLint, diff checks and seven-case static discovery. The Compose
configuration assertion is hosted-only. No local app, browser, image build, database
or real container/runtime was started. Seven unchanged seven-minute case bounds
fit the53-minute signup step and150-minute job ceiling with zero retries.

Executed run47715657059 on a1d2df4d retained coherent stamps, reviewer/licence
regressions and A through completed; F reached completed for both native owners.
B remained at credentials after submission. D-email completed its initial owner
then reopened into credentials and timed out on an unsupported automatic-dashboard
assumption. Corrected D-email/D-password's owner continuation check: require the
dashboard or an error-free native sign-in page with an active200 auth request,
then retain all original receipt/IAM/tenant/outlet and foreign spent-proof denial
assertions. This implements D's authoritative-current-state/supported-continuation
requirement; it does not establish B's post-loss sign-in or relax its MFA gate.
Allowlisted artifact copy: /private/tmp/helivanta-native-47715657059-evidence/.

After merging both import PRs, lint job146306004303 on b7100f98 passed the
relocated own-module resolver fixture. Remaining focused owner/contract checks
and signed main artifacts continue in hosted CI. Production remains354f74ea;
migrations0084/0085 still require their named production approval.

## Executed354f74ea and private identity-lookup categorization

Run47716753303 finished with signup recovery failed; its retained evidence is
in /private/tmp/helivanta-native-47716753303-evidence/. A records completed, F
records completed for both owners, and B's fresh login request returns200 while
password sign-in returns503 before its MFA gate. The private lookup remains
unavailable; no fallback user scan, copied session or invented successful login
is introduced. Resolver wiring is present in cmd/api/main.go; static review did
not establish which private owner/native dependency failed. Production behavior
and B's MFA completion requirement are unchanged.

C successfully verified email through the existing split-proof API and reached
its password-action state. Its first missing UI checkpoint expected the text
Email already verified, while the actual EmailDone heading is Your email is
already verified. Corrected that exact helper assertion so C/D-password can reach
the intended next action. This is a test text correction, not completed native C.
D-email's old automatic-dashboard assumption was already corrected separately.

Native process logs previously retained only the last200 lines, so the later
independent journeys displaced B's failing call. The hosted collector now keeps
a bounded4096-line private tail and reads at most2MiB, projecting only known
identity-projection/login-target/login-targets failures: selected HTTP statuses,
credential, transport and contract/read categories. No email, token, request body,
private URL/path or error prose is exported. Unknown operations/statuses remain
uncategorized. The regression first failed on missing identityLookups, then all44
policy/controller/parser/diagnostic/evidence tests passed on Node24.11.1. E2E
no-emit TypeScript, E2E/scoped scripts ESLint, formatting and diff checks pass.
No local runtime, app, image build, database or real container/browser was started.
The next seven-case hosted source tuple must provide the missing dependency
evidence and actual C/D/E execution; none is accepted from static checks alone.

## Seven recovery cases on f9295dca — run47725896310

Public allowlisted evidence is retained at
`/private/tmp/helivanta-native-47725896310-evidence`. Source-match diagnostics are
true. Runtime policy, reviewer journeys and licence/restart regression passed.
Lost committed signup response, native owner receipt isolation and paused owned
provisioner recovery completed their browser flows, including IAM scope and
outlet persistence. The pause case recorded pause, pending observation and exact
restore; the always-run captured-provisioner restore and owned-runtime teardown
steps succeeded. The public result still reports incomplete acceptance cleanup,
so do not treat the failed acceptance run as a complete live pilot or domain.

Four cases failed: lost email-proof response reached ordinary sign-in and its
password POST returned503; the used email link reached native credential view
but the helper required a literal Sign in heading; split password-proof loss and
used password link stopped at retail-owner.ts:93 waiting for Set your password.
The actual login heading is tenant branding (TenantLoginHeading), not literal
Sign in. Corrected that assertion to the published credential field names while
preserving bound authRequest,200 request check, fragment removal and no-alert
requirements. No authentication/MFA gate is relaxed.

The password-link failures led to a real component bug: signupLinkStore read
only the initial fragment. Navigating from consumed email proof to a new
password fragment in the same document left the original verified-email view.
A unit reproduction expected Set your password but still showed Your email is
already verified. Added hash/popstate processing with immediate fragment removal
and a local proof revision. Each new revision gets independent query, form,
mutation and completion state. Consuming an older revision cannot clear a fresh
proof, and late success/refusal from an unmounted proof cannot redirect or
change the new proof. No fragment/code is added to request URLs or storage.

All24 verification tests pass, including the same-document email-to-password
case and four late-result cases across same/different owner and success/refusal.
Shell typecheck and scoped lint pass after moving handleSubmit construction into
the event handler to satisfy the React ref analysis. E2E typecheck/scoped lint
and the next actual native execution remain separate checks. Added these focused
UI checks before runtime startup in the native workflow. Email-password503 is
still unresolved: final API diagnostic tail reports no recognized lookup cause;
this does not prove any dependency was healthy or missing. Do not add fallback
user scans or weaken native password/MFA requirements based on that absence.

## Case-time diagnostic capture candidate

The next run captures the existing sanitized native dependency report immediately
when a recovery case fails, before later cases can replace its API log tail.
Only the seven fixed case names can choose a report filename; final diagnostics
still use bootstrap-state.json. Raw logs remain in the existing private directory
and only allowlisted summaries enter bootstrap-state.<case>.json. The browser
helper suppresses collector stdout/private exceptions and bounds collection to
30 seconds; diagnostic failure cannot replace the original browser outcome.

Added fixed native-password failure operation/cause categories from recognized
structured logger records (no copied error messages, identities, paths, request
IDs or tokens). Unrecognized causes remain explicitly unclassified. No login
response, credential handling, account lookup or native MFA rule changes.
The capture command retains exact hosted-checkout and local Unix-daemon guards;
it now clears inherited DOCKER_CONTEXT for discovery, inspect and log reads.
The fake-CLI regression first failed because discovery still used the inherited
context, then passed after correcting every Docker call. Corrected the fixture's
macOS temporary-root assertion to use the actual resolved path.

All41 selected diagnostic/evidence/runtime-policy tests pass, including an actual
collector process against a fake Docker executable, stderr capture, public
redaction, fixed filenames, wrong-context clearing, self-hosted refusal and no
extra commands for an invalid case. E2E no-emit TypeScript/scoped lint, formatting
and diff checks pass. These are pure parser/fake-CLI checks; no daemon, local app,
Go compilation, database or browser runtime was started. Real case-time capture
and the24-test proof-navigation fix still require the next hosted native run.

## Run47735155638 — terminal evidence on1f25329c

The hosted run failed the signup recovery step. Runtime-policy,24 proof-navigation
unit cases/static checks, both native reviewer journeys and licence race/API
restart acceptance passed. The always-run captured-provisioner restore and isolated
runtime teardown steps both succeeded. The public result nevertheless records
cleanup incomplete; do not call full fixture/live acceptance complete.

Downloaded only the allowlisted artifact to
/private/tmp/helivanta-native-47735155638-evidence. The seven browser cases report:

- signup_loss and receipt_isolation reach completed with profile/outlet receipts.
- email_proof_loss still reaches ordinary credentials, then login_password POST503.
- password_proof_loss now passes password-link setup and reaches ordinary sign-in,
  then the same login_password POST503. This is progress beyond the earlier wait
  for Set your password, but not recovered native acceptance.
- used_email_link and used_password_link reach completed owner setup, then fail
  while the helper observes credentials. Their direct APIRequestContext check is
  not captured by page response events; the failing check/cause remains unknown.
- provisioner_pause records pause/pending/exact restore and email proof, but does
  not reach completed. Its per-case capture overlaps teardown and reports several
  services not_created; do not reinterpret this as the cause of the earlier503.

Per-case bootstrap-state files now exist for five failures, including both lost
proofs. Their API process summaries still contain no recognized native-login or
identity-lookup category. This absence does not prove a healthy dependency, an
IAM permission defect or even that a request reached the API password handler.
The provisioner process has a generic503 signal without a categorized cause.
No speculative auth fallback, user scan, MFA relaxation or unrelated restart was
introduced. The next native diagnosis must identify the actual failing boundary
and preserve sanitized evidence near the failing response/direct continuation
check instead of inferring it from an empty tail. Private failed-step workflow
output is retained at /private/tmp/helivanta-native-47735155638-failed.log; no raw
identity, credential, token or error body was copied into this document.

## Preserve the complete recovery suite and diagnose its actual failing boundary

Inspected the wrapper: local-retail-evidence.mjs killed every browser suite at
960000 ms, while signup recovery publishes seven420000 ms test deadlines. This
is a real outer-deadline mismatch and is consistent with the last case's capture
overlapping runtime restoration. It does not establish the cause of the earlier
native password503. A focused budget helper now allows55 minutes for this exact
seven-case config, including bounded failure capture/runner overhead. Other
existing configs retain16 minutes. The owning signup workflow step permits70
minutes and the job180, leaving room for bounded provider/application startup,
restoration and cleanup. Test/MFA assertions and retries are unchanged; all seven
cases remain listed. Nothing runs longer when it completes earlier.

Lost-proof cases now await and require the native password response to be200
before entering MFA setup. On failure, only a fixed native/gateway error code is
projected; private response messages/bodies are never published. Used-link direct
APIRequestContext reads now publish their bounded continuation status/category,
which page response events did not observe. Unknown, malformed or over8192-byte
UTF-8 bodies remain unclassified. The evidence projection rejects poisoned codes
or extra payload fields. This distinguishes a native refusal/dependency boundary
from a gateway outage without relaxing either.

Case-time diagnostics additionally read the existing Global API container's
private log tail and publish only platform owner-response/connection categories.
The actual fake-Docker collector regression first lacked the new gateway summary,
then passed with only fixed operation/status/cause values. Discovery still binds
the exact hosted checkout/local daemon, clears inherited context and issues only
read-only ps/inspect/logs. Raw logs remain private. No production runtime, account,
credential, IAM policy, rollout or database migration was changed.

E2E no-emit typecheck, scoped ESLint, Prettier, diff checks and the seven-case
Playwright list pass. The full local runtime-policy invocation encountered Docker
CLI ENOENT in existing compose-config tests; those remain unchanged in hosted CI.
No local daemon, application, browser, Go build/test or database was started.
Hosted runtime acceptance and the actual503 cause remain unverified.

The17 applicable pure/fake-runtime policy files pass88 tests with no failures.
A first rerun used my restrictive077 shell umask, which changed deliberately
public permission fixtures to private modes; rerunning with their expected022
umask passed without changing tests or production logic. The compose-config
checks still require the hosted Docker CLI. New targeted tests cover the timeout
budget, response-code/body redaction, poisoned metadata refusal and actual
fake-CLI Global API collection. No required hosted test was removed or skipped.

## Password continuation diagnostic gap

Run 47741857343 finished with the provisioner-pause and receipt-isolation cases
complete, while the other five cases failed. The restored timeout budget allowed
all seven cases to run. Ordinary password POSTs in email/password-proof recovery
returned 503 with the fixed `zitadel_unavailable` code. Used-link continuation
request reads returned 200. Sanitized browser coordinates identify the used-link
failure at `expectReadyOwnerContinuation`'s no-alert assertion (spec line 37),
called from lines 367/574. Signup-loss failed at the Add-details click in
`support/retail-owner.ts:169`; reviewer setup failed at the ready heading
assertion in `retail-reviewer.spec.ts:304`. These are failure locations, not
established root causes; assertions remain unchanged.

Source verification found a definite classifier gap: nativeLoginFailures accepted
only stage `password`, while Password calls continueWithSession, whose session
completion/MFA branches log `complete`, `challenge_security_key`, `register_totp`
or `register_security_key`; the shared continuation branch can log
`security_key_continuation`. The new regression returned no public failures for
those valid stages before the fix. Diagnostics now accept only these six fixed
stage names, group by stage/operation and retain fixed cause categories. Unknown
stages and raw private error strings remain excluded. This fixes evidence loss;
it does not establish that a particular omitted stage caused the prior 503.

All 89 tests in the 17 applicable pure/fake-runtime files pass. Prettier, Node
syntax and diff checks pass. Root `pnpm exec eslint` is unavailable (`eslint`
command not found); no script-lint success is claimed. Real compose-config tests
remain hosted-only. No auth behavior, MFA, permission or session policy changed.
A fresh hosted native run is needed to obtain the retained continuation stage.

## Session-completion evidence and the broker boundary

Run 47749342348 on 782d7e36 finished with runtime-policy, native startup, reviewer
regressions and licence race/API-restart checks passed. Signup-loss, receipt
isolation and provisioner-pause cases completed. Email/password-proof loss still
returned password POST 503 / zitadel_unavailable. Both used-link continuations
read their bound auth request successfully (200), then failed the unchanged
no-alert assertion. The sanitized artifact is retained locally under
`/private/tmp/helivanta-native-47749342348-evidence`; no raw process logs are
uploaded. Overall native acceptance and cleanup remain incomplete.

The corrected case-time collector now proves the 503 log stage is `complete`,
not password-session creation. Its cause remained unclassified. Source inspection
found an existing structured `identity owner read unavailable` broker warning
with fixed purpose/stage/status/transport flags, which the old textual lookup
classifier ignored. A regression first returned no such projection; the new
projection emits only known purpose/stage and fixed cause categories. This does
not establish which broker failure caused the earlier run or relax any read.

Failure-time UI diagnostics now retain only at most eight fixed alert areas and
allowlisted message categories; unavailable/truncated capture is explicit. Raw
alert text is bounded before classification and never emitted. Unknown messages
remain unclassified. Poisoned areas, codes, extra text and unavailable-but-filled
payloads are rejected by the public evidence projection. Existing assertions,
MFA and authorization remain unchanged.

Each observed case records its start in memory. Case diagnostics pass that UTC
window to read-only Docker logs; only known cases and canonical timestamps up to
one hour old are accepted. No-case final diagnostics retain their existing full
tail behavior. The fake-CLI test verifies --since on every log read and fixed
broker projection, while container discovery still binds the isolated checkout
and daemon. This prevents previous cases' errors being mistaken for the current
case. Credentials, private logs and response bodies remain withheld.

All 93 applicable pure/fake-runtime tests in 18 files pass. E2E no-emit typecheck,
scoped ESLint, Prettier, diff and seven-test Playwright discovery pass. Real
compose/runtime validation remains hosted; no local app, browser, Go build/test,
database or container runtime was started. A fresh hosted native run is pending.

## Native run 47755598526 on b708a054

Reviewer journeys and the licence concurrency/API-restart checks passed. Signup
loss, receipt isolation and provisioner pause completed. Email-proof and
password-proof response loss failed ordinary password admission with 503
`zitadel_unavailable`. Their independent case-window API logs identify the
identity-owner status projection returning HTTP 404 during native completion.
This is no longer evidence of failed password verification or a transport outage.
The identity owner fails closed; no MFA, admission or scope check is bypassed.
The precise rejected enrollment condition remains unverified.

Both used-link cases completed their original workspace and received 200 from
the bound continuation request, then failed the zero-alert assertion with only
an empty alert in the sanitized capture. The installed Next.js app-router
announcer source creates an empty `role="alert"` with ID
`__next-route-announcer__` on first load. The continuation assertion now excludes
only that exact framework announcer and continues to refuse all application
alerts. This is a one-line test correction using observed hosted failure and
installed framework evidence; no synthetic red was added. Native revalidation
remains pending. Cleanup is still reported incomplete; successful restore and
teardown steps alone do not change that artifact result.

## Identity scope investigation after b708a054

The pinned owner module is 5d42f58382dc. Its private credential projection enters
`customerIdentityScope`, which requires an active Helivanta-created organization,
active product, unrevoked enrollment and current native organization proof before
reading credential/MFA state. It returns 404 at a rejected scope, and current
logging emits detailed phases only for unavailable errors. The artifact proves a
404; it does not identify which scope condition was rejected.

Onboarding-service PR #41/commit 62bc041 explicitly restored strict tenant-owned
projection checks after an unaccepted legacy compatibility expansion. Its accepted
fresh-tenant requirement (Helivanta #1677) must be preserved. The native flow uses
a fresh synthetic signup, not a migrated legacy tenant. Do not use an unenrolled
projection fallback or weaken MFA to make the response-loss cases pass.

The owner local-runtime prerequisites remain in onboarding-service draft PRs
#71, #72 and #75; the pinned module is two commits newer than #75's current head.
No external owner code was changed in this investigation. The initial isolated owner comparison worktree at
`/private/tmp/onboarding-signup-status` started at main revision 850dd65; subsequent
work on the diagnostic branch is recorded below. Current
native revalidation is run 47760260700 on 734acc1f, still live when recorded.

## Scope-denial diagnostic and fixture-stack consolidation

Onboarding-service #75 and #72 are merged into parent #71 at e8467807 and bb4b84f8.
The reviewed changes wire the existing native Staff adapter only in explicit
fixture modes, admit four private recipient actions under workload verification,
confine contacts to TEST/@helivanta.invalid and keep invitation links at the
validated local origin. Parent #71 remains draft; these merges do not establish
full signup acceptance or production rollout.

Owner diagnostic PR #76 is based on that consolidated parent. Hosted RED
47763406933 on d07c205 failed only the new fixed-phase scope-denial assertion.
Fixture contracts, signupmail/other API packages, secret scan and container
checks passed. Implementation 6bd80dc retains unavailable errors and records
not-found scope refusals using only fixed phase and elapsed time at info level.
It adds no tenant, subject, error text, credential or response payload and does
not change any scope/admission decision. Green run 47764385054 remains pending.

The consumer is pinned to 6bd80dc with module-tool-generated checksums. Its
case-window collector publishes only four existing rejected scope phases in
`identityScopeDenials`; unknown/poisoned phases and private extra fields are
withheld. All 94 pure/fake-runtime tests pass. The local batch initially included
the hosted-only Compose configuration suite, which failed because Docker is
unavailable; it was not reported as a pass and remains hosted-only. No application,
Go compilation/test, database or container runtime was started locally.
The current native run is still 47760260700 on 734acc1f; a new exact-pin run must
observe the actual rejection before any signup fix is chosen.

## Native run 47760260700 and next proof-progress regression

Run 47760260700 on 734acc1f completed with reviewer/licence concurrency/restart
checks passed and signup recovery failed. Signup loss, receipt isolation and
provisioner pause completed. Both proof-response-loss cases still returned 503
at ordinary password admission. Both used-link cases still failed after their
original workspace completed and bound continuation returned 200. Cleanup remains
incomplete in the artifact despite the separate restore/teardown steps.

The used-link tests also create a second unproved browser. Its spent-link error
assertions still selected all alerts, including Next.js's empty route announcer;
the earlier correction applied only to the original owner's continuation. The
same application-alert selector now applies to both contexts, excluding only
`__next-route-announcer__` and continuing to require the exact refusal message.
New allowlisted checkpoints distinguish verified owner continuation, the strict
400/signup_refused proof response and the rendered refusal alert. The collector
regression first rejected these unknown phases, then passed after explicit
classification. This does not claim the next native run is green or substitute
for the remaining original-owner/cross-browser permission checks.

Owner diagnostic GREEN 47764385054 on 6bd80dc passed all hosted checks; #76 is
merged into #71 at 964551ad. Real store regressions on branch
`fix/signup-proof-wake-20261207` / 68abfbf are running in 47765197186. Source
inspection found no retry wake-up when native proof/credential progress becomes
durable, and an older delivery lease can replace a more recent due time. The
regressions require immediate reconsideration while preserving active lease
exclusion and rejecting an old result after reassignment. No scheduling or
identity-scope implementation is changed by those tests yet.

## Proof-progress wake-up candidate — owner PR #77

Hosted RED 47765197186 on 68abfbf failed all intended cases against real
PostgreSQL: new email proof, password proof and credential configuration returned
no immediately due signup, and a delivery leased before proof postponed that
progress. Other API packages, fixture contracts, mail and container checks passed.

Implementation e681963 brings only new durable proof/credential progress due
immediately in the same owner write. It retains any active lease; finishing that
lease compares its captured proof flags with current flags and preserves a newer
wake-up. Existing lease/state fences and retry budgets remain. A regression also
requires unchanged repeated proof to preserve backoff. These are scheduling
changes, not authority, native policy or enrollment changes; no migration is added.
Green run 47766186832 remains pending. PR #77 is draft on parent #71.

The Helivanta consumer now pins e681963 with module-tool-generated checksums.
All 95 pure/fake-runtime tests pass; affected E2E no-emit typecheck, scoped lint,
formatting and seven-case discovery passed after the spent-link checkpoint change.
Native run 47764803546 on 868ea9e5 remains active and uses the diagnostic-only
owner pin. The next queued native run must verify the exact functional pin and
both original/unproved-browser spent-link assertions. No signup case is promoted
to passing from these store tests, and no production rollout is claimed.

## Diagnostic 868ea9e5 completed; functional wakeup candidate now running

[47764803546](https://github.com/tesserix/helivanta/actions/runs/47764803546)
completed with runtime policy, reviewer journeys and licence race/restart passing,
and native signup recovery failing. Artifact downloaded privately to
`/private/tmp/helivanta-native-47764803546-evidence`.

The per-case `email_proof_loss` and `password_proof_loss` diagnostics now identify
`identity-owner.identityScopeDenials:["scope_organization_record"]`, alongside
API `identityProjectionFailures` purpose/status with `http_404`. The ordinary
password responses remain 503 `zitadel_unavailable`. This narrows the refused
scope to the organization record; it does not authorize bypassing that check or
prove why the record was unavailable. No subject, token or tenant value is
included in this diagnostic summary.

The original signup-loss/receipt-isolation/provisioner-pause recovery cases still
complete. Spent-email/password original owner continuations reach dashboard,
verified scope, saved profile/outlet and bound GET 200 before the second-browser
assertion fails. This run predates the centralized application-alert selector and
new spent-proof checkpoints in 1746d363. Cleanup remains recorded `incomplete`.

The queued functional wakeup/alert candidate
[47766462999](https://github.com/tesserix/helivanta/actions/runs/47766462999)
on 3414d5bb has now begun building its native runtime. Do not replace it with an
unrelated main-branch push or infer acceptance before inspecting its evidence.

## Functional wakeup run 3414d5bb: progress through ordinary MFA

[47766462999](https://github.com/tesserix/helivanta/actions/runs/47766462999)
completed with runtime policy, both native reviewer journeys and licence
race/API-restart checks passing, but overall signup recovery failing. Evidence
was retrieved privately into `/private/tmp/helivanta-native-47766462999-evidence`.

Both lost-email-proof and lost-password-proof cases now have ordinary password
admission HTTP 200, personal MFA setup/enrollment and dashboard checkpoints. The
previous 503 identity-projection failure and `scope_organization_record` denial
are absent from their per-case diagnostics. The durable provisioning wakeup fix
has made observable native progress; this does not establish full recovery.
Both cases subsequently fail before `scope_verified`, with no recorded HTTP
failure or application alert. The existing shared assertion reads permissions
and workspace context through Playwright's API request context, whose reads
were not covered by the page-response listener. The exact failed scope field or
read status remains unknown; do not infer an authorization workaround.

Signup response loss, private receipt isolation and provisioner pause complete
without a failure checkpoint. Both spent-link cases now reach
`owner_continuation_verified`, `spent_proof_response_refused` and
`spent_proof_alert_verified` without a subsequent failure checkpoint; their
remaining isolation assertions also ran before the afterEach failure recorder.
The suite still fails on the two lost-proof cases, and cleanup remains recorded
`incomplete`. No full native acceptance or owner-parent PR readiness is claimed.

### Next bounded diagnostic slice

Keep the strict original account and exact workspace-object assertions. Add
fixed checkpoints after permission status, tenant and subject verification and
after workspace status/kind/tenant/subject verification. Explicitly classify the
two direct scope GET responses using status and existing fixed error categories.
Do not publish response bodies, names, tenant/subject values, credentials or MFA
material. Unknown phases, extra fields, wrong methods and private error strings
are withheld by the existing allowlist collector.

The two collector regressions first fail before allowlisting these facts
(`/private/tmp/native-workspace-scope-diagnostic-red.log`). All 97 pure/fake-runtime
tests across 18 files then pass, including the privacy/poisoning regressions
(`/private/tmp/native-workspace-scope-pure-tests.log`). E2E `tsc --noEmit`, scoped
E2E ESLint, Node parser checks, Prettier, the current Staff source inventory check
and seven-case Playwright discovery pass. The root `pnpm exec eslint` attempt is
unavailable for script files; those scripts instead received Node parser,
Prettier and meaningful collector tests. No local runtime/browser/Go build was
started, and no application authorization, retry policy or deadline changes.

## Native workspace-context failure isolated at 119883a5

Hosted run [47776365155](https://github.com/tesserix/helivanta/actions/runs/47776365155)
completed with signup recovery failing. Both existing reviewer journeys and the
licence race/restart checks passed. The public allowlisted evidence was downloaded
to `/private/tmp/helivanta-native-47776365155-evidence` for inspection.

Both `email_proof_loss` and `password_proof_loss` passed ordinary password
admission, native MFA enrollment and dashboard navigation. Their direct
`GET /iam/me/permissions` returned 200 and verified the exact original tenant and
subject. The following `GET /workforce/workspace-context` returned 503; neither
case reached `workspace_context_received`. This is an actual failed HTTP read,
not a tenant/subject assertion mismatch. Its error category remained
`unclassified` in the closed diagnostic allowlist.

The other five signup cases passed the workspace read with 200 and completed
scope verification, business profile and outlet setup. The spent-link cases also
verified the original continuation, refused spent proof and exact alert. Cleanup
remains `incomplete`; this run does not establish full signup recovery.

Source inspection narrows the next investigation: `workspaceContext` requires
exactly one initialized Workforce registration and its attributable onboarding
audit. It fails closed for missing/ambiguous registration or a database failure.
The external onboarding owner initializes Pharmacy and Workforce asynchronously
only after the identity claim is ready. The ordinary lost-proof flow can enter
sign-in without waiting on the private ready receipt used by the normal signup
flow. Whether the observed 503 is transient admission timing or failed owner
initialization is not yet proved. Do not infer pharmacy kind from IAM membership,
weaken registration/audit authority, add unconditional retries or relax the
original assertions. Establish the actual initialization outcome and prove the
correct pending/recovery behavior before changing admission.

Read-only production discovery used account `unidevidp@gmail.com`, project
`tesseracthub-480811`, context
`gke_tesseracthub-480811_asia-south1_tesseract-prod-in-gke`, namespace `helivanta`.
API, Global API and Shell still run `354f74ea` with 2/2 ready replicas. Repository
visibility is PUBLIC. Release 47750025073 remains waiting; no production migration,
rollout or release-availability mutation followed from these observations.

### Bounded read-only initialization observation

The next native diagnostic retains the original immediate workspace-context
assertion. Only after an actual503, it records the same allowlisted GET status
for up to30 seconds, stopping at200. Each read is bounded to5 seconds; no private
body, identifier, proof or session value enters the evidence. The original503
still fails even if a later read succeeds. This is observation of whether
initialization eventually completes, not a product retry, a weakened assertion
or completed recovery. It distinguishes a pending initialization race from a
persistent owner failure before changing production admission or UI behavior.

## Delayed initialization proved; bounded readiness consumer

Run [47784480147](https://github.com/tesserix/helivanta/actions/runs/47784480147)
on3c862699 completed with the original two scope assertions still failing. Both
lost-proof cases recorded workspace-context200 during the bounded observation,
while neither reached `workspace_context_received` after the retained original
assertion. The collector keeps the latest response for a stage, so the final200
replaces its original503. The code only observes follow-up reads after503 and
still asserts the original response. This proves eventual availability during
that window; it does not establish completed signup/outlet recovery. All five
other cases completed their owner/profile/outlet scopes, and both reviewer
journeys plus licence race/restart passed. Cleanup remains incomplete. The
allowlisted artifact is at `/private/tmp/helivanta-native-47784480147-evidence`.

The current change adds bounded read-only workspace readiness to the existing
SDK hook: only503 with exact `workspace_context_unavailable` is retried, up to
six additional attempts, five seconds each, delays1/2/4/8/8/8 seconds. Every
attempt retains the verified tenant/subject and account-transition cancellation.
No authentication, MFA, provider proof, IAM role/grant or server initialization
rule changes. Workforce remains the kind owner, anchored by its initial audited
registration. Unknown kinds are not inferred from permissions or signup data.
The organization access `ORG-*` separation and fail-closed principles are
preserved; no open authority or clinical-policy decision is settled here.

The dashboard has a named checking state and a verified workspace overview.
Its business prompts/working-location controls mount only after a verified kind;
shared account tools keep the existing canonical navigation/release/permission
filter, including baseline security. Healthy background permission refresh must
not unmount the business tree: tests caught a mount/refetch loop in the first
loading-state implementation; the verified-kind gate fixes it. Tests also caught
an over-broad account-card suppression, so the original shared-tool policy is
preserved rather than a private list. The standard Panel component supplies the
checking surface, as required by the existing UI lint rule.

The native helper now waits for that real visible overview before making the
original immediate IAM/workspace HTTP, tenant, subject and kind assertions. All
of those assertions remain exact; no private receipt is recovered for the lost-
proof cases. A URL change alone is no longer treated as completed UI readiness.

The three new readiness regressions first failed against retry:false. Local
verification then passed37 SDK/identity/permission cases,101 dashboard and
workspace/appointment cases and64 shell cases. Additional cases cover bounded
exhaustion,401/403/404 and unrelated503 refusal, mismatched200, old-tenant retry
cancellation and background unavailable-kind withholding. API/Shell/E2E no-emit
checks, scoped ESLint and the unchanged Staff inventory check passed (1405
surfaces,1239 unclassified; no runtime acceptance inferred). Pure unit/component
checks used isolated dependency links; no local app, browser, database, Go build
or container runtime was started. The subsequent full hosted native run remains
required before closing either lost-proof case or the external onboarding PR.

## Native recovery accepted on the readiness revision

[Native run 47795359899](https://github.com/tesserix/helivanta/actions/runs/47795359899)
on `f6a9dbb98eb84b6df9c4c569c76f521a05a4d0a7` passed. The allowlisted artifact
records reviewer regression, signup recovery and overall result as `passed`,
cleanup as `verified`, one runtime attempt and all four runtime services on the
exact candidate revision. The licence race returned one200 and one409, retained
the independent decision and recovered its original receipts after API restart.
Both existing reviewer journeys and all seven registered signup recovery/isolation
cases completed successfully; signup execution exited zero. Exact IAM, workspace,
original owner/profile/outlet assertions remain in place. The original two
lost-proof cases now wait for the actual visible verified workspace overview.

The actual job log was inspected: Go and Node caches restored successfully.
The public artifact is retained locally at
`/private/tmp/helivanta-native-47795359899-evidence`; private runtime logs, proof
values and credentials are not published. Onboarding parent PR71 has green owner
quality/contracts/container checks at25201fa88f01; its tree is identical to the
e6819635b2c3 owner revision used by this native run.

This closes the previously failing hosted native signup readiness acceptance.
Production rollout/migrations, licence/professional acceptance in each supported
operating model, licensed drug-source rights and the full Domains01/02 matrices
remain separate unfinished work. No production runtime or release flag changed.
