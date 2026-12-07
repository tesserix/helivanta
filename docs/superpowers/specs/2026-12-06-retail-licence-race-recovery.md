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

The restart helper refuses a non-Unix or non-rootless daemon. It selects only the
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

## Current-stack hosted execution successor

The `ci/retail01-current-hosted` branch carries the existing #2070 hosted
runner onto #2093 / stack #2090, retaining the current private-root snapshot
fix, native Staff-creation dependency and reviewer/race suites. Historical
bootstrap failures remain in #2070; no native pass is inferred from this move.
The dependency review correction from #2088 is retained. No local runtime starts.

The bounded runtime-policy, evidence exporter and bootstrap-diagnostic tests are
byte-identical to #2070. The restart helper retains the current service/image
observations and only adds the previously tested exact GitHub-hosted checkout
exception; other rootful/self-hosted/fork/remote contexts remain refused.
The scenario now records actual restart observations for the existing strict
allowlisted exporter. Logs, identity credentials, mailbox contents, sessions and
raw browser reports remain VM-private; only the selected receipt/result schema
and three named synthetic screenshots may be uploaded. Missing observations
cannot become passed evidence. Cleanup targets only this checkout's ephemeral
Compose services and its private four-port evidence bridge.

Required evidence: current-head runtime-policy tests, TypeScript/lint, actual
native reviewer baseline, licence race/response-loss/process-restart recovery,
authority restoration, screenshot review, exact runtime revisions/images and
hosted cleanup. No production rollout/migration/flag change, legal policy,
independent reviewer appointment or clinical authority is activated. The full
#1989/#2011 domains and #2058/#2071 acceptance remain open.

## Bootstrap failure operation diagnostics

Hosted run 47634403936 failed before application/identity-owner creation. The
safe report identified identity_bootstrap but no HTTP, SQL or known Node error
code. Infrastructure and login were healthy at collection; that observation
does not identify the earlier failure or authorize an authentication workaround.

The bootstrap script now reports the exact allowlisted operation on failure,
with bounded error type/code/status facts from nested causes. The public
projection strictly validates the structured marker and never returns error
messages, stacks, URLs, paths, tokens, contacts or response bodies. Existing raw
errors remain in the VM-private bootstrap log. Shared known-code vocabulary and
cycle/size bounds prevent a diagnostic from expanding its public payload.
Original nonzero exit behavior, requests, credentials and authorization remain.

Tests cover nested/cyclic causes, unknown values, strict public projection and
malformed/expanded records. Per the owner's direct-main delivery instruction,
the commit is pushed without waiting for hosted checks, followed by focused
validation and an actual main-revision native retry. No root-cause fix or native
acceptance is claimed by adding these diagnostics.
