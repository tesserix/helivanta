export const nativeSignupAlertCodes = [
  "empty",
  "spent_setup_link",
  "sign_in_expired",
  "sign_in_unavailable",
  "sign_in_unverified",
  "sign_in_failed",
  "unclassified",
] as const;
type AlertCode = (typeof nativeSignupAlertCodes)[number];
const messages = new Map<string, AlertCode>([
  ["", "empty"],
  ["This link has expired or was already used.", "spent_setup_link"],
  ["this sign-in attempt has expired; start again", "sign_in_expired"],
  ["sign-in is temporarily unavailable; please try again", "sign_in_unavailable"],
  ["This sign-in attempt could not be verified. Start again to continue.", "sign_in_unverified"],
  ["Sign-in failed. Please try again.", "sign_in_failed"],
]);
export function nativeSignupAlertCode(value: unknown): AlertCode {
  if (
    typeof value !== "string" ||
    value.length > 8192 ||
    new TextEncoder().encode(value).length > 8192
  )
    return "unclassified";
  return messages.get(value.trim()) ?? "unclassified";
}
