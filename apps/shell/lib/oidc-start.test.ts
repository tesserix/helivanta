import { describe, expect, it } from "vitest";

import { oidcStartHref } from "./oidc-start";

// The API's startPayload rules (backend/internal/modules/iam/oidc_handshake.go).
describe("oidcStartHref", () => {
  const tenant = "11111111-1111-4111-8111-111111111111";

  it.each([
    [{ purpose: "email-login" }, "purpose=email-login"],
    [{ purpose: "customer-signup" }, "purpose=customer-signup"],
    [{ purpose: "workspace-login", tenantId: tenant }, `purpose=workspace-login&tenant=${tenant}`],
    [
      { purpose: "customer-signup-login", tenantId: tenant },
      `purpose=customer-signup-login&tenant=${tenant}`,
    ],
  ] as const)("builds the start URL for %j", (request, query) => {
    expect(oidcStartHref(request)).toBe(`/api/v1/auth/oidc/start?${query}`);
  });

  it("carries the login hint discovery proved, encoded", () => {
    expect(oidcStartHref({ purpose: "workspace-login", tenantId: tenant }, "a+b@x.test")).toBe(
      `/api/v1/auth/oidc/start?purpose=workspace-login&tenant=${tenant}&login_hint=a%2Bb%40x.test`,
    );
  });

  it.each([
    { purpose: "workspace-login", tenantId: "AAAAAAAA-1111-4111-8111-111111111111" },
    { purpose: "workspace-login", tenantId: "00000000-0000-0000-0000-000000000000" },
    { purpose: "workspace-login", tenantId: "other-org" },
    { purpose: "customer-signup-login", tenantId: "AAAAAAAA-1111-4111-8111-111111111111" },
    { purpose: "email-login", tenantId: tenant },
    { purpose: "unknown" },
  ])("refuses what the API would refuse: %j", (request) => {
    expect(() => oidcStartHref(request as never)).toThrow();
  });
});
