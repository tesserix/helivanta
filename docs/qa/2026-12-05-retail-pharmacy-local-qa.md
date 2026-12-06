# Retail pharmacy localhost acceptance

Requested on 5 December 2026. Scope: independent retail pharmacy in India,
Odisha, using synthetic owners and local data. This is software acceptance,
not a pharmacy licence, clinical approval or production operating authority.

## Environments and evidence

The source-based remote UI runs at `https://localhost:14301`. The complete
Compose development app runs at `http://helivanta.localhost:4301`; its database,
Zitadel and transport dependencies are local. Never run the local signup case
against a production origin or reuse production SQL credentials.

The old standalone server on 4399 returned HTML 200 and CSS 500. The supported
remote source runner loaded two stylesheets and 56 scripts and rendered in
Chrome. Hosted compiled-UI acceptance loaded three stylesheets and 18 scripts.
The new asset checker rejects a missing CSS or JavaScript response.

A fresh browser context authenticated the private remote QA account, verified its
expected tenant through the API, checked Secure/HttpOnly session cookies,
reloaded the dashboard, received `403 qa_readonly` for a business write, signed
out and received 401 from the protected API. It did not create a retail pharmacy.
The account's workspace context returns 503; it is not evidence of a correctly
onboarded native independent pharmacy. No authority was backfilled to change that.

Local bring-up reproduced a missing login HEALTHCHECK in the pinned image.
A Compose-owned probe now returns healthy, rejects HTTP 503/redirect/unreachable
responses in tests, and preserves the fail-closed startup gate. See
[#1983](https://github.com/tesserix/helivanta/issues/1983).

The real local browser also reproduced a shell gate bug: public onboarding
availability returned 401 while its owner returned 200. The gate now permits
only the exact public GET availability and POST receipt-reset contracts; 47
middleware/session-route assertions pass, including refusals of wrong methods
and protected/lookalike routes. See [#1984](https://github.com/tesserix/helivanta/issues/1984).

After that fix, the no-mock retail case opened the organisation form, selected
Independent pharmacy and Odisha, completed the owner fields and submitted from
the UI. The real local API returned **403 instead of 202**. The test remains
failed on that assertion, matching #1982. No workspace was fabricated.

Five additional local browser cases passed: hospital pharmacy/outlet registration
with no implicit operating access, low-stock minimum persistence/disable,
outlet detail/reload at 1366 and 1920 pixels, and phone Back navigation. These
use seeded identities/API fixture setup and do not prove fresh retail signup.
A sixth live local browser case passed retail organisation/owner required-field
validation, invalid-email refusal, zero premature submissions, and preservation
of pharmacy/state/owner values when moving back between steps. The separate
fresh-admission case still fails on actual HTTP 403.
Seven focused signup/profile/registry/licence component files passed 82 tests.

## Case matrix

| Case    | Observable acceptance                                                                      | Evidence / current status                                                                                                                      |
| ------- | ------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| LQ-01   | HTML, CSS and JavaScript all load                                                          | Remote browser and actual asset responses passed; compiled hosted asset check passed                                                           |
| LQ-02   | Local database and identity readiness                                                      | Local Postgres and Zitadel running; login readiness regression fixed; migrations applied                                                       |
| AUTH-01 | Fresh password login issues a real session for the expected tenant                         | Passed against the remote QA owner using private credentials                                                                                   |
| AUTH-02 | Reload keeps the session; sign-out refuses protected reads                                 | Passed remotely; local seeded password sign-ins also passed in five pharmacy browser cases; local sign-out/renewal remains separate acceptance |
| RET-01  | Choose independent pharmacy and Odisha; valid owner submits to the real local signup owner | Failed: real UI submission returned 403; #1982                                                                                                 |
| RET-02  | Required organisation/owner fields fail inline; back/forward preserves safe inputs         | Passed through the real local UI; component coverage also passes; not a native provisioning proof                                              |
| RET-03  | One-use email proof is delivered to a private local mailbox and cannot be replayed         | Blocked by RET-01/local owner integration; no real email sent                                                                                  |
| RET-04  | Password setup completes the native owner and leads to sign-in                             | Blocked by RET-03; mocked password responses do not count                                                                                      |
| RET-05  | Workspace reports kind=pharmacy and has no fabricated hospital authority                   | Blocked by RET-01; existing remote QA context 503 is a failed prerequisite                                                                     |
| RET-06  | Organisation business profile validates address/state and persists on reload               | Requires a correctly provisioned retail owner; component coverage is separate                                                                  |
| RET-07  | Owner registers the independent pharmacy and outlet through the UI                         | Requires RET-05 and current explicit setup authority; API-seeded outlets are separate fixtures                                                 |
| RET-08  | Duplicate/retried registrations keep command identity; conflicts preserve input            | Requires RET-07 for fresh retail; existing registry tests are contract coverage                                                                |
| RET-09  | Owner/account link does not imply staff employment or operating authority                  | Requires retail staff fixture and independently reviewed access; do not grant broad roles                                                      |
| RET-10  | Foreign tenant/outlet, stale account and dependency failures refuse disclosure/commands    | Owner API tests provide lower-level evidence; fresh retail end-to-end acceptance remains required                                              |
| RET-11  | Licence controls honor released capabilities and independent review                        | Locked controls must remain unavailable; a setup page is not licence approval                                                                  |
| RET-12  | Re-login resolves the same pharmacy/outlet and current permissions                         | Requires completed RET-01 through RET-09                                                                                                       |

## Run the live local admission case

```sh
pnpm dev:local
# In a second terminal, with the supported Node version:
pnpm test:local-retail
# If using an already installed Chrome instead of Playwright Chromium:
PLAYWRIGHT_CHANNEL=chrome pnpm test:local-retail
```

The dedicated configuration fixes the browser origin to the local app, checks
the real local OIDC issuer before submission, refuses external browser requests,
uses unique `.invalid` synthetic owner addresses and intercepts no successful
API responses. It records no video, trace, credentials or session storage.
One case checks real form validation and back navigation without submitting
invalid data. The admission case asserts HTTP 202 from actual signup and a real
email-action screen.
It is an admission test, not the unimplemented verification/provisioning journey.
It is opt-in because it requires the running local stack; it is not part of the
mock-backed `customer-signup.spec.ts` suite.

Fresh local signup currently needs the missing integration documented in
[#1982](https://github.com/tesserix/helivanta/issues/1982). A seeded login, an
API-created outlet, passing mocked UI tests, a deliberately unavailable control
or a successful HTML response must never be reported as a complete retail
onboarding pass. Keep failed and blocked cases visible until their real owner
and persisted outcomes have been exercised.

### Hosted seed-stage diagnosis — 7 December continuation

Native run [47652154232](https://github.com/tesserix/helivanta/actions/runs/47652154232)
at `d50bac6e` failed before application/identity-owner creation. Its allowlisted
artifact now identifies `product_seed`, after the actual migration and identity
bootstrap commands, with infrastructure and Zitadel/login healthy at collection.
The old `identity_bootstrap` summary was insufficient to locate this failure.
No HTTP/SQL code or precise seed operation was retained by that revision, so the
underlying failure remains unproven and browser acceptance remains unexecuted.

The next source adds fixed seed-operation names and known Node/PostgreSQL codes
to the existing bounded diagnostic frame; native fixture HTTP refusals retain
numeric status without response bodies. Raw seed logs, account/tenant values,
passwords, tokens and database details remain private on the ephemeral runner.
This changes diagnostics only: no credential, permission, seed role, retry,
deadline or live availability is changed. Existing native identity ownership,
nonlocal-issuer refusal and private-credential tests remain required.

The follow-up run
[47654188043](https://github.com/tesserix/helivanta/actions/runs/47654188043)
again retained only `product_seed`, with no structured seed error frame. This is
the last recognized command, not proof that the seed handler itself failed:
`local-compose.mjs` performs native identity-file validation and environment
preparation between the seed and application creation. The actual owner setup
uses `identity-owner-fixture.sh setup`, which was also missing from the old
heuristic. Explicit allowlisted phase markers now cover these orchestration gaps
through application/asset/API/signup readiness. Phase markers contain no command
arguments or private values; they do not change runtime behavior or authority.

Run [47655754156](https://github.com/tesserix/helivanta/actions/runs/47655754156)
at `7197863b` explicitly reached `onboarding_state` and failed before application
creation. Its helper read the provider-generated `helivanta-seed.pat`, required
that file to share the runner UID and attempted to chmod it. Docker-generated
files can have a different UID on Linux; the existing native seed already retains
an owner-private `native-staff-setup.pat` copy for this purpose. Preparation now
consumes that retained copy and never changes the provider file. Exact-file UID,
regular-file, non-symlink, private-mode and bounded-content checks remain; missing
or unsafe copies do not fall back to the original. Native owner proof still
precedes the manifest update. The regression proves the old selection was wrong,
leaves the provider bytes/mode unchanged and covers rejected copies without a
provider request. Hosted execution must confirm whether this clears the observed
startup failure; it does not establish completed browser/domain acceptance.
