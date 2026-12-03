# Plan: invite a staff member to sign in, slice 3

**Issue:** [#1948](https://github.com/tesserix/helivanta/issues/1948).
**Spec:** [2026-12-02-invite-staff-login-design.md](../specs/2026-12-02-invite-staff-login-design.md), D3 option B (owner decision, 2026-12-02) and its "Slice 3 design, as built".
**ADR:** [ADR-0044 ORG-D7 extended to staff account links](../../adr/0044-organization-structure-and-access-defaults.md#org-d7-extended-to-staff-account-links--2026-12-03).

## Scope

The one-person-workspace rule for hospital account links. When the tenant's sole
current owner proposes someone else's account and the tenant passes the
governance-bootstrap topology test, the link takes effect as
`provisional_active` (`authorization_mode = single_owner_provisional`), a durable
notice that every current owner and the governance auditor can read is recorded
in the same transaction, and a different reviewer later approves or rejects it.
Every other case, including an owner count or topology that cannot be verified,
stays a strict `pending` proposal.

Not in this slice: independent pharmacy and supplier links (the owner approved
D3 for them; they keep strict review until slice 4, #1965, a fail-closed
scope-down required before auth is locked), marking a notice as seen, and an auditor-facing queue screen.

## Constraints

- The SQL second-person guard is not relaxed: a provisional link is approved or
  rejected only under command `review` by someone who is neither the proposer
  nor the linked account. Provisional admission is its own transition, command
  `provisional`, checked against sole-owner evidence.
- Workforce owns the link; IAM owns owners and the notice. No module imports
  another: Workforce reaches IAM through `authz.GovernanceProvisionalLinkGuard`,
  and the notice is written through the recorder IAM hands to the callback, in
  the link's transaction.
- Every `workforce_` tenant table is sealed into the selection inventories, so
  the state lives in a column on `workforce_login_links`, not a new table, and
  no Workforce policy changes. The stored status stays `active` so every effect
  consumer, the partial unique indexes and the v1 event contract are unchanged.
- Copy: only the approved strings ("Active, waiting for review" and the owner
  notice). The inbox reuses its existing loading, error and paging copy.

## Tasks

1. **Tests first.** Real PostgreSQL, OpenFGA, IAM and Workforce
   (`internal/bootstrap/staff_governance_provisional_links_test.go`): sole owner
   and one hospital → `provisional_active`, stored `active` v2, one notice,
   history, replay; self-approval refused by the API and by a direct SQL update;
   a later second owner reads the queue and approves (v3, owner authority row);
   an account-link reviewer rejects and the link ends; second owner,
   multi-hospital, unavailable topology and the owner's own account → `pending`
   with no notice. Vitest for the panel status, review actions and the inbox
   notice; API client tests for the queue.
2. **Migration `0125_workforce_login_link_provisional`**: `authorization_mode`
   column, the sole-owner proof function, the replaced
   `workforce_login_link_guard`, and the deferred settle trigger.
3. **Migration `0064_iam_login_link_reviews`**: the immutable notice table,
   forced RLS (owner or governance auditor reads, owner writes), the sole-owner
   insert guard and the preserve trigger.
4. **IAM**: `WithGovernanceProvisionalLink` (owner source with exactly one
   owner, else denied), the recorder and `GET /v1/iam/login-link-reviews`.
5. **Workforce**: provisional proposal path with fail-closed fallback, status
   projection, transitions, history projection and the event status mapping.
6. **Contracts**: `provisional_active` in `contracts/workforce-login-links.json`,
   `LoginLinkReviewNotice` in `contracts/staff-governance.json`, release
   capability `staff_core` for the new route, contract docs, access-review
   ledger re-pin and inventory.
7. **Frontend**: the link panel treats `provisional_active` as the current
   link (MFA reset, unlock and sign-in), offers approve/reject only to a
   different reviewer and keeps revoke; the governance inbox lists the notices.
8. **Mutation checks** on a throwaway branch: removing the topology test in the
   IAM owner path, and removing the self-approval clause from the guard, each
   fail a test.
