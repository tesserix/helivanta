# Platform identity, tenancy and shared contracts

[Contract index](../README.md) · current implementation with target gaps

## Identity and scope

IAM owns membership grants/revocation, session activity/renewal/sign-out, current permission/membership queries and tenant switching. The verified Helivanta session selects tenant; IDs in request data or headers cannot override it. `GET /v1/iam/me/tenants` returns caller memberships; readable tenant names remain tracked in #1264. `GET /v1/iam/me/profile` returns the caller's Zitadel display name and email plus their role labels in the session tenant, failing closed with 503 (`authz_unavailable`, `identity_unavailable`) rather than a partial answer (#1428). Switching re-mints the session and clients must invalidate/rekey scoped state.

The current login boundary uses Zitadel and Helivanta session minting. Earlier README/backlog descriptions of hosted login/GIP/Keycloak may be historical. Current wiring in `backend/internal/bootstrap/unauthenticated.go`, IAM login handlers and `apps/shell` owns what is served. Session renewal/activity, absolute/idle lifetime, revocation watermarks and sign-out are security contracts, not optional frontend conventions. See [session lifetime](../../architecture/session-lifetime-and-remembered-login.md).

Tenant, hospital, pharmacy outlet, supply premise, emergency base and receiving facility have different scopes. A tenant can contain multiple hospitals; a standalone pharmacy is not a hospital. Forced RLS and handler object grants implement narrower boundaries in the existing domains, but the legacy visit/lab/dispense slice remains tenant-scoped. Do not claim universal hospital isolation until that slice is migrated and tested. Group-sharing architecture is proposed and does not make all same-tenant records mutually visible.

### Named accounts before ordinary membership

`POST /v1/iam/account-presentations` uses the same authenticated Global API
platform destination, `iam.member.manage` permission and current tenant-admin
check as the member presentation read below. Its canonical request is
`MemberPresentationRequest`; its response is `AccountPresentations` in
`contracts/staff-access.json`. It uses the identity owner's existing
`assignment_candidate` projection to resolve active verified humans owned by
the selected tenant's native organization, including accounts not yet enrolled
in IAM. It creates no membership, role, grant or identity master.

Replies bind tenant and actor, preserve request order and omit unknown/foreign
accounts. A verified name may have an empty role list before enrollment. Known
members with unavailable identity details retain authorized role labels without
a name. An entirely invisible batch returns 404; dependency or audit failures
return 503 with no partial disclosure. The five-second budget, twenty-account
limit, four concurrent lookups, 8 KiB request limit, before/after authority and
membership checks, 409 on membership change, and no-store policy also apply.
Audits use `iam.account_presentation.requested` / `.read` with tenant-scoped
account references, without names or email in the event payload.

The shared UI resolves names for rendered accounts in actor/tenant-bound batches,
withdraws them on lookup refusal or tenant switching and never falls back to a
raw account identifier. Named selectors retain internal subjects only in command
values. Initial enrollment is bound to the verified staff-account setup result;
users do not enter account IDs. Displayed names never establish authority.

### Named organization members for access administration

`POST /v1/iam/member-presentations` is a read through the Global API platform
destination. It accepts only `{"subjects":["account-id"]}` with 1–20 distinct
current tenant member accounts and matching expected-tenant/account headers.
IAM rechecks current native/session authority, its tenant-admin membership and
credential watermark. It reads the target membership incarnations, releases
all transactions, obtains identity-owner `assignment_candidate` presentations
with at most four concurrent lookups, then rechecks the original membership
rows and actor authority before an audited disclosure. The complete request
has a five-second deadline and an 8 KiB input bound. Names/email remain owned
by the identity service; role keys and labels remain owned by IAM. No identity
master or access grant is created.

The canonical `MemberPresentationRequest`, `MemberPresentationRole`,
`MemberPresentation` and `MemberPresentations` models are in
`contracts/staff-access.json`. Replies bind `tenant_id` and `actor_subject`.
An active verified human has `available=true`, `name`, `email` and current role
labels. A known ineligible identity is unnamed (`available=false`); an identity
outage or failed audit produces 503 with no partial names. Non-members, including
other-tenant targets, return 404 before identity I/O; a changed membership
incarnation returns 409; revoked credentials return 401; missing current owner
or route authority returns 403. Input errors return 400. All replies are no-store.

The pharmacy outlet person selector uses names, role labels and email for
disambiguation, retaining subjects only in command values. Its existing grant
list uses the same presentations. Additional member pages are loaded explicitly.
Names unavailable in the current authorized member page are withheld; the UI
does not substitute raw account IDs, invent a role or permit a stale selection.
A non-owner manager can use the existing self-profile read to name their own
account; this does not widen third-party profile disclosure. Organization roles
remain separate from the outlet's Reader/Editor level and clinical duties.

### Current identity on protected requests

Current status and self-profile reads use onboarding-service's workload-only
identity projection, bound to the verified tenant and signed subject. The owner
checks live enrolment/native scope and commits a sensitive-read audit before
disclosure. Unknown tenant/enrolment and native403 remain unavailable, not an
inactive-user observation; the login PAT gains no management-read permissions.
New-grant admission additionally requires native tenant ownership. See
[ADR-0070](../../adr/0070-tenant-owned-login-identities.md).

The production V1 middleware constructor requires IAM's current-identity guard
after rate limiting and before permission resolution. A known non-active or
deleted Zitadel identity durably revokes its observed credential before returning 401. Reactivation does not restore that credential; a fresh authentication is
required. A fresh, indexed IAM watermark read also denies a request whose replica
missed invalidation, including revocation during the upstream state read.

Provider errors, unknown state and persistence failures return the existing
`503 identity_unavailable` envelope, without executing the business handler or
turning an unavailable answer into a permanent revocation. Only the registered
POST self sign-out command skips the upstream lookup, while retaining fresh IAM
and its existing authentication. Administrative revocation must verify current
identity because it changes another user's access.
An identity outage now blocks ordinary protected requests, not only renewal.
No active-state cache or new role/endpoint is introduced. The complete check has
a ten-second budget. See [ADR-0047](../../adr/0047-current-identity-on-protected-requests.md).
Migration `0013_iam_identity_guard` admits the new `identity_inactive` watermark
reason; the invalidation event payload is unchanged. This is distinct from
hospital employment inactivation, suspension and cross-owner offboarding.

### Current IAM role admission

The current-role admission candidate additionally intersects graph-resolved
permissions with current IAM membership roles and the canonical registry grants.
Both V1 permission resolution and route membership checks use the same IAM-owned
adapter. A role removed from PostgreSQL cannot authorize a new request through
its stale graph tuple, even while another membership role remains. Final
membership removal denies business routes while authenticated self-service
routes retain their existing markers. Another tenant's current roles are
unaffected. Missing graph authority cannot be replaced by a SQL membership.

The bounded forced-RLS role read follows the external graph read; source or
graph failure denies with the existing `503 authz_unavailable` behavior. This
adds no route, role, permission or schema and does not turn request admission
into a transaction-held employment cutoff. Tenant switching/discovery still
uses its existing role-list contract. See the
[design and acceptance limits](../../superpowers/specs/2026-10-30-current-tenant-role-authority.md)
and the [full A01–A12 plan](../../superpowers/plans/2026-10-30-staff-rbac-completion.md).

### Current source for administrative credential revocation

The explicit security action `POST /v1/iam/subjects/:subject/revoke` retains its
global session effect; it is not a hospital employment or membership removal.
The candidate honors the optional `X-Helivanta-Expected-Tenant` precondition
before external lookup (`409 session_changed` for stale/malformed assertions).
Graph lookup must succeed and bind the target to the verified acting tenant.

The write additionally requires the current administrative membership and fresh
credential watermark of the actor, plus a current known target membership in
that tenant. Deterministically ordered credential advisory locks and shared
membership row locks fence the existing watermark/outbox transaction, including
source changes during external lookup or lock waits. An absent target returns
404, a removed administrator returns 403, a revoked/expired acting credential
returns 401 and unavailable authorization returns 503. Persistence failure
returns 500 and rolls back the watermark and event. No new wire payload, event,
permission or migration is introduced. Memberships in other tenants are retained;
the existing target credential invalidation remains deliberately global.

Self-sign-out keeps its separate authenticated self-service path. See the
[revocation-scope design](../../superpowers/specs/2026-10-30-current-credential-revocation-scope.md).

## Shared capability contracts

| Capability                    | Current source                                                             | Contract/review requirement                                                                                                              |
| ----------------------------- | -------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| Identity/organization linkage | IAM and `pkg/organizationidentity`; `contracts/organization-identity.json` | Verify external identity authority and current linkage; unavailable authority is not an allow                                            |
| Branding/workspace            | `workspace`; [workspace API](../workspace.md)                              | Published login branding differs from authenticated branding management; display metadata cannot confer access                           |
| Country policy                | `workspace/country_policy.go`; `contracts/trading-policy.json`             | Submit/read/review/access/version lifecycle, cited evidence and reviewer authority; no hardcoded country exception replacing policy      |
| Patient identity              | `patientmaster`; [clinical spec](patients-and-clinical.md)                 | Hospital grants, consent/matching and access audit; ID alone does not grant care access                                                  |
| Private files                 | `pkg/attachments`, workforce/supply file owners                            | Registered owner/scope, size/type, exact generation/checksum, quarantine scan, authorized release and download, revoke/retry lifecycle   |
| Audit                         | `pkg/audit`, owner audit tables and migration triggers                     | Actor/tenant/object/action/time and attributable changes; no unrestricted PHI export or mutating historical evidence                     |
| Events                        | `pkg/events`, module `/contract` packages                                  | Atomic outbox/inbox, declared subjects, bounded delivery and scoped provenance; [integration specification](../integration-contracts.md) |
| Pagination/insights           | `pkg/pagination`, platform list/insight helpers                            | Cursor bounds and calendar/timezone/window semantics; reports state freshness and missing data                                           |
| Drug master                   | `drugmaster`; [runbook](../../drugmaster.md)                               | One global catalogue, read-only to the app; content only by a release staged and decided by different people; versions never rewritten   |

File workflows require GCS, exact-content ClamAV verdicts and a matching durable Temporal execution. Storage failure leaves uploads incomplete/quarantined; scanner unavailability cannot yield clean status; revoked/changed content cannot reuse an old verdict. Protected release/download is reauthorized, and a path prefix or signed URL is not the full security model. See [file storage/scanning architecture](../../architecture/07-file-storage-and-scanning.md) and each current owner API.

## Future external/service boundaries

### Staff membership enrollment

`/workforce/access` exposes an existing-account enrollment form to callers with
`iam.member.manage`, independently of assignment administration. It submits only
`staff_member` through the Global API platform destination. This role supplies
membership with no declared business permissions. It creates no identity,
reviewed login link, hospital grant, scoped assignment or clinical privilege.
Administrators must obtain an identity-provider subject owned by this tenant's
native organisation. The generic membership endpoint now verifies current native
eligibility before adding any role: active human, verified email and exact
`resourceOwner=helivanta-<verified tenant>`. Foreign/ineligible identities return
`409 identity_ineligible`; missing or unavailable proof returns503. A provider
read never runs while a database transaction is held. Exact existing-grant repair
retains its ID and needs no native read: its final transaction re-locks that exact
row and returns409 if it was removed, rather than recreating it. This command
still creates no provider account and does not complete staff invitation/contact
verification.

`POST /v1/iam/members` now honors the optional
`X-Helivanta-Expected-Tenant` precondition through the shared principal helper.
Mismatched, malformed, empty or repeated values return `409 session_changed`
before any write; headerless clients retain their existing contract. The header
never selects the tenant. Normal membership and `iam.member.manage` checks remain
mandatory. The general endpoint still accepts the existing system-role catalog;
the Staff UI fixes its request to `staff_member`.

`MemberGrantInput` and `MemberGrantResult` in `contracts/staff-access.json` are the
canonical generated request and `{id}` response models. An accepted `202` commits
the membership row and outbox event, not a verified login or synchronized access.
The tenant/subject/role uniqueness constraint preserves the membership ID for an
identical retry and republishes the event for graph repair. The form retains its
original subject and tenant after an uncertain result. A rejected workspace or
access check requires refreshing before another attempt.

### Membership-removal workspace precondition

`DELETE /v1/iam/members/:subject/:role` now honors the same optional `X-Helivanta-Expected-Tenant` precondition as member enrollment. If supplied, it must be exactly one nonzero UUID matching the verified session tenant. Empty, malformed, changed, duplicate or comma-joined values return `409 session_changed` with `Cache-Control: no-store` before membership mutation or outbox publication. The header never selects a tenant or grants permission: `iam.member.manage`, current authenticated tenant and forced RLS remain authoritative. Omitting the header preserves the existing `202` deletion/tuple-repair contract, including replay when the role row is already absent.

This does not add actor or membership-incarnation preconditions, a versioned removal command, global identity deletion, employment suspension/offboarding or an admin removal UI. Role removal remains distinct from hospital employment and global login state. A future removal UI must reconcile uncertain outcomes and re-enrollment rather than treating this optional tenant guard as a complete offboarding workflow.

### Legacy removal migration candidate — not deployed

The follow-up branch explicitly refuses the unsafe subject/role DELETE with
`409 membership_command_required`, directing clients to the incarnation-bound
command below. It makes no target mutation or outbox publication and retains
existing authentication, permission and optional workspace checks. This is a
breaking change from the production 202 contract described above. The
[coordinated migration record](../../superpowers/specs/2026-10-30-legacy-membership-contract-migration.md)
identifies consumers, replacement behavior, review and unresolved external
sunset requirements. No production rollout or sunset date is approved.

### Ended-membership recovery admission candidate — not deployed

Migration `0019_iam_membership_recovery_admission` guards the existing IAM
continuity row: a zero-to-positive member count requires explicit recovery
command and removal-basis transaction context. Existing command triggers still
validate attributable current administration, retained same-subject removal,
ordinary membership and immutable receipts. The guard serializes on the existing
row; it does not rely on an earlier application lookup.

Legacy `POST /v1/iam/members` now returns `409 membership_recovery_required` with
`Cache-Control: no-store` when that tenant/subject has ended membership. Refused
writes leave membership, epochs, audits and outbox unchanged. Existing current-row
retries still return the same ID and publish repair intent. Explicit recovery
uses `PUT /v1/iam/membership-commands/:id` with the retained removal receipt.
This is a tightened legacy contract requiring coordinated consumer/security
review and exact production approval. First legacy enrollment, privileged role
expansion and pre-continuity history remain unresolved. See the
[admission design](../../superpowers/specs/2026-10-31-membership-recovery-admission.md).

### First enrollment candidate — not deployed

`PUT /v1/iam/membership-enrollments/:id` is an additive ordinary-membership
command. It requires a canonical UUIDv7 command ID, only `subject` and mandatory
`reason` in its body, `iam.member.manage`, current source tenant administration,
fresh acting credentials and exactly one matching expected-tenant and
expected-subject header. The subject must have no previous continuity here and
must currently be a matching active human with provider-verified email. Any
caller-supplied role/actor is invalid. A 202 returns the immutable canonical
`MembershipEnrollment` receipt; it is not proof of projection or hospital access.

Exact retries return the original receipt after current actor checks, including
after later removal or IdP disablement. Changed actor/body conflicts. A new
command cannot enroll an existing or ended subject; removal/recovery remains the
successor journey. Both preflight and write transactions check current authority,
with provider I/O outside database locks. Source insertion, trigger-generated
receipt, audit and membership outbox event commit atomically.

`GET /v1/iam/membership-enrollments` provides ordered, bounded history;
`GET /v1/iam/membership-enrollments/:id` reauthorizes a receipt. Both use the same
current actor/workspace checks, audited reads and no-store responses. Another
tenant's receipt is invisible. Invalid input is 400, stale credentials 401,
missing authority 403, invisible receipt 404, stale workspace/account or
conflicting/ineligible enrollment 409, unavailable identity/authority 503 and
persistence failure 500. Clients freeze uncertain commands and retry exactly.

Canonical models are in `contracts/staff-access.json`; persisted append-only
migration `0018_iam_membership_enrollments` adds forced-RLS, indexed, immutable
receipts linked to retained continuity. The local Staff form now uses this route
and protected history. The production generic POST and its privileged/verification/
recovery bypasses remain a coordinated migration gate. No provider account is
created by this command. See the
[first-enrollment design](../../superpowers/specs/2026-10-30-first-membership-enrollment.md)
and [provisioning audit](../../qa/staff-identity-provisioning-audit.md).

### Membership identity eligibility candidate — not deployed

Uncommitted recovery now uses one IAM identity-client GET proving the exact
subject is an active human with provider-verified email. Machine, inactive,
deleted and unverified identities are ineligible; ambiguous/mismatched/malformed
proof and provider failure return unavailable. The reader returns only a boolean.
The HTTP client consumes one complete response within its 64 KiB bound.
Committed exact retries return their original receipt after current actor checks
without re-querying the provider or re-enrolling. Bootstrap wires the same client
explicitly; an unwired reader fails closed. See the
[identity eligibility design](../../superpowers/specs/2026-10-30-membership-identity-eligibility.md).
The generic enrollment POST and full provisioning/contact-verification journey
remain separate open migration gates.

### Membership command candidate — local implementation, not deployed

The [removal/recovery design](../../superpowers/specs/2026-10-30-membership-removal-and-recovery.md)
has a local command/UI implementation. Its legacy migration, projection ordering,
full browser and release gates remain open; this is not accepted A02/A11 behavior.

| Operation                             | Contract                                                                                                     |
| ------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| `GET /v1/iam/membership-candidates`   | Current role-incarnation IDs, subject/role assertions and current membership epoch; cursor-paginated         |
| `PUT /v1/iam/membership-commands/:id` | UUIDv7 command ID; exact `MembershipCommandInput`; immutable `MembershipCommand` receipt on 202              |
| `GET /v1/iam/membership-commands`     | Cursor-paginated `MembershipCommandHistory`, including current epoch and current-source recovery eligibility |

IAM owns these records. All routes require `iam.member.manage`, the verified
session tenant and current source administrative membership. Each new route
requires exactly one `X-Helivanta-Expected-Tenant` and one
`X-Helivanta-Expected-Subject`, matching the verified session. Missing, duplicate
or stale assertions return `409 session_changed` before handler owner reads or
writes; neither assertion selects scope or acting authority. Current actor credentials and
administrative membership are checked again under transaction-held locks after
waits, with a five-second budget capped by the acting session's idle deadline.
History and candidate reads are audited and no-store. The Staff UI uses the
existing same-origin Global API destination and keys private queries by tenant
and account. No new role or permission is introduced.

`MembershipCommandInput` contains `operation` (`remove`/`recover`), `basis_id`,
`subject`, `role_key`, `expected_membership_epoch` and a mandatory bounded reason.
For removal, the basis is the exact current membership row ID. For recovery, it
is a retained removal-command ID; the role must be `staff_member`, and a fresh
identity-owner lookup must report an active account before a new write. This
does not establish contact verification, identity/background review or clinical
eligibility. Recovery creates a new membership ID and restores no historical
role, scoped assignment, login link, employment approval or card. Other roles
and tenants remain intact. Tenant-administrator removal is refused and requires
the separate governance/recovery process; this candidate does not implement it.

Migration `0015_iam_membership_commands` preserves immutable tenant-scoped
receipts, current-epoch references and indexed history. Typed concurrent-index
migration `0016_iam_membership_candidate_index` adds the tenant/created-at/ID
ordering index to the existing membership table without a blocking index build.
Database triggers create
receipts from actual membership transitions; immutable receipts, audit and
outbox commit atomically. Final-role removal preserves the existing epoch and
assignment-revocation semantics. One role's removal does not end membership
while another role remains. Exact retries by the same currently authorized actor
return their retained receipt; changed payload or command ownership returns 409.
A historical recovery receipt remains readable if the target is later disabled
or its provider is unavailable; returning that receipt performs no new grant.

Invalid input is 400, stale/revoked acting session 401, missing current authority
or governance removal 403, foreign/missing basis 404, stale epoch/reused command
or ineligible recovery 409, unavailable authority/provider 503 and failed
persistence 500. A 202 proves the transaction's receipt, not graph convergence
or effective hospital access. The UI requires reason/consequence review and
retains the exact frozen command after an uncertain response.

The legacy raw DELETE and direct grant/revoke projection consumers are still
present in the main-line baseline. The local follow-up now treats those events
as post-commit reconciliation hints and uses an incarnation-bound graph principal
for current-row permission/membership proof, discovery, switching, login and
renewal. Boot reconciliation and onboarding use the same tuple definition.
Migration `0017_iam_membership_projection_reader` grants only startup SELECT of
IAM epoch metadata to the existing system role; ordinary reads retain tenant RLS.
The delayed-grant and borrowed-old-incarnation assertions now pass in local real
provider tests, as does preserving a replacement during delayed old revocation.
The local raw DELETE refusal and ended-membership POST guard tighten the legacy
contracts explicitly; coordinated external migration and release acceptance remain
open. The production baseline retains the old behavior until that reviewed rollout. Canonical Go/Zod models are in
`contracts/staff-access.json`; no copied frontend wire model is authoritative.

### Assignment proposals and independent decisions

The Staff access page at `/workforce/access` uses the existing contracts below for
bounded proposal, history and decision reads, proposals, independent review and
proposer withdrawal. Requests carry the expected-tenant precondition and private
responses are not cached. Unknown command outcomes retain the original command
for an identical retry; stale versions require refreshing. The page distinguishes
hospital verification, review, activation and expiry. It does not expose legacy
hospital grant mutations. The only supported template is leave reviewer; hospital
administration, clinical authority and payroll access are not granted by it.
Product-route enforcement and the live independent-review journey remain separate
acceptance gates.

IAM owns `iam_assignment_proposals` and its append-only history, migration
`0008_iam_assignment_proposals`. Migration `0009_iam_assignment_decisions` adds
an immutable decision ledger and reviewed transitions. `iam.assignment.manage`
and `iam.assignment.review` have no explicit system-role grant; the current
implicit tenant-admin baseline applies. Every administrative read and command
also checks the current authoritative IAM `tenant_admin` membership, so stale
graph permissions cannot restore revoked administration. UI traffic uses the
Global API platform destination.

| Operation                                        | Contract                                                                                                                                                                      |
| ------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `PUT /v1/iam/assignment-proposals/:id`           | Stable canonical UUIDv7 ID; body `{hospital_id,subject,template_key,reason,valid_from,expires_at}`; first template `workforce.leave_reviewer.v1` proposes leave approval only |
| `GET /v1/iam/assignment-proposals`               | Audited, bounded proposal list                                                                                                                                                |
| `GET /v1/iam/assignment-proposals/:id`           | Audited detail `{id,input:{...proposal fields},proposed_by,status,version,created_at,updated_at}`                                                                             |
| `GET /v1/iam/assignment-proposals/:id/history`   | Audited, immutable ID/version/status/timestamp history; original fields remain immutable on the retained proposal                                                             |
| `POST /v1/iam/assignment-proposals/:id/decision` | `{expected_version,decision,reason}`; decision is `approve`, `reject` or `withdraw`; returns the current proposal directly                                                    |
| `GET /v1/iam/assignment-proposals/:id/decisions` | Audited, paginated immutable command ledger with actor, reason, expected/result versions and timestamp                                                                        |

The unpublished activation-assignment preparation adds
`GET /v1/iam/employment-activation-assignment-proposals`, using the same current
IAM administrator authority, private-read audit and bounded pagination, filtered
to the `activation` template family. `catalog=employment-activation-v1` returns
exactly six published template definitions. The added
`workforce.employment_activator.v1` contains only `workforce.employment.activate`;
IAM migration 0022 is additive. Existing three/four/five-template catalogs and
permission bundles remain unchanged. The Staff Access UI requires exact catalog
parity before showing the activation area. This prepares an independently
reviewed assignment; it does not itself grant employment or operational access.
IAM migration 0023 records current employment bases, immutable generation history
and proposal bindings through a transaction-bound IAM owner port. Once a basis
exists, stale/unbound assignments deny and expiry clamps to the employment basis.
Legacy role elevation on a bound subject returns 409 `employment_scope_required`.
Workforce activation remains disabled by default pending the acceptance gates in
[the activation plan](../../superpowers/plans/2026-11-01-staff-operational-activation.md).

All reads are `no-store`; collections use keyset pagination, default 50/max 200.
Bodies are limited to 8 KiB, subjects to 200 characters without whitespace, NUL
or `*#:`, and reasons to 500 characters. Validity normalizes to UTC microseconds;
expiry must be future, after start, and at most 366 days after start. The target
must currently exist in IAM's authoritative tenant membership table. Workforce
subsequently checks the proposing actor's explicit hospital-manager grant.

Identical retries return the current proposal without another owner request.
Changed content or proposer for the same ID is 409. Membership and expiry are
rechecked on retry. Invalid input is 400; missing membership or inaccessible
proposal is 404; insufficient permission is 403. The optional
`X-Helivanta-Expected-Tenant` must contain exactly one value matching the verified
tenant, otherwise 409; it never supplies authority.

Creation commits `pending_scope`, version 1, history, audit and the correlated
owner-request outbox event atomically. IAM accepts a result only for its current
tenant/proposal/request/hospital, rechecks target membership and expiry, then
records version 2 as `pending_review` or `scope_rejected`. Unknown and unauthorized
hospitals have the same negative result. Duplicate/stale responses cannot reopen
or overwrite completed checks. Outages leave the proposal visibly pending;
outbox retries and existing dead-letter replay recover delivery. Rejection is
retained; a corrected proposal uses a new ID.

Reads require manage or review permission. Approve/reject require review permission
and an actor different from both proposer and target. Only the proposer with
manage permission can withdraw. Commands require a positive current version and
a nonblank reason of at most 500 characters. A matching actor/action/reason retry
at the same expected version returns the current proposal; changed commands,
stale versions and illegal transitions return 409. Approval also rechecks target
membership and expiry on retries.

Approve/reject change `pending_review` to `pending_decision_scope`, atomically
recording the decision and a fresh owner request for the reviewer. A denied owner
check or revoked reviewer administrator membership returns to `pending_review`;
it does not finalize the decision. Successful verification records `rejected` or
`approved_pending_activation`; approval also rechecks target membership/expiry,
otherwise recording `scope_rejected`. Each transition increments the version.
Withdrawal is allowed from `pending_scope`, `pending_review`,
`pending_decision_scope`, `approved_pending_activation` and `active`; it changes the request
correlation and records `withdrawn`, so delayed responses cannot reopen it.
Rejected and withdrawn proposals cannot reopen. The Staff access UI may prepare renewal from an activated assignment, including an expired one. Renewal submits a new proposal ID with fresh mandatory dates and reason for the same account/hospital/template; it does not mutate the source or inherit its authorization. The prior ID/version in the reason is a human reference, not a server-enforced predecessor relation. Current membership generation, hospital verification, independent review and acknowledged activation apply again. Withdrawn, rejected and unactivated records have no renewal shortcut. The decision ledger records
**requested actions**, not successful review outcomes: use proposal state and
history to determine the outcome. Reasons remain private to protected reads.

Canonical models come from `contracts/staff-access.json`. Intake proof is not
reusable authorization. Even `approved_pending_activation` grants **no access**.
Migration `0010_iam_assignment_projection` adds immutable permission snapshots
and epochs scoped by tenant, hospital and subject. Approval records the reviewed
proposal revision, approver, validity and exact fixed-template permission set.
Approval and withdrawal advance the epoch atomically with a projection request
in the outbox. The request publishes only the proposal ID.

The IAM projection consumer rereads current state, projects eligible snapshots
in keyset pages of at most 200 outside database transactions, and acknowledges
only the epoch it read. Retries repeat idempotent graph writes; dependency failure
leaves the epoch unacknowledged. Concurrent changes prevent a stale acknowledgment
and retry against current state. Withdrawal preserves immutable snapshots; graph
tuples may remain, so they must never be used without authoritative state checks.
The worker has a 30-second attempt deadline and the bus's retry/dead-letter path.

Migration `0011_iam_assignment_membership` tracks a durable membership generation
and role count for each tenant/subject. Final-role removal advances the generation
and all that subject's hospital-scope epochs atomically. Re-enrollment does not
reset it; adding/removing an extra role and duplicate grants/revokes preserve it.
Proposals capture a current generation under a shared lock, and approval, scope
responses and retries recheck it. Snapshots retain that binding; the projection
worker excludes old generations. Old proposal retries return 409, and approval
commands for an unavailable membership generation return 404. A fresh proposal
and independent review are required after re-enrollment.

Final-role removal requires the authenticated actor, which the member revoke
handler supplies to the transaction. It retains immutable
`iam_membership_revocations` evidence (ended generation, removed membership/role,
actor and time) and an audit entry. Unauthorized history modification and generation
reset fail at the database boundary. No private reason or new identity payload is
published. The role-count backfill locks the membership table and temporarily
disables forced RLS only for the schema owner's read, restoring it before commit;
application-role RLS stays enabled. Historical proposal/snapshot bindings remain
zero and cannot be assumed continuous. Rollback retains the prior database state.

Migration `0012_iam_assignment_activation` adds `active`. After a snapshot's graph
write succeeds, the worker rechecks membership, expiry and scope epoch in a short
transaction and records activation/history with actor
`system:iam-assignment-projector`. The proposal version increments; the reviewed
snapshot version is unchanged. Activation does not advance the scope epoch again.
An `active` state alone is not access: until the whole scope is acknowledged,
authorization still denies. Future-dated active records also deny until valid.

IAM's `authz.ScopedAuthorizer` implementation selects current valid active
snapshots for a verified tenant/subject/hospital and the server-declared action.
It requires matching current membership generation and scope acknowledgment,
checks the exact immutable FGA object, then rereads the same version, generation,
scope epoch and validity. The five-second request budget allows at most 200
candidates; overflow or any database, graph or audit failure returns unavailable
without a grant. State-based denials and allows are audited without private
reasons or staff profiles. Returned grant evidence belongs to one request
and must not be cached or treated as a bearer token.

API bootstrap now installs the provider in the shared router. Opt-in routes use
`POSTScopedHospital`, declaring their hospital parameter and permission. Registry
and contract export retain optional `scope_kind` and `scope_parameter` metadata.
Middleware keeps membership first and constructs scope requests from verified
principal and path values. Private request evidence is bound to principal,
hospital and action; browser assignment headers cannot supply it. Legacy route
permission remains an independent gate, with failure state available to the
product handler when the scoped lookup is unavailable.

The shared gate passes Global API tests with real IAM/Postgres/NATS/OpenFGA using
a test-only registered endpoint. Production workforce routes have not opted in.
Workforce staff/link lifecycle and object checks, broader
administrative revocation workflows and administration UI remain unfinished.
No business route gains access from these changes alone. Historical zero-generation
bindings require withdrawal and fresh review; no legacy grant is converted.

The worktree adds `staff_member` to the IAM system-role catalogue, labelled
"Staff member (membership only)". Existing `POST /v1/iam/members` and
`DELETE /v1/iam/members/:subject/:role` retain their `iam.member.manage`
requirement. Production has asynchronous 202 behavior; the local migration
candidates above explicitly refuse unsafe legacy removal and ended-membership
restoration. The role grants tenant membership
and no declared business permissions. It does not create a workforce link,
hospital grant, scoped assignment or clinical privilege. Existing member events
retain their payload shape; `role_key` can now carry this additional value.
`GET /v1/iam/roles` exposes it to authorized administrators. No existing member
is automatically reassigned. The Global API keeps routing these paths to the
platform owner.

Machine delegation, audience/scopes, Istio workload identity, region/country routing, product entitlements, DPA activation, cross-hospital sharing and offboarding/retention require reviewed contracts before API extraction. A browser session API is not automatically an external partner interface. Preserve current resource IDs and a single writer during extraction; route/version rollout must include reconciliation and recovery for writes accepted by the new owner.

Adapters for FHIR/ABDM, HL7 analysers, DICOM/PACS, TPA/NHCX, payment, accounting/ERP, SMS/email/WhatsApp and government emergency systems need explicit tenant mapping, credential ownership, authenticity/replay checks, minimum disclosure, idempotency, timeout reconciliation and approved country policy. No connector is certified merely because its issue or route prefix is present.

Threat boundary: patient/staff/commercial personal data, financial/stock state and credentials are protected from unauthenticated callers, another tenant, overprivileged insiders and compromised adapters. Validate and authorize every boundary crossing, minimize broker/CRM payloads and logs, and fail closed for clinical/security authority. Record availability effects separately from permission denial.

### Tenant-owned membership identity

ADR-0070 tightens new membership enrolments and role grants: the identity owner
must prove the exact active, email-verified human's native resourceOwner equals
`helivanta-<verified tenant UUID>`. A matching email or membership in another
organisation is insufficient. Unknown/ineligible/foreign accounts retain the
same generic eligibility conflict; unavailable or malformed proofs fail closed.
Current memberships, historical receipts, removals and their audit are retained.
Existing foreign-account memberships are not silently moved; new grants or
restorations require the tenant-owned identity. This is a coordinated tightening
of the earlier eligibility contract; activate only with the onboarding/login
consumer release and negative database tests.

### Customer signup and owner security

Public signup is served by the Global API at `/v1/auth/signup` and its explicit
status, native email/password proof, receipt-bound sign-in and link-delivery routes. The public contract
is generated by `onboarding-service/apps/api/customercontract` and consumed from
`@tesserix/onboarding-contracts/customer-signup`. Hospital and independent pharmacy
intents are distinct; independent signup does not create a hospital.

ADR-0070 changes public intake to fresh tenant-owned native identities. Each
new tenant gets `helivanta-<tenant UUID>` and a new inline human with unique
`owner-<tenant UUID>` username. The same email may receive separate tenant-account
verification/password messages. Global email lookup and foreign-account adoption
are removed. Native passwords, MFA and identity-provider links are not copied.
The approved schema expansion and coordinated release are prerequisites; this
contract does not claim the redesign is deployed.

`POST /v1/auth/signup/new` opens a separate browser receipt with an empty JSON
body and the existing same-origin protections. It returns `not_started` and
rotates only the Secure, HttpOnly, SameSite receipt cookie: no native identity,
tenant, membership or existing request is created, changed or deleted. The UI
cancels old receipt polling before replacing its cache and opens a blank form.
Save a ready workspace's specific sign-in link before starting another; an
unfinished request is retained server-side but this browser now tracks the new
receipt. An uncertain network outcome requires refresh to inspect current state.
The next normal signup submission creates the independent tenant under existing
intake limits, idempotency and native verification requirements.

`POST /v1/auth/signup/sign-in` retains same-origin receipt, native token
signature/issuer/audience/expiry, five-minute authentication and current subject
revocation checks. The onboarding owner accepts only the immutable new owner
verified in the target native organisation, or recovery of a previously accepted
legacy binding. It cannot establish a new foreign-owner binding by email.
Active unbound legacy intents recover their original deterministic fresh owner;
expired intents do not resume. Already accepted legacy identities are preserved.

Ready-workspace and workspace-specific `/login?workspace=<tenant UUID>` links
start fresh OIDC with the exact native organisation scope and PKCE. The callback
uses protected OIDC state to request that exact Helivanta tenant; server membership
checks still decide authority. The login client uses onboarding's private workload-only `/internal/v1/customer-signups/login-target` lookup (canonical private types in customercontract) to resolve email only inside the
organisation in the current native request, requires exactly one active verified
human, checks its password by user ID, and verifies the resulting session's
organisation. It refuses ambiguous/foreign bindings and unexpected clients. An
unscoped legacy login retains canonical-login-name behavior and never searches
across tenants by email. Public progress remains receipt-bound and generic.

Native email verification and password setup links currently expire after one
hour, enforced by Zitadel. Initial mail and email/password resends share three
attempts per one-hour window and ten per rolling 24 hours per signup, including
provider failures. Requests for an already verified email generate no new
verification code or email. Password setup remains separate until credential
completion is recorded. Unknown, completed and quota-limited delivery requests
retain generic public responses; the UI must not claim that a request guarantees
mail delivery. The onboarding owner serializes quota reservations on the signup
row and appends them to its existing indexed audit ledger before remote I/O.

`GET /v1/iam/me/security` reads current native owner MFA enforcement;
`POST /v1/iam/me/security` requests the managed minimum again. Both require
`iam.member.manage`, verified current tenant membership, locked current IAM
administrator authority and unambiguous `X-Helivanta-Expected-Tenant` and
`X-Helivanta-Expected-Subject` preconditions. POST additionally requires the exact
browser origin, authentication within five minutes and the canonical
`SecurityInput` (request UUID and expected revision). This is organization-owner
administration, not a clinical or department posting permission.

The private onboarding owner resolves the enrolled organization and rechecks
active native human/verified email, exact ORG_OWNER membership, product grant and
managed claim. It records sensitive reads and requests before disclosure/change.
The private `/internal/v1/owner-security/{read,reconcile}` endpoints accept only
the Helivanta API workload with audience `helivanta-owner-security`, independently
of the public-signup workload audience. They are not public Global API routes.

Reconciliation changes only a resource-version-fenced request annotation. The
identity operator remains the native login-policy writer. A successful request
is pending until a fresh native read confirms mandatory MFA, external-provider
coverage and zero enrollment grace. Revision conflicts require a fresh read;
identity/audit failures return unavailable. Preserved legacy policies cannot be
cut over through this panel. No disabling control, secret, recovery code or
second native-policy configuration owner is introduced.

### One email-and-password card (#1751)

On an auth request that names no organisation, `POST /v1/auth/login/password`
with a login name containing `@` asks the identity owner's private
`login-targets` lookup (onboarding-service ADR 0005) for every eligible account
behind that email, at most five, and checks the password against each at once.
Every session is rechecked to sit in its own candidate's organisation. Outcomes:

- No account accepted the password, or the email has no account: the shared
  `invalid_credentials` refusal at the usual floor. An email with no account
  costs one ordinary login-name check.
- One accepted: exactly the scoped card's next step.
- Several accepted: HTTP 200
  `{"account_choice_required":[{"tenant_id","name","account"}]}`. Names come
  from the identity owner and appear only after the password matched. The
  sessions are parked server-side for the attempt TTL.
- More than five eligible accounts: HTTP 400 `too_many_accounts`, with no
  password checked.
- Lookup or any candidate check unavailable: HTTP 503 `zitadel_unavailable`;
  sessions already created are terminated.

`POST /v1/auth/login/account` `{auth_request_id, tenant_id}` continues the
picked account through the same steps a single match takes and terminates the
others. An unknown, expired or already-used pick is `auth_request_invalid`. A
second password bucket keyed on the email's hash keeps a spray on one email
below production's ten-attempt lockout, whatever the number of client IPs: five
wrong passwords at once, then one every three minutes. A right password does
not spend it. Login names without `@` and scoped requests are
unchanged.

### Server-side OIDC handshake (#915)

`GET /v1/auth/oidc/start?purpose=&tenant=&login_hint=` and
`GET /v1/auth/oidc/callback?code=&state=` move the authorization-code exchange
from the browser to the API
([design](../../superpowers/specs/2026-11-20-server-side-oidc-handshake-design.md),
D1, D2). Both are unauthenticated, outside the `/v1` chain, baseline, and
rate-limited per client IP in their own buckets.

Start accepts the shell's sign-in purposes: `email-login` and `customer-signup`
with no tenant, `workspace-login` with a lowercase GUID tenant that is not the
nil UUID, and `customer-signup-login` with a lowercase RFC UUID tenant.
`login_hint` is at most 320 characters. Anything else is HTTP 400
`invalid_request` and sets no cookie. A valid start seals the state, nonce,
PKCE verifier, purpose, tenant, login hint and issue time with AES-256-GCM
under a key derived by HKDF-SHA256 from the session signing key (info
`helivanta-oidc-handshake-v1`) into `helivanta_oidc`
(`HttpOnly; SameSite=Lax; Path=/api/v1/auth/oidc; Max-Age=3600`, and `Secure`
outside dev), refusing to mint above 3,800 bytes. It answers 302 to the issuer's authorize endpoint
with the configured client, `redirect_uri` `HELIVANTA_WEB_ORIGIN` +
`/api/v1/auth/oidc/callback`, `response_type=code`, scope
`openid profile email` plus `urn:zitadel:iam:org:id:helivanta-<tenant>` for
the two tenant purposes, S256 PKCE, `prompt=login` and the login hint. The
redirect URI never comes from the request's Host.

The callback always expires `helivanta_oidc`. It opens the seal (refusing a
tampered seal or one issued more than 60 minutes ago), compares `state` in
constant time, records the state's hash in `iam_oidc_handshakes` so each
cookie completes at most once, exchanges the code with the verifier as a
public client, verifies the ID token with the existing Zitadel verifier and
compares its `nonce`. It also refuses an `auth_time` from before the start
(less one minute of clock skew), more than one `helivanta_oidc` cookie, and
an over-budget request, each with the same start-again redirect. The ledger
row lives until the seal's lifetime plus that skew. Login purposes then run
the sign-in decision (per-subject budget, OpenFGA membership, native
credential evidence; tenant from `workspace-login`/`customer-signup-login`,
the first binding for `email-login`), set `helivanta_session` recording the
ID token's `sid` as the session's Zitadel session, and answer 302
`/dashboard`. `customer-signup` runs the `POST /v1/auth/signup/sign-in`
continuation with the verified principal and answers 302 `/signup`. Every
refusal mints nothing and answers 302 `/login?again=1`, or
`/login?workspace=<tenant>&start=1` for a tenant purpose; only the refusal
stage is logged. A ledger that cannot be written refuses.

Renewal, activity and tenant switching carry the recorded Zitadel session
forward. An ID token whose `sid` exceeds 128 bytes is refused
(`session_unavailable`).

The shell's `/login` decides on the server (D3, `apps/shell/lib/login-decision.ts`,
applied by `middleware.ts` as real 302s): `?authRequest=` renders the card,
`?workspace=<tenant>&start=1` starts `workspace-login` for a tenant start
accepts (anything else renders the landing, never a guess), `?workspace=<tenant>`
does the same unless a `helivanta_ended` cookie is present, which renders the
landing (#1947), `?again=1` starts `email-login` (a confirmed Switch account
lands here), a `helivanta_ended` cookie renders the landing with its
wording, a `helivanta_session` cookie renders the client session check, and
anything else starts `email-login`. `?signout=failed` comes first and renders
the failed sign-out landing, never the session check. Only a document
navigation (`sec-fetch-dest: document`, or no Fetch Metadata) reaches a start
row or `/api/v1/auth/oidc/start`; a prefetch, RSC or other fetch is answered
204, and both `/login` answers are `Cache-Control: no-store`. The
browser holds no ID token, PKCE verifier or state, and runs no code exchange.

`POST /v1/iam/me/sign-out` (D4, D5) admits a session past its idle deadline
(that route only; signature, `exp` and watermark still apply), writes the
revocation watermark, then
deletes the recorded Zitadel session with `DELETE /v2/sessions/{sid}` on the
login-client PAT. A failed delete is logged at error level and a session
with no recorded `sid` skips it with a warning; neither fails the sign-out,
which still revokes and clears its cookies. It sets
`helivanta_ended=signed_out` (`HttpOnly; Secure; SameSite=Lax; Path=/login;
Max-Age=300`). The shell's `POST /logout`, which answers the browser, sets the
same cookie: `signed_out` after a confirmed revoke, `idle` for
`?ended=idle` (whether or not the revoke answered), none for `?ended=none`
or a failed sign-out. A sign-out the API did not confirm answers 502 without
`ok`, clears the session cookie and holds the token in
`helivanta_signout_pending` (`HttpOnly; Secure; SameSite=Strict;
Path=/logout`, at most 15 minutes and never past the token's `exp`), which is
never read as a session; the browser goes to `/login?signout=failed`, whose
"Sign out again" posts `/logout` to revoke the held token. A 401 counts as
nothing left to revoke only for `unauthenticated`/"credential revoked",
`session_expired`, or `session_idle` during idle teardown; any other 401 is a
failure. Every `/v1` route now answers a session past its `exp` with 401
`session_expired` ("your session has expired") instead of
`unauthenticated`/"invalid credentials", which stays the answer for a token
that cannot be verified. `/login` reads the session-end cookie once and expires
it.

`?scope=session` ends only the calling session (idle teardown, #848 D6): it
deletes that token's Zitadel session, writes no revocation watermark, and sets
`helivanta_ended=idle`; any other `scope` is 400. The shell's
`POST /logout?ended=idle` uses it.

Slice 4 (D7.3) removed the browser-era path: the `/api/auth/callback` redirect
URI is no longer registered on any Helivanta OIDC app (dev bootstrap and the
production claim), the shell's `app/api/auth/callback` route is gone, and
`POST /v1/auth/login`, which exchanged a browser-held ID token for a session,
is no longer mounted (404). The server-side callback is the only way a
Zitadel sign-in becomes a Helivanta session.

### Explicit security-key continuation

`POST /v1/auth/login/password` may return HTTP 200
`{"security_key_required":{"url":"https://<configured issuer>/ui/v2/login/password?requestId=oidc_<same request>&loginName=<native verified login name>"}}`
after the password is verified and U2F is the only additional enrolled method
(PASSWORD and linked IDP are neutral). This alternative contains no
`callback_url`, native session token or tenant grant. Its native URL carries the
canonical login name from the same password-verified session, as required by the
native password page; the URL is not logged. The native
session must contain a dated password proof; the same native auth request must
still exist, match and belong to this deployment’s configured OIDC web client.
Foreign-client requests fail closed. Unsupported/mixed methods retain the existing refusal.
Expired requests return `auth_request_invalid`; unavailable or unprovable native
state returns `zitadel_unavailable`.

The UI validates HTTPS, exact configured issuer origin, fixed native path and
exact auth-request query, clears credential state and offers an explicit
**Continue with security key** action. It does not automatically navigate or
finalize the password-only session. Native Login V2 collects the key on its
registered relying-party origin and returns through the original OIDC callback.
Existing state/PKCE, token verification, fresh-auth signup binding, revocation,
verified membership and resource scope remain required. See
[ADR-0069](../../adr/0069-explicit-native-security-key-continuation.md).

## Staff MFA recovery admission candidate — not deployed

The [Staff authenticator recovery design](../../superpowers/specs/2026-11-19-staff-mfa-recovery.md)
adds a signed `recovery_generation` application-session claim. It is an opaque
owner command UUID, never a role or native session identifier. Missing claims
remain acceptable only when the identity owner explicitly reports no recovery
requirement for the account. Renewal, activity and tenant switching preserve the
admitted generation together with the existing authentication bounds.

Private credential status now opts into the owner's account-wide recovery
projection. Prepared/processing/uncertain recovery, required enrollment and a
generation mismatch deny protected access and renewal with 401. Missing or invalid
recovery evidence fails closed with 503. A completed requirement admits only an
already owner-admitted matching generation; ordinary identity, password freshness,
global revocation, tenant membership and narrower resource checks still apply.
The same native subject cannot bypass this requirement through a legacy membership
in another tenant. Separate accounts sharing email remain distinct.

A reset removes the account's authenticator app and every security key (#1905,
[design](../../superpowers/specs/2026-11-28-reset-removes-security-keys-design.md)).
Once the owner confirms the removal, the account's `iam_security_keys` rows
registered before the reset fence are deleted. A prepared, cancelled or
unconfirmed reset keeps them. Admission needs a new TOTP or key enrolled after the
removal, and the native session must prove that same factor.

The projection exposes no originating employer, actor, reason or native evidence.
HMS login obtains a generation only from the private credential owner's native
admission API, with a `sid` retained from a normally verified ID token. It re-reads
current credentials and membership after admission. Historical Staff versions or
later promotions do not prevent authentication; reset authority and current
operating authorization remain separate. A new admitted generation opens a fresh
idle window; same-generation renewal preserves the existing deadline.

The managed native organization's current private recovery requirement also gates
all three login-client completion entries (password, factor and password change).
Pending recovery or unavailable evidence denies completion. A retained enrollment
or completed requirement forces TOTP even under a permissive organization policy,
using the existing native enrollment/factor UI. Factor presence at this stage does
not prove fresh enrollment; final application admission still requires the owner's
exact native lifecycle and session proof. Non-managed native organizations retain
their native policy behavior; they cannot mint an HMS session without the normal
owned identity, membership and recovery checks at application admission.

These private controls do not register a public reset route. Workforce/IAM reset
authority, command orchestration, idempotent revocation and hospital/independent
native-browser acceptance remain unfinished. Deploy the reviewed owner schema
and owner implementation before opting HMS in; live migration and QA factor
resets require their named approvals. Do not enable or close #1703 based only on
this candidate.

## Email-first separate-account discovery

`POST /v1/auth/accounts` accepts `{email}` under exact same-origin checks and
returns only `{state:"check_email"}`. The workload-only identity owner reserves
delivery and mails an eight-digit code without looking up accounts. The browser
receives a separate Secure, HttpOnly, host-only, SameSite=Strict capability lasting
ten minutes; signup receipts and delivery budgets are unchanged.

`POST /v1/auth/accounts/verify` accepts `{code}` with that capability. Five atomic
attempts are allowed, expiry is checked in SQL, success consumes the code, and
foreign/replayed/expired proof has the same refusal. `GET /v1/auth/accounts`
uses its verified capability to return `{accounts:[{tenantId,name,account}]}`,
max twenty, with current native/customer eligibility and sensitive-read audit.
IDs are internal routing hints; normal password/MFA and current IAM membership
remain required. No email-based account merge or new membership is introduced.
All routes go through Global API; responses are no-store. 404 covers unavailable
proof, 429 delivery budget, 503 identity/provider/storage unavailability. Follow
Retry-After on delivery limits; resend does not revive an old code.

Canonical wire models are owned by onboarding-service/customercontract and its
generated `@tesserix/onboarding-contracts` Zod package. See
[discovery delivery](../../design/account-discovery-delivery.md) for limits,
retention, rollback, deployment order and uncompleted live acceptance. Existing
same-subject membership routes do not implement separate-account switching.

The authenticated `/v1/iam/me/profile` response adds optional `tenant_name` for
the verified session tenant. The private owner projection receives explicit
`includeTenantName: true` only for profile reads; older requests retain their
existing response shape. The adapter requires a valid current customer name
when an opted-in active profile exists and otherwise refuses that profile read.
The header and role menu use this name as display metadata; it grants no
membership, role or native account authority. Status and membership projections
do not request or disclose names. See the
[current-account name design](../../design/current-account-tenant-name.md) for
compatibility and failure behavior. The name follow-up requires owner-first
deployment; it is separate from the deployed discovery release.
