# Plan: organisation details open on their own; Workforce and workspace security tidy

**Issue:** [#1938](https://github.com/tesserix/helivanta/issues/1938).
**Spec:** [2026-12-01-org-details-and-security-tidy-design.md](../specs/2026-12-01-org-details-and-security-tidy-design.md).

## Constraints

- Copy: only the owner-approved "Add details" and "Add hospital" are new; every
  other string is existing wording.
- No change to the business-profile API, permissions or audit. Two additive
  one-row reads (spec D7); release classification adds them and the two pages.
- Every changed or new component has a Vitest test with `renderWithProviders`;
  each new assertion is checked to fail against the old behaviour.

## Tasks

1. **Details pages (spec D1, D2).** `OrganisationDetailsPage` in
   `apps/shell/components/organization/`, routes
   `apps/shell/app/(workspace)/workforce/hospitals/[hospital]/details/page.tsx`
   and `apps/shell/app/(workspace)/pharmacy/setup/[pharmacy]/details/page.tsx`.
   Classify both in `contracts/release-capabilities.json`, run
   `node scripts/generate-release-capabilities.mjs` and `--check`.
   `BusinessProfilePanel` focuses "Organisation phone" when the form opens from
   `defaultOpen` or "Edit details". Tests: new page test, panel focus test,
   release-capability test.
2. **Prompt (D4).** New hrefs, "Add details" action inside the card. Update
   prompt and dashboard release tests.
3. **Workforce (D5).** Replace the `<details>` panel with the "Add hospital"
   button and on-request form; drop `details=edit`. Pharmacy workspace drops
   `details=edit`. Update `page.test.tsx`, `hospital-deep-link.test.tsx`.
4. **Workspace security (D6).** Status-only when applied, reapply only when
   attention is needed, no "Refresh security", fixed failure text. Update
   `security-panel.test.tsx`.
   4a. **Name the page (spec D7).** One-row `GET` reads in Workforce and
   PharmaConnect with backend tests; release manifest, `contractdocs`, access
   ledger re-pin and inventory regenerated; the page shows the name and access
   level and gates the panel on manager access.
5. **e2e.** `business-profile-completion.spec.ts` follows the prompt to the new
   route.
6. **Checks.** Vitest for `apps/shell` and `packages/api`; eslint + tsc for
   `apps/shell`; prettier on touched files; release generator `--check`.
   Playwright runs in CI only.
