# Plan: invite a staff member to sign in, slice 1

**Issue:** [#1948](https://github.com/tesserix/helivanta/issues/1948).
**Spec:** [2026-12-02-invite-staff-login-design.md](../specs/2026-12-02-invite-staff-login-design.md) (all owner decisions accepted; section 10 copy approved).

## Scope

Slice 1 of the spec's rollout (section 8): invite, status, resend by the inviting
administrator, automatic membership on acceptance (D4) with its reconciler, the
Workforce **Sign-in** section and invite dialog for hospitals, pharmacies and
suppliers, the acceptance-page pending copy, release capability
`staff_login_invitations` (created disabled), audit, the D7 limits and the
seven-day validity.

Not in this slice: cancel and another administrator's resend or **Give access**
(slice 2, owner changes O2/O3); the one-person-workspace provisional link and its
ADR-0044 amendment (slice 3). The expert **Set up new staff login** flow is
unchanged.

## Constraints

- Owner contract pinned at onboarding-service `8a7f3edebcdb` (includes O1); slice 1
  uses only O1 (`staffclient.ErrContactInUse`).
- Copy: only section 10 strings. Every refusal maps to one of them.
- IAM owns the ledger and owner calls; Workforce owns the routes and resolves the
  Staff record through `platform.StaffInvitationTargets`. No module imports another.
- Only the administrator's own fresh request sends owner Create/Deliver (spec
  D2, section 6). The reconciler and the status list read the owner's command
  receipt only and never request a delivery; an undelivered invitation waits for
  the inviter's own Check again or Resend, or becomes unconfirmed at the horizon.
- Automatic membership needs the tenant's effective `staff_login_invitations`
  capability; the flag stays off for every tenant until slice 2 ships.

## Tasks

1. **Pin** the owner commit (go.mod, go.sum, contracts, lockfile, owner fixture
   schema `789734fe`), re-pin the access-review ledger.
2. **Ledger** `0062_iam_staff_login_invitations`: invitations plus append-only
   history, forced RLS, attribution and transition guard, live-uniqueness indexes,
   system-pool column grant for the reconciler.
3. **IAM service**: invite (retain → Create → Deliver → disclosure recheck),
   list with settle, resend, admission (enrollment path, inviter attribution,
   projection wait), reconciler. Unit tests for authority-before-IO and
   presentation; real-PostgreSQL integration tests for the flows, refusals,
   lost answers, admission conditions, limits, resend and the database guard.
4. **Workforce routes** for each family with approved error copy; target reader.
5. **Setup proxy**: admit before parking; `Helivanta-Workspace-Access: pending`.
6. **Release capability**, contract docs, ledger and inventory regeneration.
7. **Frontend**: API client, **Sign-in** section and dialog in both account-link
   panels, panel rename to **Sign-in access**, link prefill after joining,
   acceptance pending copy. Vitest with `renderWithProviders`; Playwright spec
   for the panel and acceptance page with the owner and API stubbed at the
   network boundary.
