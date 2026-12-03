# ADR-0044: Organization structure owner and access defaults

Date: 2026-10-26. Status: accepted by the product owner; no implementation in this change.

Settles ORG-D1, ORG-D3, ORG-D4 and ORG-D7 from the
[organization knowledge index](../domain/organization/README.md#open-decisions).
ORG-D2, ORG-D5 and ORG-D6 stay open. Each decision takes the recommendation
already recorded there, which follows common practice for least privilege,
joiner-mover-leaver control and administrator recovery: NIST SP 800-53 AC-2
(account management), AC-5 (separation of duties) and AC-6 (least privilege),
ISO/IEC 27001:2022 Annex A 5.15–5.18 and 8.2, and Microsoft Entra guidance to keep
more than one privileged administrator and a verified recovery path. Helivanta is
built for hospitals in any country and launches in India first, so none of these
decisions depends on one country's titles or law.

## Decisions

**ORG-D1. A platform organization-structure owner holds the department and
sub-unit master.** It owns one effective-dated tree per hospital. FacilityConnect
owns physical locations, workforce owns postings, and every product references
department and sub-unit IDs from this owner. This resolves the overlap between
#22, #287 and #616 and unblocks #429.

**ORG-D3. The tenant owner holds no clinical access by default.** Clinical access
comes only from a separately assigned clinical template whose credential and
privilege preconditions are met. The reconciler must stop appending `tenant_admin`
to clinical permissions (ORG-AC-03), which also removes the current conflict with
[ADR-0008](0008-multi-hospital-tenancy-and-sharing.md).

**ORG-D4. A posting proposes access; it never grants it.** An authorized approver
activates the proposed assignment. Ending a posting, exit, suspension and
credential expiry revoke dependent access automatically on the effective date,
without waiting for a person.

**ORG-D7. Privileged grants always need a second person.** Multi-hospital tenants
must keep at least two owners. In a single-owner tenant, a privileged grant takes
effect but notifies every owner and enters a review queue the auditor template can
read; it cannot be self-approved. Lost owner access is recovered only through
verified platform support on the just-in-time operator path, with tenant-visible
audit.

## Consequences

The department owner is a new module with its own migration, RLS and contract;
products must not create private department lists in the meantime (ORG-ST-02).
Removing clinical permissions from `tenant_admin` changes existing tenants, so it
ships as its own slice with a test proving no patient-identifiable permission is
reachable through the template. Posting proposals depend on linking workforce staff
to login subjects. Rejected: letting postings grant access directly (an HR edit
would become a clinical grant) and allowing a single owner to self-approve
privileged grants (no second person ever sees them).

## ORG-D7 extended to staff account links — 2026-12-03

Accepted by the product owner on 2026-12-02 as decision D3 option B of the
[staff sign-in invitation design](../superpowers/specs/2026-12-02-invite-staff-login-design.md)
(#1948). ORG-D7 now names Workforce account links explicitly, because a reviewed
link is a precondition for hospital operational access (ADR-0049).

- **Approved scope.** The owner approved D3 for a tenant with one current
  owner and one hospital or independent employer.
- **Delivered scope (slice 3).** Hospital employers only, as a fail-closed
  scope-down: a hospital account link proposed by the tenant's sole current
  owner for someone else's account, in a tenant with exactly one hospital (the
  database rechecks the hospital count; more than one hospital needs at least
  two owners). Two or more owners, a multi-hospital tenant with one owner and
  an owner's own account keep strict two-person review. Independent pharmacy
  and supplier employers keep strict review until slice 4, tracked in #1965,
  which is required before auth is locked.
- **Outcome.** The link takes effect as `provisional_active` with
  `authorization_mode = single_owner_provisional`. In the same transaction a
  durable in-product notice is recorded that every current owner, and the
  tenant governance auditor, can read; it is the review queue entry.
- **Review.** A different person with account-link review authority (a later
  second owner or an account-link reviewer) approves or rejects it. Neither the
  proposer nor the linked account can decide it; the database guard enforces
  this, and the second-person rule is not relaxed. Provisional admission is a
  distinct recorded outcome, never an independent approval. Rejection ends the
  link at once.
- **Fail closed.** If the owner count or topology cannot be verified, the link
  is a strict `pending` proposal. Pending grants nothing.
- **What the link grants.** Nothing durable outside its own row: every consumer
  (Staff actor, posting and leave discovery, assignment-target qualification,
  account recovery) reads the current `active` link at use. Rejection or
  revocation therefore ends every capability the link enabled; it writes no IAM
  membership, assignment or session. Actions already completed under the link
  (for example stocktake evidence or posting approvals) keep their attribution,
  because history is preserved, not erased.

Rejected: treating the invitee's mailbox proof as the second party (the
recipient is the subject) and letting Helivanta support approve (no standing
operator authority inside a tenant).
