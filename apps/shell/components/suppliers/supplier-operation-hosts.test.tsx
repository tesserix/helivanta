import { screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { NavigationGuardProvider, refusedDefault } from "@helivanta/ui";
import { HospitalSupplierOperations } from "./hospital-supplier-operations";
import { SourceSupplierOperations } from "./source-supplier-operations";
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));
const id = (n: number) => `0199e000-0000-7000-8000-${String(n).padStart(12, "0")}`;
const target = { hospitalId: id(1), departmentId: id(2), pharmacyId: id(3), outletId: id(4) };
const identity = { tenant_id: id(5), subject: "TEST-current-staff" };
const empty = { data: [], page: { has_more: false, next_cursor: null } };
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  useReleaseCapabilities: () => ({ available: (key: string) => key === "supplier_collaboration" }),
}));
afterEach(() => vi.unstubAllGlobals());
it("opens both hospital purposes through exact department routes without catalogue-directory authority", async () => {
  const fetch = vi.fn<(path: string, options?: RequestInit) => Promise<Response>>(async (path) =>
    String(path).endsWith("/iam/me/permissions") ? Response.json(identity) : Response.json(empty),
  );
  vi.stubGlobal("fetch", fetch);
  const { user } = renderWithProviders(
    <NavigationGuardProvider>
      <HospitalSupplierOperations {...target} />
    </NavigationGuardProvider>,
  );
  await screen.findByText("No supplier shipments for this outlet.");
  await user.click(screen.getByRole("button", { name: "Hospital pharmacy fulfilment" }));
  await screen.findByText("No supplier orders at this location.");
  const business = fetch.mock.calls.filter(
    ([path]) => !String(path).endsWith("/iam/me/permissions"),
  );
  expect(business.map(([path]) => String(path))).toEqual(
    expect.arrayContaining([
      expect.stringContaining(
        `/supply/hospitals/${target.hospitalId}/departments/${target.departmentId}/outlets/${target.outletId}/supplier-shipments`,
      ),
      expect.stringContaining(
        `/supply/hospitals/${target.hospitalId}/departments/${target.departmentId}/pharmacies/${target.pharmacyId}/outlets/${target.outletId}/supplier-orders`,
      ),
    ]),
  );
  for (const [, init] of business) {
    const headers = new Headers(init?.headers);
    expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(identity.tenant_id);
    expect(headers.get("X-Helivanta-Expected-Subject")).toBe(identity.subject);
  }
  expect(
    fetch.mock.calls.some(
      ([path]) => String(path).includes("/catalogue") || String(path).includes("/pharmacies?"),
    ),
  ).toBe(false);
});
for (const product of ["pharmacy", "supply"])
  it(`opens the ${product} operating source without an administrative directory`, async () => {
    const fetch = vi.fn<(path: string, options?: RequestInit) => Promise<Response>>(async (path) =>
      String(path).endsWith("/iam/me/permissions") ? Response.json(identity) : Response.json(empty),
    );
    vi.stubGlobal("fetch", fetch);
    renderWithProviders(
      <NavigationGuardProvider>
        <SourceSupplierOperations product={product} organizationId={id(10)} locationId={id(11)} />
      </NavigationGuardProvider>,
    );
    await screen.findByText("No supplier orders at this location.");
    expect(
      screen.queryByRole("link", { name: "Manage test supplier connections" }),
    ).not.toBeInTheDocument();
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining(
        `/supply/stock-owners/${product}/organizations/${id(10)}/locations/${id(11)}/supplier-orders`,
      ),
      expect.objectContaining({ cache: "no-store" }),
    );
  });
it("shows current-scope denial even when the hospital workspace link is structurally valid", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path) =>
      String(path).endsWith("/iam/me/permissions")
        ? Response.json(identity)
        : Response.json(
            { error: "order_forbidden", message: "TEST no current duty" },
            { status: 403 },
          ),
    ),
  );
  renderWithProviders(
    <NavigationGuardProvider>
      <HospitalSupplierOperations {...target} />
    </NavigationGuardProvider>,
  );
  expect(await screen.findByText(refusedDefault)).toBeInTheDocument();
  expect(screen.queryByText("No supplier shipments for this outlet.")).not.toBeInTheDocument();
});

it("opens private connection management using the verified account and exact source without requesting orders", async () => {
  const fetch = vi.fn(async (path: string) => {
    if (path.endsWith("/iam/me/permissions")) return Response.json(identity);
    if (path.endsWith("/supplier-reference-workplace"))
      return Response.json({
        source_product: "supply",
        source_organization_id: id(10),
        source_location_id: id(11),
        organization_name: "TEST Supplier",
        location_name: "TEST Premise",
        location_code: "TEST-P",
        time_zone: "Asia/Kolkata",
        organization_version: 1,
        location_version: 1,
        observed_at: "2026-12-06T01:00:00Z",
      });
    return Response.json(empty);
  });
  vi.stubGlobal("fetch", fetch);
  renderWithProviders(
    <NavigationGuardProvider>
      <SourceSupplierOperations
        product="supply"
        organizationId={id(10)}
        locationId={id(11)}
        view="connections"
      />
    </NavigationGuardProvider>,
  );
  await screen.findByText("No test supplier connections configured at this workplace.");
  expect(screen.getByRole("heading", { name: "Supplier test connections" })).toBeInTheDocument();
  expect(fetch.mock.calls.some(([path]) => path.includes("/supplier-orders"))).toBe(false);
  expect(
    fetch.mock.calls.some(([path]) =>
      path.includes(
        `/stock-owners/supply/organizations/${id(10)}/locations/${id(11)}/supplier-reference-configurations`,
      ),
    ),
  ).toBe(true);
});

it("offers the connection page only with both private reader and configurator permissions", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) =>
      path.endsWith("/iam/me/permissions")
        ? Response.json({
            ...identity,
            data: ["supply.supplier_connection.read", "supply.supplier_connection.configure"],
          })
        : Response.json(empty),
    ),
  );
  renderWithProviders(
    <NavigationGuardProvider>
      <SourceSupplierOperations product="supply" organizationId={id(10)} locationId={id(11)} />
    </NavigationGuardProvider>,
  );
  const link = await screen.findByRole("link", { name: "Manage test supplier connections" });
  expect(link).toHaveAttribute(
    "href",
    `/suppliers/stock-owners/supply/organizations/${id(10)}/locations/${id(11)}/supplier-connections`,
  );
});
