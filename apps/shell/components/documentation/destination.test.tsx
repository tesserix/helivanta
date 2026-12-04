import { beforeEach, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import { renderWithProviders } from "@helivanta/api/testing";
import { DocumentationDestination } from "./destination";

const state = vi.hoisted(() => ({
  pending: false,
  error: false,
  released: true,
  allowed: true,
  tenant: "tenant-a",
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  usePermissions: () => ({
    can: () => true,
    isLoading: false,
    subject: "reader",
    tenantId: "tenant-a",
  }),
  useApiQuery: () => ({
    isFetching: state.pending,
    error: state.error ? new Error("offline") : null,
    data: {
      subject: "reader",
      tenant_id: state.tenant,
      data: state.allowed ? ["pharmacy.stock.read"] : [],
    },
  }),
  useReleaseCapabilities: () => ({
    available: () => state.released,
    isLoading: false,
    isTransitioning: false,
    error: null,
  }),
}));
beforeEach(() =>
  Object.assign(state, {
    pending: false,
    error: false,
    released: true,
    allowed: true,
    tenant: "tenant-a",
  }),
);
it("withholds the workspace link during fresh identity verification", () => {
  state.pending = true;
  renderWithProviders(<DocumentationDestination href="/pharmacy/stock" />);
  expect(screen.queryByRole("link")).not.toBeInTheDocument();
  expect(screen.getByRole("status")).toHaveTextContent("Checking");
});
it.each(["error", "released", "allowed", "tenant"] as const)(
  "withholds a workspace when %s refuses it",
  (key) => {
    if (key === "tenant") state.tenant = "tenant-b";
    else if (key === "error") state.error = true;
    else state[key] = false;
    renderWithProviders(<DocumentationDestination href="/pharmacy/stock" />);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  },
);
it("offers a guarded destination only after current identity and feature checks", () => {
  renderWithProviders(<DocumentationDestination href="/pharmacy/stock" />);
  expect(screen.getByRole("link")).toHaveAttribute("href", "/pharmacy/stock");
});
