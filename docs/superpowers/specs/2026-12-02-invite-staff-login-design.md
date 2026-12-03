# Invite a staff member to sign in from Workforce

**Issue:** [#1948](https://github.com/tesserix/helivanta/issues/1948). Related: #1777 (acceptance page), #1778 (continue after password), #1132 (staff-to-login link, Sam123ben), #855 (admin unlock, the owner-call ledger model), onboarding-service#12 (production product registration).
**Status:** owner decisions accepted (below). Slice 1 is implemented by the [slice 1 plan](../plans/2026-12-02-invite-staff-login-slice-1.md). Slice 2 (cancel, invite again, other-administrator resend and Give access; migration `0063_iam_staff_login_invitation_followup`) is implemented. Slice 3 (D3 option B; the owner approved D3 for one hospital or independent employer, and slice 3 delivers hospital employers only as a fail-closed scope-down; migrations `0125_workforce_login_link_provisional` and `0064_iam_login_link_reviews`) is implemented by the [slice 3 plan](../plans/2026-12-03-invite-staff-login-slice-3.md), with the [ADR-0044 amendment](../../adr/0044-organization-structure-and-access-defaults.md#org-d7-extended-to-staff-account-links--2026-12-03). Independent pharmacy and supplier employers are slice 4, tracked in [#1965](https://github.com/tesserix/helivanta/issues/1965), required before auth is locked.
**Sources read:** helivanta `origin/main` at `c4b76bf2`. onboarding-service `origin/main` at `62a7052456c80fec4fca1cddea70d34bd329382a`, which is also the image running in production (`onboarding-api:sha-62a7052`). Production deployment env var _names_ were checked read-only. No secret values were printed.

## Owner decisions (2026-12-02)

The owner accepted every recommendation in this spec:

- D1: the recommended authority rule.
- D3: option B, the ADR-0044 single-owner provisional link with an owners' review queue, never self-approved; multi-hospital tenants stay strict. Ships as its own slice with an ADR amendment.
- D4: membership only, granted automatically on acceptance.
- D5/D7: 7-day invitation validity; 20 invites per admin per hour, 100 per tenant per day; the owner's 30-minute link stays.
- Section 5: owner changes O1, O2 and O3, O1 first.

The section 10 strings were approved by the owner on 2026-12-02.

## 1. What exists, verified against source

The issue says "nothing in Helivanta calls" the identity owner's staff provisioning. That is out of date. The real gaps are different, and two of them break the flow.

**Already built and wired.**

- **IAM routes.** `PUT/GET /v1/iam/staff-account-commands/:id`, `POST …/:id/observations` and `PUT …/:id/invitations/:delivery` (`backend/internal/modules/iam/staff_accounts.go`). Each needs `iam.member.manage`, a current `tenant_admin` row (`membershipActorProof`), a credential that hasn't been revoked and an unexpired session. Each audits before and after the owner call. Release capability: `team_accounts`.
- **The owner client.** `staffclient` is built in `cmd/api/organization_identity.go` with `ORGANIZATION_IDENTITY_PRODUCT_KEY`. The browser code pins `product_key === "helivanta"`.
- **The admin UI.** `apps/shell/components/workforce/staff-account-initiation.tsx` is reachable from Workforce → directory row **Account link** → **Set up new staff login**. That needs a `manager` hospital, `workforce.login_links.manage`, `iam.member.manage`, an active staff record and no current link. The same flow is on `/workforce/access`. It is an expert flow:
  - the admin types the contact and a reason;
  - the admin keeps a "command reference";
  - the admin sends the email;
  - the admin presses **Check recipient setup** until the recipient has finished;
  - the admin enrolls `staff_member` (`iam/membership_enrollments.go`, which rechecks `MembershipEligible` with the owner);
  - the admin proposes a login link, which a _different_ person must approve (`workforce/login_links.go`, `login_review_authority.go`, and a SQL second-person guard).
- **The recipient side.** `/staff/accept` (#1777) is proxied by `customeronboarding/staff_setup.go`. Password and email proof happen in one step. On `complete` the proxy parks a password session (#1778), so the recipient goes straight on to authenticator setup.

**Owner contract (onboarding-service).**

- **Implemented and enabled.** `PUT /v1/orgs/:id/staff-identities/:command` creates the account. `GET` reads the receipt, `POST …/observations` observes, and `PUT …/invitations/:invitationId` delivers. The recipient routes are `status`, `email`, `password` and `resend`. Production has `STAFF_IDENTITY_PRODUCT_KEY` set, to the same value as Helivanta's `ORGANIZATION_IDENTITY_PRODUCT_KEY`. Startup (`cmd/server/main.go:81`) therefore enables staff identity, MFA recovery and unlock.
- **Still marked draft and not accepted.** `docs/api/staff-identity-provisioning.md` says "Not accepted or deployed". ADR-0004 says "implementation in progress". owner#12 (canonical product registration) is still **open**. The invitation email (`signupmail/staff.go`) links to `https://helivanta.app/staff/accept#…`.

**Findings that shape this design.**

| #   | Finding                                                                                                                                                                                                                                                                                                                                                                           | Consequence                                                                                                                                                                                 |
| --- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| F1  | Sign-in needs tenant membership. `iam/login.go` refuses with "no accessible hospital for this account" when OpenFGA holds no binding for the tenant. Membership is created only by the admin's later enrollment click.                                                                                                                                                            | **The recipient's first sign-in always fails today.** The #1778 shortcut sends them to `/login`, which refuses them, because nobody has enrolled them yet. Fixed by D4.                     |
| F2  | The owner's tenant login lookup (`zitadel/login_target.go`) treats anything other than exactly one account per email in the organisation as missing (`len(wire.Result) != 1`). The contact reservation covers only staff _commands_, not the owner's signup account or other users.                                                                                               | Inviting an email that already has an account in this workspace (for example the owner's own) creates a second account. **Both accounts then stop signing in.** Needs an owner change (O1). |
| F3  | Admin deliveries are scoped to the command's original initiating actor (`staffIdentityScope(…, ActorSubject, …)`). The owner doc says any other actor must use the platform operator recovery workflow.                                                                                                                                                                           | Only the inviting admin can resend. If they leave, the invitation is stuck. Needs an owner change (O2) or the restriction stays.                                                            |
| F4  | The owner has no product operation to revoke or cancel an invitation. Recipient `resend` works from any valid ticket, expired or not.                                                                                                                                                                                                                                             | A "cancelled" invitee could keep sending themselves fresh "You're invited" emails. Cancel needs an owner change (O3).                                                                       |
| F5  | Contact roots are permanent within the organisation. "A different command cannot bypass a retained root."                                                                                                                                                                                                                                                                         | One email is one owner command in a workspace, forever. Re-inviting the same email must reuse its command, never a new one.                                                                 |
| F6  | Links expire after 30 minutes (ADR-0006). The limits are 5 deliveries per account per rolling day and 1 per phase per 60 s, enforced by the owner.                                                                                                                                                                                                                                | A 30-minute link is fine only because the recipient can ask for a fresh one from the expired page. The existing acceptance UI does this ("Send a fresh link").                              |
| F7  | Accounts are per organisation. The native username is the immutable user ID, so the same mailbox can hold separate accounts in different workspaces.                                                                                                                                                                                                                              | An email that belongs to _another_ workspace does not affect this one. There is no cross-tenant lookup and nothing to enumerate.                                                            |
| F8  | ORG-D7 (ADR-0044, accepted): in a single-owner tenant, a privileged grant takes effect provisionally, notifies every owner and goes into a review queue. It can't be self-approved. Multi-hospital tenants need two owners. The governance bootstrap implements this as `provisional_active` (`iam/governance.go`). The login-link authority proof already carries `owner_count`. | A precedent exists for the one-person workspace (D3).                                                                                                                                       |

## 2. Goal and scope

An admin with the right permissions invites the person behind a Workforce staff record by email:

1. The person gets the invitation.
2. They set a password and an authenticator.
3. They land in this workspace as a member.

From there, the existing link and assignment reviews decide what the person can do.

**In scope:** invite, see the status, resend, cancel, finishing an invitation whose inviter lost authority, and the one-person-workspace rule. It covers hospital staff and independent pharmacy and supplier employers, the same three families as unlock.

**Not in scope:** see section 9.

## 3. The flow, screen by screen

### 3.1 Admin: invite

1. **Workforce → Staff directory.** Each row's **Account link** action is renamed **Sign-in access** (OWNER copy, see section 10). It is shown under the existing rule: a manager hospital and either link permission.
2. **The Sign-in access panel** (today's Account link panel) gets a new top section, **Sign-in**:
   - **No account link and no invitation, active staff, and the actor may invite:** the button **Invite to sign in**.
   - **Inactive staff:** the existing "Inactive staff cannot receive a new account link." No invite.
   - **An invitation exists:** its status line and actions (3.3).
   - **An active link exists:** "Signed in as {account}". The MFA reset and unlock sections continue below as today.
3. **Invite to sign in** opens a dialog. It is a `useZodForm` form with `noValidate`, not a `ConfirmDialog`.
   - **Fields:** **Work email** (prefilled from `profile.work_email`), **First name** and **Last name** (prefilled from the enrollment `given_name`/`family_name`).
   - **Body:** "{Name} gets an email to set a password and an authenticator, then joins {Workspace}. They get no access to patients or records until you assign it."
   - **Buttons:** **Send invitation** and **Cancel**.
   - **No reason field.** The owner needs a reason, so the server sends a fixed one: "Invited to sign in from Workforce (invitation {id})". Inviting is a routine action, unlike unlock.
4. **Submit.**
   - The client freezes a UUIDv7 invitation ID and the submitted input.
   - A retry reuses both. The leave guard stays on while the request is uncertain.
   - **Success:** toast "Invitation sent", and the panel shows 3.3.
5. **Inline refusals:**
   - "Sign in again to invite staff" (`fresh_auth_required`);
   - "This email already has an account or invitation in this workspace" (409 `contact_in_use`);
   - "This staff member already has an invitation or account link" (409);
   - "You can't invite this staff member" (403/404);
   - "Too many invitations. Try again later" (429).

   An uncertain answer shows "We couldn't confirm the invitation was sent. We'll keep checking. Don't invite them again." The panel then shows the retained status. The reconciler settles it (section 6).

### 3.2 Recipient: accept

1. **The email.** The owner sends it, with copy the owner already has: "You're invited to {Workspace}" with the button **Accept invite**.
2. **`/staff/accept#invitation=…&ticket=…&phase=email&code=…`.** This is the existing #1777 page: choose a password, which also verifies the email.
   - An **expired** link shows "This link has expired or been used" and **Send a fresh link**. The recipient can do this themselves (F6).
3. **On `complete`, the setup proxy admits the membership first, then parks the session.** The same request runs the admission step (D4) and then parks the #1778 session.
4. **Admitted.** The page starts sign-in. `/login` resumes the parked session and shows authenticator setup, because the tenant forces MFA (#1778 D4: never password-only). After setup the person reaches the workspace dashboard.
5. **Not admitted.** The invitation was cancelled or expired, or the inviter lost authority. The proxy does not park a session. It returns the owner's receipt plus a header, `Helivanta-Workspace-Access: pending`, because the owner's receipt contract stays strict. The page shows the "Your account is ready" screen with new body copy: "Your administrator hasn't finished giving you access to this workspace. Ask them to check your invitation." There is no automatic sign-in.

### 3.3 Admin: follow up

The status line in the Sign-in section comes from Helivanta's own ledger, read on each request:

| State                    | Line                                                                                                                                                         | Actions (permission-gated)                                                                                                                                                                                                        |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `sending` / `unresolved` | "Sending invitation…" / "We couldn't confirm the invitation was sent."                                                                                       | **Check again** (any current administrator's own request retries the same invitation's delivery, D2/O2; only the inviter's retries a lost Create)                                                                                 |
| `sent`                   | "Invitation sent to {email} · {date}"                                                                                                                        | **Resend invitation**, **Cancel invitation**                                                                                                                                                                                      |
| `joined`                 | "Joined {date}"                                                                                                                                              | **Confirm account link** when no link exists (3.4)                                                                                                                                                                                |
| `needs_admin`            | "Accepted, but the inviting admin can no longer give access."                                                                                                | **Give access** (D4: re-admission under the current admin's own authority), **Cancel invitation**                                                                                                                                 |
| `expired`                | "Invitation expired {date}"                                                                                                                                  | **Resend invitation**, **Cancel invitation**                                                                                                                                                                                      |
| `cancelled`              | "Invitation to {email} cancelled {date}", and when the owner has not confirmed it revoked the link, "We couldn't confirm the invitation link was cancelled." | **Invite {email} again** (confirm dialog; reuses the same owner command, F5; needs the confirmed revoke), **Invite to sign in** (a corrected email is a new invitation), **Try cancelling again** while the revoke is unconfirmed |
| `unconfirmed`            | "We couldn't confirm this invitation. Contact Helivanta support."                                                                                            | none                                                                                                                                                                                                                              |

- **Resend invitation:** toast "Invitation resent".
- **Cancel invitation:** a `ConfirmDialog`, because it is destructive. Title "Cancel invitation?", body "{Name} won't be able to use their invitation to join. You can invite them again later.", confirm button "Cancel invitation", dismiss button "Keep invitation". Toast "Invitation cancelled".

### 3.4 Admin: link the account

**Confirm account link** opens the existing link `ProposalForm`:

- the account is fixed to the joined subject;
- **Reason** is required (the existing rule), prefilled "Joined from invitation on {date}" and editable.

Then:

- **Multi-person workspace:** the link stays `pending` until a different authorised person approves it, exactly as today.
- **One-person workspace:** see D3.

Business access (governance and operating assignments) is then granted on `/workforce/access` as today.

## 4. Decisions

### D1 Authority: who may invite (recommended; OWNER to confirm)

Inviting creates a login and grants membership when the invitation is accepted. It needs both the account authority and the staff-record authority:

- **Account authority:** `iam.member.manage` and a current `tenant_admin` row, via the existing `membershipActorProof` with its locking form.
- **Staff-record authority, by family:** `workforce.login_links.manage` with a `manager` hospital, or `workforce.independent_login.manage` on the pharmacy or supplier employer (the `PermIndependentLoginManage` route permission, as in `staff_mfa_recovery.go`).
- **Fresh authentication:** within five minutes, with the existing `fresh_auth_required` 401. This matches unlock and MFA reset, because creating a credential path into the tenant is as sensitive as resetting one. The current account-command routes don't require it. The new routes do.
- **Target binding:** `expected_staff_version` binds the exact staff record the admin saw, as in unlock. The staff record must be active, with no pending or active link and no live invitation.

Binding and isolation:

- The actor comes from `authn.TenantPrincipal`. The tenant comes from the verified session, together with `X-Helivanta-Expected-Tenant`/`-Subject` (`membershipCommandPrincipal`).
- The owner command carries `actor_subject = p.Subject`. Its tenant comes from the session, never from the body.
- A foreign or missing employer, staff record or invitation answers **404**, never 403.
- A member without the permission gets 403.
- An OpenFGA or owner outage answers 503. It never fails open.

### D2 One invitation ledger in IAM, owner calls only from the admin's own request

IAM already holds the owner client and membership. It owns a new append-only ledger, `iam_staff_login_invitations`, in migration `NNNN_iam`. The ID is the next free one when the work starts (currently after `0061_iam_staff_account_unlocks`).

**Each row holds:**

- tenant, invitation ID;
- employer kind and ID, staff ID and staff version;
- the owner command ID and the account subject (from the creation receipt's `user_id`);
- the email, given name and family name, frozen as submitted;
- inviter, state, version;
- current delivery ID, `valid_until`;
- created and updated times.

**History table.** A separate append-only history table records each state with actor and time.

**Storage rules:**

- Forced RLS with the tenant boilerplate.
- A unique partial index allows at most one open invitation (`sending|unresolved|account_created|sent|needs_admin`) per staff record and one per account subject. An `expired` invitation does not hold the staff record, so it can be invited again (security review M1). `needs_admin` does hold it until slice 2's **Give access** or cancel resolves it, so the release flag must not be enabled for any tenant before slice 2 ships.
- The email is protected personal data. It goes into no log, audit column, outbox payload or error.

**Workforce routes.** Workforce exposes the routes and resolves the staff target through a `platform` reader, the same pattern as `account-unlocks`. Modules never import each other. All paths are under `/v1/workforce/{hospitals|pharmacies|suppliers}/:employer/staff/:id/`:

| Method | Path                                                 | Body                                                       | Result                                                                       |
| ------ | ---------------------------------------------------- | ---------------------------------------------------------- | ---------------------------------------------------------------------------- |
| PUT    | `login-invitations/:invitation`                      | `{email, given_name, family_name, expected_staff_version}` | 202 with the invitation (async-create rule); an exact retry returns the same |
| GET    | `login-invitations`                                  | none (cursor page, newest first, max 200)                  | Invitation records for this staff record, audited read                       |
| PUT    | `login-invitations/:invitation/deliveries/:delivery` | `{expected_version}`                                       | Resend                                                                       |
| POST   | `login-invitations/:invitation/cancellation`         | `{expected_version}`                                       | Cancel                                                                       |
| POST   | `login-invitations/:invitation/admission`            | `{expected_version}`                                       | `needs_admin` → `joined` under the current admin                             |

**Request rules:**

- IDs are canonical lowercase UUIDv7.
- Bodies are at most 4 KiB, strictly decoded with no unknown fields.
- Email and names use the owner's `staffcontract.DecodeStaffContact` rules, so Helivanta never invents its own.
- Responses are `no-store`.
- A 409 comes from a status-guarded UPDATE on `expected_version`.

**Create sequence.** No database transaction spans HTTP.

1. Authorize (D1) and retain the intent: the row in `sending`, the audit `staff_login_invitation_requested`, and the server-generated owner command ID and delivery ID. All of this commits in one transaction.
2. Call owner Create with that command.
   - `created` → store `user_id` and move to `account_created`.
   - 202 or a timeout → `unresolved`.
   - 409 → `contact_in_use`. The row ends `rejected`, which frees the staff record.
3. Call owner Deliver with the retained delivery ID.
   - Accepted → `sent`, with `valid_until` set (D5).
   - `delivery_unresolved` or a timeout → `unresolved`.
4. Recheck authority and audit the disclosure before answering (existing pattern).

**The rule from the unlock security review applies.** Only the admin's own fresh request ever sends an owner _mutation_: Create, Deliver, or Revoke (O3). The status read and the reconciler only read:

- owner `GET` receipt;
- `MembershipEligible`.

They never request a delivery. Re-requesting a retained delivery ID sends the email if the owner never claimed that ID, so it is a mutation. Only an administrator's own fresh request (**Check again**, which retries the same invitation with its frozen input, **Resend**, **Invite again** or **Cancel**) may make it, as that administrator (`RequestedBy`).

**Delivery receipts (security review H1).** Only `email_action_required`, `password_action_required`, `complete` and `already_verified` count as sent and start the 7-day validity. A replayed delivery the owner answers `expired`, `superseded` or `consumed` proves no email reached the recipient from that request, because the mail may have failed before the link lapsed. It is recorded `unconfirmed`, for support. `proof_unresolved` and `delivery_unresolved` stay `unresolved`.

**Resend refusals (security review M2, L3).** When the owner refuses (404/409), limits (429) or answers a resend with a non-sent receipt, the invitation keeps its earlier `sent` state, delivery ID and validity. The ledger keeps the replaced delivery ID in `previous_delivery_id` and restores it, so an unsent delivery ID is never the current one, and retrying it cannot answer "sent".

**Uncertain resends (security review L4).** An Invite again or a resend whose owner answer is lost and that nobody retries stays `unresolved` and ends `unconfirmed` at the settle horizon: it fails closed and never admits.

**Re-invite after cancel (F5).** It reuses the cancelled row's owner command with a new delivery ID, and moves the same row to `sent`. If the owner command was closed or superseded by operator recovery, the row shows `unconfirmed`, for support.

### D3 Dual control in a one-person workspace (OWNER decision)

The issue's blocker: a link needs a second person, and a workspace whose only person is the owner who just signed up has none. The link itself grants no access (`2026-10-27-staff-login-links.md`). But ADR-0049 makes a reviewed link a precondition for hospital operational access, so in practice it sits on the access path.

| Option                                                  | Rule                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       | Assessment                                                                                                                                                                                                                                                                                                                                                               |
| ------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **A. Keep strict two-person review everywhere**         | The invitee signs in as a member. Their link stays `pending` until a second authorised person exists.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Honest, but a sole-owner clinic can never give anyone operational access. The second person would need a reviewer grant too, which itself goes through the single-owner path. Leaves #1948 unsolved for small workspaces.                                                                                                                                                |
| **B. Apply ORG-D7 to links (recommended)**              | Applies only when the tenant has exactly one current owner **and** one hospital or independent employer (the governance bootstrap topology test). The owner's own link proposal then becomes `provisional_active` with `authorization_mode = single_owner_provisional`. It takes effect, adds a durable in-product notification for every current owner, and enters the review queue that a later auditor or second owner can read. That person may approve or reject it, never self-approve. Rejection revokes the link. Multi-hospital tenants and tenants with two or more owners keep strict review. If the topology or owner count can't be verified, the answer is a strict `pending` (fail closed). | Grounded in accepted ADR-0044 ORG-D7 and the existing governance-bootstrap implementation. The link authority proof already carries `owner_count`. The SQL second-person guard is **not** relaxed. The new state is a separate outcome, as the bootstrap spec requires ("a provisional single-owner grant is a distinct policy outcome, never an independent approval"). |
| C. Treat the recipient's acceptance as the second party | The invitee's mailbox proof completes the review.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Rejected. The recipient is the subject (ORG-AU-07), and owning a mailbox is not an independent review.                                                                                                                                                                                                                                                                   |
| D. Helivanta support approves                           | The platform operator acts as second reviewer.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | Rejected. ORG-AU-09 forbids standing operator authority inside a tenant.                                                                                                                                                                                                                                                                                                 |

**Recommendation: B, as its own slice.** It changes the link state machine, the SQL guards and the review queue, so it needs an ADR amendment to ADR-0044 that names links explicitly. Option A remains the behaviour until B ships. Invites still work then: the person signs in as a member with no operational access.

**Slice 3 design, as built (2026-12-03).**

- **Who and where.** The owner approved B for one hospital or independent employer. Slice 3 delivers hospital account links only, as a fail-closed scope-down. The proposer must be the sole current owner, proposing someone else's account. Independent pharmacy and supplier links keep strict review until slice 4, tracked in [#1965](https://github.com/tesserix/helivanta/issues/1965), which is required before auth is locked (section 9).
- **Owner count and topology.** Workforce asks IAM through `authz.GovernanceProvisionalLinkGuard` inside the guarded owner-source callback. IAM's owner path already applies the bootstrap topology test (more than one hospital needs two owners) under the shared topology lock, so an owner source with `owner_count = 1` is the sole owner of a tenant with at most one hospital. The database does not trust that evidence for topology: `workforce_login_provisional_proof` rechecks that the tenant has exactly one hospital, and the admission's `workforce.login_link.changed` audit row records `authorization_mode` and the `owner_membership_id` IAM verified (the database does not recheck it against IAM) (identifiers only). Any other answer, including no guard, an unavailable owner list or topology, or another owner, gives a strict `pending` proposal.
- **State machine.** The proposal is v1 `pending` with `authorization_mode = single_owner_provisional`; in the same transaction the owner admits it as v2 `active` (command `provisional`, checked against the sole-owner evidence by `workforce_login_link_guard`). The API reads that version as `provisional_active`. Stored as `active`, it takes effect for every existing consumer, including the reviewed-link checks that need version 2 or later; the `login_link_changed.v1` event also carries `active`. A deferred trigger refuses to commit a provisional proposal that was not admitted.
- **Review.** A different person with account-link review authority (a later second owner, or an account-link reviewer) decides v2: approve gives v3 `active`, reject gives v3 `rejected`, which ends the link for every consumer. The link writes no IAM membership, assignment or session; every consumer (Staff actor, posting and leave discovery, assignment-target qualification, account recovery) reads the current `active` row at use, so the rejected status alone removes everything the link enabled. Revocation and Staff inactivation end a provisional link exactly as an active one. The unchanged guard refuses the proposer and the linked account, so a self-approval fails in the database even past the API. The governance auditor template reads the queue but holds no link-review source.
- **Notice and queue.** IAM records one immutable `iam_login_link_reviews` row in the link's transaction; its insert guard rechecks a single `tenant_admin`. Every current owner (including one added later) and the governance auditor read it through `GET /v1/iam/login-link-reviews` (`iam.governance.read`, release capability `staff_core`). The owner's governance inbox shows it with the approved notice copy. The row is history: a decision does not remove it, and the link's current state is read from Workforce.

### D4 What the invitee gets on first sign-in: membership only, granted automatically on acceptance (OWNER decision)

**Recommended.** Inviting means "this person may join as a member once they prove the mailbox". On owner `complete`, Helivanta admits `staff_member` in one transaction:

- **The invitation is live.** State `sent` or `expired-but-within-valid_until`, not cancelled, and `now < valid_until`.
- **The subject matches.** The owner's `subject` equals the invitation's stored account subject, and `organization_id == helivanta-<tenant>`.
- **The inviter is still authorised.** The inviter is still a current `tenant_admin` with `iam.member.manage`. There is no credential-freshness check, because the inviter is not present. Their authority is checked as of now, not as of invite time.
- **The staff record is still active.**
- **The account is eligible.** `MembershipEligible(tenant, subject)` is true, using the existing enrollment admission, so an unverified or inactive account is never admitted.

**The write.** It reuses the enrollment path's member insert, audit (`membership_enroll`, with the invitation as the source) and `MemberGranted` outbox event. It is attributed to the **inviter**, with the invitation ID as the basis.

**Effect on sign-in.** Login then finds the OpenFGA binding once `iam-fga-sync` has applied it. The proxy waits for the projection, with a 5-second bound, before parking the session. If the wait runs out, the proxy does not park, and the page shows the normal **Sign in** button. That fixes F1.

**When a condition fails:**

- The inviter has lost authority → `needs_admin`.
- Expired or cancelled → no admission.
- Ineligible → stays `sent`. The reconciler retries.

**Where admission runs:**

- in the setup proxy for the `email`/`password` actions on `complete`;
- in a bounded reconciler, every minute, 20 rows, exponential backoff. It covers a lost proxy step or a recipient who completed through another path. It reads `MembershipEligible` for `sent` rows that have a subject.

Admission is idempotent: one membership epoch per invitation, keyed on the invitation ID.

**Why this does not conflict with unlock's "no stale authority" rule.** Unlock forbids _re-sending an owner mutation_ on old authority. Here the grant is the explicit, revocable consequence the admin chose at invite time, and the inviter's current role is rechecked at the moment of grant.

**Alternative (status quo):** the admin presses **Give access** after acceptance. It is simpler and keeps authority fresh. The cost is that the recipient's first sign-in fails until the admin acts (F1), which is the bug the owner hit.

**Give access (security review L5).** Give access has no `valid_until` bound: `needs_admin` is reached only after an in-validity acceptance, and Give access is a fresh, attributed decision under the current administrator's authority. An account whose earlier membership ended cannot be given a first enrollment, so Give access is refused and **Cancel invitation** is the only exit. Every Give access refusal says "You can't give this person access".

**Not granted:** no login link (3.4, D3), no assignments and no clinical or business permission. `staff_member` is role-free (authority-and-roles.md).

### D5 Expiry, resend, cancel

**Expiry.**

- The owner link lasts 30 minutes (F6). The recipient can renew it from the expired page.
- The Helivanta invitation is valid for **7 days** from the last admin delivery (OWNER may change the number). After that, completion does not admit, and the row shows `expired`.
- Admin **Resend** extends `valid_until` and uses a new delivery ID. It is subject to the owner's 60-second and 5-per-day limits. A 429 shows "Wait before sending another invitation", with `Retry-After`.

**Who may resend.** Any current authorised administrator (O2, implemented in slice 2): the same authority as Invite, with the original inviter kept as the owner scope key and the requesting administrator recorded as `RequestedBy`. The "Only {inviter} can resend this invitation" copy is dropped. Owner Create takes no requester, so a lost Create is still retried only by the inviter's own request.

**Cancel.**

1. A status-guarded transition to `cancelled`, with audit.
2. Then, once O3 ships, owner **revoke**, which supersedes the current link and suspends recipient-initiated resend until the next product delivery.
3. A lost or unconfirmed revoke answer is retried only by an administrator's own request: **Try cancelling again** repeats the cancel at the current version with the stored revocation ID, never the reconciler. The view carries `revoked` (the owner confirmed it). The owner revokes every delivery of the command through its latest attempt and names that attempt, which after an invitee's own renewal (the owner link lasts 30 minutes, the invitation 7 days) is one Helivanta never stored. So any successful receipt for the stored revocation ID that names a delivery confirms it; this is safe because Invite again needs the confirmed revoke, so no later product delivery can exist. An owner error (404, 400, 409 or an unreadable answer) or a receipt naming no delivery is logged as an error and leaves the invitation unconfirmed and visible. Only the toast "Invitation cancelled" follows a confirmed revoke. The row shows `cancelled` either way: admission is already blocked in Helivanta. An owner 400, 404 or 409 refuses a delivery, but an unreadable 200/202 answer to Deliver is the unknown outcome (`unresolved`) for a first delivery, a resend and an invite again alike: the owner did the work and may have sent the email, so only the same delivery's replay by an administrator settles it, and the reconciler never sends it (an uncertain invite again keeps `revoked` false and becomes `unconfirmed` at the horizon). **Invite again** needs the confirmed revoke (409 otherwise), because an unconfirmed revoke may still supersede the new delivery at the owner, and a Staff record that changed since the invitation (409 `staff_changed`) makes it a new invitation, because the frozen email is re-sent.

The **Cancel invitation** button is not exposed until O3 is deployed. A cancel that still lets the invitee email themselves "You're invited" would be misleading.

**The native account stays.** It is role-free and has no membership, so it cannot sign in here (F1). Deactivating it is not in scope.

**A wrong email after sending.** Cancel, then invite with the corrected email. That creates a new command. The old reservation remains, as owner policy requires.

### D6 Duplicate and foreign emails, privacy

| Case                                                                                      | Behaviour                                                                                                                                                                                                                                                                              |
| ----------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The same staff record already has a live invitation or a pending/active link              | 409, shown inline (3.1.5).                                                                                                                                                                                                                                                             |
| The email is already reserved by a staff command in this workspace                        | Owner 409 → `contact_in_use`.                                                                                                                                                                                                                                                          |
| The email belongs to an existing account in this workspace (owner signup, earlier member) | Owner change **O1** refuses creation with 409 `contact_in_use` (F2). Until O1 ships, Helivanta pre-checks through the existing workload lookup (`TenantLoginSubject`) and refuses. This is only a usability check, because it can race. **The feature must not be enabled before O1.** |
| The email belongs to another workspace only                                               | Allowed. A separate account is created in this workspace (F7). Nothing reveals the other workspace.                                                                                                                                                                                    |
| The invitee is the actor                                                                  | Their own email has an account here → `contact_in_use`.                                                                                                                                                                                                                                |

**Privacy.**

- An admin learns only that an email is in use _in their own workspace_. That is tenant data they can already see in the member list. Nothing reveals other tenants.
- The recipient routes stay generic. They are owner-limited and Helivanta IP-limited, and they never say whether an account exists.
- Owner codes, tickets and passwords never reach the admin, logs or audit.

### D7 Rate limits

- **Helivanta, new invitations:** at most 20 per admin per hour and 100 per tenant per day, counted from the invitation ledger itself under a per-tenant advisory lock, so every replica agrees and the count survives restarts (not `pkg/ratelimit`). Limits are counted before any owner call; a refusal answers 429 with `Retry-After`. These are planning numbers from ADR-0004 (20 hires per tenant per month, bursts of 5 per second). OWNER may change them.
- **Resend and recipient actions:** the owner's 60 seconds per phase and 5 per account per day.
- **The `/staff/accept` proxy:** keeps its per-IP limiter.

### D8 Audit and events

**Helivanta `audit_events`.** Each row has `resource_type = iam_staff_login_invitations` and carries only IDs and state. The actions are:

- `staff_login_invitation_requested`, `_account_created`, `_sent`, `_resent`, `_unresolved`;
- `_cancelled`, `_revoked`, `_expired`, `_needs_admin`, `_admitted`, `_unconfirmed`;
- `_already_member` when admission finds the account already a current member (security review L5);
- `_read` for the audited list.

**Membership.** Admission writes the existing `membership_enroll`.

**Owner side.** The owner audits its own commands, as today.

**Events.** The only event is the existing `MemberGranted`. No new subject is added, and no email or name goes into any event.

## 5. Identity-owner contract

### Used as is (implemented, enabled in production, not formally accepted)

- `PUT/GET /v1/orgs/:id/staff-identities/:command`: create and receipt.
- `PUT /v1/orgs/:id/staff-identities/:command/invitations/:invitationId`: deliver. An exact repeat returns the retained state without sending.
- `POST /internal/v1/customer-signups/staff-invitations/{status,email,password,resend}`: the recipient routes, through the existing proxy. The `complete` receipt carries `subject` and `organization_id` (#1778).
- The identity projection behind `MembershipEligible`.
- `POST …/customer-signups/login-target`: the interim usability pre-check (D6).

### Changes the owner must make and accept

| ID            | Change                                                                                                                                                                                                                                                     | Why                                                                                                                               | Needed before                                                       |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| **O1**        | Creation refuses (409, a distinct problem code) when the organisation already has any human with that email (case-insensitive, using the reservation's normalisation). The check runs before dispatch, inside the reservation transaction's preconditions. | F2: a duplicate silently breaks sign-in for **both** accounts. This is a latent bug in today's `staff-account-commands` path too. | Enabling the capability anywhere.                                   |
| **O2**        | Product delivery, receipt read and revoke accept the _current_ product-authorised human (for example a `requested_by` field). The original `actor_subject` stays as the immutable scope key, and the requester is recorded in the delivery and audit.      | F3: routine resend and cancel must survive the inviter leaving, without operator recovery.                                        | Resend or cancel by another admin. Until then, inviter-only resend. |
| **O3**        | A product revoke, for example `POST …/invitations/revocations` with `{actor_subject, requested_by}`. It supersedes the current delivery and suspends recipient `resend` for that command until the next product delivery. It is idempotent and audited.    | F4: cancel must stop the invitation emails.                                                                                       | Exposing **Cancel invitation**.                                     |
| O4 (optional) | A longer link expiry (ADR-0006: 30 minutes).                                                                                                                                                                                                               | Not needed, because the recipient can renew. Listed so the owner can decide deliberately.                                         | Nothing.                                                            |

**Acceptance gates the owner still lists:**

- consumer UI, which this feature supplies;
- full real-source HTTP acceptance;
- owner#12 production product registration.

The gate is already _configured_ in production (verified: the key is set and matches Helivanta's), and MFA reset and unlock use the same gate. Close or record owner#12 against that evidence after the live acceptance in section 8.

## 6. Uncertain owner answers: ledger and reconciler

This follows the unlock model (`2026-11-29-admin-unlock-design.md` D3).

**The intent commits before any owner call.** A lost Create or Deliver answer leaves the row `unresolved`. The reconciler (every minute, 20 rows, exponential backoff capped at an hour) and the status list read only:

- **owner `GET` receipt:** `created` → `account_created`. `prepared`/`dispatched` stays unresolved. A recovery annotation (`closed_unresolved`/`superseded`) → `unconfirmed`.

An invitation whose email may not have gone out then waits, with no owner call, for the inviter's own **Check again** or **Resend** (D2). Without one it becomes `unconfirmed` at the 7-day horizon.

**In-flight requests (security review L4).** Settling leaves alone any invitation changed in the last 90 seconds. That is well past its own request's 30-second deadline and the owner's 25-second timeout, so a create still being dispatched is never read as "never claimed" and abandoned. A new or changed invitation's first reconcile waits 2 minutes. These remaining checks run outside the state-changing transaction, so each transition is still guarded by the state and version it was read in: the request's elapsed-time guard, the reconciler's horizon and the admission eligibility read.

**Final outcomes:**

- An owner 404, meaning the command was never claimed, → `abandoned`, audited. The staff record is free to invite again.
- No terminal answer within 7 days → `unconfirmed`, audited, for support.

**Admission (D4)** has its own idempotent retry, keyed on the invitation ID. An admission that can never apply settles instead of retrying (security review L5). If the account is already a current member, the invitation becomes `joined` with no second membership (audit `staff_login_invitation_already_member`). If the account has an ended earlier membership, which first enrollment cannot replace, it becomes `needs_admin`.

## 7. Release capability

- **New capability:** `staff_login_invitations`, owner `workforce`, dependencies `["staff_core", "team_accounts"]`, `eligible: false` and `pilot_eligible: true` until live acceptance. The catalogue job creates it disabled.
- **Routes:** all five Workforce routes in D2, for each family, are classified to it.
- **The `/staff/accept` proxy:** stays `baseline`, as an unchanged public route.
- **The Sign-in panel section:** gated by the capability plus the permissions in D1.
- **Automatic membership:** admission (the setup proxy and the reconciler) reads the tenant's effective capability and admits no one when it is off or unknown (security review M3). The proxy then answers with `Helivanta-Workspace-Access: pending`, and the invitation stays `sent`, so re-enabling the flag lets a later acceptance or reconcile admit it.
- **Pilot activation:** slice 2 has shipped, so a `needs_admin` invitation can be resolved by Give access or Cancel and a pilot may be enabled. Slice 3 (D3) lets a one-person hospital workspace link the joined account provisionally; independent pharmacy and supplier workspaces still need a second reviewer for the link.
- **When the capability is off:**
  - the panel keeps today's link, MFA and unlock sections;
  - the expert **Set up new staff login** flow keeps working as it does today. It is removed from the staff-record panel in the slice that turns the capability on, and stays on `/workforce/access` only for recovering old commands.
- **Dashboard shortcuts:** none are added.
- **Generators:** regenerate `contracts/release-capabilities.json` outputs and run `go run ./cmd/contractdocs` and `-check`.

## 8. Tests, rollout and size

### Tests

**onboarding-service (real PostgreSQL, fake Zitadel):**

- **O1:** existing human email → 409, with no dispatch claim; a case variant is also refused.
- **O2:** a different requester is recorded; the original scope is kept.
- **O3:** revoke suspends recipient resend; the next product delivery resumes it; idempotent replay.

**Helivanta Go (real PostgreSQL and OpenFGA, owner via `staffclienttest`):**

- every D1 refusal: missing permission → 403; foreign employer, staff or invitation → 404; stale authentication → 401; inactive staff; existing link; live invitation;
- duplicate invitation ID with the same input → same answer; changed input → 409;
- an owner timeout on Create or Deliver → `unresolved`, and the reconciler settles it without a second Create or a new delivery ID (asserted on the owner fixture's call count);
- `contact_in_use`;
- D4 admission: the happy path; inviter demoted → `needs_admin`; cancelled or expired → no member row; ineligible → no admission;
- idempotent admission and the race between proxy and reconciler: one epoch;
- cancel and re-invite reuse the command;
- the D7 limits;
- RLS forced and the history append-only;
- no email in logs, audit or outbox (asserted on captured output);
- mutation checks: removing the inviter recheck, the subject match or the expiry check each fails a test.

**D3 slice:**

- single owner and single hospital → `provisional_active` plus an owner notification;
- a second owner, or multi-hospital → `pending`;
- unverifiable topology → `pending`;
- self-approval refused;
- an auditor approves or rejects, and a rejection revokes.

**Vitest (`renderWithProviders`):**

- each state row of 3.3 with its actions and permission gating;
- the dialog prefill, zod errors and `noValidate`;
- retry keeps the invitation ID;
- the toasts;
- the cancel `ConfirmDialog`;
- the acceptance page `pending` header → the new copy, with no auto sign-in.

**e2e (Playwright, owner fixture):**

1. An admin invites from Workforce.
2. The fixture captures the email link.
3. The recipient sets a password.
4. Authenticator enrollment follows.
5. The recipient lands on the workspace dashboard.

Also: a cross-tenant invitation ID → 404; a cancelled invitation → no sign-in. Keep the `smoke.spec.ts` selectors.

### Rollout

1. **onboarding-service:** O1 alone, first, because it also protects today's path. Then O3 and O2 together, with any tesserix-k8s canonical SQL changes they need (chart version bump).
2. **Helivanta:** pin the new owner revision in `backend/go.mod` and `packages/api`. Re-pin the access-review ledger hash in `docs/qa/staff-operational-access-reviews.json` (editing `go.mod` changes it).
3. **Helivanta slice 1:** ledger migration, invite, status, resend (inviter only), D4 admission and reconciler, the Sign-in panel section, acceptance-page copy, capability and tests. One vertical PR. Cancel is hidden until O3.
4. **Helivanta slice 2:** cancel, plus resend and give-access by another admin (after O2 and O3).
5. **Helivanta slice 3:** D3 option B, with its ADR-0044 amendment, migration, review queue and notification.
6. **Production:**
   - confirm owner#12 registration evidence;
   - check that `HELIVANTA_EMAIL_FROM` and the Resend key are present on `onboarding-api` (names verified);
   - check that the staff ledgers in `onboarding_db.sql` are applied;
   - the catalogue job creates `staff_login_invitations` disabled;
   - the operator enables it for one pilot tenant in Tesserix Console;
   - run live acceptance with a labelled QA mailbox: invite, accept, MFA, first sign-in, cross-tenant denial, duplicate email, an uncertain retry;
   - record the running revisions;
   - restore the flag if the acceptance is temporary.

### Size estimate

| Repo               | PRs                                                                                                                                 |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| onboarding-service | 2: O1 (small), then O2+O3 (medium)                                                                                                  |
| tesserix-k8s       | 0–1: only if O3 needs schema                                                                                                        |
| helivanta          | 1 contract pin, then 3 slices. Slice 1 is large: backend, migration, reconciler, proxy, panel, e2e. Slices 2 and 3 are medium each. |

That is about 6–7 PRs across 3 repos.

## 9. Not covered

- **Choosing business access in the invite dialog.** Assignments stay on `/workforce/access` and use their existing reviews.
- **Deactivating or deleting the native account** of a cancelled invitee.
- **Changing the email of a sent invitation.** Cancel and invite again.
- **Bulk invites or CSV import.**
- **Invites for anyone without a Workforce staff record**, such as partner or supplier portal users.
- **SMS or WhatsApp delivery.**
- **Linking one person's accounts across workspaces (F7).**
- **Owner self-recovery,** which stays with support (ORG-D7).
- **D3 for independent pharmacy and supplier employers.** Approved by the owner but not delivered here: slice 3 is a fail-closed hospital-only scope-down, and their links keep strict two-person review until slice 4, tracked in [#1965](https://github.com/tesserix/helivanta/issues/1965), which is required before auth is locked.
- **Marking a review notice as seen**, and an auditor-facing queue screen. The API serves the queue to the governance auditor; only the owner inbox renders it.

## 10. New user-visible strings (all need owner approval)

**Reused unchanged:** the owner's email copy; the acceptance page's existing strings ("This link has expired or been used", "Send a fresh link", "Your account is ready", "Sign in"); "Inactive staff cannot receive a new account link."; "Staff changed since you opened this form. Reload before saving." (Workforce enrollment's stale-version message, for a stale `expected_staff_version`; review L1); "Sign in again to …" (the pattern from unlock); the link `ProposalForm` labels.

**New, Helivanta:**

| Where                                           | String                                                                                                                                                                                                                                                                                                                                                                                       |
| ----------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Directory row action (replaces "Account link")  | **Sign-in access** · aria "Sign-in access for {name}"                                                                                                                                                                                                                                                                                                                                        |
| Panel heading (replaces "Account link")         | **Sign-in access**                                                                                                                                                                                                                                                                                                                                                                           |
| Panel section heading                           | **Sign-in**                                                                                                                                                                                                                                                                                                                                                                                  |
| Button                                          | **Invite to sign in**                                                                                                                                                                                                                                                                                                                                                                        |
| Dialog title                                    | **Invite {Name} to sign in**                                                                                                                                                                                                                                                                                                                                                                 |
| Dialog body                                     | "{Name} gets an email to set a password and an authenticator, then joins {Workspace}. They get no access to patients or records until you assign it."                                                                                                                                                                                                                                        |
| Dialog field labels                             | **Work email**, **First name**, **Last name** (match the existing labels)                                                                                                                                                                                                                                                                                                                    |
| Dialog buttons                                  | **Send invitation**, **Cancel**                                                                                                                                                                                                                                                                                                                                                              |
| Toasts                                          | "Invitation sent", "Invitation resent", "Invitation cancelled", "Access given"                                                                                                                                                                                                                                                                                                               |
| Refusals                                        | "Sign in again to invite staff" · "This email already has an account or invitation in this workspace" · "This staff member already has an invitation or account link" · "You can't invite this staff member" · "Too many invitations. Try again later" · "Wait before sending another invitation"                                                                                            |
| Uncertain                                       | "We couldn't confirm the invitation was sent. We'll keep checking. Don't invite them again." · **Check again**                                                                                                                                                                                                                                                                               |
| Status lines                                    | "Sending invitation…" · "Invitation sent to {email} · {date}" · "Joined {date}" · "Accepted, but the inviting admin can no longer give access." · "Invitation expired {date}" · "Invitation cancelled {date}" · "We couldn't confirm this invitation. Contact Helivanta support." · "Signed in as {account}"                                                                                 |
| Actions                                         | **Resend invitation** · **Cancel invitation** · **Invite again** · **Give access** · **Confirm account link**                                                                                                                                                                                                                                                                                |
| Cancelled and unconfirmed revoke                | "Invitation to {email} cancelled {date}" · "We couldn't confirm the invitation link was cancelled." · **Try cancelling again** · **Invite {email} again** · **Invite to sign in**. Invite again toasts "Invitation sent". Its dialog: title "Send a new invitation to {email}?", buttons **Send invitation** / **Keep cancelled**. Give access refusals: "You can't give this person access" |
| Inviter-only hint                               | "Only {inviter} can resend this invitation" (dropped in slice 2: any current administrator may resend)                                                                                                                                                                                                                                                                                       |
| Cancel dialog                                   | Title "Cancel invitation?" · body "{Name} won't be able to use their invitation to join. You can invite them again later." · confirm **Cancel invitation** · dismiss **Keep invitation**                                                                                                                                                                                                     |
| Link reason prefill                             | "Joined from invitation on {date}"                                                                                                                                                                                                                                                                                                                                                           |
| Owner reason (server-sent, not shown in the UI) | "Invited to sign in from Workforce (invitation {id})"                                                                                                                                                                                                                                                                                                                                        |
| Acceptance page, access pending                 | "Your administrator hasn't finished giving you access to this workspace. Ask them to check your invitation."                                                                                                                                                                                                                                                                                 |
| D3 slice: link status and owner notification    | "Active, waiting for review" · notification "{Admin} linked {Name}'s account. A second reviewer must confirm it."                                                                                                                                                                                                                                                                            |

The acceptance page's current completion line, "Your organisation administrator will confirm your staff access.", stays accurate under D4: business access is still confirmed separately.
