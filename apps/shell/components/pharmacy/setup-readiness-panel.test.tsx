import { screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { SetupReadinessPanel } from "./setup-readiness-panel";

const state = vi.hoisted(() => ({
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-owner",
  enabled: true,
}));
vi.mock("@helivanta/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@helivanta/api")>()),
  usePermissions: () => ({ tenantId: state.tenantId, subject: state.subject }),
  useReleaseCapabilities: () => ({
    isLoading: false,
    isTransitioning: false,
    error: null,
    available: () => state.enabled,
    refresh: vi.fn(),
  }),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-owner",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
};
const payload = {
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
};
let fetcher: ReturnType<typeof vi.fn>;
beforeEach(() => {
  Object.assign(state, { tenantId: scope.tenantId, subject: scope.subject, enabled: true });
  fetcher = vi.fn(async () => Response.json(payload));
  vi.stubGlobal("fetch", fetcher);
});
afterEach(() => vi.unstubAllGlobals());
it("separates recorded setup evidence from unverified professional authority", async () => {
  renderWithProviders(<SetupReadinessPanel scope={scope} />);
  expect(
    await screen.findByText("Professional authority is not verified by this checklist."),
  ).toBeVisible();
  expect(screen.getByText("Reviewed retail licence in force")).toBeVisible();
  expect(screen.getByText(/does not authorize receiving, dispensing or sales/i)).toBeVisible();
});
it.each(["release", "account"])("withholds setup requests for unavailable %s", async (kind) => {
  if (kind === "release") state.enabled = false;
  else state.subject = "TEST-other";
  renderWithProviders(<SetupReadinessPanel scope={scope} />);
  expect(screen.getByRole("status")).toBeVisible();
  expect(fetcher).not.toHaveBeenCalled();
});
it("hides previously ready facts when refresh cannot verify the current source", async () => {
  const { user } = renderWithProviders(<SetupReadinessPanel scope={scope} />);
  await screen.findByText("Reviewed retail licence in force");
  fetcher.mockResolvedValue(
    Response.json({ error: "readiness_unavailable", message: "TEST unavailable" }, { status: 503 }),
  );
  await user.click(screen.getByRole("button", { name: "Refresh setup evidence" }));
  await screen.findByText("Current setup evidence could not be verified.");
  await waitFor(() =>
    expect(screen.queryByText("Reviewed retail licence in force")).not.toBeInTheDocument(),
  );
});
