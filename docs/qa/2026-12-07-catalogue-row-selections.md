# Catalogue row-selection implementation evidence

Related #619/#2012; [design](../superpowers/specs/2026-12-07-catalogue-row-selections.md)
and [remaining implementation](../superpowers/plans/2026-12-07-catalogue-row-selections.md).
This is a candidate in development, not a completed importer or active API.

## Contract/SDK stage

The new canonical input generates Pharmacy Go/Zod proposal models and composes
Drug Master's existing canonical `CatalogueProduct` via qualified references;
there is no independently copied source payload. The SDK prepares `proposed`
row selections under an exact current account/outlet/batch/preview/row scope,
checks full source/version correspondence and retains uncertain outcomes for
explicit original receipt recovery/retry. No automatic write retry is added.

TDD evidence:

- Missing SDK module: `/private/tmp/catalogue-row-selections-sdk-red.log`.
- A swapped command with otherwise identical input initially recovered the wrong
  fake receipt: one intended failure/23 passing cases in
  `/private/tmp/catalogue-row-selection-command-binding-red.log`. Including the
  command ID in the request fingerprint closes that ambiguity.
- Reload could not reconstruct the original source/version intent using hashes
  alone: one intended failure/24 passing cases in
  `/private/tmp/catalogue-row-selection-reload-reference-red.log`. Retain only the
  four opaque source/preview version references and counters along with command
  identity and scope/input fingerprints. IDs are recovery references, not copied
  source contents or authority. This corrects the initial over-restrictive fixture
  that excluded even source IDs; reason, raw staged cells, source names and
  source contents remain withheld. Matching reason re-entry is still required.
- The current 25 selection SDK tests pass. They include wrong account/outlet/row,
  canonical source/DTO mismatch, unknown state/fields, original command/input
  binding, opaque references, reload re-entry and completed account transitions.
- Four affected SDK files pass 121 tests:
  `/private/tmp/catalogue-row-selections-api-suite.log`. API no-emit typecheck,
  scoped ESLint and generator checks passed at the first SDK stage; repeat after
  the final recovery-reference refinements and in hosted CI.

The strict Go JSON input tests deliberately precede their decoder implementation.
Their hosted RED is still pending; no local Go build/test ran. No server route,
migration or publication/stock effect exists in this candidate. New owner
persistence, current-source/preview fences, privacy/source review, UI, real
Global API and final hosted acceptance remain to implement. The new focused
workflow target separates SDK/static checks from the strict-input TDD step.

Native signup scope diagnosis continues independently on main revision 119883a5.
Neither this candidate nor the native diagnostic work closes Domains 01/02,
licensed-source rights/reviewer decisions or named production migration approval.

## Hosted strict-input red and green

Run [47780796917](https://github.com/tesserix/helivanta/actions/runs/47780796917)
on `2a817ede` passed all 121 SDK tests and static checks, and failed the Go
regressions as intended: missing/duplicate/unknown keys, client approval/source,
null/nil identities, unsafe versions, malformed text and reason normalization.
Actual logs are retained in
`/private/tmp/catalogue-row-selection-input-red-hosted.log`; the Go cache restored
successfully. The failure was input behavior, not cache restoration.

The custom decoder reuses the existing bounded, UTF-8-validating exact-object
parser, rejects invalid identity/version/reason values and only assigns a fully
valid input. Run
[47781513852](https://github.com/tesserix/helivanta/actions/runs/47781513852)
on `aa7bf207` passed the original unchanged strict-input tests with the race
detector, all 121 SDK tests, generator checks, API no-emit typecheck and scoped
ESLint. Actual logs were inspected and retained in
`/private/tmp/catalogue-row-selection-input-green-hosted.log` and
`/private/tmp/catalogue-row-selection-sdk-green-hosted.log`.

Local repeat used `pnpm --filter @helivanta/api type-check` successfully. The
initial `typecheck` spelling ran no check because that script does not exist;
that invocation is not evidence. No local Go build/test or runtime was started.

A first real owner regression now stages a private source/preview through the
existing GCS/scan/owner harness and requires a nullable selection head only for
the original actor, rejects foreign/reader/unscoped actors and requires audit
on the actual head read. Its separate hosted owner target precedes route or
persistence implementation. That next RED remains pending; no server route or
migration has been implemented or delivered to main.

Native run47776365155 isolated both remaining lost-proof failures to HTTP503
from workspace-context after valid original-account IAM admission. The detailed
findings are recorded on main at725e0c55. Full recovery remains unverified.

## Private owner head implementation in progress

Run47782316049 onb83f37d5 failed the real owner test at the intended assertion:
expected200 for an original actor's selection head, actual404. Existing source
upload, scan and preview setup had succeeded. The log is retained at
`/private/tmp/catalogue-row-selection-owner-red-hosted.log`.

Candidate227382e8 adds the private head handler and append-only migration0087.
The handler requires exact original preview/row actor and current outlet read
admission, queries retained state and audits even a nullable head. Migration0087
preserves predecessor operating/hospital seals, adds forced tenant/outlet/actor
RLS and append-only/source-lineage/row-version constraints. No PUT route or new
catalogue/stock effect is implemented yet. Migration0087 is a candidate and has
no production approval; keep it off main until the complete selection slice.

Run47783290677 on7fbb1a5e is the hosted head/migration acceptance attempt.
The hosted workflow runs the actual contractdocs generator and its check, then
exports the generated candidate reference artifacts for incorporation. Local
release generation emitted the new compiled binding; its check correctly refused
the stale unregenerated registry inventory. Do not hand-edit that inventory or
claim registry parity before applying the actual hosted outputs.

Candidatecac87117 adds the next proposal/replay regression with real Drug Master
staging and independent publication identities, using synthetic content only.
It requires recovery after withdrawal, changed-intent refusal and no catalogue
product/Pharmacy event. That new regression has not yet run. Full source/preview/
mapping fences, concurrency, audit rollback, history, Global API and UI acceptance
remain required before the slice is delivered.

Hazard/acceptance note: a retained source candidate could be mistaken for a
reviewed medicine or authorize a stockable item. The only supported receipt state
is `proposed`; the selection table is immutable and original-actor private; no
product/stock/event writer is invoked. Wrong-row, stale-source and audit-failure
cases must prove refusal at the real owner boundary. Qualified pharmacist review,
source rights and any later review/commit permission stay independently required.

## Owner proposal/recovery acceptance and history stage

Run47783290677 rejected migration0087 before any route assertion: PostgreSQL
reported22P02 because the JSON subtraction expression needed parentheses.
Candidate528848fa corrected the expression. Run47784339785 then passed the
private empty-head/audit test and failed proposal creation at the intended404
versus201 assertion, after real Drug Master publication and source staging.

Run [47785622312](https://github.com/tesserix/helivanta/actions/runs/47785622312)
on082a6b89 passed both owner tests with the race detector. It exercised real
Drug Master author/reviewer publication, retained proposals, original GET/PUT
recovery after recall, changed-command-content refusal, current-source refusal,
forced actor privacy on the head and no catalogue product or Pharmacy event.
Logs were inspected at `/private/tmp/catalogue-selection-proposal-green-attempt.log`;
the Go cache restored successfully. This is synthetic integration evidence,
not approved medicine content or production acceptance.

The handler rechecks current outlet/actor, preview/source generations, current
mapping authority and row version inside the source-held commit. A concurrent
accepted identical command can still be recovered if source resolution later
fails. No approval, product, stock or event writer is invoked. New migration0087
is append-only; rollback by dropping retained evidence is unsupported. Any future
production problem requires a separately authorized roll-forward/recovery plan.

Run47786663488 on5ac7f122 failed the added history assertion with404 instead
of200; head/proposal/replay had reached that stage successfully. The next
candidate adds audited actor-private history using the standard keyset route
(maximum20), including audit for empty reads. Additional real-owner coverage now
checks same/different-command races, audit failure/recovery, forced scope,
immutability and newer-preview refusal while preserving original receipts.
Those additional checks and preserved operating/hospital seals are still pending.
Contract references must be taken from the actual final hosted generator output;
UI, full Global API acceptance and the rest of Domain02 remain unfinished.

## Expanded owner green and browser recovery controller

Run [47787910913](https://github.com/tesserix/helivanta/actions/runs/47787910913)
on92e6ed5f passed all selection input/owner tests with the race detector, plus
actual `TestReorderScopeReplayConcurrencyAndHistory` and all eight stocktake
hospital integrity-drift cases. Logs at
`/private/tmp/catalogue-selection-owner-92e6ed5f-green.log` confirm test execution
and cache restoration. The run proved bounded private history, same-command
concurrency, competing next-version refusal, audit-failure disclosure denial and
write rollback, original recovery after audit restoration, forced scope,
immutable rows and newer-preview refusal preserving original receipts.

The actual generated reference artifact from that run was downloaded to
`/private/tmp/catalogue-selection-contracts-47787910913` and applied verbatim to
`docs/api/reference/`. The local release generator check now passes against the
registered routes/migration. All four selection API routes remain unreleased.

The new browser recovery controller retains the eight opaque reference fields
before transport, never reason/raw cells/source content. A refused-version wrapper
adds only a fixed local control state; the original reference remains unchanged.
It requires explicit current-source/preview checks before clearing that state.
Unknown outcomes, current-scope404, persistence/clear failure, malformed or changed
storage and late account/row results cannot start a replacement command.
SDK original-retry verification still checks the full normalized input hash.

The first hook suite failed because the module was absent. Its first implementation
then failed seven cases because a UUIDv4 was used where v7 is required; switching
to the existing Pharmacy ID generator corrected that behavior. A later original-
actor binding regression failed before the explicit preview/actor binding guard
was added. A separate fixture-constructor ordering mistake was corrected; it is
not product behavior. The final local run passed12 controller cases and31 adjacent
preview cases. The controller tests mock the verified SDK boundary; actual DTO,
intent-hash, transition and transport checks are covered separately by the SDK and
real hosted owner tests. All195 catalogue SDK tests passed after public exports;
API and Shell no-emit checks and scoped ESLint passed. No application or local Go
runtime/build was started. The named candidate/history UI and full Global API,
release lock and native importer acceptance are still pending.

## Hosted browser green and integrated main readiness

Run [47790506099](https://github.com/tesserix/helivanta/actions/runs/47790506099)
on616ef7a0 passed199 SDK/contract/account-scope cases and43 browser recovery/
preview cases, generator checks, API/Shell typechecks and scoped ESLint on hosted
Node24. Actual job146531303816 logs were inspected through the GitHub connector;
the Node cache restored successfully. No Go owner rerun was required for that
browser-only target.

Main readiness fixf6a9dbb9 was integrated into the candidate at7f7f7429 without
conflicts. The backend is byte-identical to the owner-tested92e6ed5f; local release
manifest parity still passes. The integrated local run passed219 SDK and65
selection/preview/dashboard cases. Staff inventory check correctly refuses the
changed module.go authority source basis from0087 registration; source re-review
and inventory regeneration remain pending. The remaining plan explicitly includes
Unicode reason validation parity before UI exposure, actual named proposal/
history controls, Global API and broader cutoffs.

Full native run
[47795359899](https://github.com/tesserix/helivanta/actions/runs/47795359899)
on mainf6a9dbb9 is active for the real delayed-initialization fix. Its runtime
policy passed; the native runtime was observed building. Do not duplicate it or
infer recovery completion while it is live. Production was not mutated. The
specific prior release782d7e3 with migrations0084/0085/0086 remains subject to the
outstanding named approval; it does not authorize candidate migration0087.

## Unicode parity and the retained-row proposal UI

The actual installed Zod minimum counts Unicode code points, not UTF-16 code
units. Hosted strict-input run
[47801009067](https://github.com/tesserix/helivanta/actions/runs/47801009067)
onb70025dc failed both short supplementary/accented reason cases as intended:
the custom Go decoder accepted fewer than five code points. The canonical Zod
schema also lacked the owner's300 UTF-8 byte bound, exposed by the SDK test.
The canonical input now declares that byte bound; its generated schema enforces
it before command retention. The custom owner decoder uses rune count for the
minimum and bytes for the maximum. Actual HTTP regressions cover short reasons,
normalized five-emoji input and the300-byte accented/supplementary boundaries.

Hosted web run
[47800086840](https://github.com/tesserix/helivanta/actions/runs/47800086840)
on8a79c0db passed the pre-UI SDK/controller/static checks. The earlier owner/input
attempts were cancelled by the workflow's shared ref concurrency group, not a
cache or assertion result. Focused targets now have independent concurrency keys;
this is a single configuration correction, validated by hosted dispatch rather
than an artificial unit test.

The new row panel deliberately searches named published packs through the
account-bound SDK. It shows composition, form, route, pack/unit, manufacturer,
barcode and source/licence/version provenance. Only an explicit reasoned command
records a proposed revision; original row concerns remain visible. Current read
authority and the original preview actor are required to mount private reads.
Edit permission loss removes new choices and retry writes while retaining original
receipt recovery. Unknown commands survive reload through opaque references;
original retry uses retained coordinates even after the current head advances.
History is bounded and read-only, and stale source revisions cannot start a new
proposal. Every new panel and API remains explicitly unreleased.

Local tests first failed for the absent SDK search and component/row mount. A
realistic exact-permission fixture then caught the wrong permission name; the UI
now uses existing `pharmacy.catalogue.write`. A mismatched preview-coordinate
regression also failed before the mount guard was added. The actual shared leave
guard holds draft refresh; unknown references never retain reason or pack names.
After correction,206 SDK/account cases and25 proposal/preview component cases
passed. The broader116-case UI suite passed before the final three extra proposal
regressions. API and Shell no-emit checks, scoped ESLint and14 release-contract
tests passed; repeat focused hosted checks on this UI revision. No local app, Go
compilation, database, browser or container runtime was used.

Global API acceptance, final owner/HTTP checks, populated upgrade and current-duty/
mapping/publication cutoffs, actual contract artifacts and Staff source inventory
review remain before main delivery.0087 has no production migration approval.
The full importer, licensed-source rights and qualified acceptance remain open.

## Routed owner acceptance and database reason regression

[47802577780](https://github.com/tesserix/helivanta/actions/runs/47802577780)
on2541132b passed strict input, real owner race/audit/immutable/preview/source
recovery checks, Unicode HTTP boundaries and the prior Reorder/eight hospital-seal
cases. [47802583741](https://github.com/tesserix/helivanta/actions/runs/47802583741)
on the same revision passed206 SDK/account tests,53 browser/controller/preview
tests, generator checks, API/Shell no-emit checks and scoped ESLint. Actual logs
were inspected; caches restored. Main's native acceptance record is integrated
at9cf5b18a without changing those UI/server bytes.

The new real Global API acceptance passed in
[47803240616](https://github.com/tesserix/helivanta/actions/runs/47803240616)
ondca8167d: expected-account refusal before effect, original proposal/read/replay,
foreign actor/tenant denial, three private revisions across two cursor pages,
malformed cursor refusal and original recovery after canonical source withdrawal.
The same run failed the new real SQL Unicode regression as intended: an insert
with a complete five-emoji reason passed its control transaction, while three
emojis incorrectly passed the minimum byte check. The candidate0087 constraint
now requires five characters and at most300 UTF-8 bytes.0087 remains unapplied
in production; no previously released migration was rewritten.

The two existing reviewed module.go pins were rechecked: that file only embeds
the new SQL and appends0087, leaving Routes, Permissions and their authority
unchanged. Four new proposal/read/history surfaces received explicit source
review against actual handler/transaction/RLS/publication guards, with runtime
and production obligations retained. Generated inventory/check now pass with
1409 surfaces and1239 unclassified;15 inventory tests pass. This source review
does not grant operating duty or licensed/qualified review authority.

The next hosted revision also adds actual populated predecessor-to0087 upgrade,
editor-loss/read-revocation recovery and mapping-retirement admission checks,
plus scoped owner lint and architecture checks. Those are not yet accepted.

## Main delivery and broader architecture follow-up

Per the user's direct-main/monitor-afterwards instruction,cb24032f was pushed
to main while remaining hosted checks ran. APIs and panel remain unreleased;
no production rollout/migration followed.

[47804307730](https://github.com/tesserix/helivanta/actions/runs/47804307730)
on that exact revision passed the complete focused owner suite, including routed
Global API flow, Unicode input/HTTP/SQL, populated0086-to0087 upgrade with retained
source/preview bytes, current Editor loss/read revocation, mapping retirement,
audit rollback, immutable/RLS, race and original receipt recovery. Reorder and
all eight hospital drift cases passed; scoped golangci-lint reported zero issues.

The newly broadened architecture job then correctly failed: the Pharmacy external
test package directly imported Drug Master for real synthetic publication, and
the singleton original receipt/nullable head were missing explicit singleton
registration reasons. Cross-owner fixture setup/publication now lives in the
existing shared `internal/testutil` support package, following its existing
cross-owner claim-fixture pattern. It still uses the real Drug Master module and
independent staging/approval database roles. No production module now imports
another owner, and no fake catalogue was substituted. The two singleton GETs are
explicitly described alongside existing singleton registrations; their collection
history remains a20-row cursor route, proved by actual two-page routed acceptance.
No architecture assertion was removed or relaxed. Repeat hosted architecture
and owner acceptance on the correction before reporting the run green.

## Exact main acceptance and approved production deployment

Run47805538149 on22912881 passed the original focused owner assertions, the
new populated upgrade/cutoff/Global API/Unicode checks, all architecture tests and
scoped lint. Logs were inspected. The actual generated contract artifact was
applied verbatim, including the corrected0087 SQL checksum; regenerated inventory
parity passes1409/1239. This supersedes earlier pending/review-needed statements
for this bounded proposal slice, not the full importer.

The user explicitly approved release22912881 and migrations0084–0087. Signed
[release47805700769](https://github.com/tesserix/helivanta/actions/runs/47805700769)
completed; the migration job applied them, and Kargo became Ready/Healthy/Verified
at11:12:21 UTC. All seven application deployments reached2/2 ready on approved
digests, with14/14 actual containers ready and zero restarts. See the
[release evidence](../deployment/releases/2026-12-07-catalogue-proposals.md).
Availability remains unreleased; no production proposal UI/API acceptance or
complete Domain02 acceptance is inferred.

## User-requested dedicated availability

After the22912881 rollout, the user explicitly requested release of the proposal
feature. The new capability/page exposes private preparation/proposals independently
of the broad Catalogue and Stock locks, with current permissions/grants unchanged.
It adds an exact original-row candidate read rather than rebinding the general
catalogue search. Original selection GETs become baseline recovery continuations.
The chart-owned definition still starts disabled; its actual Console enable and
subsequent application acceptance remain pending until the new release is deployed.

Red evidence: the new canonical eligibility test failed with an absent capability;
the SDK still used the broad catalogue search; all three new workspace cases
failed before the dedicated view existed. Hosted
[47809868133](https://github.com/tesserix/helivanta/actions/runs/47809868133)
on9424de59 reproduced missing row lookup (expected200, actual404); caches restored.
Local corrected checks pass15 release-contract cases,36 selection/account cases,
60 workspace cases,75 affected preparation/proposal component cases and58 navigation
cases. The nav tests caught a duplicate catalogue icon; it now has its own proposal
icon, and existing explicit navigation expectations include the new entry. A history
fixture now models the dedicated flag, so it proves broad Catalogue is unnecessary.
All behavioral assertions remain, including original concerns, account/cursor bounds,
read-only controls, dark feature state and absence of product/stock queries.

Shell/API no-emit and scoped lint passed before final hosted generation. The new
route requires actual hosted contract artifacts before final generator/inventory
parity. New Go checks exercise actual GrowthBook dependency evaluation without
releasing broad Catalogue/Stock, and baseline original-read bindings. Current read
revocation and audit-failure regressions now include candidate lookup. No local
Go compilation, application, database, browser runtime or container validation ran.
The production Console was reached through native browser fallback; the connector
attachment error no longer blocks that audited operator step.

## Dedicated availability released

The pending activation above completed on signed526cf34a through
[Release47815086210](https://github.com/tesserix/helivanta/actions/runs/47815086210).
Kargo verified at12:05:36 UTC; all seven deployments reached2/2 ready with exact
approved image IDs and zero restarts. GitOps PR1791 delivered matching policy
`2026-12-07.pharmacy-catalogue-proposals.v1`; the12:05 catalogue job created the
new definition disabled while preserving27 existing definitions.

Audited Console command `cd8032aa-87ea-4066-9a55-40c2cff89fac` enabled only the
proposal capability. Refresh confirmed **Available**. The live Test Pharmacy
owner/outlet session displayed its navigation, direct page, source-preparation
controls and successfully loaded empty source history. No live source/proposal
write was attempted. Full native journey, foreign-scope denial and independent
reader checks remain unexecuted in production.

Exact526cf34a hosted owner/lint47814951777 and web47814956891 passed. The latter
ran206 SDK/account and163 component/controller cases plus generators, no-emit
and scoped lint. Logs and restored caches were inspected. API full no-emit,
69 Shell/release-zone cases and22 dashboard cases also passed locally without
starting applications or Go compilation. See the
[release evidence](../deployment/releases/2026-12-07-catalogue-proposals.md)
for digests, command and deployment details. This supersedes earlier unavailable
statements for this bounded proposal feature, not full Domain02 acceptance.
