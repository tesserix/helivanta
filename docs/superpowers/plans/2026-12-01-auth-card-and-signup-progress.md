# Auth card, signup progress and one handoff message — plan

Issue: #1937. Spec: `docs/superpowers/specs/2026-12-01-auth-card-and-signup-progress-design.md`.

## D1 Elevated card

- `packages/ui/src/branding.tsx`: `LoginSurface` wraps `children` in
  `<div className="login-card">` inside `.login-content`; the content column
  widens by the card's padding so the form keeps its 400px width.
- `packages/ui/styles.css`: `.login-card` rule (tokens only: `--card`,
  `--border`, `--radius-xl`, one `--hms-shadow` `color-mix` shadow, padding
  1.5rem, 2rem from `sm`); the `AuthCardCentered` neutraliser is rescoped from
  `.login-content > div` to `.login-card > div`, so it cannot reach the card.
- Tests: `branding.test.tsx` (one `.login-card`, children inside it);
  `login-card-styles.test.ts` (the card rule reads tokens only; the neutraliser
  targets the card's children, never the card).

## D2 Signup progress

- New `apps/shell/components/signup-progress.tsx` (`SignupProgress`, five
  steps, `<ol aria-label="Signup progress">`, `aria-current="step"`, tick plus
  sr-only "completed" on completed steps).
- `apps/shell/lib/setup-resume.ts`: `markSetupResume("signup" | "staff")`;
  `peekSetupResume`/`takeSetupResume` return the journey or `null`. Callers:
  `lib/signup-signin.ts` (staff), `app/signup/verify/verification.tsx` (signup),
  `app/login/login-card.tsx` (reads once at mount).
- `app/signup/signup-form.tsx`: indicator above the heading for the
  organisation, owner and "Check your email" screens (the release check moves
  up to the form so an unavailable registration shows no indicator).
- `app/signup/verify/verification.tsx`: Verify email / Password on the form,
  Secure account on "Setting up your workspace" and "Signing you in".
- Tests: `signup-progress.test.tsx` (each stage's completed/current/future
  ARIA); `setup-resume.test.ts` (round trip, unknown value, storage refused);
  `signup-form.test.tsx` and `verification.test.tsx` (indicator per screen);
  `signup-signin.test.ts` (staff journey written); e2e
  `customer-signup.spec.ts` expects the `signup` journey.

## D3 One handoff message

- `login-card.tsx`: `AuthChromeLoading` reads the note after hydration and
  renders "Signing you in" (with the indicator for signup) when present; the
  `if (resuming)` paragraph becomes the same card.
- `verification.tsx`: "Signing you in" keeps its heading; its status becomes
  the spinner.
- Tests: `login-resume.test.tsx` (resume card inside `.login-card`, heading
  "Signing you in", indicator only for signup); `login.test.tsx` (unchanged
  wording without a note).

## D4 Account ready

- `login-card.tsx`: `EnrollStep` takes the journey; both enrol views open
  with "Your account is ready" and the approved text when a journey is set,
  plus the indicator for signup.
- Tests: `login-resume.test.tsx` (signup: ready text and indicator; staff:
  ready text, no indicator; no journey: neither).

## D5 Factor steps

- `login-card.tsx`: `FactorHeading` (h1, optional icon, the typed login name
  kept in `LoginFlow` state); `SecurityKeyStep` shows Try again whenever not
  pending; `StartAgainButton quiet` renders a link-style control on the key and
  code steps.
- Tests: `login.test.tsx` (headings and name, focus, Try again hidden while
  pending and shown idle without an error, action order, Start again demoted).

## Checks

Vitest for `apps/shell` and `packages/ui`, eslint and `tsc` for both,
prettier `--check` on touched files. No builds, containers or Playwright.
