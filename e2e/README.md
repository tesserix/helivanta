# E2E test support

## Native Staff MFA recovery renewal

The hospital and independent-pharmacy recovery journeys still require revoked
cookies to return 401, a replacement factor to be enrolled and the recovered
account to renew successfully in the same tenant.

After enrollment, `renewRecoveredNativeSession` accounts for the documented
transient `503 identity_unavailable` response. Current identity remains checked
by the real owner on every attempt; no active-state cache or authorization
bypass is introduced. Native organization proof has a 750 ms budget, and the
29 November 2026 CI failure reached that budget under concurrent native tests.
The browser already treats unavailable renewal as retryable.

The test helper permits at most four requests, each bounded to ten seconds,
with 250/500/1000 ms backoff. It verifies that every temporary refusal issues no
cookie. A 401/403/404, another status or error reason, malformed JSON, transport
failure or cookie on refusal fails immediately. Persistent identity failure
still fails the journey. Whole-test retries remain disabled.

Run the support regression tests without an application, browser or container:

```sh
pnpm --filter @helivanta/e2e test
pnpm --filter @helivanta/e2e type-check
pnpm --filter @helivanta/e2e lint
```

These tests use synthetic response doubles to check the helper's boundaries.
The native-recovery Playwright project in CI separately exercises the real
isolated API, identity owner, Zitadel, browser and revocation records. Passing
the support tests is not a claim that those integration journeys passed.
