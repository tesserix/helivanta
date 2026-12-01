# Auth pages: elevated card, signup progress, one handoff message — design

Issue: #1937 (from the owner's production signup test, 2026-12-01, auth audit run).
Supersedes: the card-stripping rule from #1090 (`packages/ui/styles.css`
`.login-content > div, .login-content > div > div`), and #1853 D1's "one
centred card" now means a visible card, not an unframed column.

## Problem

1. **No card.** Every auth page draws its form straight on the page
   background. `@tesserix/web`'s `AuthCardCentered` has a surface, border and
   shadow, but `styles.css` strips all three inside `.login-content` (#1090).
   The owner wants an elevated card.
2. **No sense of progress in signup.** Signup spans five screens across two
   routes (`/signup`, `/signup/verify`) and `/login` (the first security
   setup). Nothing says which step the person is on or how many remain.
3. **Four messages for one handoff.** After the password is set the person
   sees, in turn: "Setting up your workspace" → "Signing you in"
   (`verification.tsx`) → "Sign in to continue." + spinner
   (`AuthChromeLoading`, `/login`) → "Opening sign-in…" (`login-card.tsx`,
   `if (resuming)`), the last one a bare `<p>` with no layout, so it renders in
   the top-left corner.
4. **The security setup doesn't say the account exists.** The enrol step
   opens straight on the factor choice.

## Decisions

### D1 The card is structural, drawn by `LoginSurface`

`LoginSurface` (`packages/ui/src/branding.tsx`) wraps `children` in one card
element (class `login-card`) inside `.login-content`. Every auth page already
renders through `LoginSurface` (#1853 D1), so every page, loading state and
landing gets the card without each page remembering to add one. The existing
neutralising rule for `AuthCardCentered`'s own surfaces stays, scoped so it
can't strip the new card, so there is exactly one frame.

Card look, tokens only (frontend.md §7; raw colours are lint errors):

- background `var(--card)` on `var(--background)`;
- `1px solid var(--border)`;
- radius from the shared scale (`var(--radius-xl)`, or the nearest existing step);
- soft shadow built from `--hms-shadow` with `color-mix` (low alpha, small
  offset and blur), one value, defined once in `styles.css`;
- padding 2rem from `sm`, 1.5rem below;
- below `sm` the card keeps its border and radius and the existing page
  gutter, so it still reads as a card on a phone.

The split entry page keeps its ink story panel; the card sits in the content
column.

### D2 Signup progress indicator

A `SignupProgress` component in `apps/shell/components/` shows five steps,
copy approved by the owner 2026-12-01:

**Organisation → You → Verify email → Password → Secure account**

- An `<ol>` with an accessible name ("Signup progress"); the current step has
  `aria-current="step"`; completed steps show a tick and say "completed" to
  assistive tech; future steps are muted. Labels stay visible on phones (wrap
  or compact, never hidden behind a tooltip).
- Placed inside the card, above the page heading.
- Mapping:
  - `/signup` organisation step → Organisation; owner step → You;
  - `/signup` "check your email" and `/signup/verify` email phase → Verify email;
  - `/signup/verify` password phase → Password;
  - "Setting up your workspace", "Signing you in" and the `/login` enrol step
    reached from signup → Secure account.
- On `/login` the indicator shows only when the page was reached from customer
  signup. The setup-resume note (`lib/setup-resume.ts`) records which journey
  set it: `markSetupResume("signup" | "staff")`. `/login` reads the journey
  once at mount (before `takeSetupResume` consumes it) and keeps it for the
  page's life. The note stays non-secret and cosmetic: missing or unreadable
  storage means no indicator, never a broken sign-in (fail toward the plain
  card).

### D3 One handoff message

From the moment the password is set until the security setup (or the
dashboard, if no setup is needed), every screen shows the same card content:
heading **"Signing you in"**, a spinner with `role="status"`, and (from
signup) the progress indicator on Secure account.

- `verification.tsx` already shows "Signing you in"; it keeps it.
- `AuthChromeLoading` shows "Signing you in" instead of "Sign in to continue."
  when a setup-resume note is present; otherwise it is unchanged.
- The `if (resuming)` bare `<p>` is replaced by the same card content inside
  `TenantLoginLayout`/`AuthCardCentered`.

"Setting up your workspace" stays before it: that wait is real and has its own
copy.

### D4 First security setup says the account is ready

When the enrol step is shown on a `/login` page reached from a setup journey
(signup **or** staff invitation; both just created the account), the step
opens with, copy approved by the owner 2026-12-01:

- Heading: **"Your account is ready"**
- Text: **"Now secure it. Add a passkey or an authenticator app. You'll use it each time you sign in."**

then the existing choice. An existing user whose organisation newly requires a
factor keeps the current enrol wording (their account isn't new).

### D5 Sign-in factor steps name themselves

Added to #1937 by the owner on 2026-12-01. The security key step and the
authenticator code step (`login-card.tsx`) open with their own `h1` under the
layout's brand mark, copy approved by the owner 2026-12-01:

- security key: **"Use your security key"**, with a decorative key icon
  (`aria-hidden`);
- authenticator code: **"Enter your authenticator code"**.

Under the heading, the email or username typed on the credential card, when
the page has it. No API call is added for it: a sign-in resumed after a setup
page typed no name, so it shows none. The key step's instruction stays
"Insert or touch your security key."

Security key actions, in order:

1. **Try again**, the primary button, whenever no ceremony is in progress
   (not only after an error). The step still starts the key once on its own,
   and the button is hidden while a ceremony runs, so two never overlap.
2. "Use your authenticator app instead", when offered.
3. **Start again**, demoted to a small link-style control at the bottom (same
   behaviour); the code step demotes it the same way.

Focus is unchanged (#1854 D2): the key step's heading takes focus; the code
step focuses its first digit.

## Not covered

- Recovery, Find my accounts and staff acceptance get the card (D1) but no
  progress indicator; their flows are reviewed in the audit's flow
  simplification items.
- No change to the hosted credential page or to sign-in behaviour; this is
  presentation and copy only.

## Tests

- Vitest (`renderWithProviders`): `SignupProgress` marks completed/current/
  future steps with the right ARIA for each stage; `LoginSurface` renders one
  `.login-card` around its children; `/login` resume renders "Signing you in"
  inside the card (not a bare paragraph); `AuthChromeLoading` wording with and
  without a setup note; the enrol step shows "Your account is ready" only with
  a setup journey, and the indicator only for `signup`; `markSetupResume`
  journey round-trip and storage-refused fallback; the factor steps' headings
  and account name, Try again hidden while a ceremony runs and shown when idle
  with or without an error, and the action order.
- e2e: existing auth specs and `smoke.spec.ts` selectors keep passing;
  `csp.spec.ts` stays clean.
