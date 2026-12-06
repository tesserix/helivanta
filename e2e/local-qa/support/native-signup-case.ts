type CaseName = "signup_loss" | "email_proof_loss";

export function nativeSignupCase(title: string): CaseName | null {
  return title.startsWith("RET01-02B:")
    ? "email_proof_loss"
    : title.startsWith("RET01-02A:")
      ? "signup_loss"
      : null;
}
