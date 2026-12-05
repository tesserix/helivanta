# Story #2059 — verified pharmacy Staff reviewer context

Workforce owns the account-bound initial workspace kind and authorized employer
projection; IAM owns membership, epochs, nonclinical appointments and current
source authority. The UI consumes existing governance/workspace/release contracts
through Global API. It adds no schema, route, migration, product role, release
value or professional policy. Supplier and hospital authorization stay server-owned.

The two product files had remained only in draft integration #2049. This delivery
extracts them and their regression tests into #2061, based on registry evidence
#2056. Verified pharmacy workspaces show Pharmacy Staff wording, pharmacy/workspace
review scopes and named employers, with no Hospital control or source calls.
A verified hospital workspace retains its supported explicit choices. The shared
form prefers Pharmacy when available; this presentation choice grants nothing.
Unknown/failed/switched context withholds controls. Empty/unavailable/paged source
states, immutable intent and membership epoch retain existing contracts.

## Commands and observed results

The old product code reproduced **10 failures /89 passes** across three component/
release files. The extracted source then passed **99/99 in10.80s**. Shell/E2E
TypeScript and scoped ESLint passed. The inventory check passed1382 surfaces,
1218 unclassified, without broadening classifications. Namespace/master-key
helpers passed4/4. See [validation-results.json](validation-results.json).

The entire shell/API package source is byte-identical to the already-built local
integration3551cd34. The running shell is b0f4fec2, API/Global03ae1830 and identity
a9a377b7. API source differs from this proposed branch only in Go dependency files;
this is acceptance on that actual tuple, not a claim of another deployed API build.
Current-head hosted builds and required checks remain merge gates.

From the authorized rootless Podman localhost environment, with private retained
synthetic owner/reviewer/target fixtures:

```sh
LOCAL_RUNTIME_UID=0 LOCAL_RUNTIME_GID=0 \
HELIVANTA_LOCAL_QA_EVIDENCE_CONFIG=e2e/playwright.local-reviewer.config.ts \
HELIVANTA_LOCAL_QA_FRESH_EVIDENCE=1 node scripts/local-retail-evidence.mjs
```

The existing private PATH/DOCKER_HOST select the task's rootless local daemon.
Mapped runtime IDs0 are required for this VM's existing private bind mounts; this
changes no product role or production container policy. Other environments must
use their own authorized runtime IDs. No Colima or production service is used.

Final native result: **2 passed /34.1s, zero retries**, runner exit0. It verifies
current personal password/MFA sign-in, pharmacy-specific form/source, bounded
provisional appointment, exact-scope refusals, original independent Staff receipt
replay, maker denial and changed-intent conflict, plus fresh licence image upload,
real private worker/generation flow, exact-byte download, independent approval,
duplicate review409, current professional authority unknown, and scope/role cleanup.
The shared seeded hospital-kind workspace also prefers Pharmacy without submitting
an appointment or changing its verified kind.

The existing native accounts and completed setup were reused; this repeat does not
claim fresh third-person creation. An old09:38UTC grant remains retained; a new
explicit one-hour provisional pharmacy appointment expires14:18UTC. It is not
independently approved governance or licence/professional authority. Temporary
Pharmacy product roles and exact outlet grants used only for licence QA were
removed through owner APIs. Completed QA declarations and decisions retain history.

## Failures, corrections and recovery

[Chronological steps](steps.json) retain earlier failures and later observations.

1. Native first run:1 failed/1 passed. The harness mistook an immutable appointment
   receipt for current authority after its actual expiry. An owner read confirmed
   expiry09:38UTC. Preserve that reference and create a new explicit bounded UI
   appointment; never alter or reactivate the old grant.
2. Native second:1 failed/1 passed. Original approval receipt version3 was correctly
   stable while later lifecycle work had advanced the current link to4. The harness
   now asserts the historical receipt and current snapshot separately. Historical
   replay must leave the whole current link unchanged; a fresh decision advances once.
3. Native third:0 tests executed. A duplicate variable in the harness edit caused
   a parse failure. It was renamed and TypeScript passed before the next run.
4. Native fourth:1 failed/1 passed. The real download returned503 with temporary
   evidence storage off. This was fail-closed unavailability, not missing bytes
   disguised as success. The explicit fresh evidence cycle retains old declaration
   references and creates a new labelled TEST declaration/upload under the fixture.
5. First fixture runner: browser never started. Its noncanonical shared-worktree
   path failed namespace selection, and broad dependency recreation with the host
   UID broke helper bind mounts. Recovery restored the local stack; the runner now
   resolves the workspace, honors explicit runtime IDs and uses app-only --no-deps.
   This runner correction is also delivered in its owning evidence PR #2041.
6. Second fixture run:1 failed/1 passed,53.0s. Upload, scan, exact bytes and approval
   succeeded. A screenshot assertion counted a hidden pending label inside another
   collapsed declaration. It now scopes the selected declaration and additionally
   asserts that its clean evidence is visible; no business assertion was removed.
7. Third fixture run:2 passed34.1s, exit0. Normal services restored; fixture stopped.
   The default evidence-runner regression also passed separately:1 native case3.4m,
   two fresh retail owners, exact bytes, maker refusal and foreign isolation. Direct
   local inspection confirmed the restricted worker NOLOGIN and password cleared.

Synthetic scanner/GCS/Temporal infrastructure is not production integration or
signature-coverage proof. Temporary emulator bytes are ephemeral; this record does
not claim old fixture bytes survive its teardown. No real password/MFA reset or
production action was performed. Whole-domain personas, all consumers, qualified
professional policy, hospital-native coverage and wider accessibility remain open.

## Visually reviewed screenshots

- [Retained creation receipt and separate membership history](screenshots/02-retained-account-creation-receipt.png)
- [Personal native sign-in before temporary licence authority](screenshots/05-personal-login-without-licence-authority.png)
- [Bounded provisional pharmacy appointment](screenshots/06-bounded-provisional-reviewer-appointment.png)
- [Current Staff link and retained history](screenshots/07-retained-Staff-link-and-history.png)
- [Current fresh independent licence evidence/review](screenshots/08-current-independent-licence-review.png)
- [Pharmacy workspace form and named employer](screenshots/09-pharmacy-specific-reviewer-form.png)
- [Shared workspace Pharmacy default](screenshots/10-shared-workspace-pharmacy-default.png)

All seven images were reviewed. They contain synthetic QA records, no credentials,
MFA setup keys or private invitation URLs. This evidence must be posted to the
story before readiness/resolution; protected hosted checks and dependent merges
are pending. #1989/#2011 and licence race/restart #2058 remain open.

The final history scan identified the recorded backend Git revision under a key
that resembled an API credential. `git cat-file` verified it is a commit object.
The provenance field is now named `backend_revision`; no scanner allowlist was
added. Only this unpublished evidence branch was refreshed, retaining the earlier
local branch for investigation. No product behavior, test or screenshot changed.

## Hosted regression and clean restack

Original source a39c76a5 passed 2771 shell tests in hosted run
[47524013291](https://github.com/tesserix/helivanta/actions/runs/47524013291),
but the hospital assignment browser fixture failed discovery because it omitted
the trusted initial onboarding anchor now required by the actual UI. Source
a511f948 seeds only that isolated fixture, first asserting real owner503, then
exact200/no-store hospital context for both actors. The browser also verifies the
actual Global API context before discovery. No production fallback or response
interception was added. Current-head hosted validation remains pending.

The source/evidence stack was rebuilt on registry evidence1b09a03b to exclude
the old scanner-misleading provenance field from its ancestry. Original screenshots,
results and historical failures are preserved. Historical local UI acceptance
still describes the recorded running tuple, not a rebuilt current-head backend.
Following the latest hosted-validation instruction, this continuation did not
start a local app, database or container runtime or run a local build.

The dependent registry/Staff layers were then reconstructed on current readiness
`e1389c0c` to remove stale pre-merge ancestry and the resulting #2055 conflict.
Current Staff source is `e20885666d6390890d77f6bb673b6430a5f86e5b`. Its shell, API package, backend
and hospital browser harness match a511f948 byte-for-byte. Reviewer harness and
screenshots match bc8de828; readiness runner/evidence match e1389c0c exactly.
Registry source `4deef599a33ff2dcd9eadf73bc58bb27d896cb51` and evidence `b26bbc38a8e680047bccb764783de8cc02fcbf9d`
retain their accepted files. This is history repair, not a claim of a new test run.
