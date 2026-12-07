# A locked clinician gets back in during the shift: administrator unlock with a reason

**Issue:** [#855](https://github.com/tesserix/helivanta/issues/855). Its first criterion is already met (see "What exists"). This spec closes the second: "a documented, tested path back in that does not require waiting out a timer".
**Builds on:** staff authenticator reset ([#1905](https://github.com/tesserix/helivanta/issues/1905), `iam/staff_mfa_reset.go`, onboarding-service ADR 0009). It follows the same owner boundary, authority and audit shape.
**Decided by the user, 2026-11-29:** a tenant administrator unlocks, and must give a reason.

## What exists

- **Lockout.** tesserix-k8s `zitadel-bootstrap` pins the policy at `maxPasswordAttempts: 10` and `maxOtpAttempts: 10`, verified live 2026-08-31. Zitadel locks the user, not the factor, so a wrong password and a wrong authenticator code count toward the same lock state. Security keys have no attempt counter. The lock has no expiry: Zitadel never unlocks by time.
- **Refusal.** `loginclient` classifies the three Zitadel lock errors as `ErrAccountLocked`. The sign-in page shows "account is locked, contact your tenant administrator for recovery" without revealing whether the account exists (`e2e/tests/account-lockout-native.spec.ts`).
- **The gap.** Nothing lets the administrator act on that message. `docs/runbooks/account-recovery.md` sends the clinician to an administrator who has no button to press.

## Decisions

### D1: who may unlock

Exactly the authority for an authenticator reset, enforced by the same code (`staffMFAResetService.authorize` and `ordinaryMFATarget`, extracted for shared use rather than copied):

- The actor holds `iam.member.manage` in this tenant.
- The actor authenticated within the last five minutes and holds a current credential and an eligible membership.
- The actor is not the target.
- The target is an ordinary member. Owners, governance delegates and supply owners/admins are refused. Their path is Helivanta support through the operator runbook, as for authenticator reset.

Each refusal uses the reset's existing answer: 403 for a member without the permission, 404 for a target outside the tenant or not found, and 401 with the reset's `fresh_auth_required` code for a stale sign-in.

### D2: a reason is required

1 to 500 characters, cleaned, reusing the reset's `reason` field rules (`StaffMFAResetInput.Reason`). It is recorded with the actor, the target and the time:

- in Helivanta's `audit_events`, as `staff_account_unlocked`, pointing at an append-only `iam_staff_account_unlocks` row that holds the reason (`audit_events` has no column for it);
- in the owner's command record.

It is not shown to the clinician. It is never logged at info level.

### D3: the owner performs the unlock

onboarding-service owns staff identities, so it performs the unlock:

- A new command `PUT /v1/orgs/:id/staff-account-unlocks/:commandId` (the authenticated product-machine group, beside `staff-mfa-recoveries`) takes `{actorSubject, subject, staffId, expectedStaffVersion, reason}`. Tenant and command ID come from the path. `GET` on the same path returns the stored receipt to the same actor.
- The command ID is client-generated UUIDv7, so a retry is the same command.
- The owner checks that the user is in its organisation and currently `USER_STATE_LOCKED`. It calls Zitadel's unlock for that user, then reads the state back and requires `USER_STATE_ACTIVE` before answering `completed`.
- Answers (receipt `{commandId, result}`):
  - unlocked and read back active → `completed`;
  - not locked → `not_locked`, a no-op success with no Zitadel write;
  - unlock refused, or the target is a native org owner/manager → `rejected`, final;
  - unlock not confirmed → 503, retryable under the same command ID. A retry whose readback is active answers `completed`, because the earlier attempt may have unlocked before its acknowledgement was lost.

Helivanta calls it through `staffclient.UnlockAccount` (`GetAccountUnlock` reads it), the client the reset uses. Its Workforce route is `PUT /v1/workforce/{hospitals|pharmacies|suppliers}/:employer/staff/:id/account-unlocks/:command`, taking the reset's `StaffMFAResetInput` so the reviewed link and Staff version bind the target. Helivanta records `staff_account_unlocked` only on `completed`.

**Stale authority (security review, 2026-11-29).** Only the administrator's own request sends the owner's unlock. That request is inside its five-minute fresh-auth window and has just re-proved the actor's membership and credential. Helivanta retains the intent before that call, in the same transaction as its authorization. Every later settle is read-only and never resends: the initiator's status read, and the bounded reconciler (every minute, 20 intents, exponential backoff). Each uses `GetAccountUnlock`, and a terminal answer is recorded once:

- the owner's stored `completed`, `not_locked` or `rejected`; only `completed` writes `staff_account_unlocked`, attributed to the original actor;
- owner 404, meaning the command was never claimed and nothing happened natively, becomes `abandoned`, audited as `staff_account_unlock_abandoned`;
- a deterministic owner refusal (400 or 409), or no answer within seven days, becomes `unconfirmed`, audited as `staff_account_unlock_unconfirmed`, for support;
- an owner that is still processing or unavailable is retried later.

**Lock state on the staff record (revised 2026-11-29).** The owner adds no `locked` field to `StaffIdentityObservationReceipt` (that would break the deployed Helivanta's strict decoder), and its Observe read is bound to the account-creation command. Instead it adds a read keyed by the account: `GET /v1/orgs/:id/staff-accounts/:subject/lock-state?actor_subject=` → `{subject, locked}` (`customercontract.StaffAccountLockState`, `staffclient.AccountLockState`). `locked` is true only for `USER_STATE_LOCKED`; owners and managers report their real state. Workforce reads it through `GET /v1/workforce/{family}/:employer/staff/:id/account-lock-state`, which resolves the single active reviewed link and answers `{locked, unlockable}`. `unlockable` is the unlock's own ordinary-member rule (`ordinaryMFATarget`) for this administrator.

### D4: what unlock does not do

It does not change the password, the authenticator or security keys, and it signs nobody in:

- A clinician who forgot their password still uses password recovery.
- A clinician whose authenticator is lost still needs an authenticator reset.

Unlock only clears the lock, and the attempt counter with it (Zitadel's unlock resets it). The clinician signs in normally straight away.

It also never acts on old authority: a lost answer is settled by reading the owner's record, not by unlocking again on the administrator's behalf (see D3).

### D5: Workforce

Copy below approved by the user on 2026-11-29.

- **The staff record.** When the owner reports the account locked, it shows a **Locked** badge. The **Unlock account** action shows only when the account is locked and `unlockable`, and only with `Can` for `iam.member.manage`; the server enforces it regardless. A locked owner or privileged account shows the badge without the action. A lock-state read that fails (404 or 503) shows neither, so an unlock is never offered without proof it is needed, and the rest of the record is unaffected.
- **The dialog.** It's titled "Unlock account" with the body "{Name} can sign in again straight away. Their password and authenticator stay the same." It has a required **Reason** field and the buttons **Unlock account** and **Cancel**. It is not a `ConfirmDialog`, because the action is not destructive. It is a form with `useZodForm`.
- **Success** shows the toast "Account unlocked".
- **`not_locked`** shows the toast "This account is not locked". The record refreshes.
- **Refusals** show inline in the dialog with the server's message: "Sign in again to unlock accounts" for reauthentication, and "You can't unlock this account" for 403 or 404.

### D6: recovery guidance

- **The runbook.** `docs/runbooks/account-recovery.md` gains "Locked account":
  - what locks an account: 10 wrong passwords or authenticator codes in a row;
  - who unlocks it and where in Workforce;
  - that a reason is required;
  - that owners go to Helivanta support.
- **The sign-in refusal wording** is unchanged. It already says to contact the tenant administrator, and that is now actionable.

## Not covered

- **Lock and unlock events in the tenant audit trail viewer (#54).** The unlock is written to `audit_events`. The lock itself happens inside Zitadel and is seen only as a refusal (`account_locked` in logs). Importing Zitadel's lock events is #54's work.
- **Self-service unlock**, for example by email code. The user chose administrator unlock.
- **Owners.** They go through support, as for authenticator reset.

## Verification

- **onboarding-service.** Against a fake Zitadel: unlock a locked user, confirmed by the readback. A not-locked user gets `not_locked` with no Zitadel write. An unconfirmed readback gets `unavailable`. A retried command ID is idempotent. A user in another organisation gets 404. A missing or oversized reason is refused. The staff read reports `locked`.
- **Helivanta Go.** Each D1 refusal, using the reset's tests as the template: self, owner, cross-tenant, stale authentication, missing permission. A successful unlock writes `audit_events` with the actor, target and reason. An owner `unavailable` maps to 503 and writes no success audit.
- **Shell (Vitest).** The badge and action appear only when locked and permitted. The reason is required (inline zod error). A success toast fires and the record refreshes. `not_locked` and the refusals show the messages above.
- **e2e.** Extend `account-lockout-native.spec.ts`. Lock a seeded native staff account with wrong passwords. An administrator unlocks it from Workforce with a reason. The clinician then signs in with the right password without waiting.
