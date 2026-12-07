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
import { ApiError, apiFetch } from "./client";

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
  const id = z.string().guid().parse(resourceId);
  return kind === "hospital"
    ? `/workforce/hospitals/${id}/business-profile`
    : `/pharmacy/pharmacies/${id}/business-profile`;
}

// Request bodies stay strict. A read view is parsed tolerantly so a newer API that
// adds a field never breaks an older shell mid-rollout (#1767 review M3): unknown
// keys are stripped at every object level; every known field keeps its validation.
function tolerant(schema: z.ZodType): z.ZodType {
  if (schema instanceof z.ZodObject)
    return z.object(
      Object.fromEntries(
        Object.entries(schema.shape as Record<string, z.ZodType>).map(([key, value]) => [
          key,
          tolerant(value),
        ]),
      ),
    );
  if (schema instanceof z.ZodNullable) return tolerant(schema.unwrap() as z.ZodType).nullable();
  if (schema instanceof z.ZodOptional) return tolerant(schema.unwrap() as z.ZodType).optional();
  return schema;
}
const businessProfileReadView = tolerant(
  CustomerBusinessProfileViewContract,
) as unknown as typeof CustomerBusinessProfileViewContract;

function parseBusinessProfileView(raw: unknown): CustomerBusinessProfileView {
  // An API older than the versioned view cannot say which version an edit replaces,
  // so the details are unavailable until it is replaced, not malformed.
  if (raw && typeof raw === "object" && !("version" in raw))
    throw new ApiError(
      "unavailable",
      "Organisation details are temporarily unavailable. Try again shortly.",
      503,
    );
  return businessProfileReadView.parse(raw);
}

export async function getCustomerBusinessProfile(
  tenantId: string,
  kind: "hospital" | "pharmacy",
  resourceId: string,
  signal?: AbortSignal,
) {
  return parseBusinessProfileView(
    await apiFetch(businessProfilePath(kind, resourceId), {
      signal,
      cache: "no-store",
      headers: { "X-Helivanta-Expected-Tenant": z.string().guid().parse(tenantId) },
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
  return parseBusinessProfileView(
    await apiFetch(businessProfilePath(kind, resourceId), {
      method: "PUT",
      cache: "no-store",
      body: JSON.stringify(body),
      headers: { "X-Helivanta-Expected-Tenant": z.string().guid().parse(tenantId) },
    }),
  );
}
