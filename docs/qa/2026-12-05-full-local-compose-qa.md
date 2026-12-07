# Full localhost Compose acceptance — 5 December 2026

## Latest complete run before the provisioning runtime

Private run `acceptance-hgnyTp` completed all six phases: **135 passed, 2 failed,
1 skipped**, without retries. Native recovery had 3 passes; main had 128 passes,
1 failure and 1 skip; bulk, idle and renewal each passed; retail had 1 pass and
1 failure. Fresh retail admission still returned 403. The other failure was the
pharmacy outlet test's setup PUT returning `503 identity_unavailable`, before its
UI assertion. Neither failure is treated as resolved by an isolated successful
retry. This evidence remains retained under the private Compose workspace.

The follow-up in [#1985](https://github.com/tesserix/helivanta/pull/1985) adds the
real local provisioning dependencies. Its local control plane and owner images
build; real workload RBAC, focused race tests, backend signup integration tests,
contract documentation checks and launcher tests pass. A new complete suite is
still pending the final image rebuild. The results below describe earlier runs
and are not a clean acceptance of that follow-up.

## Held-browser fresh independent pharmacy

The visible Chrome session completed a new `TEST` independent pharmacy in Odisha
through the actual UI. Admission returned 202. A native verification email arrived
through local SMTP in Mailpit; its real proof verified the email and set the
password (200). The production identity controller reconciled the native
organization, project enrollment, membership, callback and retained archive.
The onboarding owner reached `ready` with email and primary credential verified.

The owner completed native authenticator MFA. Permissions and workspace-context
reads returned 200 for the new subject/tenant and `kind: pharmacy`; the dashboard
showed pharmacy navigation without Hospital overview. Contact, head-office and
main-branch details saved (200) and survived reload. The first outlet registered
(200). Its explicit Editor grant was confirmed through the owner UI (200).
Sign-out revoked the session (permissions 401); password/MFA re-login returned to
the same tenant, with the saved profile and outlet intact. No direct database
writes, synthetic receipts or administrator-grant bypass created this account.

The dummy account, password, native MFA setup and scoped context are retained in
the ignored `.local-qa/retail-pharmacy-account.json` (0600; parent directory 0700).
No credential values are recorded in this report. The original earlier QA
account file is preserved. The Chrome window remains open for manual testing.

Outlet regulatory review is pending and no licence declaration or trading
approval is claimed. Before the explicit outlet grant, read denials were expected.
The automated journey exposed stale denied licence/stocktake panels after a grant;
the outlet mutation now invalidates that outlet's query prefix. A new component
regression failed before the fix; all 74 affected component cases then passed.
Its complete unmocked browser journey is included in the next full-suite run.

## Scope and reproduction

The application UI, Global API, owning backend, Postgres, NATS, cache, OpenFGA,
Zitadel and local identity-owner adapter ran in the `helivanta-local` Compose
project. The shell and APIs use the production Dockerfiles with development-only
configuration. No production port-forward, database or API was used.

```sh
make local-up
make local-test HELIVANTA_BROWSER_CHANNEL=chrome
make local-status
make local-down # retains volumes
```

See [the local-stack runbook](../development/local-stack.md) for prerequisites,
ports, optional focused reruns and the separate production-backed readonly mode.

The browser suite used real application APIs, authorization and local persistence.
Individual existing tests also use browser-route fixtures for their own specified
boundaries; these are not evidence of live upstream integration. Payment tests use
a synthetic provider and real scoped ephemeral OpenBao. Evidence processing uses
real Temporal and a storage emulator with a bounded scanner fixture. The native
identity recovery tests use real local Zitadel. Fresh retail admission is unmocked.
These results do not prove bank, production identity or regulatory acceptance.

## Full-suite result before repeat-run corrections

Private run: `acceptance-ej5b9p` under
`.local-qa/compose-workspace/.local-qa/`. Runtime logs, account data and browser
failure contexts remain ignored and private.

| Phase                    | Passed | Failed | Skipped |
| ------------------------ | -----: | -----: | ------: |
| Native identity recovery |      1 |      2 |       0 |
| Main                     |    126 |      3 |       1 |
| Bulk                     |      1 |      0 |       0 |
| Idle timeout             |      1 |      0 |       0 |
| Session renewal          |      1 |      0 |       0 |
| Retail admission         |      1 |      1 |       0 |

The live-production test remains intentionally skipped in this local suite.
No retries were enabled. Failures were retained and investigated individually.

## Repeat-run corrections

- Isolated the message bus and database host bindings from an unrelated host API
  in another checkout; that process and its data were preserved.
- Restored only the explicitly opted-in synthetic native password-recovery
  account after its test changes its password. The reset requires the exact local
  issuer, development environment, live subject/email/organization proof and the
  recognized wrong-password response. Dependency failures remain failures.
- Native MFA setup now creates a fresh synthetic identity through local Zitadel,
  verifies organization ownership and enrolls it through the application's
  membership API. Clearing native factors alone was insufficient: prior subjects
  correctly retain reviewed Staff links and recovery requirements. Their audit
  history remains intact; no business role is granted to the new target.
- The synthetic payment provider now namespaces its numeric references per run.
  Restarting its old sequence collided with persisted payment references; the real
  unique constraint caused the worker to fail and dead-letter the command.
- Staff enrollment uses a unique display name per run so retained audit rows do
  not make the locator ambiguous. Receiving waits for a chosen location/product
  to appear before starting the next selection.
- Launcher readiness now tolerates a bounded API startup delay after container
  readiness. Private per-run/per-phase output preserves earlier failure evidence.

## Focused reruns

`acceptance-1q8eHM`: stock selection and enrollment corrections passed; main
selection had 11 passed and 2 payment failures. QR creation succeeded, but the
first random namespace exceeded the 40-character synthetic RRN storage bound.
The namespace was shortened to stay within that contract.

`acceptance-Z1RVP1`: all 3 payment-return cases passed, including both verified
UPI/refund paths, against the retained database and freshly restarted provider.
Native MFA setup was still being corrected in this run; its 2 failures remain
recorded. `acceptance-lqHjup` subsequently passed hospital native recovery and
account lockout; pharmacy membership setup returned 503 and was not counted as a
pass. `acceptance-swZk9O` then passed all 3 native cases, including independent pharmacy
MFA recovery, hospital security-key recovery and account lockout. The pharmacy
identity projection needed a bounded setup wait with the same idempotent
enrollment command; application access was granted only after the real API
returned 202.

Across the full run and focused reruns, all 5 corrected failed cases now pass.
This is **136 passing cases, 1 remaining admission failure and 1 intentional
live-production skip** across the suite. It is not a single clean full-suite rerun
after all corrections. All original failure evidence remains retained.

## Remaining admission blocker

Fresh independent retail workspace submission returns **403**, where the real
admission contract requires **202**. Form validation, step navigation and field
retention pass. Backend signup composition still names the production owner URL,
service-token path and origin; the local owner adapter supports existing-account
identity/recovery, not fresh retail organization provisioning. Tracking:
[#1982](https://github.com/tesserix/helivanta/issues/1982).

The suite keeps this case failing. It does not synthesize an admission receipt,
create an owner through direct database writes or grant administrator permissions.
A fresh pharmacy's complete signup, email verification, first sign-in and operating
setup therefore remain unproven. Existing seeded pharmacy setup and operational
flows are separate evidence.

## Other validation

Executed Node configuration/launcher tests (13 passed), `make qa-test` (18 passed),
scripts ESLint, affected E2E ESLint, E2E TypeScript checking, formatting and scoped
whitespace checks. A scoped secret scan found only the existing public development
signing-key references in Make and the local overlay. It found no new private
credential. The normal stack serves 3 stylesheets and 18 scripts; public capability
reads return 200. The repository remains public.

This report records local acceptance before publication. The normal main/deploy
delivery pipeline promotes production; no production rollout or other live
mutation was performed as part of local acceptance. The known retail-admission
failure remains tracked separately and is not reported as a passing end-to-end flow.
