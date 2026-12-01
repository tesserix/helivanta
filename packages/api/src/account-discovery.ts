import {
  AccountDiscoveryRequestContract,
  AccountDiscoveryCodeContract,
  AccountDiscoveryAcceptedContract,
  AccountDiscoveryVerifiedContract,
  AccountDiscoveryChoicesContract,
} from "@tesserix/onboarding-contracts/customer-signup";
import { apiFetch } from "./client";

export type { AccountDiscoveryChoice } from "@tesserix/onboarding-contracts/customer-signup";
export { AccountDiscoveryRequestContract, AccountDiscoveryCodeContract };

// "password_recovery" mails the existing reset message; only such a proof can
// later be adopted for a password reset (#1939). The finder sends no purpose.
export async function requestAccountCode(email: string, purpose?: "password_recovery") {
  const body = AccountDiscoveryRequestContract.parse(purpose ? { email, purpose } : { email });
  return AccountDiscoveryAcceptedContract.parse(
    await apiFetch("/auth/accounts", {
      method: "POST",
      body: JSON.stringify(body),
      cache: "no-store",
    }),
  );
}

export async function verifyAccountCode(code: string) {
  const body = AccountDiscoveryCodeContract.parse({ code });
  return AccountDiscoveryVerifiedContract.parse(
    await apiFetch("/auth/accounts/verify", {
      method: "POST",
      body: JSON.stringify(body),
      cache: "no-store",
    }),
  );
}

export async function getAccountChoices() {
  return AccountDiscoveryChoicesContract.parse(
    await apiFetch("/auth/accounts", { cache: "no-store" }),
  );
}
