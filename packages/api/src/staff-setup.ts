import { v7 } from "uuid";
import {
  StaffInvitationReceiptContract,
  type StaffRecipientInput,
} from "@tesserix/onboarding-contracts/staff-setup";
import { apiFetchResponse } from "./client";

export { StaffInvitationReceiptContract };
export type { StaffRecipientInput };
/**
 * workspaceAccess "pending": setup finished but the Workforce invitation can
 * no longer give access to the workspace (#1948), so sign-in must not start.
 */
export type StaffSetupReceipt = ReturnType<typeof StaffInvitationReceiptContract.parse> & {
  workspaceAccess?: "pending";
};
export type StaffSetupAction = "status" | "email" | "password" | "resend";

export function newStaffInvitationDeliveryID() {
  return v7();
}

export async function staffSetup(
  action: StaffSetupAction,
  input: StaffRecipientInput,
  signal?: AbortSignal,
) {
  const response = await apiFetchResponse(`/auth/staff-setup/${action}`, {
    method: "POST",
    body: JSON.stringify(input),
    cache: "no-store",
    signal,
  });
  const receipt: StaffSetupReceipt = StaffInvitationReceiptContract.parse(await response.json());
  if (
    receipt.state === "complete" &&
    response.headers.get("Helivanta-Workspace-Access") === "pending"
  )
    receipt.workspaceAccess = "pending";
  const expected = action === "resend" ? input.delivery_id : input.invitation_id;
  if (receipt.invitation_id && receipt.invitation_id !== expected?.toLowerCase()) {
    throw new Error("The setup response could not be verified.");
  }
  return receipt;
}
