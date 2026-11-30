import { z } from "zod";
import {
  CustomerBusinessAddressContract,
  CustomerOrganizationProfileContract,
  CustomerBusinessProfileViewContract,
  CustomerBusinessProfileUpdateContract,
  type CustomerBusinessProfileUpdate,
  type CustomerBusinessProfileView,
  type CustomerOrganizationProfile,
  CustomerSignupInputContract,
  CustomerSignupReceiptContract,
  CustomerSignupProofContract,
  CustomerSignupSigninInputContract,
  type CustomerSignupSigninInput,
  CustomerSignupDeliveryContract,
  type CustomerSignupInput,
  type CustomerSignupReceipt,
  type CustomerSignupProof,
  type CustomerSignupDelivery,
} from "@tesserix/onboarding-contracts/customer-signup";
import { apiFetch } from "./client";

export type {
  CustomerSignupInput,
  CustomerSignupReceipt,
  CustomerBusinessProfileUpdate,
  CustomerBusinessProfileView,
};
export {
  CustomerSignupInputContract,
  CustomerSignupReceiptContract,
  CustomerBusinessAddressContract,
  CustomerOrganizationProfileContract,
  CustomerBusinessProfileUpdateContract,
};
export type { CustomerOrganizationProfile };

async function signupRequest(path: string, init: RequestInit = {}) {
  return CustomerSignupReceiptContract.parse(
    await apiFetch<unknown>(path, { ...init, cache: "no-store" }),
  );
}

export function getCustomerSignup(signal?: AbortSignal) {
  return signupRequest("/auth/signup", { signal });
}

export function newCustomerSignupReceipt() {
  return signupRequest("/auth/signup/new", { method: "POST", body: "{}" });
}

export function startCustomerSignup(input: CustomerSignupInput) {
  const body = CustomerSignupInputContract.parse(input);
  return signupRequest("/auth/signup", { method: "POST", body: JSON.stringify(body) });
}

export function continueCustomerSignup(input: CustomerSignupSigninInput) {
  const body = CustomerSignupSigninInputContract.parse(input);
  return signupRequest("/auth/signup/sign-in", { method: "POST", body: JSON.stringify(body) });
}

export function verifyCustomerEmail(input: CustomerSignupProof) {
  const body = CustomerSignupProofContract.parse(input);
  return signupRequest("/auth/signup/verify-email", { method: "POST", body: JSON.stringify(body) });
}

export function setCustomerPassword(input: CustomerSignupProof) {
  const body = CustomerSignupProofContract.parse(input);
  return signupRequest("/auth/signup/password", { method: "POST", body: JSON.stringify(body) });
}

export function sendCustomerLink(kind: "email" | "password", input: CustomerSignupDelivery = {}) {
  const body = CustomerSignupDeliveryContract.parse(input);
  return signupRequest(`/auth/signup/${kind}-link`, { method: "POST", body: JSON.stringify(body) });
}

function businessProfilePath(kind: "hospital" | "pharmacy", resourceId: string) {
  const id = z.string().uuid().parse(resourceId);
  return kind === "hospital"
    ? `/workforce/hospitals/${id}/business-profile`
    : `/pharmacy/pharmacies/${id}/business-profile`;
}

export async function getCustomerBusinessProfile(
  tenantId: string,
  kind: "hospital" | "pharmacy",
  resourceId: string,
  signal?: AbortSignal,
) {
  return CustomerBusinessProfileViewContract.parse(
    await apiFetch(businessProfilePath(kind, resourceId), {
      signal,
      cache: "no-store",
      headers: { "X-Helivanta-Expected-Tenant": z.string().uuid().parse(tenantId) },
    }),
  );
}

// Replaces the owner's current details when its version is still expectedVersion (#1767).
export async function saveCustomerBusinessProfile(
  tenantId: string,
  kind: "hospital" | "pharmacy",
  resourceId: string,
  input: CustomerBusinessProfileUpdate,
) {
  const body = CustomerBusinessProfileUpdateContract.parse(input);
  return CustomerBusinessProfileViewContract.parse(
    await apiFetch(businessProfilePath(kind, resourceId), {
      method: "PUT",
      cache: "no-store",
      body: JSON.stringify(body),
      headers: { "X-Helivanta-Expected-Tenant": z.string().uuid().parse(tenantId) },
    }),
  );
}
