# Fewer auth clicks and one card layout — plan

Issue: #1947. Spec: `docs/superpowers/specs/2026-12-02-fewer-auth-clicks-design.md`.

## 1. `/login` decision (D4, D5)

- `apps/shell/lib/login-decision.ts`: drop the `find=accounts` row; `?workspace=<valid>` redirects to the scoped
  start when `start=1` or no session-end cookie; otherwise render.
- Tests: `lib/login-decision.test.ts`, `middleware.test.ts`.
- Docs: `docs/api/domains/platform.md` D3 paragraph; #915 spec D3 table rows for `?workspace=` and `?find=accounts`.

## 2. Switch account (D6)

- `apps/shell/components/tenant-picker.tsx`: confirmed → `/login?again=1`.
- Tests: `components/tenant-picker.test.tsx`; e2e `tenant-switch.spec.ts` (lands on the credential card).

## 3. Sign-in card and landing (D3, D4, D8)

- `apps/shell/app/login/login-card.tsx`: remove the remember-username checkbox, read/save helpers and prefill;
  delete the stored key on every `/login` load; remove the finder link from the credential card and landing and the
  finder branch of `RedirectLanding`; scoped card keeps "Not your workspace?".
- Tests: `app/login/login.test.tsx`; e2e `account-discovery.spec.ts`, `security-key-enrol.spec.ts`,
  `password-recovery-native.spec.ts`, `support/staff-mfa-native.ts`.

## 4. Code entry (D2)

- `apps/shell/components/account-discovery.tsx`: recovery-only (drop the `purpose` prop and finder wording);
  **Verify**; "Didn't get it? Send a new code"; no "Show my accounts again"; "Use another email" as the quiet link.
- Tests: `components/account-discovery.test.tsx`.

## 5. Recovery (D1, D2, D8)

- `apps/shell/app/recover-password/password-recovery.tsx`: heading in the component; auto-`prepare` effect guarded by the
  status receipt and `begin()`; refused alert above the form; completed card ("Password updated", one **Sign in**);
  code step **Verify** and "Didn't get it? Send a new code"; full-width primaries.
- `apps/shell/app/recover-password/page.tsx`: heading moves into the component, which moves (with its test) from
  `components/` beside the route (the `components/**` h1 rule, #1274).
- Tests: `app/recover-password/password-recovery.test.tsx` (incl. StrictMode single prepare); e2e
  `password-recovery.spec.ts`, `password-recovery-native.spec.ts`.

## 6. Signup verify and staff invitation (D8)

- `app/signup/verify/verification.tsx`, `app/staff/accept/acceptance.tsx`: full-width primaries; "Sign in" links
  become full-width buttons.
- Tests: `verification.test.tsx`, `acceptance.test.tsx`.

## Checks

Node v24.21.0 (`.nvmrc`), CI `NEXT_PUBLIC_ZITADEL_*` values: `vitest run` for `apps/shell`; `tsc --noEmit` and
`eslint` for `apps/shell`; `prettier --check` on touched files. e2e runs in hosted CI only.
