import { screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { WardIndentLink } from "./ward-indent-link";
const state = vi.hoisted(() => ({ available: true, permitted: true }));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  useReleaseCapabilities: () => ({
    available: (key: string) => state.available && key === "pharmacy_ward_indents",
  }),
  usePermissions: () => ({ can: () => state.permitted }),
}));
afterEach(() => {
  state.available = true;
  state.permitted = true;
});
it("uses the canonical destination and carries only the bed lookup hint", () => {
  renderWithProviders(<WardIndentLink hospital="TEST-hospital" room="R1" bed="B1" />);
  expect(screen.getByRole("link", { name: "Request ward medicines" })).toHaveAttribute(
    "href",
    "/pharmacy/ward-indent-requests?hospital=TEST-hospital&room=R1&bed=B1",
  );
});
it.each(["availability", "permission"])("withholds the link without %s", (control) => {
  if (control === "availability") state.available = false;
  else state.permitted = false;
  renderWithProviders(<WardIndentLink hospital="TEST-hospital" room="R1" bed="B1" />);
  expect(screen.queryByRole("link")).toBeNull();
});
