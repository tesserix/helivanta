import { screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { LicenceSetupPanel } from "./licence-setup-panel";

const state = vi.hoisted(() => ({
  tenantId: "test-tenant",
  subject: "test-owner",
  loading: false,
  transitioning: false,
  error: null as Error | null,
  enabled: new Set<string>(),
  refetch: vi.fn(),
}));
vi.mock("@helivanta/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@helivanta/api")>()),
  usePermissions: () => ({ tenantId: state.tenantId, subject: state.subject, can: () => true }),
  useReleaseCapabilities: () => ({
    isLoading: state.loading,
    isTransitioning: state.transitioning,
    error: state.error,
    available: (key: string) => state.enabled.has(key),
    refresh: state.refetch,
  }),
}));
const scope = {
  tenantId: "test-tenant",
  pharmacyId: "0199e000-0000-7000-8000-000000000010",
  outletId: "0199e000-0000-7000-8000-000000000011",
};
let fetcher: ReturnType<typeof vi.fn>;
beforeEach(() => {
  Object.assign(state, {
    tenantId: "test-tenant",
    subject: "test-owner",
    loading: false,
    transitioning: false,
    error: null,
  });
  state.enabled.clear();
  state.refetch.mockClear();
  fetcher = vi.fn(async () =>
    Response.json({ data: [], page: { has_more: false, next_cursor: null } }),
  );
  vi.stubGlobal("fetch", fetcher);
});
afterEach(() => vi.unstubAllGlobals());
const panel = () => <LicenceSetupPanel scope={scope} subject="test-owner" today="2026-12-04" />;

it("shows unavailable rather than missing-access and makes no licence requests", () => {
  state.enabled.add("pharmacy_setup");
  renderWithProviders(panel());
  expect(screen.getByText("Drug licence setup is not available in this workspace.")).toBeVisible();
  expect(fetcher).not.toHaveBeenCalled();
});
it.each(["loading", "transitioning"] as const)("withholds licence requests while %s", (key) => {
  state[key] = true;
  renderWithProviders(panel());
  expect(screen.getByRole("status")).toHaveTextContent("Checking drug licence availability");
  expect(fetcher).not.toHaveBeenCalled();
});
it("allows retry when availability cannot be checked without requesting licences", async () => {
  state.error = new Error("Synthetic release lookup failure");
  const { user } = renderWithProviders(panel());
  expect(screen.getByText("Could not check drug licence availability.")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Try again" }));
  expect(state.refetch).toHaveBeenCalledTimes(1);
  expect(fetcher).not.toHaveBeenCalled();
});
it.each(["tenantId", "subject"] as const)(
  "withholds another account's outlet when %s changes",
  (key) => {
    state.enabled = new Set(["pharmacy_setup", "pharmacy_catalogue"]);
    state[key] = "other-account";
    renderWithProviders(panel());
    expect(screen.getByRole("status")).toHaveTextContent("Checking drug licence availability");
    expect(fetcher).not.toHaveBeenCalled();
  },
);
it("requires setup availability as well as catalogue reads", () => {
  state.enabled.add("pharmacy_catalogue");
  renderWithProviders(panel());
  expect(screen.getByText("Drug licence setup is not available in this workspace.")).toBeVisible();
  expect(fetcher).not.toHaveBeenCalled();
});
it("loads the existing licence reader only when both capabilities and account match", async () => {
  state.enabled = new Set(["pharmacy_setup", "pharmacy_catalogue"]);
  renderWithProviders(panel());
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(2));
  const urls = fetcher.mock.calls.map(([url]) => String(url));
  expect(urls.some((url) => url.includes("/licences"))).toBe(true);
  expect(urls.some((url) => url.includes("/licences/renewals"))).toBe(true);
});

it("hides loaded licence content during an account transition", async () => {
  state.enabled = new Set(["pharmacy_setup", "pharmacy_catalogue"]);
  const view = renderWithProviders(panel());
  expect(await screen.findByText("No licence declaration recorded.")).toBeVisible();
  fetcher.mockClear();
  state.subject = "other-account";
  state.transitioning = true;
  view.rerender(panel());
  expect(screen.queryByText("No licence declaration recorded.")).not.toBeInTheDocument();
  expect(screen.getByRole("status")).toHaveTextContent("Checking drug licence availability");
  expect(fetcher).not.toHaveBeenCalled();
});
