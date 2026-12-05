# Retail Domain 01 local acceptance — 2026-12-05

Scope: independent retail pharmacy organization and operating authority, epic
[#1989](https://github.com/tesserix/helivanta/issues/1989), acceptance matrix
[#2011](https://github.com/tesserix/helivanta/issues/2011). This is evidence for
bounded implementation slices. It is not full epic acceptance, professional
verification, an approved state policy, or production release authorization.

## Delivery sequence

| Order | Story / PR    | Delivered behavior                                                                                                      | Remaining acceptance                                                                 |
| ----- | ------------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| 1     | #2037 / #2038 | Local launcher preserves Make-owned identity key for every Compose call                                                 | Hosted checks passed; native localhost signup/sign-in passed                         |
| 2     | #2034 / #2036 | Effective retained licence revocation blocks retail status/quote/sale under shared source locks                         | Hosted checks passed; PostgreSQL/race coverage passed                                |
| 3     | #1965 / #2039 | Sole-owner independent pharmacy/supplier proposes another person's provisional Staff link, retaining independent review | Native recipient/MFA/link later passed; reviewer appointment review remains open                |
| 4     | #2035 / #2040 | Exact-outlet audited setup assessment through Global API, account-scoped SDK/UI                                         | No professional readiness grant; current hosted rerun pending                        |
| 5     | #1391 / #2041 | Fresh native owner licence image upload, scan release, byte download and self-review refusal                            | Native independent reviewer later passed; remaining hostile-file cases open |

PR #2039 is stacked on #2036; #2040 is stacked on #2039. The evidence follow-up
includes the independent #2038 local-runtime prerequisite and stacks on #2040.
These PRs have not been merged or deployed by this task.

## Registered native GitHub story stacks

These groups are registered in [GitHub Stacks](https://github.com/tesserix/helivanta/stacks),
not merely recorded as branch dependencies. GitHub requires at least two PRs per
native stack. Each current story has implementation plus a concrete acceptance /
test-evidence layer. Historical merged PRs stay linked on their original issues.

| Story                                            | Native stack | Ordered PRs   |
| ------------------------------------------------ | ------------ | ------------- |
| #2037 local runtime                              | #2046        | #2038 → #2045 |
| #2034 licence revocation                         | #2044        | #2036 → #2043 |
| #1965 independent Staff                          | #2048        | #2039 → #2047 |
| #2035 setup evidence / related domain acceptance | #2042        | #2040 → #2041 |

The story issue and both PRs link the native stack. #2041 also supplies the
cross-story #2011 acceptance report and #1391 private-file evidence; it does not
replace those existing acceptance owners. No PR was merged to register stacks.
Cross-story prerequisites remain licence → Staff → setup; the runtime story is
independent. After an upstream story lands, verify/retarget the next stack's base
to main before merging it. Current feature-branch bases preserve incremental
review; native stack membership does not remove these prerequisites.

## Environment and source

Local validation is expressly authorized by the user. The isolated Podman VM
`helivanta-local-qa` runs synthetic identity/email, application PostgreSQL, OpenFGA,
Global API, actual product handlers and the web app. Node 24.11.1 is used.
Only `.invalid` contacts and labelled TEST records are created. No production
contacts, patient records, passwords, tokens or private local artifacts belong in
this report or Git.

The completed native baseline ran against `00252276` with #2038's identical local
launcher overlay (`06b59dac`). The subsequent architecture fix is `95bc4773`.
The application revision is distinct from test-only changes in this PR.

Local attachments use the repository's explicit dev-only provider: real Temporal,
GCS emulator, a bounded synthetic scanner, and the actual restricted Pharmacy
worker. This validates application integration and retained bytes. It does not
validate production malware signatures, cloud retention or licensed authority.
The provider temporarily enables only its local restricted worker login and
restores `NOLOGIN`/null password on shutdown. Retained QA records and audits are
not deleted. The evidence runner restores the normal application topology.

## Executed checks

- `pnpm exec playwright test --config e2e/playwright.local-qa.config.ts`:
  **2 passed (2.0m)**. Fresh native signup/email verification/MFA; complete business
  profile, named outlet, explicit owner outlet grant; readiness 404 before grant,
  exact current account/outlet and business version after grant, no contact
  disclosure, stale expected tenant 409, visible professional unknown, logout
  with session denial, personal native login and retained setup.
- `go test -race ./internal/bootstrap -run '^(TestSoleOwnerIndependentEmployerLinkRetainsProvisionalReview|TestProvisionalLink)' -count=1`:
  **passed** with real PostgreSQL/Workforce/IAM/OpenFGA. Extra employer/hospital/
  owner topology stays pending; replay, changed intent, independent rejection,
  review notice and inaccessible scope covered. Separate notice-failure rollback
  test **passed (17s)**.
- Licence acceptance/race suite: **passed (34.253s)**; effective revocation denies
  status, quote and new sale without changing stock; another eligible licence
  still qualifies; source lock and history preserved.
- Readiness PostgreSQL/race tests, affected SDK/UI suites, scoped typechecks,
  lint/format, Go vet and generators: **passed** in #2040. Canonical contractdocs
  generation/check and source-review inventory check passed. No source-review
  inventory entry was treated as business acceptance.
- `node --test scripts/lib/local-master-key.test.mjs scripts/local-compose.test.mjs`:
  **8 passed**. The master key is neither duplicated nor printed.
- `go test ./internal/archtest -run '^TestEveryCollectionGETIsPaginated$' -count=1`:
  reproduced missing assessment registration, then **passed** with the documented
  bound (exactly three checks, at most three next steps).
- `go test ./internal/archtest -count=1` with task Podman socket configured:
  **passed (38.216s)**. Initial broad attempt omitted `DOCKER_HOST` and could not
  start its PostgreSQL/OpenFGA fixtures; that attempt did not pass.

The full affected Staff compound test uses the repository's existing 35-minute
budget: `go test -race -v -failfast -timeout 35m ./internal/globalapi -run
'^TestPreEmploymentPersonReviewPreservesInactiveJoiner$' -count=1`.
**Passed (1175.074s)** against the corrected historical fixture. A prior default 10-minute run timed out; an
isolated child selection lacked shared preceding setup and returned 403. Neither
attempt was counted as passing acceptance. Historical fixture corrections in
`cd3b4481` preserve production migrations and original assertions.

The subsequent Staff compatibility fix `e02e2ec6` restores the established 409
conflict for maker/target self-review before mutable membership lookup; the
transactional denial remains. CI and a local regression reproduced 403 instead of 409. The unchanged supplier recovery test passed with race detector (17.437s),
and both provisional employer cases passed (30.138s). Go vet, re-reviewed source
pins/inventory and 15 inventory tool tests passed. A prior local attempt lost its
PostgreSQL connection when the task VM stopped and was not counted as a pass.

## Current hosted limitation

The e02e2ec6 Staff revision's `capacity-regressions` job failed
`TestStocktakeCapacityAt10000Buckets`: a 500-adjustment approval returned 500 at
its existing 10-second database deadline. The actual logs show active
stocktake-difference/lock statements; no cache defect is inferred. Pharmacy
source files in that revision are identical to #2036, whose capacity checks
passed. The failure is retained. GitHub initially refused workflow/job retry while
the sibling capacity job was running. Once it completed, the failed job retry was
accepted and is running. No timeout/assertion/dependency/cache was changed.
Current hosted checks are not declared all green.

The exact isolated local replay on Staff source `e02e2ec6` **passed (180.286s)**:
`HELIVANTA_STOCKTAKE_CAPACITY=1 go test -v -count=1 -timeout=15m
./internal/modules/pharmacy -run '^TestStocktakeCapacityAt10000Buckets$'`.
The task Podman provider and disposable PostgreSQL/NATS were used. It created
10,000 stocked batches through normal APIs (141.95s), started the snapshot in
1.16s, paged 100 pages at p99 15.19ms, submitted in 48.39ms and posted 500
adjustments in 1.125s with HTTP 200. Existing receipt/replay and conservation
assertions remained intact. The original hosted failure is retained; one local
pass is not a hosted retry result.

## Final two-owner native file result

`node scripts/local-retail-evidence.mjs`: **1 passed (3.5m)**. Application image
remains `00252276` with #2038 launcher; test checkout base `76915e15` plus the
final E2E changes published in #2041. Tested `retail-evidence.spec.ts` SHA-256:
`e95a214ad89d98806dd5fdd672cfaf59673abefdcabd7e49e9f73245e01aff00`.

Two separate retail tenants are created through real signup, verification email,
password/MFA and explicit outlet access. The first owner uploads, scans and
byte-verifies the retained image, cannot self-review (409 `four_eyes`), and
receives blocked retail licence / unknown professional authority. The second
fresh owner receives 404 for both foreign evidence listing and content, with no
filename disclosure. Forged expected-account headers still receive 404: these
legacy file handlers use the verified principal, exact outlet grant and tenant
RLS, and client assertions cannot supply authority. Readiness separately checks
stale expected-account assertions with 409.

The initial cross-tenant extension omitted its browser fixture binding (caught
by TypeScript); that test error was fixed before the final run. A subsequent
attempt expected 409 for a foreign file with forged account assertions but got
the existing hidden-resource 404. Source inspection confirmed the file handler
uses principal/outlet authorization and RLS; the assertion now requires that
exact 404 and absent filename. No permission or server denial was changed.
Neither failed attempt was counted as a passing complete run.

The runner restored normal Compose services. A direct read-only catalog query
confirmed the restricted evidence worker has `rolcanlogin=false` and its password
removed. The normal localhost login returned its expected 302. Private runtime
logs remain ignored. Original checkout's unrelated files were preserved.

## Earlier native file result

`node scripts/local-retail-evidence.mjs` against application `00252276` and test
revision `3a8b5a24`: **1 passed (1.8m)**. Fresh native signup/email/MFA/outlet grant,
licence declaration (201), real binary upload (202), clean scan (available),
byte-identical download, internal object generations withheld, API owner self-review
409 `four_eyes`, unchanged null decision, retail licence blocked and professional
authority unknown. Normal Compose topology and restricted worker login restored.

The first draft run had a CommonJS/import.meta incompatibility, then an incorrect
200 expectation for the documented declaration 201. These were test errors and
were corrected. One later run failed before upload: after sign-out the Sign in
click stayed on the signed-out landing. This is retained as unresolved intermittent
behavior, not a passing file result. The fresh-owner file scenario is now separate
from the original retained logout/re-login scenario. A subsequent baseline attempt
could not reach localhost because the Podman VM had stopped; that attempt did not
pass **the restored-runtime baseline passed both tests (2.1m)** against the extracted helper in `3a8b5a24`. The prior pre-upload Sign in failure remains an observed intermittent issue; a passing rerun does not erase it.

## Reproducing native evidence

Start the normal localhost app with the repository local launcher and select
Node 24. Supply the task's Podman `DOCKER_HOST` and Compose wrapper if needed.
Run `node scripts/local-retail-evidence.mjs` from the checkout. It starts only the
existing evidence provider, enables its API/worker bridge, runs
`e2e/playwright.local-evidence.config.ts`, and restores normal Compose services.
Its provider, Compose and browser logs are kept under ignored local QA state.
Keep those files private; they may contain native identity diagnostics.

The baseline config remains independent of the optional evidence pipeline. The
separate evidence config requires it and never accepts fabricated successful
responses or silently skips an unavailable upload.

## Acceptance matrix mapping

| Cases        | Established local evidence                                                                                     | Still open                                                       |
| ------------ | -------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| RET01-01, 03 | Fresh independent native signup/email/MFA, pharmacy context, profile and named outlet persist through re-login | Released/live supported-model acceptance                         |
| RET01-06     | Actual IAM/Workforce/FGA sole-owner topology, notice/replay and independent rejection tests                    | Independent review of reviewer appointment and cutoff/recovery   |
| RET01-07, 08 | Fresh owner private upload/scan/download, exact bytes, owner self-review 409 and unchanged decision            | Remaining hostile-file cases and production-source acceptance     |
| RET01-12     | Effective revocation denies status/quote/new sale; source lock and stock/history preservation                  | Every remaining consumer, suspension and approved policy         |
| RET01-17     | Readiness audit refusal and Staff notice rollback; professional unknown                                        | Full source/scanner failure and consumer acceptance              |
| RET01-18, 19 | Account/scope/stale refresh refusal in SDK/UI plus native expected-tenant 409                                  | Complete release-switch and consequential-command coverage       |
| RET01-20     | Real supplier command/recovery and Staff activation concurrency tests                                          | Full domain command/reviewer/restart matrix                      |

These are case mappings, not checked-off end-to-end acceptance. RET01-02, 04, 05,
09–11, 13–15, 21 and 22 retain the prerequisites in #2011; do not infer a pass from
neighboring component or source tests.

## Open gates

- #1391: the local distinct-recipient/MFA, reviewed Staff link, byte disclosure
  and independent licence review journey is now recorded in the
  [reviewer journal](retail01/reviewer-20261205/README.md). The one-hour Staff
  reviewer appointment is provisional; temporary product/outlet grants were
  removed. Remaining hostile-file, production-source and cutoff gates stay open.
- #418 / #169: current professional source, qualified reviewed state/service
  policy, coverage, suspension/reinstatement and clinical consumer gates.
  Awaiting an approved policy and Indian state/UT. Unknown remains unknown;
  licence evidence and checklist never confer clinical or legal authority.
- Hospital criteria in the original epic/matrix remain open. Retail-first
  priority does not waive them or change their acceptance evidence.
- Live production onboarding, staff login, cross-tenant and audit acceptance,
  release capability approval and deployment remain separate from local fixtures.

Do not close the epic or mark the 22-case matrix complete on this evidence.
