# Retail licence decision race and recovery — story #2058

Retail pharmacy Domain01, acceptance #2011 RET01-09/20; owner #1391. This
candidate test stack follows #2063. It is not completed acceptance, a release,
a professional grant or a production operation.

Pharmacy owns the declaration, immutable independent decision and private evidence.
Workforce owns Staff/employer identity; native identity owns personal password/MFA;
IAM owns current membership and Pharmacy product roles. Exact outlet grants remain
server-owned. The browser uses Global API; no route, schema, migration or clinical
policy changes. The canonical fields remain contracts/pharmacy.json and its generated
Go/Zod consumers. Review metadata uses the existing PharmacyLicence SDK type.

Hazard: two reviewers or a lost response could cause a guessed result, duplicate
review or acceptance of different bytes. The existing owner serializes on the
original declaration, pins released evidence and returns409 for subsequent POSTs.
Recovery uses a current authorized read, never guessed success or a new declaration.
Unknown professional source stays unknown (IN-PH-10); synthetic approval is not legal
licence verification or dispensing authority.

## Candidate journey and existing APIs

1. Create a native retail owner and two distinct Staff recipients in that same
   pharmacy. Reuse the shared UI setup helper: Staff record, protected account
   command, Mailpit invitation, personal email/password, ordinary membership and
   personal MFA. Assert both lack licence permission/outlet access before QA grants.
2. The maker records a new TEST declaration with PUT …/licences/:id and uploads a
   real synthetic image through evidence PUT/content and the actual private worker.
   Wait for available status; maker review POST must return409 four_eyes.
3. Temporarily add the existing Pharmacy owner product role and exact outlet Editor
   for each recipient through owner APIs. Each lists evidence and downloads exact
   original bytes; both must read the same released evidence ID.
4. Both native forms submit: one Approve and one Reject, with different reasons.
   Hold the real requests until both arrive, then forward concurrently. Exactly
   one200 and one409 are required. Save the winning real receipt privately and
   abort only its successful browser response after commit. Retain every status.
5. Read the original declaration and compare its entire receipt, including actor,
   decision, reason, time and reviewed evidence ID. Restart only the task-owned
   running API/Global API containers, preserving their IDs and recording changed
   StartedAt. Reopen both reviewers in fresh browser contexts and repeat exact
   receipt/byte reads. Identical and changed-intent review POSTs must return409
   without changing the retained record. Show that original reason in each UI.
6. Restore every temporary outlet grant and product role even after failure; attempt
   all cleanup operations, report failures and confirm both recipients again lack
   licence permission and outlet access. Preserve ordinary accounts, declaration,
   evidence and decision history. Mark the private run finished only after cleanup.

## Runtime boundary and validation status

The restart helper requires the selected Unix daemon. Local use requires rootless;
the exact ephemeral tesserix/helivanta GitHub-hosted checkout may use its default
Unix Docker daemon. Ordinary rootful, self-hosted, fork, remote and different
checkout contexts are refused. It selects only the
running api/global-api services with the exact helivanta-local project and physical
shared compose workspace labels. No database, identity service, infrastructure,
volume, environment value, production context or release flag is mutated.
The evidence runner's bounded browser deadline is16 minutes for this14-minute case.
The existing reviewer suite retains its original private paths and names; a second
fixture can reuse the same verified owner while creating a distinct recipient.

Candidate command, only when local runtime validation is authorized:

```sh
LOCAL_RUNTIME_UID=0 LOCAL_RUNTIME_GID=0 \
HELIVANTA_LOCAL_QA_EVIDENCE_CONFIG=e2e/playwright.local-licence-recovery.config.ts \
HELIVANTA_LOCAL_QA_FRESH_EVIDENCE=1 node scripts/local-retail-evidence.mjs
```

This continuation did not execute that command, start local applications/databases/
containers, or run a local build, following the latest hosted-validation instruction.
Formatting and diff checks are distinct from TypeScript, native/browser or restart
acceptance. node --check rejected the TypeScript type syntax under the current Node
invocation; it executed zero tests and supplies no application failure/pass evidence.
Hosted type/lint/build checks and actual native execution remain pending. The prior
shared reviewer implementation's recorded2-case native pass is baseline evidence
only; it does not prove this refactor or the new race. Keep both PRs draft and #2058
open until current-source acceptance, screenshots and cleanup evidence are recorded.

An explicit fresh evidence cycle archives a completed private run, preserves its
original declaration/decision and reuses the retained native recipients for a new
TEST declaration/image/race. It refuses to replace an incomplete run; recover that
original outcome and restore authority first. A repeat does not claim new recipient
creation or durability of bytes from a stopped emulator.

Before native account or authority mutations, capture the candidate harness Git
revision separately from actual shell/identity-owner/API/Global API container
IDs, image IDs, start times and optional standard image revision labels. Keep
each attempt in the private journal. Missing image Git labels remain null; a
candidate branch revision never substitutes for a running artifact revision.
The restart must retain each selected API container's original image ID as well
as its container ID while changing its start time. No environment dump is read
or recorded. This candidate instrumentation is still awaiting execution.

Hosted red evidence: Local QA run47531668899/job145710021716 on cb97370c
failed TypeScript with TS2552 at the existing independent Staff review's
recipientLink call. The shared fixture extraction had retained its internal use
but omitted that second caller from its returned surface. Restore the original
helper through the factory return and spec destructure; both callers use the
same Mailpit lookup. No browser assertion, account/MFA setup step or authority
check is removed. The shared source and dependent race layer were cleanly
restacked. Current-head hosted typecheck/native regression remain pending.

## Isolated hosted execution

The dedicated read-only-token workflow runs only its named QA push branch or an
explicit dispatch. It checks runtime policy/evidence privacy first, then builds
and starts the existing native Compose profile on a fresh GitHub-hosted runner.
Run both existing native reviewer cases before the new race/restart case. No
repository/environment secret or external production context is used. The exact
Unix daemon and physical checkout are operational context guards; they do not
replace the native owner's tenant/account/outlet authorization.

Linux containers need an explicit host-gateway entry on the app namespace. A
hosted-only bridge binds the default private Docker gateway on ports18910–18913
and forwards only to the synthetic loopback health/storage/workflow/scanner
providers. Their original loopback guards remain. It does not bind wildcard or
public interfaces. Connections are bounded and are closed during owned cleanup.

Build/native logs, passwords, MFA, sessions, provider configuration and raw
Playwright reports stay VM-private. Export only an allowlisted result schema
and the three named maker/post-restart screenshots; no failure/setup/MFA image
or arbitrary private file is uploaded. A success exit alone is insufficient:
require both reviewer regression and race success, original200/409 pair,
complete cleanup, exact runtime/restart metadata and all three screenshots.
Missing or mismatched proof is incomplete. Ephemeral bytes are not represented
as a durable external licence store. Inspect the actual generated screenshots
and hosted logs before adding final acceptance evidence to #2058 or changing
any readiness/merge state.

Hosted test-first evidence: run47533622395 on2a75cd7d reproduced the intended
rootful hosted selection gap (4 passed/1 failed). Run47533871584 ond9844c50
passed all5 context cases and failed the missing evidence module before its
implementation. This does not execute or accept the native journey. Shared
source95410520 separately passed Local QA run47532858176, including TypeScript,
13 focused UI files and unprivileged QA shell boot; native regression remains
a separate gate. Formatting also caught a pre-push YAML insertion error in the
host alias edit; it was corrected to change only the app-network definition.

Hosted web red evidence: run47532857051/job145713695924 on d0e53f6a
failed no-unsafe-finally because cleanup explicitly threw from finally. Retain
journey errors and cleanup errors separately, attempt every restoration and
context close, then throw their aggregate after finally. Cleanup denial checks
still run when the journey itself failed. Mark a run finished only after an
accepted journey and successful restoration; do not disable the lint rule.
Corrected race source90ac1fae and the restacked hosted layer need current-head
validation. Hosted native preflight now runs E2E lint before an expensive boot.

First hosted native run47535355774/head6cf6670c passed policy/export8/8 and
TypeScript/lint/browser preflight, then failed its build/start step after5m20s.
Both native suites were unexecuted. The inspected allowlisted artifact records
not_run,0 screenshots,no runtime/receipt/restart and incomplete cleanup; retain
it under docs/qa/retail01/licence-recovery-20261206/failures. Earlier diagnostics
only selected product/owner services and gave no infrastructure/bootstrap cause.
No root cause or application fix is inferred. Test-first run47538358042 on
ec2dc28c passed the existing8 tests and failed the absent bootstrap diagnostic
module; native execution was skipped by that gate. The new bounded exporter
classifies only known phases/status/error categories and selected infrastructure
health/exit facts. It does not export raw build logs, response/health bodies,
paths, environment, credentials or arbitrary labels. The next native attempt
must expose enough safe evidence to diagnose the actual bootstrap failure.

Next acceptance story #2071 (native receipt/provisioning interruption) now owns
RET01-02's6 unexecuted loss/replay/isolation cases. It follows #2058/#2070 and
does not substitute mocked signup receipt states for native proof.

Second native attempt47538877115/head71a8db6a also failed before either browser
suite. At diagnostic collection, database/messaging/FGA/login services were
running/healthy, while application, local owner and provisioner services were
not_created. The coarse log phase was identity_bootstrap with no known signal.
Retain its selected state/result artifacts beside the first failure; do not
infer an API, credential, key, cache or transport root cause from that alone.
The original bootstrap already prints nested Node errors privately; the public
classifier omitted their fixed transport/file codes. Focused hosted run
47543827647 on988aa1a3 reproduced that gap (3 passed/1 failed);47544127669 on
1a531c8c passed4/4 after a fixed, bounded Node-code allowlist. Those exact two
source/test files are promoted here, without the temporary focused workflow.
No authentication, receipt, retry, deadline or key value is changed. This adds
observability, not a claimed bootstrap repair. Re-run the complete native gate
and diagnose its actual selected error before accepting the journey.
