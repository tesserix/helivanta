# Story #2035 — current retail outlet setup evidence

Pharmacy owns outlet/business/licence facts; IAM owns the current account and
outlet access. The checklist grants no receiving, dispensing, sales or clinical
authority. Professional authority remains explicitly unverified. Existing
consequential commands continue to check their own current sources.

Consulted Pharmacy, HTTP, Global API, integration, canonical schema and release
contracts, the source review inventory and organization access model. This
follow-up adds no route, schema, migration, permission or professional policy.
The optional v1 expected-account headers retain compatibility when absent;
supplied blank, duplicate or mismatched assertions are refused before filters.

## Corrections proved before acceptance

- Pending refresh retained old facts as current. A failing component test proved
  it; pending/fetching now withholds facts, announces status, marks the region busy
  and disables duplicate refresh.
- Removing the retry button dropped keyboard focus to the document. A failing
  test proved it. Completion focuses the heading only when that control owned
  focus; fast/coalesced completions use the query's update timestamps.
- Chromium blurs a disabled refresh button differently from jsdom. The native
  run reproduced both immediate and delayed-refresh failures. The handler records
  the initiating element and restores it, or the heading if removed, only when
  focus fell to the document. Moving to another task does not steal focus.
- A real PostgreSQL/API regression returned 200 for a supplied mismatched account
  assertion, expected 409. Reusing existing stock-command scope validation fixes
  that precondition without creating another authority mechanism.

The changed product component, its tests, handler and Go tests are byte-identical
between implementation PR #2040 at `8f30c6b90151f39d117eaeb914c814a6f2c8b155`
and tested integration `b0f4fec2cfce9cef7b6ce1c3079468c10a16e8d2`.
Runtime API/Global API is `03ae183030e5c54c30f7324f1a346daf23d48884`, shell
`b0f4fec2cfce9cef7b6ce1c3079468c10a16e8d2`, identity `a9a377b7`.
Later evidence/test-only commits do not change that runtime tuple.

## Native boundary and reproduction

From the repository root, with the authorized Podman localhost stack and private
retained synthetic owner/reviewer/reviewed-licence fixtures:

```sh
pnpm exec playwright test --config e2e/playwright.local-readiness.config.ts --reporter list,json
```

The runner uses one worker, zero retries and bounded waits. Private `.local-qa`
contains sessions, generated QA credentials and MFA state; none is published.
The account-switch test creates a separate real native owner through email/MFA
so global sign-out does not invalidate the retained owner. The real second person
signs in with its existing password/MFA; no reset or administrator grant is used.
The outlet-switch test reuses a separately reviewed synthetic licence; the test
itself does not grant or review that licence. Completed records retain history.

Four scenarios cover real owner facts/unknown authority, actual foreign tenant
and ungranted outlet refusal, reviewer refusal, stale-account refusal, long names,
390px reflow and keyboard refresh; controlled loading/pending/503/409/403/404 and
recovery; actual account switch/logout/new sign-in with an old response delayed;
and actual switch to a separately scoped reviewed outlet with an old response
delayed. Response delays hold actual owner reads. Error statuses in scenario two
are explicit read-only browser fault injection, not actual backend outage proof.
No successful write or identity/business response is fabricated.

## Failure history and limits

Earlier red tests and browser failures were retained in the private run journal.
One component-matrix attempt incorrectly removed its QueryClientProvider during
rerender; the harness was fixed to retain it. An initial worktree generator run
needed a frozen offline dependency install; dependencies/lockfiles were unchanged.
The first outlet-switch run timed out because the harness used the requested
lowercase code while the owner canonicalized it to uppercase. The corrected
locator uses the actual owner response; no product navigation defect is inferred.

The first combined four-case suite passed. Visual review then found the initial
loading panel below the screenshot viewport and the next-account screenshot
captured before its name loaded. The capture helper now scrolls the panel into
view and waits for account loading to finish. Assertions were preserved.

This establishes scoped setup-checklist acceptance, not exhaustive pharmacy
acceptance, screen-reader conformance, production rollout, professional policy,
or every consumer's lifecycle/outage/recovery behavior. Domain #1989, matrix
#2011 and policy/consumer work #169/#418 remain open. Current-head protected checks
must pass before merge; prior four-PR bypass approval does not apply to this stack.

[Step ledger](steps.json) · [Actual commands/results](validation-results.json).

## Final reviewed run

Four passed in 123.6s, zero failed/skipped/flaky and zero retries. All nine images
were visually reviewed. The second account is settled and named; initial loading,
pending and recovery states are visible. Scoped UI component/parent tests passed
27 cases; the SDK passed seven and real PostgreSQL/race passed three.

- [01-native-long-name-mobile](screenshots/01-native-long-name-mobile.png)
- [02-controlled-initial-loading](screenshots/02-controlled-initial-loading.png)
- [03-controlled-pending-refresh](screenshots/03-controlled-pending-refresh.png)
- [04-controlled-409](screenshots/04-controlled-409.png)
- [04-controlled-503](screenshots/04-controlled-503.png)
- [05-controlled-recovery-mobile](screenshots/05-controlled-recovery-mobile.png)
- [06-native-account-transition](screenshots/06-native-account-transition.png)
- [07-native-next-account](screenshots/07-native-next-account.png)
- [08-native-current-outlet-after-late-response](screenshots/08-native-current-outlet-after-late-response.png)
