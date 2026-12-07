import { z } from "zod";
import { v7 } from "uuid";
import { accountScopedRequest } from "./account-scoped-request";
import { staffRecordPath, type StaffMFARecoveryScope } from "./staff-mfa-recovery";

// Sign-in invitations (#1948). The scope is the Staff record's employer
// route, the same as authenticator recovery.
export type StaffLoginInvitationScope = StaffMFARecoveryScope;
export { v7 as newStaffLoginInvitationId, v7 as newStaffInvitationResendId };

const id = z.uuidv7().refine((value) => value === value.toLowerCase());
const instant = z.string().datetime({ offset: true });

export const STAFF_LOGIN_INVITATION_STATES = [
  "sending",
  "unresolved",
  "sent",
  "expired",
  "joined",
  "needs_admin",
  "cancelled",
  "rejected",
  "abandoned",
  "unconfirmed",
] as const;

export const staffLoginInvitationSchema = z
  .object({
    id,
    employer_kind: z.enum(["hospital", "pharmacy", "supplier"]),
    employer_id: z.string().guid(),
    staff_id: z.string().guid(),
    email: z.string().min(1).max(254),
    given_name: z.string().min(1).max(200),
    family_name: z.string().min(1).max(200),
    account_subject: z.string().min(1).max(200).optional(),
    inviter_subject: z.string().min(1).max(200),
    staff_version: z.number().int().positive(),
    state: z.enum(STAFF_LOGIN_INVITATION_STATES),
    version: z.number().int().positive(),
    // The owner confirmed it revoked a cancelled invitation's link.
    revoked: z.boolean(),
    valid_until: instant.optional(),
    created_at: instant,
    updated_at: instant,
  })
  .strict();
export type StaffLoginInvitation = z.infer<typeof staffLoginInvitationSchema>;

// Presence and shape only, with the product's existing field messages; the
// server applies the identity owner's own contact decoder.
const required = (max: number) => z.string().trim().min(1, "Complete this field.").max(max);
export const staffLoginInvitationInputSchema = z
  .object({
    email: required(254).email("Enter a valid email address."),
    given_name: required(200),
    family_name: required(200),
  })
  .strict();
export type StaffLoginInvitationInput = z.infer<typeof staffLoginInvitationInputSchema> & {
  expected_staff_version: number;
};

const page = z
  .object({
    data: z.array(staffLoginInvitationSchema).max(20),
    page: z
      .object({ has_more: z.boolean(), next_cursor: z.string().min(1).max(2048).nullable() })
      .strict(),
  })
  .strict();

function invitationsPath(scope: StaffLoginInvitationScope) {
  return `${staffRecordPath(scope)}/login-invitations`;
}

function bound(value: unknown, scope: StaffLoginInvitationScope) {
  const invitation = staffLoginInvitationSchema.parse(value);
  if (
    invitation.staff_id !== scope.staffId.toLowerCase() ||
    invitation.employer_id !== scope.employerId.toLowerCase() ||
    invitation.employer_kind !== scope.employerKind
  )
    throw new Error("The invitation response could not be verified.");
  return invitation;
}

export const staffLoginInvitationsKey = (scope: StaffLoginInvitationScope) => [
  "staff-login-invitations",
  scope.tenantId,
  scope.subject,
  scope.employerKind,
  scope.employerId,
  scope.staffId,
];

/** The Staff record's newest invitations; the first is the one the panel shows. */
export async function listStaffLoginInvitations(
  scope: StaffLoginInvitationScope,
  signal?: AbortSignal,
) {
  const result = page.parse(
    await accountScopedRequest(scope, `${invitationsPath(scope)}?limit=20`, signal),
  );
  return result.data.map((row) => bound(row, scope));
}

export async function inviteStaffToSignIn(
  scope: StaffLoginInvitationScope,
  invitation: string,
  input: StaffLoginInvitationInput,
) {
  const { expected_staff_version: version, ...contact } = input;
  const body = {
    ...staffLoginInvitationInputSchema.parse(contact),
    expected_staff_version: z.number().int().positive().parse(version),
  };
  const result = bound(
    await accountScopedRequest(
      scope,
      `${invitationsPath(scope)}/${id.parse(invitation)}`,
      undefined,
      {
        method: "PUT",
        body,
      },
    ),
    scope,
  );
  if (result.id !== invitation) throw new Error("The invitation response could not be verified.");
  return result;
}

// Resend an invitation that is sent or expired. For a cancelled one it is
// Invite again: the same owner command, a new delivery and a new validity.
export async function resendStaffLoginInvitation(
  scope: StaffLoginInvitationScope,
  invitation: StaffLoginInvitation,
  delivery: string,
) {
  return versionedCommand(scope, invitation, "PUT", `deliveries/${id.parse(delivery)}`);
}

/** Cancels a sent, expired or waiting invitation; the owner's revoke follows. */
export async function cancelStaffLoginInvitation(
  scope: StaffLoginInvitationScope,
  invitation: StaffLoginInvitation,
) {
  return versionedCommand(scope, invitation, "POST", "cancellation");
}

/** Gives an accepted recipient access under the current administrator's authority. */
export async function giveStaffLoginInvitationAccess(
  scope: StaffLoginInvitationScope,
  invitation: StaffLoginInvitation,
) {
  return versionedCommand(scope, invitation, "POST", "admission");
}

async function versionedCommand(
  scope: StaffLoginInvitationScope,
  invitation: StaffLoginInvitation,
  method: "PUT" | "POST",
  action: string,
) {
  const result = bound(
    await accountScopedRequest(
      scope,
      `${invitationsPath(scope)}/${id.parse(invitation.id)}/${action}`,
      undefined,
      { method, body: { expected_version: invitation.version } },
    ),
    scope,
  );
  if (result.id !== invitation.id)
    throw new Error("The invitation response could not be verified.");
  return result;
}
