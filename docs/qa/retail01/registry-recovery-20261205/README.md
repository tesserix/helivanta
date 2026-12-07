# Story #2054 — retail registry replay and stale profile recovery

Current Pharmacy HTTP/schema contracts own immutable organization registration
intent and versioned business profiles. IAM owns account/tenant authority; clients
use Global API. This acceptance slice adds no product route, model, migration,
release value or professional policy. Registration and contact details grant no
outlet, employment, licence or clinical authority.

## Actual end-to-end execution

From the repository root against the authorized synthetic Podman localhost stack:

```sh
pnpm exec playwright test --config e2e/playwright.local-registry.config.ts --reporter list,json
```

One bounded native scenario passed three times (10.2s,8.5s and final8.0s), with zero retries,
failures, skipped or flaky cases. TypeScript and scoped ESLint/format passed. The
actual command/results and exact runtime tuple are in [validation-results.json](validation-results.json).
This test-only commit does not change that runtime. Existing native owner session
and separate tenant sign-in are real, private fixtures; credentials are excluded.

1. Native form issued an independent pharmacy command with a retained UUID.
   Browser interception let the actual owner commit and return200, then aborted
   only the browser response. This simulates response loss after commit rather
   than a server restart. The form retained the original fields.
2. Native retry used the same UUID and intent; identical owner replay returned
   the stored row. Changed intent returned409; original identity remained.
3. A current business profile saved version1. Identical replay of expected0
   retained version1. Two real requests at expected1 raced:200/409, one persisted
   version2 matching the successful writer.
4. A native editor retained a draft while another current owner write saved
   version3. Stale UI save returned409, displayed recovery and kept its draft.
   Explicit Reload details discarded the draft and showed current owner facts;
   current version3 remained unchanged.
5. An actual different tenant could not read/change the organization/profile.
   The exact refusal statuses and final owner version are in [steps.json](steps.json).

All completed synthetic records retain history. No real patient/staff contact,
credential reset, authority grant or production operation was used. No product
failure occurred in these three runs; existing behavior met this bounded contract.
An evidence audit found the foreign write status was accepted as403/404 but
not recorded exactly; a story comment had incorrectly said403. The logger was
corrected and the final native run proved actual404 for both reads and write.
The comment and current evidence were corrected; no behavioral assertion was
relaxed.

## Reviewed screenshots

- [Unknown response: original native inputs retained](screenshots/01-registration-unknown-outcome.png)
- [Stale editor:409 explanation, retained draft and explicit reload](screenshots/02-stale-profile-retains-draft.png)
- [Current owner data after explicit reload](screenshots/03-current-profile-after-explicit-reload.png)

All three were visually reviewed. The contact/address displayed is the existing
explicit synthetic QA fixture, including its `.invalid` email domain.

## Remaining gates

This closes only RET01-04's scoped native response-loss/replay/concurrency/editor
case. It does not establish provisioning interruption, process restart recovery,
every downstream consumer, regulatory/professional approval or whole-domain
acceptance. #19/#1989/#2011 remain open. Required current-head hosted checks and
review must pass before merging #2055 and this evidence layer. Readiness #2041 is
the prior dependency. Record this evidence in #2054 before readiness/resolution.

## Evidence manifest correction

GitGuardian flagged a generic high-entropy value in the prior checksum manifest.
The reviewed JSON contained only run metadata and SHA-256 digests; the test digest
matched the source, and retained native/type/lint/scan logs matched their digests.
The formatting log had since been rewritten by formatting, so its old digest no
longer matched. The public manifest now keeps source revisions, results and private
log filenames without unnecessary digest values. Current evidence is a single
ordinary commit above the tested source. No product code, assertion, result
or screenshot changed; the hosted scanner must pass before merge.

A subsequent Gitleaks CI scan also treated the backend source revision field as
an API key. `git cat-file` verifies that value is the recorded commit object.
The field is now `backend_revision`, retaining provenance without credential-like
labels. No allowlist or scan rule changed; this evidence-only branch was refreshed
from its unchanged tested source parent to remove the misleading field in the PR
commit range. Native test behavior, results, steps and screenshots are unchanged.
