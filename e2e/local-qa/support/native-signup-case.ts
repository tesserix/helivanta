type CaseName =
  | "signup_loss"
  | "email_proof_loss"
  | "receipt_isolation"
  | "used_email_link"
  | "password_proof_loss"
  | "used_password_link"
  | "provisioner_pause";

export function nativeSignupCase(title: string): CaseName | null {
  if (title.startsWith("RET01-02A:")) return "signup_loss";
  if (title.startsWith("RET01-02B:")) return "email_proof_loss";
  if (title.startsWith("RET01-02C:")) return "password_proof_loss";
  if (title.startsWith("RET01-02D-password:")) return "used_password_link";
  if (title.startsWith("RET01-02D:")) return "used_email_link";
  if (title.startsWith("RET01-02E:")) return "provisioner_pause";
  if (title.startsWith("RET01-02F:")) return "receipt_isolation";
  return null;
}
