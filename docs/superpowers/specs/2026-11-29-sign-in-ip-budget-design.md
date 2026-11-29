# Sign-in page budget sized for a building, not a person

**Issue:** [#1278](https://github.com/tesserix/helivanta/issues/1278).

## Problem

The sign-in page's routes that have no verified subject yet are limited per client IP:

- `GET /v1/auth/login/request/:id`;
- `POST /v1/auth/login/password` (IP bucket);
- `POST /v1/auth/login/account`;
- `POST /v1/auth/login/password-change`.

They draw on `bootstrap.LoginRateLimitRule`: 20 a minute, burst 10. That rule was sized for **one subject's** sign-in exchanges on `POST /v1/auth/login`. Every person behind one hospital NAT or proxy address therefore shares one person's budget. About ten people opening the sign-in page within a few seconds at a shift change get "too many sign-in attempts". The e2e suite sees the same thing from 127.0.0.1.

## Decisions

### D1: a separate per-IP rule

`bootstrap.SignInIPRateLimitRule(cfg)` is `Rate = RATE_LIMIT_SIGNIN_IP_PER_MIN` (default 300) a minute, `Burst` 60. The four routes above take it. `LoginUIHandlers.limit` is that rule.

Basis: a large hospital behind one address, at a shift change, has a few hundred staff signing in over a quarter of an hour. Each sign-in costs about three of these requests: the auth request, the password, and sometimes the account choice. 60 at once covers a ward's worth of people opening the page in the same few seconds. 300 a minute refills that in 12 seconds and admits roughly 100 sign-ins a minute, sustained.

Unchanged:

- the per-subject `login:` budget (`LoginRateLimitRule`, `POST /v1/auth/login`);
- the factor and enrolment budgets (`FactorRateLimitRule`, six-digit code guessing);
- the per-email password bucket (`emailPasswordRule`, five failures then one every three minutes).

The per-email bucket and Zitadel's ten-attempt lockout are what bound guessing against an account. A larger per-IP budget lets one address try more _different_ accounts. Each of those accounts is still bounded by its own email bucket and lockout. That is the trade, and it is the right one: the per-IP budget is a capacity control for the shared Zitadel instance, not the brute-force control.

### D2: the client address must be the real client

The key is `c.ClientIP()`. It honours `X-Forwarded-For` only when the connecting peer is in `TRUSTED_PROXY_CIDRS`. Production sets `10.20.0.0/16`, the pod CIDR. The chart marks that value as an inference never checked against a live request.

The production API runs with an Istio sidecar (`istio-init`, REDIRECT interception). In that mode the app's peer is usually the sidecar on a loopback address, not the gateway pod. If so, `ClientIP()` is the same address for every request, and **every user in production shares one per-IP budget**. That would be worse than the problem this issue names.

This slice cannot settle that from source, and reading inside the production pod needs the user. So:

- The `login: auth request read` log line gains `client_ip_class`: `loopback`, `private`, `public` or `invalid`. It also gains `peer_class` for the connecting peer. Neither field logs the address itself. One day of production logs then answers D2 without anyone exec-ing into a pod. All loopback means the trusted-proxy value is wrong for a sidecar.
- Correcting `TRUSTED_PROXY_CIDRS` is a tesserix-k8s change made on that evidence. It is not guessed here.

## Not covered

- Changing the per-subject login budget, the factor budgets or the email bucket.
- Changing `TRUSTED_PROXY_CIDRS` (D2: evidence first).

## Verification

- Go: 60 distinct sign-ins' worth of auth-request reads from one IP within a second are admitted under the new rule, and they would have been refused under the old one. A flood beyond the burst from one IP is still refused with 429. A different IP is unaffected.
- Go: `client_ip_class` and `peer_class` classify loopback, private, public and invalid addresses. The log line carries the classes and never the address.
- Config: `RATE_LIMIT_SIGNIN_IP_PER_MIN` defaults to 300 and follows the existing fail-open parse for a mistyped value.
