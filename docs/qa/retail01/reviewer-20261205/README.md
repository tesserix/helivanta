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
