# Retail Domain 01 local acceptance — 2026-12-05

Scope: independent retail pharmacy organization and operating authority, epic
[#1989](https://github.com/tesserix/helivanta/issues/1989), acceptance matrix
[#2011](https://github.com/tesserix/helivanta/issues/2011). This is evidence for
bounded implementation slices. It is not full epic acceptance, professional
verification, an approved state policy, or production release authorization.

## Delivery sequence

| Order | Story / PR                    | Delivered behavior                                                                                                      | Remaining acceptance                                                                        |
| ----- | ----------------------------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| 1     | #2037 / #2038                 | Local launcher preserves Make-owned identity key for every Compose call                                                 | Hosted checks passed; native localhost signup/sign-in passed                                |
| 2     | #2034 / #2036                 | Effective retained licence revocation blocks retail status/quote/sale under shared source locks                         | Hosted checks passed; PostgreSQL/race coverage passed                                       |
| 3     | #1965 / #2039                 | Sole-owner independent pharmacy/supplier proposes another person's provisional Staff link, retaining independent review | Native distinct-recipient invitation/MFA/link acceptance remains open                       |
| 4     | #2035 / #2040                 | Exact-outlet audited setup assessment through Global API, account-scoped SDK/UI                                         | No professional readiness grant; current hosted rerun pending                               |
| 5     | #1391 / follow-up evidence PR | Fresh native owner licence image upload, scan release, byte download and self-review refusal                            | Browser evidence pipeline validation in progress; distinct authorized reviewer remains open |

PR #2039 is stacked on #2036; #2040 is stacked on #2039. The evidence follow-up
includes the independent #2038 local-runtime prerequisite and stacks on #2040.
These PRs have not been merged or deployed by this task.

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

## Open gates

- #1391: separate independently authorized reviewer account, real invitation /
  recipient setup/MFA, reviewed source, file disclosure and independent licence
  review. Owner self-review is not a substitute.
- #418 / #169: current professional source, qualified reviewed state/service
  policy, coverage, suspension/reinstatement and clinical consumer gates.
  Awaiting an approved policy and Indian state/UT. Unknown remains unknown;
  licence evidence and checklist never confer clinical or legal authority.
- Hospital criteria in the original epic/matrix remain open. Retail-first
  priority does not waive them or change their acceptance evidence.
- Live production onboarding, staff login, cross-tenant and audit acceptance,
  release capability approval and deployment remain separate from local fixtures.

Do not close the epic or mark the 22-case matrix complete on this evidence.
