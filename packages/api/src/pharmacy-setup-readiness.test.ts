import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "./client";
import { readOutletSetupReadiness } from "./pharmacy-setup-readiness";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";

vi.mock("./client", () => ({ apiFetch: vi.fn() }));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-owner",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
};
const payload = () => ({
  tenant_id: scope.tenantId,
  outlet_id: scope.outletId,
  evaluated_at: "2026-12-05T00:00:00Z",
  business_profile_version: 1,
  checks: [
    { code: "business_setup", status: "ready", reason: "business_profile_recorded" },
    { code: "retail_licence", status: "ready", reason: "retail_licence_in_force" },
    { code: "professional_authority", status: "unknown", reason: "professional_source_unverified" },
  ],
  next_steps: ["obtain_current_professional_authority"],
});
afterEach(() => {
  vi.resetAllMocks();
  cancelTenantTransition();
});

it("reads the owner's current scoped checklist using account preconditions", async () => {
  vi.mocked(apiFetch).mockResolvedValue(payload());
  expect(await readOutletSetupReadiness(scope)).toEqual(payload());
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/operating-readiness`,
  );
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});
it.each([
  { tenant_id: "0199e000-0000-7000-8000-000000000099" },
  { outlet_id: "0199e000-0000-7000-8000-000000000099" },
  { checks: [payload().checks[0], payload().checks[0], payload().checks[0]] },
  { checks: [...payload().checks.slice(0, 2), { ...payload().checks[2], status: "ready" }] },
  { next_steps: ["automatically_approve_pharmacist"] },
])("refuses misbound or unverifiable setup evidence", async (change) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...payload(), ...change });
  await expect(readOutletSetupReadiness(scope)).rejects.toThrow();
});
it("does not fetch setup facts while the workspace is switching", async () => {
  beginTenantTransition();
  await expect(readOutletSetupReadiness(scope)).rejects.toThrow(/switching/);
  expect(apiFetch).not.toHaveBeenCalled();
});
