# One email: verify the address and set the password in one step

**Issues:** [#1763](https://github.com/tesserix/helivanta/issues/1763),
[onboarding-service#50](https://github.com/tesserix/onboarding-service/issues/50).
The customer flow below supersedes the original password-first ordering.

## Authority and ownership

Onboarding-service owns immutable signup intent, proof-attempt accounting and
receipt rotation. Zitadel owns native code verification and credentials.
Helivanta forwards commands through its same-origin API and presents the owner's
receipt. A receipt cookie, workload credential or submitted account ID alone is
not mailbox proof or authority to set a credential.

## Customer flow

The email link opens a password form. Submission posts `{userId, code, password}`
to the Global API signup endpoint, which delegates to onboarding-service.

1. Reserve the bounded proof attempt and verify the immutable native owner binding.
2. Verify the submitted email code, then reread the exact native owner as verified.
3. Rotate the receipt and persist mailbox proof before optional password setup.
4. For an initially unverified owner without a configured credential, obtain and
   consume a native reset code in memory to attempt initial password setup.
5. Record password configuration only after native success. An existing configured
   password is not replaced by the email flow.

A rejected code reaches no credential mutation, credential marking or receipt
rotation. This ordering replaces the earlier password-first decision. The
alternative of holding a reset code under an unproved receipt is also rejected:
a browser capability alone must never gain credential-setting authority.

## Partial failure and recovery

| Outcome                                                                    | Owner response                            | Consumer action                                               |
| -------------------------------------------------------------------------- | ----------------------------------------- | ------------------------------------------------------------- |
| Invalid, expired or consumed email proof                                   | 400                                       | Offer a fresh email link                                      |
| Identity or receipt persistence unavailable before optional password setup | 503                                       | Show unavailable; do not claim completion                     |
| Email proved; optional password refused or native outcome uncertain        | 200 `password_action_required`            | Offer the native emailed password-link flow                   |
| Email and password completed                                               | Current `provisioning` or `ready` receipt | Await provisioning, then scoped sign-in                       |
| Password-only policy refusal                                               | 422 `password_policy`                     | Retry the same native password proof with a stronger password |

A successful HTTP response to email proof does not imply password completion.
The shell uses the returned state, clears the consumed email code and offers
**Send password link** when needed. The proxy must not park a sign-in session
with an unconfirmed password. Password links keep their own native proof.
Codes and credentials remain request-memory-only and are not logged or persisted.
Proof and delivery budgets remain unchanged.

## Delivery and validation gates

The compatible consumer recovery handling must be available before enabling the
owner's new partial-success behavior. Dependency pins and deployed revisions must
be verified independently; editing a source repository does not activate it in
Helivanta or prove live acceptance.

Required owner coverage: rejected proof has no credential effect; valid proof
precedes credential setup; configured credentials remain unchanged; policy and
reset-code failures retain a rotated verified receipt; password-link recovery
completes the same signup; consumed proof cannot be replayed. Database and native
integration checks remain separate from the isolated exact-method harness.

Required consumer coverage: `password_action_required` after submission offers
password delivery without claiming password success, replaying the consumed code
or parking a sign-in handle. Preserve normal combined success and password-only
retries. Hosted component/type/build and protected integration checks are required
before merge. Native browser acceptance and deployed-revision verification remain
release acceptance gates; synthetic checks do not establish those outcomes.

## Staff invitations (#1777, onboarding-service#54)

The same decisions apply to a staff invitation (`/staff/accept`).

- **D1 and D2.** The `phase=email` link opens the password form. Its submit sends `staff-setup` action `email` with `code` and `password`.
- **Identity owner (onboarding-service#60).**
  - It claims one attempt of the invitation's existing proof budget.
  - It sets the password with a native reset code obtained and spent inside the request.
  - It then verifies the emailed code and marks both facts on the setup.
  - A policy refusal is a 422 that spends that one attempt and leaves the link usable.
  - A wrong or expired code is a 400.
- **Helivanta's proxy** passes the 422 through as `password_policy` with the owner wording above. A 400 shows "This link has expired or been used" with a fresh-link button.
- **D4.** Success starts sign-in at once on the single email card (`purpose: "email-login"`, `prompt=login`, `max_age=0`). The page knows no tenant, so the API resolves the account after the password. A failed start leaves a **Sign in** link.
- **Kept:**
  - the ticket and proof ledger;
  - superseded-link refusal;
  - `delivery_unresolved` and `proof_unresolved`;
  - the attempt budget;
  - codes never stored or logged.
- **Links issued before this ships.** A link whose email was already verified keeps the existing password-setup email path.
- **Not covered:**
  - The second password entry at sign-in, which is #1778.
  - An e2e for the staff email journey. The CI identity owner is a fixture, not onboarding-service, so no staff invitation email is sent in e2e. The DB-backed owner test and the shell tests cover the behaviour.
