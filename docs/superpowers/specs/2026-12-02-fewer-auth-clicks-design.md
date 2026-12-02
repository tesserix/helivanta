# Fewer auth clicks and one card layout

Issue: [#1947](https://github.com/tesserix/helivanta/issues/1947) (owner's production test 2026-12-02; auth audit
A7, A12, A13, A17, A18, A25 and flow simplification F2–F6).
Status: owner-approved scope and copy ("Password updated", "Didn't get it? Send a new code", "Sign in"); F3 is not
implemented here and waits for an owner decision (section F3).
Builds on: [server-side OIDC handshake](2026-11-20-server-side-oidc-handshake-design.md) (#915 D3–D5, C1),
[auth card](2026-12-01-auth-card-and-signup-progress-design.md) (#1937), [one Forgot-password flow](2026-12-01-one-forgot-password-design.md)
(#1939), [sign-in never routes by memory](2026-11-24-no-sign-in-routing-by-memory-design.md) (#1828),
[Sign in again starts fresh](2026-11-24-sign-in-again-starts-fresh-design.md) (#1830).

No API, event, permission, schema or migration changes. Recovery proofs, capabilities and command semantics
(#1856, #1939) are unchanged; only when the browser issues `prepare` changes.

## Decisions

### D1 Recovery: the new-password form follows the code (F2, A13)

`apps/shell/app/recover-password/password-recovery.tsx`. Today `ready` / `refused` / `cancelled` show "Your email is
verified. Choose a new password." and a **Choose a new password** button whose only job is to mint a command ID
and call `prepare`. The person decides nothing there.

- When the status read settles on `ready`, `refused` or `cancelled` and the page is not uncertain, an effect mints a
  fresh command ID and runs `prepare` itself. The card shows the existing "Checking recovery securely…" status until
  the form appears.
- **Exactly once per status receipt.** The effect remembers the receipt it prepared for (`dataUpdatedAt` of the
  status query, in a ref) and only records it after the existing `begin()` guard admits the command. React Strict
  Mode's second effect run sees the ref (or `busy`) and does nothing, so there is never a second `prepare` for the
  same receipt. A later receipt (after a refused password, or after **Cancel and start again**) is a new decision
  point and prepares again, which is what the removed button did.
- Never automatic while uncertain: a `prepare` whose answer was lost sets `uncertain`, and the page keeps the
  existing "We couldn't confirm whether that worked. Select Check again…" state. Nothing is retried on its own.
  The `prepared`-without-fresh-command, `processing`, `applied`, `unconfirmed` and unknown-command states, **Check
  again** and **Cancel and start again** are unchanged.
- A refused password keeps its alert ("That password doesn't meet your organisation's password policy. Choose
  another one.") above the new form: `prepare` carries the state it started from, and the form shows the alert
  when that was `refused`.
- **Completion**: heading **Password updated**, the existing line "Sign in with your new password and your usual
  verification method.", one full-width **Sign in** button to the same `/login?authRequest=…` (or `/login`). No
  "Back to sign in" link on that card, and no **Check again**. The audit's toast alternative is not used: the owner
  chose a success card.

The page heading moves from `app/recover-password/page.tsx` into the component so it can name the step:
"Recover your password" everywhere except completion. The component moves from `components/` to `app/recover-password/`, beside its only route: `components/**` may
not draw an `h1` (workspace pages start at `h2`, #1274), and the auth route already owns its heading.

### D2 Code entry (A12)

`apps/shell/components/account-discovery.tsx` (the unscoped recovery code step) and the scoped recovery code step:

- Primary button **Verify** (`MfaCodeForm`'s existing default label), replacing "Verify email" and
  "Verify recovery code". The code still submits itself on the eighth digit.
- Under it one quiet line: "Didn't get it? **Send a new code**" (approved). An uncertain resend in recovery keeps
  its existing **Try sending again** button, because that retry must reuse the delivery ID (#1939).
- "Show my accounts again" is removed. It called `getAccountChoices()` with no proof in this session and answered
  with an API refusal.
- "Use another email" becomes the quiet back link on the code and choice steps.
- The recovery code step drops its rate-limit paragraph; the 429 refusal already states the limits (A16 rule
  applied as signup does).

### D3 Sign-in card: Sign in + Forgot password? (A7, A18, F6)

`apps/shell/app/login/login-card.tsx` `CredentialForm`:

- "Find my accounts by email" is removed. The single card resolves the account from email and password and shows
  the account chooser itself (#1751 D3); recovery has its own one-code flow (#1939).
- A scoped card keeps "Not your workspace? Sign in with your email" (#1820 D3): without it a person on someone
  else's workspace link has no way back to the unscoped card except editing the URL. It is the scoped card's quiet
  link in place of the finder link.
- "Remember my username" is removed with its storage. The field starts empty unless the authorize URL carried a
  `login_hint`; password managers and browser autofill still work (`autocomplete="username"`). Every `/login` load
  deletes `localStorage["helivanta.login.remembered-username"]` (inside `try`, storage may be blocked), so a shared
  terminal stops showing the previous person's email at the next visit, before anyone signs in.

### D4 What `/login?find=accounts` does now

The finder is no longer a sign-in page. The D3 table drops its `find=accounts` row, so such a URL is decided like
plain `/login`: a `helivanta_ended` cookie renders the landing, a session cookie runs the session check, anything
else starts `email-login`. An old bookmark therefore lands on the sign-in card (or the landing right after a
sign-out), never a dead end. `AccountDiscovery` stays only as the unscoped recovery step (`purpose:
password_recovery`), so its finder-only wording and mode are removed. The owner's discovery endpoints are not
changed; recovery uses them.

### D5 Workspace link starts at once (F4)

`apps/shell/lib/login-decision.ts`. `?workspace=<uuid>` with a tenant start accepts now redirects to the scoped
start, exactly like `&start=1`, **unless a `helivanta_ended` cookie is present**, in which case it renders the
landing (the #847 rule plain `/login` already follows). Kept:

- An id start would refuse is never redirected; it renders the landing, whose button shows "Enter a valid
  workspace ID from your workspace link." (#915 D3, audit A5).
- `&start=1` keeps starting even right after a sign-out (#915 "start even right after a sign-out").
- A live session does not change the answer: the start forces a fresh authentication (`prompt=login`), as the
  landing's button did.

### D6 Switch account lands on the credential card (F5, A17)

`apps/shell/components/tenant-picker.tsx`: after a **confirmed** `POST /logout` the browser goes to `/login?again=1`
instead of `/login`. That row starts `email-login` without consulting any session (#1830 D1) and the middleware
clears the session-end cookie as it does for every `/login`. Kept:

- The ConfirmDialog ("You'll be signed out on all your devices.") — revoking every session is destructive.
- The sign-out runs and must be confirmed **before** any navigation, so the current session on this browser is
  ended before the next person signs in (the shared-terminal guarantee).
- An unconfirmed sign-out still goes to `/login?signout=failed`, the first row of the table, which renders
  "Sign-out didn't finish" / "Sign out again" and never runs the session check (#915 C1). It is never skipped.

### D7 What stays, and why

- The signed-out and idle landings after an explicit sign-out or idle teardown (audit F7): a shared terminal must
  not start a sign-in on page load, and the two wordings tell the truth about how the session ended (#847, #848 D6).
  Only the user-menu sign-out and idle teardown reach them now; Switch account does not.
- The start hop (API start → Zitadel → callback): state, nonce and PKCE live in the API's HttpOnly cookie (#915 D1).
- "Check again", "Cancel and start again" and the uncertain recovery states (#1856).
- The account chooser after the password (only for two or more matches).

### D8 One card layout

Every auth card reads: heading naming the step, one line, one full-width primary button, at most one quiet link.
Applied with existing wording only:

- Recovery: step heading (D1), primary buttons full width, "Back to sign in" as the one quiet link (hidden on the
  success card). The email step keeps its secondary "I already have a recovery code" (it is the only way to enter
  a code from another tab) — the one exception, stated here.
- Finder/code: D2.
- Landings (signed out, idle, neutral, failed sign-out): one full-width button; the landing's "Find my accounts by
  email" link goes with the finder (D4), so the landing is **Sign in** only.
- Signup verify (`/signup/verify`) and staff invitation (`/staff/accept`): primary buttons full width; the bare
  "Sign in" links on the failed-start, missing-link and superseded-link states become full-width **Sign in**
  buttons (audit A21), never prefetched (`/login` may start a sign-in, #915 I3).

No new copy beyond the three approved strings.

### D9 Only a real visit consumes the session-end cookie (pre-existing race, found by CI on this PR)

`signout.spec.ts` failed on CI: after a confirmed sign-out the browser reached a fresh sign-in
(`/login?authRequest=…`) instead of "You are signed out.". The trace shows why. `POST /logout` set
`helivanta_ended=signed_out` correctly. Before the browser navigated, router prefetches of protected rail pages
(started while the session was live) were 307'd to `/login` now that the session cookie was gone. Middleware
expired the one-shot cookie on that RSC fetch (it answered 204 or rendered, and still cleared the cookie). The real
navigation 20 ms later found no cookie and took the last D3 row: start `email-login`. On a shared terminal this
throws the next person at a credential form, the exact #847 failure.

This was not caused by this PR: the cookie handling predates it (#915), and the same helper flaked on #1945.
Fix: `middleware.ts` expires the cookie only on a document navigation, the same `isDocumentNavigation` test that
already gates every start. A prefetch still sees the cookie (and so renders the landing row, never a start).
`middleware.test.ts` reproduces it: a prefetch, RSC fetch or stripped Next prefetch with the cookie leaves it in
place, and the following navigation still renders the signed-out landing and clears it. The tests fail without the
fix.

## F3 Signup: start setup when the verification email is sent — not implemented, owner decision needed

### What actually waits today

Reviewed `tesserix/onboarding-service@62a7052` (origin/main, 2026-12-02), `apps/api/internal/onboarding/customer.go`
and `store/customer_signups.go`, plus `docs/hospital-onboarding.md`:

1. `StartCustomer` records the signup. The delivery worker (`DeliverCustomers`, every 10 s, batch of 2 with mail
   on) **already creates the identity claim before verification**: the `ZitadelOrganization` claim with the new
   owner, then sends the verification email (`recorded` → `identity_requested`).
2. The identity operator then reports `OwnerVerificationPending` and **grants no product access** until that exact
   owner has a verified email (onboarding docs, "Zitadel creates the organization and its human owner together").
3. After the owner proves the email (`ProveCustomer`), the next worker pass that leases the row annotates the claim
   (`RequestSecurityReconcile`) to wake the operator instead of waiting for its five-minute drift check
   (onboarding-service#32: "Unverified signups … do not use this path").
4. The worker re-checks the row every 30 s until `HospitalReady` (activated, archive receipt, `Ready`), then calls
   Helivanta's `POST /customer-workspaces` to initialise the business tenant, and the receipt becomes `ready`.

So the part F3 wants to overlap with the inbox is steps 2–4, and every one of them is deliberately gated on the
verified email by the identity owner and the operator. Nothing in Helivanta controls it.

### Options

- **A. Activate before verification.** The operator activates and archives the organisation and onboarding
  initialises the Helivanta tenant while the email is unproven; sign-in still needs the verified email. Changes the
  operator (`tesserix-operators`) and onboarding-service. Risks: anyone can create live tenants, organisations and
  archives with any email (squatting someone else's address or a hospital's name; resource abuse bounded only by the
  mail budgets); never-verified tenants need a reaper, and onboarding-service holds create/get on claims but **not
  delete**; the first-registrant-becomes-owner policy ("automatic onboarding after verified signup") is weakened. Not
  recommended.
- **B. Shorten the verified path (owner-local, low risk).** Keep the verification gate; remove the polling slack
  after it: `ProveCustomer` requests the reconcile annotation in the same request (or marks the row due now) instead
  of waiting for the next lease, and a verified-but-pending row is re-checked sooner than every 30 s. Saves up to the
  10 s tick plus a 30 s retry per hop. onboarding-service only, no contract change.
- **C. Pre-stage what does not depend on the owner.** Let the operator prepare the organisation's non-access parts
  (project grant scaffolding, archive) while `OwnerVerificationPending`, leaving only the owner grant and `Ready` for
  after verification. Needs the operator owner's design and a measurement of which step dominates the 1m40s.

### Recommendation

Measure first (timestamp proof → annotation → operator `Ready` → `customer-workspaces` → `ready` on one dev signup),
then do **B** in onboarding-service; consider **C** only if the measurement shows the operator's post-verification
work dominates. Decline **A**. Until then the signup wait (A25) stays as it is. This PR therefore references #1947
rather than closing it.

## Tests

- `lib/login-decision.test.ts`, `middleware.test.ts`: `?workspace=<uuid>` redirects (302 to the scoped start) with
  no session-end cookie and with a session cookie; renders with the cookie; an invalid id renders; `&start=1` still
  starts after a sign-out; `?find=accounts` follows the plain `/login` rows (start, session check, landing).
- `tenant-picker.test.tsx`: confirmed switch goes to `/login?again=1`; unconfirmed still `/login?signout=failed`;
  the sign-out completes before the navigation.
- `login.test.tsx`: unscoped card has **Forgot password?** and no "Find my accounts by email" or "Remember my
  username"; a stored remembered username is not prefilled and is deleted on load; the landing has **Sign in** only.
- `password-recovery.test.tsx`: verified → form with exactly one `prepare` (also under `React.StrictMode`); refused
  → alert + new form with a fresh command ID; cancelled → form; uncertain prepare → no automatic retry; completed →
  heading "Password updated" and one **Sign in** button to the login URL, no "Back to sign in".
- `account-discovery.test.tsx`: code step shows **Verify**, "Didn't get it? Send a new code", "Use another email";
  no "Show my accounts again".
- `verification.test.tsx`, `acceptance.test.tsx`: failed start / missing / superseded link offer a **Sign in**
  button to `/login`.
- e2e (updated, run in CI): `password-recovery*.spec.ts`, `account-discovery.spec.ts`, `tenant-switch.spec.ts`,
  `security-key-enrol.spec.ts`, `password-recovery-native.spec.ts`, `staff-mfa-native.ts` (workspace links now start
  at once).

## Not covered

- F3 (above): owner decision.
- Audit A2/F1 beyond #1939, A8 (no-auth-request recovery copy), A14–A16 copy changes, A10 single-page signup: their
  proposed wording is not approved.
- Control heights (A20) beyond full-width primaries.
