# Local QA reviewer setup and retest

Parent stories: #1965, #2034, #2035 and #2037; epic #1989, matrix #2011.
Application runtime at start: cb57907e. Consolidated branch evidence: 608a7b2b.
Only synthetic local data is used. This is an execution journal, not completed
acceptance or evidence of professional authority.

| Step | Action                                                                             | Observed result                                                                                                                                                                                                        |
| ---- | ---------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1    | Confirm current synthetic local tenant and previously created TEST pharmacy/outlet | Signed in as the original seeded owner; no fresh-independent-tenant claim                                                                                                                                              |
| 2    | Register TEST Retail Integration cb57907e as an employer through the UI            | Employer registered; owner becomes its Staff manager                                                                                                                                                                   |
| 3    | Add TEST QA Licence Reviewer, employee code TEST-RET01-REVIEWER, category Other    | Saved in this pharmacy's own Staff directory; no login, outlet or clinical authority implied                                                                                                                           |
| 4    | Open Staff access and request a separate synthetic reviewer account                | Failed; immutable command 01a24548-dd8a-7025-9c43-83bf0aa47663 retained for same-command recovery; no replacement command generated                                                                                    |
| 5    | Inspect canonical local identity owner configuration                               | Local customer fixture omitted WithStaffIdentity; public recipient routes were not admitted                                                                                                                            |
| 6    | Add regression tests in owning onboarding-service checkout                         | Local recipient status returned 404; invitation targeted production; synthetic-contact boundary accepted external contact — all reproduced before correction                                                           |
| 7    | Correct the local owner fixture and mail origin                                    | Affected complete packages pass with race detector; production-mode mail suite and focused vet pass. Existing opaque-code test caught double encoding during implementation; corrected without weakening the assertion |

Identity correction: tesserix/onboarding-service#72, a draft stack on #71.
It uses existing native identity and current product/workload authorization,
confines local account creation to TEST/@helivanta.invalid contacts and admits
only the four canonical recipient actions. Membership, Staff linking, reviewer
appointment and outlet authority remain distinct audited steps.

Remaining execution is recorded below as it is performed. No story is resolved
and no PR is marked ready while acceptance is incomplete. Credentials, links,
passwords, MFA secrets and private mailbox/API logs are excluded from public
screenshots and this journal.

## Native follow-up before retail UI correction

A fresh independent pharmacy workspace now has a distinct recipient who completed
native email/password setup, ordinary membership and TOTP sign-in. Its owner
issued a one-hour pharmacy-scoped account-link reviewer appointment. A third,
separate recipient completed private setup and ordinary membership; the owner
prepared that person's Staff/account link and the new reviewer approved it.
Maker self-review and changed decision intent returned 409; exact decision replay
retained the original result and one version increment. A separate licence check
used the existing temporary Pharmacy owner helper and an exact outlet grant:
the reviewer downloaded identical clean-scanned bytes, approved the declaration,
reloaded its retained approval, and duplicate review was refused. Temporary
product role and outlet grant were removed. Professional authority stayed unknown.

The original seeded workspace has a non-RFC UUID variant and cannot use the
canonical Staff client. Its original failed command was preserved; no validation
was relaxed. Fresh normal onboarding supplies valid canonical tenant identity.
Membership and governance PUT acceptance are 202 by contract; the harness was
corrected to recover their original receipts rather than create replacements.
Pharmacy Staff API fixtures require directory_context=v1 and expected version;
that omission was corrected. Missing reviewer source denies 403 before resource
lookup; a hidden Staff record with current source denies 404, as documented.

The download-scope test originally used GET on upload-only /content. It now
uses /download, first proves owner HTTP 200 and byte equality, then checks real
foreign listing/download 404 and forged expected-account precondition 409. An
old signed-out re-login failure was reproduced: the helper waited against the
enrollment TOTP step rather than the logout second. It now waits for both a later
credential issue second and an unused authenticator step without weakening
server revocation. The corrected native baseline passed two tests (128.31s).

## Retail reviewer UI correction

The supplied screenshot's Hospital default was reproduced by a failing
component assertion and by the browser against the old localhost shell.
[Design and contract assessment](../../../superpowers/specs/2026-12-05-retail-reviewer-scope.md)
uses the existing verified workspace context and canonical governance schema.
Independent pharmacies default to Pharmacy, omit hospital-only roles, source
calls and assignment panels, and explain empty/unavailable pharmacy choices.
Verified context is retained across background refresh; unknown/switched context
withholds controls and resets drafts. No schema, endpoint or migration is added.

Affected checks before rebuilding: 98 UI tests, 97 SDK tests, shell typecheck,
scoped ESLint, owner fixture/mail race tests, production mail tests, and API plus
customer-onboarding consumer race tests passed. Dependency authority pins were
rechecked against an exact source comparison; all clients/contracts, production
API/onboarding/Zitadel/auth/workload sources are unchanged. The nine reviewed
MFA pin entries retain every outstanding runtime/release obligation; the source
inventory still has 1,218 unclassified surfaces out of 1,382.

The new shell/API runtime build and its post-build native results will be
recorded below before any resolution or readiness transition. The integration
PR and identity fixture PR remain draft.


## Pharmacy-first correction on the shared workspace

The initial independent-pharmacy-only UI correction still selected Hospital in
`test Seed / Synthetic local fixture`, whose verified workspace kind is hospital.
The failing shared-workspace regression reproduced the user-visible defect. Commit
`b2aa2d5953a0d84a837d2a3537bbf27ad79e9e32` makes the shared appointment form
prefer Pharmacy whenever available, preserves a supported explicit scope on role
changes, and uses pharmacy-first page wording. It neither rewrites workspace kind
nor changes permissions. Hospital scope remains an explicit choice in hospital
workspaces; independent pharmacy workspaces omit it entirely.

No schema, endpoint or migration was necessary: canonical
`contracts/staff-governance.json` already owns the pharmacy scope contract.
`docs/api/staff-governance.md` and the design were updated in the same change.

Focused regression commands completed:

- From `apps/shell`: `pnpm exec vitest run components/workforce/governance-appointments.test.tsx 'app/(workspace)/workforce/access/page.test.tsx' 'app/(workspace)/workforce/access/release.test.tsx'`: **99 passed**.
- `pnpm --filter @helivanta/shell type-check`: passed.
- Scoped shell ESLint for the changed component, test and page: passed.
- From `e2e`: `pnpm exec tsc --noEmit` and ESLint for `local-qa/retail-reviewer.spec.ts`: passed.
- An initially overbroad test invocation was stopped and is not counted as completed validation.

The prior hosted web job rejected routine `console.info` in the QA ledger.
Playwright annotations now retain the steps without disabling the lint rule.
Latest hosted checks remain pending; local success is not a hosted CI result.

Local runtime tuple: shell `b2aa2d5953a0d84a837d2a3537bbf27ad79e9e32`,
API/Global API `8beea9f534501179d309a8a814b65b1229d850e6`,
identity owner `a9a377b7f7319c9930c3d19abe45a0e5cfedea59`.
Shell-only rebuild/recreate completed healthy; persisted databases, private
identity state and evidence providers were retained. Native Chrome was refreshed
on the user's exact seeded workspace: Appointment scope displayed Pharmacy and
its existing TEST Retail Integration pharmacy was selectable without a command.

Post-rebuild reviewer suite: **2 passed (38.8 seconds)**. It resumed the real
native recipient session, verified personal MFA and narrow pharmacy scope,
rechecked retained independent Staff approval and replay conflicts, downloaded
exact clean licence evidence bytes and independently approved through the UI,
confirmed approval after reload and removed temporary product/outlet authority.
The second test exercised the same seeded workspace the user reported. A further
screenshot pass waits for member-name loading to finish before capture.


Fresh onboarding baseline rerun: **2 passed (127.81 seconds wall time)**,
including native email verification, personal MFA, outlet registration and
logout/re-login. The login helper waits past both the actual logout second and
an unused TOTP step; authentication checks were preserved.

Historical evidence correction: the earlier test used GET `/content` (the upload
route) for the foreign file check. That did not prove download isolation. The
updated test first asserts owner success and byte equality on GET `/download`,
then tests a foreign authenticated account on that same route. Forged expected
account headers must return **409 `session_changed`**; an earlier 404 expectation
failed and was corrected against the implementation. No server denial behavior
was weakened to satisfy the test.

Screenshots 01–04 record the original native setup; 05–10 are refreshed on the
retained workflow. The step ledger preserves failed attempts as well as later
passing checks. Screenshots exclude private recipient codes, passwords, MFA
secrets, cookies and browser chrome. The local evidence hold still serves the
restricted worker login and synthetic scanner; cleanup is not claimed while it
is active.


Corrected real-download isolation suite: **1 passed (3.5 minutes)**. Owner
`/download` returned the exact uploaded bytes; another real tenant received 404
on that same route. Forged expected-account headers returned 409
`session_changed`. Maker review remained denied and professional authority
remained unknown. These checks used the retained local private-storage emulator,
real Temporal worker, synthetic scanner and native identity owners.

The three serial post-build suites passed **5 native tests total**. This does
not close all 22 domain cases: independently approved reviewer appointments,
applicable professional/suspension/locum policy, complete consumer/restart/cutoff
and hostile-file matrices, hospital-owned pharmacy evidence and comprehensive
accessibility remain partial/open. Stories remain open; PRs remain draft.


Final settled-screenshot reviewer rerun: **2 passed (25.2 seconds)** after
waiting for member-name and evidence-image loading to finish. No reviewer grant
renewal or broad authority was needed. Screenshots below were visually reviewed
before publication; 01–04 retain original setup evidence.

| Evidence | Screenshot |
| --- | --- |
| Pharmacy Staff source | [01](screenshots/01-native-reviewer-staff-record.png) |
| Native account created, no access implied | [02](screenshots/02-native-account-created.png) |
| Private recipient setup complete, MFA next | [03](screenshots/03-recipient-completed-no-membership.png) |
| Ordinary membership retained | [04](screenshots/04-ordinary-membership-recorded.png) |
| Personal native recipient sign-in | [05](screenshots/05-personal-login-without-review-authority.png) |
| Bounded provisional reviewer appointment | [06](screenshots/06-bounded-provisional-reviewer-appointment.png) |
| Independently reviewed active Staff link | [07](screenshots/07-independent-staff-link-approved.png) |
| Independently approved scanned licence | [08](screenshots/08-independent-licence-review-retained.png) |
| Independent pharmacy form | [09](screenshots/09-pharmacy-specific-reviewer-form.png) |
| Same legacy seeded workspace, Pharmacy selected | [10](screenshots/10-shared-seeded-workspace-pharmacy-default.png) |

[Chronological steps and retained failures](steps.json) ·
[Sanitized result and runtime summary](results.json).
The provisional Staff reviewer appointment expires at 2026-12-05 09:38 UTC;
ordinary membership and evidence history remain separate from current authority.


## Diagram reconciliation and merge request

The existing pharmacy domain-01 PNG and editable board were reconciled with this
journal: historical signup failure text was replaced by current passed evidence,
independent review is recorded, the bounded outlet setup read is an implemented
candidate, and expired provisional authority and remaining gates remain explicit.
The status card was resized and the diagram visually checked before PNG export.

Hosted secret scan on `a97eb746` flagged only the public API/Global Git revision
in `results.json` as a generic API key. `.gitleaks.toml` exempts only that exact
public commit hash, following the existing value-only exception policy. A red
scan found one result; the same branch range then scanned clean. An isolated
synthetic unrelated API-key-shaped value remained detected (one finding, exit 1).
No credential, path, rule or scan gate was broadly excluded.

The user requested merging the integration. Required current-head hosted checks
remain enforced; remaining domain stories are not closed by the merge request.
