import { z } from "zod";
import { staffDirectoryViewSchema } from "./staff-directory";
import { pharmacyStaffRecordSchema } from "./pharmacy-staff";
import { supplierStaffRecordSchema } from "./supplier-staff";
import {
  StaffMFAResetInputContract,
  StaffMFARecoveryReceiptContract,
  type StaffMFAResetInput,
  type StaffMFARecoveryReceipt,
  StaffAccountUnlockReceiptContract,
  type StaffAccountUnlockReceipt,
} from "@tesserix/onboarding-contracts/customer-signup";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";

export { StaffMFAResetInputContract, StaffMFARecoveryReceiptContract };
export type { StaffMFAResetInput, StaffMFARecoveryReceipt, StaffAccountUnlockReceipt };
export { v7 as newStaffMFARecoveryCommandId } from "uuid";
export type StaffMFARecoveryScope = AccountRequestScope & {
  employerKind: "hospital" | "pharmacy" | "supplier";
  employerId: string;
  staffId: string;
};

const employerKind = z.enum(["hospital", "pharmacy", "supplier"]);
const resourceId = z
  .string()
  .guid()
  .refine((id) => id !== "00000000-0000-0000-0000-000000000000" && id === id.toLowerCase());
/** The Staff record's API path under its employer family. */
export function staffRecordPath(scope: StaffMFARecoveryScope) {
  const kind = employerKind.parse(scope.employerKind);
  const family = { hospital: "hospitals", pharmacy: "pharmacies", supplier: "suppliers" }[kind];
  return `/workforce/${family}/${resourceId.parse(scope.employerId)}/staff/${resourceId.parse(scope.staffId)}`;
}
function commandPath(scope: StaffMFARecoveryScope, command: string) {
  return `${staffRecordPath(scope)}/mfa-recoveries/${StaffMFAResetInputContract.shape.commandId.parse(command)}`;
}
function receiptFor(value: unknown, command: string) {
  const receipt = StaffMFARecoveryReceiptContract.parse(value);
  if (receipt.commandId !== command)
    throw new Error("The recovery response could not be verified. Check the existing request.");
  return receipt;
}
export async function resetStaffMFA(scope: StaffMFARecoveryScope, input: StaffMFAResetInput) {
  const body = StaffMFAResetInputContract.parse(input);
  return receiptFor(
    await accountScopedRequest(scope, commandPath(scope, body.commandId), undefined, {
      method: "PUT",
      body,
    }),
    body.commandId,
  );
}
export async function readStaffMFARecovery(
  scope: StaffMFARecoveryScope,
  command: string,
  signal?: AbortSignal,
) {
  return receiptFor(
    await accountScopedRequest(scope, commandPath(scope, command), signal),
    command,
  );
}
export async function cancelStaffMFARecovery(scope: StaffMFARecoveryScope, command: string) {
  return receiptFor(
    await accountScopedRequest(scope, commandPath(scope, command) + "/cancel", undefined, {
      method: "POST",
      body: {},
    }),
    command,
  );
}

// Account unlock (#855) carries the same reviewed-link intent as a reset.
export async function unlockStaffAccount(scope: StaffMFARecoveryScope, input: StaffMFAResetInput) {
  const body = StaffMFAResetInputContract.parse(input);
  const receipt = StaffAccountUnlockReceiptContract.parse(
    await accountScopedRequest(
      scope,
      `${staffRecordPath(scope)}/account-unlocks/${body.commandId}`,
      undefined,
      {
        method: "PUT",
        body,
      },
    ),
  );
  if (receipt.commandId !== body.commandId)
    throw new Error("The unlock response could not be verified. Try again.");
  return receipt;
}

const lockStateSchema = z.object({ locked: z.boolean(), unlockable: z.boolean() }).strict();
export type StaffAccountLockState = z.infer<typeof lockStateSchema>;
// Whether the reviewed account is locked now, and whether this administrator
// may unlock it (an ordinary member). The server enforces unlock regardless.
export async function readStaffAccountLockState(
  scope: StaffMFARecoveryScope,
  signal?: AbortSignal,
) {
  return lockStateSchema.parse(
    await accountScopedRequest(scope, `${staffRecordPath(scope)}/account-lock-state`, signal),
  );
}

// The current Staff record behind a recovery or unlock form: its canonical
// version (the command binds it), whether it is active, and its display name
// for the unlock dialog's body (#855 D5).
export async function readStaffMFAReviewContext(
  scope: StaffMFARecoveryScope,
  signal?: AbortSignal,
) {
  const path = staffRecordPath(scope);
  const value = await accountScopedRequest(scope, path + "?directory_context=v1", signal);
  const row =
    scope.employerKind === "hospital"
      ? staffDirectoryViewSchema.parse(value)
      : scope.employerKind === "pharmacy"
        ? pharmacyStaffRecordSchema.parse(value)
        : supplierStaffRecordSchema.parse(value);
  const owner =
    "hospital_id" in row
      ? row.hospital_id
      : "pharmacy_id" in row
        ? row.pharmacy_id
        : row.supplier_id;
  if (row.id !== scope.staffId || owner !== scope.employerId)
    throw new Error("The current Staff record could not be verified. Refresh the Staff panel.");
  return {
    staffVersion: row.version,
    active: row.employment_status === "active",
    name: row.display_name,
  };
}
