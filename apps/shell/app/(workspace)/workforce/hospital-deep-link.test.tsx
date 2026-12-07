import { NavigationGuardProvider } from "@helivanta/ui";
import { screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import Workforce from "./page";

const search = vi.hoisted(() => ({ value: "" }));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => "/workforce",
  useSearchParams: () => new URLSearchParams(search.value),
}));

const tenant = "11111111-1111-4111-8111-111111111111";
const first = "22222222-2222-4222-8222-222222222222";
const second = "33333333-3333-4333-8333-333333333333";
const page = (data: unknown[]) => ({ data, page: { has_more: false, next_cursor: null } });

function serve() {
  const requested: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      requested.push(url);
      if (url.includes("/iam/me/permissions"))
        return Response.json({
          tenant_id: tenant,
          subject: "basic-manager",
          data: ["workforce.hospital.manage"],
        });
      if (url.endsWith("/hospitals") || url.endsWith("/hospitals?business_profile=missing"))
        return Response.json(
          page([
            { id: first, name: "TEST First Hospital", access_level: "manager" },
            { id: second, name: "TEST Second Hospital", access_level: "manager" },
          ]),
        );
      if (url.endsWith("/business-profile")) return Response.json({ profile: null, version: 0 });
      return Response.json(page([]));
    }),
  );
  return requested;
}

afterEach(() => {
  vi.unstubAllGlobals();
  search.value = "";
});

function renderWorkforce() {
  return renderWithProviders(
    <NavigationGuardProvider>
      <Workforce />
    </NavigationGuardProvider>,
  );
}

// #1938: the dashboard prompt opens its own details page, so the Staff page keeps
// the chosen hospital but no longer opens details from `details=edit`.
it("chooses the hospital an address names without opening its details", async () => {
  search.value = `hospital=${second}&details=edit`;
  const requested = serve();
  renderWorkforce();
  expect(await screen.findByRole("heading", { name: "TEST Second Hospital" })).toBeVisible();
  expect(screen.getByRole("button", { name: "View contact and addresses" })).toBeVisible();
  expect(screen.queryByLabelText("Organisation phone")).not.toBeInTheDocument();
  expect(requested.some((url) => url.includes("/business-profile"))).toBe(false);
});

it("offers Add hospital beside the picker and shows its form only when asked", async () => {
  serve();
  const { user } = renderWorkforce();
  const add = await screen.findByRole("button", { name: "Add hospital" });
  expect(screen.queryByLabelText("Hospital name")).not.toBeInTheDocument();
  expect(add).toHaveAttribute("aria-expanded", "false");
  await user.click(add);
  expect(screen.getByLabelText("Hospital name")).toHaveFocus();
  expect(add).toHaveAttribute("aria-expanded", "true");
});

it("falls back to the first hospital for an address naming one the viewer cannot choose", async () => {
  search.value = `hospital=44444444-4444-4444-8444-444444444444`;
  const requested = serve();
  renderWorkforce();
  expect(await screen.findByRole("heading", { name: "TEST First Hospital" })).toBeVisible();
  expect(screen.getByRole("button", { name: "View contact and addresses" })).toBeVisible();
  expect(requested.some((url) => url.includes("/business-profile"))).toBe(false);
});

it("lists only hospitals missing details for the dashboard's See all link", async () => {
  search.value = "business_profile=missing";
  const requested = serve();
  renderWorkforce();
  expect(await screen.findByLabelText("Organisation phone")).toBeVisible();
  expect(
    requested.some((url) => url.endsWith("/workforce/hospitals?business_profile=missing")),
  ).toBe(true);
  expect(requested.some((url) => url.endsWith("/workforce/hospitals"))).toBe(false);
});
