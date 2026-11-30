import { z } from "zod";

// Every sign-in starts at the API (#915 spec D1): GET /v1/auth/oidc/start
// mints the state, nonce and PKCE verifier into its own HttpOnly cookie and
// 302s to Zitadel, so the browser never holds any of them. The rules below
// are startPayload's (backend/internal/modules/iam/oidc_handshake.go): a
// tenant the API would refuse is refused here before navigating, rather than
// stranding the person on a 400.
const NIL_TENANT = "00000000-0000-0000-0000-000000000000";
const lowercase = (value: string) => value === value.toLowerCase();

export const oidcStartContract = z.discriminatedUnion("purpose", [
  z.object({ purpose: z.literal("customer-signup") }).strict(),
  z
    .object({
      purpose: z.literal("customer-signup-login"),
      tenantId: z.string().uuid().refine(lowercase),
    })
    .strict(),
  z
    .object({
      purpose: z.literal("workspace-login"),
      tenantId: z
        .string()
        .guid()
        .refine((tenant) => lowercase(tenant) && tenant !== NIL_TENANT),
    })
    .strict(),
  // The single email-and-password card (#1751 spec D4): no tenant is known
  // before the password, and the API takes the subject's only binding.
  z.object({ purpose: z.literal("email-login") }).strict(),
]);

export type OIDCStartRequest = z.input<typeof oidcStartContract>;

export const OIDC_START_PATH = "/api/v1/auth/oidc/start";

// oidcStartHref throws on a request start would refuse; callers that take a
// tenant from a URL show their own wording for that.
export function oidcStartHref(request: OIDCStartRequest, loginHint?: string): string {
  const parsed = oidcStartContract.parse(request);
  const query = new URLSearchParams({ purpose: parsed.purpose });
  if ("tenantId" in parsed) query.set("tenant", parsed.tenantId);
  if (loginHint) query.set("login_hint", loginHint);
  return `${OIDC_START_PATH}?${query.toString()}`;
}
