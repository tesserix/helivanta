type CaseName = "signup_loss" | "email_proof_loss" | "receipt_isolation";

export function nativeSignupCase(title: string): CaseName | null {
  if (title.startsWith("RET01-02A:")) return "signup_loss";
  if (title.startsWith("RET01-02B:")) return "email_proof_loss";
  if (title.startsWith("RET01-02F:")) return "receipt_isolation";
  return null;
}
