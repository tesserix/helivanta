"use client";

import { useId, useRef, useState } from "react";
import { z } from "zod";
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
} from "@tesserix/web";
import {
  AccountName,
  ConfirmDialog,
  Field,
  RefreshButton,
  formatDateTime,
  useLeaveGuard,
  useZodForm,
} from "@helivanta/ui";
import {
  ApiError,
  Can,
  ENROLLMENT_CONTACT_MASTERS_PROJECTION,
  ENROLLMENT_PROFILE_MASTERS_PROJECTION,
  ENROLLMENT_QUALIFICATION_MASTERS_PROJECTION,
  ENROLLMENT_REQUEST_CONTEXT_PROJECTION,
  accountProfileSchema,
  apiFetch,
  cancelStaffLoginInvitation,
  capabilityForPanel,
  enrollmentRequestOptions,
  getPharmacyEnrollment,
  giveStaffLoginInvitationAccess,
  inviteStaffToSignIn,
  listStaffLoginInvitations,
  newStaffInvitationResendId,
  newStaffLoginInvitationId,
  readStaffMFAReviewContext,
  resendStaffLoginInvitation,
  staffLoginInvitationInputSchema,
  staffLoginInvitationsKey,
  useApiMutation,
  useApiQuery,
  useReleaseCapabilities,
  type StaffLoginInvitation,
  type StaffLoginInvitationInput,
  type StaffLoginInvitationScope,
} from "@helivanta/api";

type Props = {
  scope: StaffLoginInvitationScope;
  /** The single active reviewed account link, if there is one. */
  activeSubject?: string;
  /** A pending or active account link exists. */
  linkHeld: boolean;
  staffActive: boolean;
  /** The family's account-link manage permission (D1 staff-record authority). */
  canManage: boolean;
  /** Opens the link proposal for the joined account (spec 3.4). */
  onConfirmLink?: (subject: string, joinedAt: string) => void;
};

// The newest invitation that still describes this Staff record. A refused
// or abandoned one freed the record, so the panel offers a new invitation.
function shown(rows: StaffLoginInvitation[] | undefined) {
  const newest = rows?.[0];
  return newest && newest.state !== "rejected" && newest.state !== "abandoned" ? newest : undefined;
}

const uncertain =
  "We couldn't confirm the invitation was sent. We'll keep checking. Don't invite them again.";

/**
 * The Sign-in section of the Sign-in access panel (#1948): invite the person
 * behind a Staff record, follow the invitation, and link the joined account.
 * Shown only when the capability is released and the administrator may
 * invite (D1); the API enforces every rule regardless.
 */
export function StaffSignIn(props: Props) {
  const release = useReleaseCapabilities();
  if (!release.available(capabilityForPanel("staff.sign_in.invitations"))) return null;
  if (!props.canManage) return null;
  return (
    <Can permission="iam.member.manage">
      <SignInSection {...props} />
    </Can>
  );
}

function SignInSection({ scope, activeSubject, linkHeld, staffActive, onConfirmLink }: Props) {
  const [inviting, setInviting] = useState(false);
  const invitations = useApiQuery(staffLoginInvitationsKey(scope), "", {
    fetcher: (signal) => listStaffLoginInvitations(scope, signal),
    retry: false,
    refetchOnWindowFocus: false,
  });
  const current = invitations.isSuccess ? shown(invitations.data) : undefined;
  // A refused read hides the action: asking again can't change access.
  const readAgain = (
    <RefreshButton
      busy={invitations.isFetching}
      refresh={invitations.refetch}
      error={invitations.error}
    >
      Check again
    </RefreshButton>
  );
  return (
    <section aria-labelledby={`${scope.staffId}-sign-in`} className="my-4 space-y-3">
      <h4 id={`${scope.staffId}-sign-in`} className="font-semibold">
        Sign-in
      </h4>
      {activeSubject ? (
        <p>
          Signed in as <AccountName subject={activeSubject} />
        </p>
      ) : invitations.isError ? (
        readAgain
      ) : !invitations.isSuccess ? null : current ? (
        <Invitation
          scope={scope}
          invitation={current}
          // Any current administrator's own fresh request may retry an email
          // that may not have gone out (#1948 D2, O2).
          checkAgain={<SendAgain scope={scope} invitation={current} />}
          linkHeld={linkHeld}
          onConfirmLink={onConfirmLink}
          // A cancelled invitation no longer holds the Staff record, so a
          // corrected email is a new invitation (D5).
          onInviteNew={staffActive && !linkHeld ? () => setInviting(true) : undefined}
        />
      ) : (
        staffActive &&
        !linkHeld && <Button onClick={() => setInviting(true)}>Invite to sign in</Button>
      )}
      {inviting && <InviteDialog scope={scope} onClose={() => setInviting(false)} />}
    </section>
  );
}

function Invitation({
  scope,
  invitation,
  checkAgain,
  linkHeld,
  onConfirmLink,
  onInviteNew,
}: {
  scope: StaffLoginInvitationScope;
  invitation: StaffLoginInvitation;
  checkAgain: React.ReactNode;
  linkHeld: boolean;
  onConfirmLink?: Props["onConfirmLink"];
  onInviteNew?: () => void;
}) {
  switch (invitation.state) {
    case "sending":
      return (
        <>
          <p role="status">Sending invitation…</p>
          {checkAgain}
        </>
      );
    case "unresolved":
      return (
        <>
          <p>We couldn&apos;t confirm the invitation was sent.</p>
          {checkAgain}
        </>
      );
    case "sent":
      return (
        <>
          <p>
            Invitation sent to {invitation.email} · {formatDateTime(invitation.updated_at)}
          </p>
          <Resend scope={scope} invitation={invitation} />
          <CancelInvitation scope={scope} invitation={invitation} />
        </>
      );
    case "expired":
      return (
        <>
          <p>
            Invitation expired {formatDateTime(invitation.valid_until ?? invitation.updated_at)}
          </p>
          <Resend scope={scope} invitation={invitation} />
          <CancelInvitation scope={scope} invitation={invitation} />
        </>
      );
    case "cancelled":
      return (
        <>
          <p>
            Invitation to {invitation.email} cancelled {formatDateTime(invitation.updated_at)}
          </p>
          {invitation.revoked ? (
            <Resend scope={scope} invitation={invitation} again />
          ) : (
            <TryCancellingAgain scope={scope} invitation={invitation} />
          )}
          {onInviteNew && (
            <Button variant="outline" onClick={onInviteNew}>
              Invite to sign in
            </Button>
          )}
        </>
      );
    case "joined":
      return (
        <>
          <p>Joined {formatDateTime(invitation.updated_at)}</p>
          {!linkHeld && onConfirmLink && invitation.account_subject && (
            <Button
              onClick={() => onConfirmLink(invitation.account_subject!, invitation.updated_at)}
            >
              Confirm account link
            </Button>
          )}
        </>
      );
    case "needs_admin":
      return (
        <>
          <p>Accepted, but the inviting admin can no longer give access.</p>
          <GiveAccess scope={scope} invitation={invitation} />
          <CancelInvitation scope={scope} invitation={invitation} />
        </>
      );
    case "unconfirmed":
      return <p>We couldn&apos;t confirm this invitation. Contact Helivanta support.</p>;
    default:
      return null;
  }
}

// The inviter's Check again retries the same invitation with its frozen
// input: the server reads the owner's receipt and replays the retained
// delivery, which the owner answers without sending twice.
function SendAgain({
  scope,
  invitation,
}: {
  scope: StaffLoginInvitationScope;
  invitation: StaffLoginInvitation;
}) {
  const [message, setMessage] = useState<string | null>(null);
  const retry = useApiMutation(
    () =>
      inviteStaffToSignIn(scope, invitation.id, {
        email: invitation.email,
        given_name: invitation.given_name,
        family_name: invitation.family_name,
        expected_staff_version: invitation.staff_version,
      }),
    {
      suppressErrorToast: true,
      invalidate: [staffLoginInvitationsKey(scope)],
      invalidateOnError: true,
      successToast: (result) => (result.state === "sent" ? "Invitation sent" : undefined),
      // Another administrator's retry cannot send a create, so the email may
      // still be on hold: say so instead of showing nothing.
      onSuccess: (result) =>
        setMessage(result.state === "sending" || result.state === "unresolved" ? uncertain : null),
      onError: (error) => setMessage(refusal(error) ?? uncertain),
    },
  );
  return (
    <div className="space-y-1">
      <Button variant="outline" disabled={retry.isPending} onClick={() => retry.mutate()}>
        Check again
      </Button>
      {message && <p role="alert">{message}</p>}
    </div>
  );
}

// Any current administrator may resend (#1948 D5, O2). A cancelled
// invitation is invited again the same way. A retry after an unconfirmed
// answer reuses the same delivery.
function Resend({
  scope,
  invitation,
  again = false,
}: {
  scope: StaffLoginInvitationScope;
  invitation: StaffLoginInvitation;
  /** Invite again: asks which email first, because it re-sends to the frozen one. */
  again?: boolean;
}) {
  const [confirming, setConfirming] = useState(false);
  const delivery = useRef<string | undefined>(undefined);
  const [message, setMessage] = useState<string | null>(null);
  const resend = useApiMutation(
    () => {
      delivery.current ??= newStaffInvitationResendId();
      return resendStaffLoginInvitation(scope, invitation, delivery.current);
    },
    {
      suppressErrorToast: true,
      invalidate: [staffLoginInvitationsKey(scope)],
      invalidateOnError: true,
      successToast: (result) =>
        result.state === "sent" ? (again ? "Invitation sent" : "Invitation resent") : undefined,
      onSuccess: (result) => {
        delivery.current = undefined;
        setConfirming(false);
        setMessage(result.state === "sent" ? null : uncertain);
      },
      onError: (error) => {
        setConfirming(false);
        if (error instanceof ApiError && error.status < 500) {
          delivery.current = undefined;
          // A changed invitation shows its refreshed status instead; a changed
          // Staff record is its own refusal (#1948 §10).
          if (error.code === "staff_changed")
            setMessage("Staff changed since you opened this form. Reload before saving.");
          else setMessage(error.status === 409 ? null : error.message);
        } else setMessage(uncertain);
      },
    },
  );
  return (
    <div className="space-y-1">
      <Button
        variant="outline"
        disabled={resend.isPending}
        onClick={() => (again ? setConfirming(true) : resend.mutate())}
      >
        {again ? `Invite ${invitation.email} again` : "Resend invitation"}
      </Button>
      {message && <p role="alert">{message}</p>}
      {again && (
        <Dialog open={confirming} onOpenChange={(open) => !resend.isPending && setConfirming(open)}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Send a new invitation to {invitation.email}?</DialogTitle>
            </DialogHeader>
            <DialogFooter>
              <Button
                variant="outline"
                disabled={resend.isPending}
                onClick={() => setConfirming(false)}
              >
                Keep cancelled
              </Button>
              <Button disabled={resend.isPending} onClick={() => resend.mutate()}>
                Send invitation
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}

// The owner never confirmed it revoked the link, so the invitation cannot be
// invited again yet: the same cancel at the current version tries once more.
function TryCancellingAgain({
  scope,
  invitation,
}: {
  scope: StaffLoginInvitationScope;
  invitation: StaffLoginInvitation;
}) {
  const [message, setMessage] = useState<string | null>(null);
  const retry = useApiMutation(() => cancelStaffLoginInvitation(scope, invitation), {
    suppressErrorToast: true,
    invalidate: [staffLoginInvitationsKey(scope)],
    invalidateOnError: true,
    successToast: cancelledToast,
    onSuccess: () => setMessage(null),
    onError: (error) => setMessage(followUpMessage(error)),
  });
  return (
    <div className="space-y-1">
      <p>We couldn&apos;t confirm the invitation link was cancelled.</p>
      <Button variant="outline" disabled={retry.isPending} onClick={() => retry.mutate()}>
        Try cancelling again
      </Button>
      {message && <p role="alert">{message}</p>}
    </div>
  );
}

// "Invitation cancelled" only once the owner confirmed it revoked the link;
// otherwise the panel keeps saying it could not confirm that.
function cancelledToast(result: StaffLoginInvitation) {
  return result.state === "cancelled" && result.revoked ? "Invitation cancelled" : undefined;
}

// A refused follow-up says what the server said, which is approved copy. A
// changed invitation (409) shows its refreshed status instead; anything the
// server could not settle is the product's generic retry copy.
function followUpMessage(error: Error) {
  if (!(error instanceof ApiError) || error.status >= 500)
    return "Something went wrong. Try again.";
  return error.status === 409 ? null : error.message;
}

function CancelInvitation({
  scope,
  invitation,
}: {
  scope: StaffLoginInvitationScope;
  invitation: StaffLoginInvitation;
}) {
  const [confirming, setConfirming] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const cancel = useApiMutation(() => cancelStaffLoginInvitation(scope, invitation), {
    suppressErrorToast: true,
    invalidate: [staffLoginInvitationsKey(scope)],
    invalidateOnError: true,
    successToast: cancelledToast,
    onSuccess: () => {
      setMessage(null);
      setConfirming(false);
    },
    onError: (error) => {
      setMessage(followUpMessage(error));
      setConfirming(false);
    },
  });
  return (
    <div className="space-y-1">
      <Button variant="outline" onClick={() => setConfirming(true)}>
        Cancel invitation
      </Button>
      {message && <p role="alert">{message}</p>}
      <ConfirmDialog
        open={confirming}
        onOpenChange={(open) => !cancel.isPending && setConfirming(open)}
        title="Cancel invitation?"
        description={`${invitation.given_name} ${invitation.family_name} won't be able to use their invitation to join. You can invite them again later.`}
        confirmLabel="Cancel invitation"
        cancelLabel="Keep invitation"
        busy={cancel.isPending}
        onConfirm={() => cancel.mutate()}
      />
    </div>
  );
}

// The current administrator re-admits an accepted recipient under their own
// authority (#1948 D4); the server rechecks every condition.
function GiveAccess({
  scope,
  invitation,
}: {
  scope: StaffLoginInvitationScope;
  invitation: StaffLoginInvitation;
}) {
  const [message, setMessage] = useState<string | null>(null);
  const give = useApiMutation(() => giveStaffLoginInvitationAccess(scope, invitation), {
    suppressErrorToast: true,
    invalidate: [staffLoginInvitationsKey(scope)],
    invalidateOnError: true,
    successToast: () => "Access given",
    onSuccess: () => setMessage(null),
    // Every refusal of the request itself says it is giving access that is
    // refused (#1948 §10).
    onError: (error) =>
      setMessage(
        error instanceof ApiError && [400, 403, 404].includes(error.status)
          ? "You can't give this person access"
          : followUpMessage(error),
      ),
  });
  return (
    <div className="space-y-1">
      <Button disabled={give.isPending} onClick={() => give.mutate()}>
        Give access
      </Button>
      {message && <p role="alert">{message}</p>}
    </div>
  );
}

const enrollmentPrefill = z
  .object({
    profile: z
      .object({ given_name: z.string(), family_name: z.string(), work_email: z.string() })
      .passthrough(),
  })
  .passthrough();

// The Staff record's own contact, when this administrator may read the
// enrollment. Without that access the fields start empty.
async function readPrefill(scope: StaffLoginInvitationScope, signal: AbortSignal) {
  try {
    if (scope.employerKind === "pharmacy") {
      const document = await getPharmacyEnrollment(scope, scope.employerId, scope.staffId, signal);
      return document.profile;
    }
    if (scope.employerKind === "hospital") {
      const query = [
        ENROLLMENT_PROFILE_MASTERS_PROJECTION,
        ENROLLMENT_QUALIFICATION_MASTERS_PROJECTION,
        ENROLLMENT_CONTACT_MASTERS_PROJECTION,
        ENROLLMENT_REQUEST_CONTEXT_PROJECTION,
      ]
        .map((projection) => `${projection.query}=${projection.version}`)
        .join("&");
      const value = await apiFetch(
        `/workforce/hospitals/${scope.employerId}/staff/${scope.staffId}/enrollment?${query}`,
        { ...enrollmentRequestOptions(scope), signal },
      );
      return enrollmentPrefill.parse(value).profile;
    }
  } catch {
    // Prefill is a convenience; the administrator types the contact instead.
  }
  return null;
}

function InviteDialog({
  scope,
  onClose,
}: {
  scope: StaffLoginInvitationScope;
  onClose: () => void;
}) {
  const context = useApiQuery(
    [
      "staff-sign-in-invite",
      scope.tenantId,
      scope.subject,
      scope.employerKind,
      scope.employerId,
      scope.staffId,
    ],
    "",
    {
      fetcher: async (signal) => ({
        record: await readStaffMFAReviewContext(scope, signal),
        prefill: await readPrefill(scope, signal),
      }),
      staleTime: 0,
      gcTime: 0,
      retry: false,
      refetchOnWindowFocus: false,
    },
  );
  const profile = useApiQuery(["iam", "me", "profile"], "/iam/me/profile");
  const workspace = accountProfileSchema.safeParse(profile.data);
  const workspaceName = workspace.success ? workspace.data.tenant_name : undefined;
  if (!context.isSuccess || !workspaceName)
    return (
      <Dialog open onOpenChange={(next) => !next && onClose()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Invite to sign in</DialogTitle>
            <DialogDescription>Checking the current Staff record…</DialogDescription>
          </DialogHeader>
          {context.isError && <p role="alert">You can&apos;t invite this staff member</p>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    );
  return (
    <InviteForm
      scope={scope}
      name={context.data.record.name}
      staffVersion={context.data.record.staffVersion}
      active={context.data.record.active}
      workspace={workspaceName}
      prefill={context.data.prefill}
      onClose={onClose}
    />
  );
}

// Each refusal shows the copy approved for it (#1948 §10). A 503 before
// anything was stored keeps the server's generic retry copy (review L2).
function refusal(error: Error) {
  if (error instanceof ApiError && error.code === "invitation_unavailable") return error.message;
  if (!(error instanceof ApiError) || error.status >= 500) return null;
  if (error.status === 401) return "Sign in again to invite staff";
  if (error.status === 409 && error.code === "contact_in_use")
    return "This email already has an account or invitation in this workspace";
  if (error.status === 409 && error.code === "staff_changed")
    return "Staff changed since you opened this form. Reload before saving.";
  if (error.status === 409) return "This staff member already has an invitation or account link";
  if (error.status === 429) return "Too many invitations. Try again later";
  return "You can't invite this staff member";
}

function InviteForm({
  scope,
  name,
  staffVersion,
  active,
  workspace,
  prefill,
  onClose,
}: {
  scope: StaffLoginInvitationScope;
  name: string;
  staffVersion: number;
  active: boolean;
  workspace: string;
  prefill: { given_name: string; family_name: string; work_email: string } | null;
  onClose: () => void;
}) {
  const prefix = useId();
  const form = useZodForm(staffLoginInvitationInputSchema, {
    email: prefill?.work_email ?? "",
    given_name: prefill?.given_name ?? "",
    family_name: prefill?.family_name ?? "",
  });
  // A retry resends the same invitation ID and input (D2).
  const [retained, setRetained] = useState<{
    id: string;
    input: StaffLoginInvitationInput;
  } | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const invite = useApiMutation(
    (command: { id: string; input: StaffLoginInvitationInput }) =>
      inviteStaffToSignIn(scope, command.id, command.input),
    {
      suppressErrorToast: true,
      invalidate: [staffLoginInvitationsKey(scope)],
      invalidateOnError: true,
      successToast: (result) => (result.state === "sent" ? "Invitation sent" : undefined),
      onSuccess: (result) => {
        if (result.state === "sent") {
          setRetained(null);
          onClose();
          return;
        }
        // The panel shows the retained status; the reconciler settles it.
        setMessage(uncertain);
      },
      onError: (error) => {
        const refused = refusal(error);
        if (refused) setRetained(null);
        setMessage(refused ?? uncertain);
      },
    },
  );
  const unsettled = retained !== null;
  useLeaveGuard(unsettled, name, invite.isPending);
  return (
    <Dialog open onOpenChange={(next) => !next && !invite.isPending && onClose()}>
      <DialogContent>
        <form
          noValidate
          aria-label={`Invite ${name} to sign in`}
          className="space-y-4"
          onSubmit={form.handleSubmit((input) => {
            const command = retained ?? {
              id: newStaffLoginInvitationId(),
              input: { ...input, expected_staff_version: staffVersion },
            };
            setMessage(null);
            setRetained(command);
            invite.mutate(command);
          })}
        >
          <DialogHeader>
            <DialogTitle>Invite {name} to sign in</DialogTitle>
            <DialogDescription>
              {name} gets an email to set a password and an authenticator, then joins {workspace}.
              They get no access to patients or records until you assign it.
            </DialogDescription>
          </DialogHeader>
          {!active && <p role="alert">Inactive staff cannot receive a new account link.</p>}
          {(
            [
              ["email", "Work email"],
              ["given_name", "First name"],
              ["family_name", "Last name"],
            ] as const
          ).map(([field, label]) => (
            <Field
              key={field}
              id={`${prefix}-${field}`}
              label={label}
              error={form.formState.errors[field]?.message}
            >
              <Input
                id={`${prefix}-${field}`}
                type={field === "email" ? "email" : "text"}
                disabled={unsettled || invite.isPending}
                aria-invalid={!!form.formState.errors[field]}
                {...form.register(field)}
              />
            </Field>
          ))}
          {message && <p role="alert">{message}</p>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={invite.isPending}>
              Cancel
            </Button>
            <Button type="submit" disabled={invite.isPending || !active}>
              Send invitation
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
