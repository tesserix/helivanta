# Server-side OIDC handshake: start, callback and sign-out without browser tokens

**Issue:** [#915](https://github.com/tesserix/helivanta/issues/915). This spec widens #915 from "move the code exchange" to the whole handshake.
**Also resolves:** [#1289](https://github.com/tesserix/helivanta/issues/1289) (one-step sign-in), finished at the server.
**Builds on:** [#1751](https://github.com/tesserix/helivanta/issues/1751) (unscoped sign-in), PR #1819 (single sign-in card), PR #1828 ([sign-in never routes by memory](2026-11-24-no-sign-in-routing-by-memory-design.md)) and PR #1830 ([Sign in again starts fresh](2026-11-24-sign-in-again-starts-fresh-design.md)).
**Revisits:** [D1 and D4a of the Zitadel auth design](2026-08-15-zitadel-auth-design.md). Its author must agree; see "Decisions that need agreement".
**Status:** slices 0-3 merged (PRs #1917, #1921, #1924, #1927; slice 3 reached production on 2026-11-30); slice 4 (D7.3) in review, see its notes below.
**Reference implementation:** mark8ly admin, `apps/admin/app/login/authorize/route.ts`, plus the session-cookie size guard in tesserix-home `packages/platform-auth/src/session-cookie-size.ts` (#915, 2026-08-19 comments).

## Problem

A fresh `/login` makes three steps visible in the browser before the credential card appears:

1. **Session check.** It renders, then `POST /api/v1/auth/renew`. The page cannot see the `HttpOnly` session cookie.
2. **Authorize start.** It renders again, then `oidc-client-ts` creates PKCE and `state` in `sessionStorage` and navigates to Zitadel `/oauth/v2/authorize`.
3. **Auth request read.** Zitadel 302s back to `/login?authRequest=…`, and the page renders and reads the request.

PR #1758 makes these look like one card, but the page still loads, runs JavaScript and navigates three times. mark8ly shows only the final card: every step before it is an HTTP 302 issued by the server.

The same browser-side design is #915's security finding:

- The code-for-token exchange runs in browser JavaScript (`app/api/auth/callback/page.tsx`).
- The resulting `id_token` lives in `sessionStorage`, where any XSS can read it.
- `endZitadelSession` needs that stored `id_token` as the `id_token_hint` for sign-out.

## Goal

Every step before the credential card is a server 302. The browser never holds an `id_token`, PKCE verifier or `state`. Helivanta's own session model does not change: the small `helivanta_session` cookie, the idle deadline (#848), revocation (#781) and first-party renewal (#916).

## Decisions

### D1 — The Go API owns the handshake, not a Next.js BFF

Two new unauthenticated API routes, declared in `bootstrap.UnauthenticatedRoutes`:

- `GET /v1/auth/oidc/start?purpose=&tenant=&login_hint=`. It validates its input against the same purposes `customerSignupSigninStateContract` allows today (`email-login`, `workspace-login` with a tenant UUID, `customer-signup`, `customer-signup-login` with a tenant UUID). It mints `state`, `nonce` and a PKCE verifier, stores them in a sealed cookie (D2), and 302s to Zitadel's authorize endpoint:
  - with `prompt=login`, always;
  - with the org scope for a tenant purpose;
  - with `login_hint` when given (length-bounded as today).
- `GET /v1/auth/oidc/callback?code=&state=`. It opens the sealed cookie, checks `state` in constant time and expires the cookie, then exchanges the code with the verifier at Zitadel's token endpoint. It verifies the `id_token`, including its `nonce`, with the existing verifier. It then runs the existing `Login` decision, unchanged, as a function rather than over HTTP, which keeps the tenant binding from the state purpose. Finally it sets `helivanta_session` and 302s to `/dashboard`. A `customer-signup` purpose instead runs the existing signup continuation and 302s to `/signup`.

The Go API, not Next.js, because it already holds the login-client PAT and the session signing key, and #915 argues against a second secret holder. Next.js stays a proxy: `/api/v1/*` already reaches the API.

### D2 — Handshake state in one sealed, short-lived cookie

`helivanta_oidc` holds `{state, nonce, verifier, purpose, tenant, issued_at}`:

- sealed with AES-GCM under a key derived from the session signing key (HKDF, info `helivanta-oidc-handshake-v1`);
- `HttpOnly; Secure; SameSite=Lax; Path=/api/v1/auth/oidc`;
- `Max-Age` of 60 minutes, the same as the browser's started-sign-in lifetime today (`staleStateAgeInSeconds`, commit `c7e8ba83`). A first sign-in includes finding and setting up an authenticator app, and a shorter lifetime strands the person after every step succeeded (#1767). The cookie is single-use and PKCE-bound, so the longer lifetime does not widen what a stolen code can do.

`Lax`, not `Strict`: the callback is a top-level cross-site navigation from Zitadel, and `Strict` would drop the cookie. A fresh start overwrites any earlier cookie, so two tabs racing a start leaves the later one winning and the earlier callback refused. The refusal lands on the landing page with the existing "start again" wording, and the person loses nothing. The size is bounded and checked at mint, with the console's guard ported per #915: refuse loudly with the byte count, and warn at 90%.

### D3 — `/login` decides on the server

`app/login/page.tsx` becomes a server component at the top. It reads the request, decides, and redirects before rendering:

| Request                      | Answer                                                                                                                                                    |
| ---------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `?authRequest=…`             | Render the credential card, as today.                                                                                                                     |
| `?find=accounts`             | Render the emailed-code finder, as today.                                                                                                                 |
| `?workspace=<uuid>&start=1`  | 302 to `/api/v1/auth/oidc/start` with `workspace-login` for that tenant. This is the signup hand-off and the workspace form of **Sign in again** (#1830). |
| `?workspace=<uuid>`          | Render the landing with its button, which starts `workspace-login` for that tenant, as today.                                                             |
| `?again=1`                   | 302 to start with `email-login`, without consulting the live session (#1830 D1).                                                                          |
| A session-end cookie (D5)    | Render the landing with its wording and button, and clear the cookie.                                                                                     |
| A `helivanta_session` cookie | Render the client session check, as today. A cookie is not proof of a session, and the check can rotate it.                                               |
| None of the above            | 302 to start with `email-login`.                                                                                                                          |

A tenant that is not a lowercase UUID is refused by start, never guessed. Only the URL pins a workspace ([#1828 D1](2026-11-24-no-sign-in-routing-by-memory-design.md)): there is no remembered-workspace cookie, and nothing stored in the browser chooses the workspace. **Not your workspace?** on a pinned card links to plain `/login`, the last row.

The common case, a fresh visitor with no cookie, therefore sees exactly one page: the card.

### D4 — Sign-out ends the Zitadel session server-side

The browser no longer has an `id_token` to pass as `id_token_hint`. `POST /v1/iam/me/sign-out` already writes the revocation watermark. It additionally ends the Zitadel session that the session claims record:

- The callback stores the `id_token`'s `sid` in `pkg/session.Claims` as `ZitadelSessionID`, which adds a few dozen bytes.
- Sign-out calls `DELETE /v2/sessions/{sid}` with the login-client PAT.

This depends on spike 1 below. `loginclient.DeleteSession` today sends the session's own token with the delete, and Helivanta holds that token only for sessions it created itself. If the PAT alone cannot delete the session, the fallback in spike 1 applies.

- It answers JSON, as before; the shell's `POST /logout`, which calls it server to server, answers the browser, and the browser then navigates to `/login` (or to `/login?signout=failed` when the sign-out was not confirmed). The browser never navigates to Zitadel's end-session endpoint again.
- It admits a session past its idle deadline, on that route alone (`authn.IdleTolerantRoute`): idle teardown must still revoke and end the Zitadel session. Signature, `exp` and the watermark are still checked, and ending a session never gains privilege.

Fail direction: if the Zitadel delete fails, the Helivanta session is still revoked and the cookie cleared (#781's watermark is what protects the next user). `prompt=login` on every interactive start (D1) means a surviving Zitadel session can never sign the next person in silently. The failure is logged at error level so a delete that is never working is visible.

### D5 — Session-end marks become a cookie the server can read

`SIGNED_OUT_MARK` and `IDLE_ENDED_MARK` move from `sessionStorage` to one cookie, `helivanta_ended`, with value `signed_out` or `idle`:

- `HttpOnly; Secure; SameSite=Lax; Path=/login`;
- `Max-Age` of 5 minutes;
- set by the sign-out and idle-teardown responses;
- read and cleared by D3.

This keeps #847: arriving after a sign-out shows the button, never a start. It stays per-browser rather than per-tab. That is a deliberate change: today a second tab of the same browser arriving at `/login` in that window would auto-start. With this design, that tab shows the button for up to five minutes, which is the safer reading on a shared terminal.

### D6 — What leaves the browser

The following are deleted:

- `oidc-client-ts`, `lib/oidc.ts`, `packages/ui/src/zitadel-session.ts`;
- the `sessionStorage` user store;
- `app/api/auth/callback/page.tsx`;
- `exchangeIdToken` and the raw-fetch exception in `docs/standards/frontend.md` §3 for it.

The exception for `renewSession` remains.

`POST /v1/auth/login` (id_token in the body) stays only while a deploy is in flight, then goes in the same release train. D7 orders this.

### D7 — Cutover order

1. **Zitadel.** Add `https://helivanta.app/api/v1/auth/oidc/callback` (and the dev equivalent) to the app's redirect URIs in `scripts/zitadel-bootstrap.mjs` and `tesserix-k8s` `zitadel-bootstrap` values, alongside the old one.
2. **One Helivanta release** ships D1–D6. Old tabs holding a browser-started request still complete through the old callback page until it is removed, because both URIs are registered.
3. **Next release** removes the old redirect URI, the old callback route and `POST /v1/auth/login`'s id_token path.

## Decisions that need agreement

- **Public client with PKCE versus confidential client.** #915 proposed a confidential client. This spec keeps the app a **public client with PKCE**: the verifier never leaves the server and the sealed cookie, so a stolen code cannot be exchanged. That avoids a new client secret to provision through OpenBao → ESO. Switching to `private_key_jwt` later is a provisioning change only. **Agreed by the D1 author on 2026-11-28.**
- **D1/D4a of the 2026-08-15 design.** D1's "public client in the browser" premise is replaced. D4a stands: no refresh token, no `offline_access`, and renewal remains first-party.

## Must be proven before implementation (spike, dev Zitadel)

1. That the `id_token`'s `sid` equals the v2 session id, and that the login-client PAT may `DELETE /v2/sessions/{id}` without that session's token. The existing `loginclient.DeleteSession` sends the token, so this is not yet shown. If either fails, D4 falls back to a server-built end-session redirect with `client_id` and `post_logout_redirect_uri`, whose behaviour without `id_token_hint` must then be verified the same way.
2. That `SameSite=Lax` cookies on `/api/v1/auth/oidc` survive Zitadel's 302 in Chromium, Firefox and Safari, as an e2e assertion.

Both run in CI (slice 0, agreed 2026-11-28):

- Spike 1 is `e2e/tests/oidc-session-delete.spec.ts`, against the e2e job's real Zitadel.
- Spike 2 is `e2e/oidc-spike/handshake-cookie.spec.ts` in the `oidc-spike` job, on Chromium, Firefox and WebKit. It uses two local servers on different sites (localhost and 127.0.0.1). The dev hosts `*.localhost` count as one site, so they cannot show a cross-site hop. A Strict control cookie proves the hop really is cross-site. The servers use plain HTTP, so the cookie is not `Secure` there.

### Spike results (CI, 2026-11-28, PR #1917)

1. **Proven.** Against the e2e job's real Zitadel, the `id_token`'s `sid` is the v2 session of the same user. `DELETE /v2/sessions/{sid}` with the login-client PAT alone, without the session token, returns 200, and the session then reads 404. D4 needs no fallback.
2. **Proven.** On Chromium, Firefox and WebKit, the `Lax` cookie on `/api/v1/auth/oidc` reached the callback after a cross-site 302. The `Strict` control did not reach it.

## Implementation notes and residual risks (slice 2, 2026-11-29)

- **Freshness is checked, not trusted.** `prompt=login` is a request. The callback also refuses an `id_token` whose `auth_time` is before the handshake's `issued_at`, less the one-minute clock-skew allowance (OIDC Core 3.1.2.1). A reused live Zitadel session keeps its original `auth_time`, so this check is what makes "a surviving Zitadel session never signs the next person in" structural.
- **Single use is a ledger, not the seal.** The callback records the state's hash in `iam_oidc_handshakes` before the code exchange, and refuses a second use. The row expires at `issued_at` + 60 minutes + the skew allowance, so a replica with a lagging clock cannot open a seal whose row was already swept. If the ledger cannot be written, the callback refuses.
- **More than one handshake cookie is refused** (`cookie_ambiguous`), as the signup receipt is.
- **Residual: a sibling host can plant a handshake.** A cookie set for `.helivanta.app` by another `*.helivanta.app` host would reach the callback. If it is the only cookie, it can complete a sign-in the attacker started, which is login CSRF. Every `*.helivanta.app` host must therefore stay first-party. A `__Host-` prefix would close this, but it requires `Path=/`, which is incompatible with scoping the cookie to `/api/v1/auth/oidc`.
- **Residual: start is a cross-site-triggerable GET.** A third-party page can restart a victim's sign-in and prefill `login_hint`. This is a nuisance and availability matter only: nothing is granted without the password, and it is consistent with "a later start wins" (D2).
- **Signing-key rotation strands in-flight sign-ins.** The handshake key derives from the session signing key. After a rotation, a handshake started before it no longer opens, and the callback lands on the start-again page (fail closed).
- **`POST /v1/auth/login` now records `sid` too.** Because it shares the Login decision, an `id_token` whose `sid` exceeds 128 bytes is refused with 503 `session_unavailable` on both paths. Zitadel's `sid` is an 18-digit snowflake.

## Implementation notes and residual risks (slice 3, 2026-11-29)

- **D3 runs in middleware, the page renders.** A `redirect()` thrown by the page streams as a 200 with a meta refresh under `app/loading.tsx`'s Suspense boundary, which is the intermediate page D3 removes. `apps/shell/lib/login-decision.ts` holds the table once; `middleware.ts` answers its redirect rows with real 302s and `app/login/page.tsx` re-runs it for what it renders.
- **The session-end cookie reaches the page in a header.** Middleware expires `helivanta_ended` on the response, and Next can show the page a cookie its middleware deletes as already gone, so the value is passed in `x-helivanta-ended`, which middleware always overwrites on `/login`: a browser cannot supply its own.
- **An unknown `helivanta_ended` value counts as ended** (the button, neutral wording), never as "nothing ended" (#847).
- **`?workspace=<tenant>&start=1` and `?again=1` start even right after a sign-out.** They come before the session-end row in the table: both are links a person just clicked, and the #847 race (a start racing Zitadel's teardown) no longer exists, because the Zitadel session is deleted server-side before the browser reaches `/login`.
- **Who sets the cookie.** The shell's `POST /logout` answers the browser, so it sets `helivanta_ended`: `signed_out` after a confirmed revoke, `idle` for idle teardown whether or not the revoke answered (an idle session is refused by the API anyway), nothing for a session that ended for another reason or a failed sign-out. `POST /v1/iam/me/sign-out` sets `signed_out` too, for a caller that reaches the API directly.
- **A failed sign-out fails closed for the terminal, and can still be finished.** When the API does not confirm, `POST /logout` answers 502, drops `helivanta_session`, and moves the token into `helivanta_signout_pending` (`HttpOnly; Secure; SameSite=Strict; Path=/logout`, `Max-Age` = the token's remaining `exp`, at most 15 minutes). Nothing reads that cookie as a session (`authn` and `middleware.ts` read `helivanta_session` only, both tested). The browser lands on `/login?signout=failed`, a D3 row checked first, which renders "Sign-out didn't finish" with "Sign out again" and never runs the session check. The retry posts `/logout`, which revokes the pending token; only then does it clear it and show the signed-out landing, and on failure it keeps it and stays. With neither cookie, `/logout` answers ok: this browser holds nothing to revoke. A 401 counts as nothing left to revoke only when its code proves the token dead everywhere: `unauthenticated`/"credential revoked" (the watermark), `session_expired` (past `exp`; `pkg/authn` now tells it apart from a token it cannot verify), or `session_idle` when idle teardown asked. Any other 401, a bad signature or unknown key included, is a failure and the token stays pending. The copy ("Sign-out didn't finish", "Sign out again before you leave this computer.", "Sign out again") was approved by the user on 2026-11-30.
- **Idle teardown ends this session only, as #848 D6 requires.** `POST /logout?ended=idle` calls `POST /v1/iam/me/sign-out?scope=session`, which deletes this token's recorded Zitadel session and writes no watermark, so the person's other sessions stay valid; explicit sign-out still revokes everywhere. Its token is already refused by its idle deadline, so an unconfirmed idle teardown lands on the inactivity wording, never on the failed sign-out page, and holds no pending token.
- **Only a document navigation starts.** Middleware answers `/login`'s start rows and `/api/v1/auth/oidc/start` itself with 204 for anything else. Next 16 strips `rsc`, `next-router-prefetch` and the other flight headers before middleware runs, so this is decided by Fetch Metadata (`sec-fetch-dest` must be `document`; a browser sending none counts as navigating), plus any prefetch hint that does arrive. Found by the #847 e2e: after sign-out, the router re-prefetched the rail's zone links, which 307'd to `/login`, which 302'd into start three times, each overwriting the handshake cookie. `/login` links that can reach a start row are also `prefetch={false}`, and both `/login` answers are `Cache-Control: no-store`.
- **The old callback route redirects.** `/api/auth/callback` stays registered in Zitadel until slice 4, so a sign-in a tab started before the deploy lands there; it now 302s to `/login?again=1` instead of a 404.
- **`POST /v1/auth/login` e2e coverage now mints its own ID token** (`e2e/tests/support/id-token.ts`, PKCE against the old redirect URI) until slice 4 removes that path.
- **The first renewal after a sign-in is at the floor.** The API's callback 302s to `/dashboard` and cannot hand the browser `renew_at`, which the removed browser callback page stored, so `SessionRenewal` holds no schedule after every sign-in. It now renews at `FIRST_RENEWAL_DELAY_MS` (the 30s floor) instead of the five-minute fallback, which lost every session under a five-minute `SESSION_TTL` (the renewal e2e fixture's 180s, and any TTL down to the 90s minimum). The server's `renew_at` schedules every renewal after that.
- **Residual: the login card clears the permissions cache** that the removed browser callback cleared, on mount; the server callback cannot reach `localStorage`.

## Implementation notes and residual risks (slice 4, 2026-11-30)

- **Nothing called `POST /v1/auth/login` but tests and one dev script.** After slice 3 the shell, `@helivanta/api`, the Global API (which proxies by prefix and names no route) and customer onboarding (`POST /v1/auth/signup/sign-in` is its own route) send nothing to it. Its callers were `e2e/tests/ratelimit.spec.ts` (through `support/id-token.ts`) and `scripts/zitadel-verify-login.mjs`. The route is removed entirely, not just its body path: it had no other body. It is gone from `bootstrap.UnauthenticatedRoutes` and `MountUnauthenticated`, the release manifest, the contract inventory and the access inventory, and `TestIDTokenLoginRouteIsGone` pins the 404.
- **The decision stays, and so do its tests.** `issueSession` (budget, membership, native credential evidence, idle-deadline carry, mint) is what the callback runs. Its tests now drive it directly through `IssueSessionForTest` and assert the refusal stage the callback logs, not an HTTP status the callback never answers. Dropped with the route: the malformed-body and bad-token cases (the callback's `id_token_invalid` test covers the second), the byte-identical refusal-body test (every callback refusal is the same redirect) and `TestLoginAndRenewAgreeOnRenewAt` (the callback answers no `renew_at`).
- **The per-subject budget is a Go test, not an e2e.** A flood through the callback needs a full password sign-in per attempt, slower than the `login:` bucket's 3s refill, so it cannot trip the budget deterministically, and the callback's refusal is the start-again redirect, so there is no `Retry-After` to check. `TestLogin_RefusesOverBudget`, `TestLoginThrottledMakesNoRolesListCall` and `TestLogin_BudgetIsPerSubject` carry the claim; refill is `pkg/ratelimit`'s own test. `LoginRateLimitRule` stays: the callback's `issueSession` still draws on it.
- **`scripts/zitadel-verify-login.mjs` now drives the API's own handshake**: start, a Zitadel v2 password sign-in on the authorize URL start returned, then the callback with the handshake cookie, asserting a 302 to `/dashboard` with `helivanta_session`. It no longer exchanges the code itself.
- **The old redirect URI is removed everywhere it was registered**: the dev bootstrap (its full `oidc_config` PUT drops it from an existing app on rerun), and the production claim in `tesserix-k8s` `k8s/operators/zitadel/claims/helivanta.yaml`. `oidc-callback-registered.spec.ts` asserts each dev app now refuses it. The shell's middleware no longer treats `/api/auth` or the bare `/api/v1/auth/login` as public.
- **Residual: the production app is reconciled by the identity operator from the claim.** Whether the live `helivanta-web` app drops the URI is that operator's behaviour; confirm it in Zitadel after Argo applies the claim. Until then the URI is registered but nothing serves it, so a sign-in sent there ends at a 401 or 404 in the shell and never reaches a session.

## Not in scope

Renewal and idle timeout (unchanged), passkeys (#422), enterprise SSO (#423), D10 and D11 of #1751. D11 builds on this spec's callback, not on `oidc-client-ts`, so it waits for it.

## Verification

- **Go:** start 302s with PKCE S256, `prompt=login`, the org scope only for tenant purposes, and the cookie sealed and size-bounded.
- **Go, callback refusals:** the callback refuses a missing cookie, a mismatched `state`, a reused cookie, an expired cookie, a wrong `nonce` and a tampered seal. Each is refused with the start-again landing and no session.
- **Go, callback success:** a good callback sets `helivanta_session` and expires `helivanta_oidc`.
- **Go, sign-out:** sign-out deletes the recorded Zitadel session. A failed delete still revokes and clears.
- **Next:** `/login` with no cookies 302s to start before any HTML is rendered; with `helivanta_ended` it renders the landing and clears the cookie.
- **e2e:**
  - home → card with no intermediate page;
  - sign-out → a different user signs in (#847);
  - the #781 replay test rewritten: there is no browser token left to replay, so it asserts there is none in any storage after sign-in;
  - `e2e/tests/csp.spec.ts` stays clean.
- **Contracts:** `UnauthenticatedRoutes`, `release-capabilities.json`, `docs/api/domains/platform.md`, `go run ./cmd/contractdocs`.
