import { afterEach, expect, it, vi } from "vitest";
import { getSupplierReferenceWorkplace } from "./supplier-reference-workplace";
import type { SupplierSourceOrderScope } from "./supplier-orders";

const scope: SupplierSourceOrderScope = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  subject: "TEST-current-operator",
  product: "supply",
  organizationId: "019a55c0-1111-7111-8111-111111111112",
  locationId: "019a55c0-1111-7111-8111-111111111113",
};
const workplace = {
  source_product: "supply",
  source_organization_id: scope.organizationId,
  source_location_id: scope.locationId,
  organization_name: "TEST Named Employer",
  location_name: "TEST Named Workplace",
  location_code: "TEST-LOC",
  time_zone: "Asia/Kolkata",
  organization_version: 2,
  location_version: 3,
  observed_at: "2026-12-06T01:00:00Z",
};
function serve(value: unknown = workplace, status = 200) {
  const fetch = vi.fn().mockImplementation(
    async () =>
      new Response(JSON.stringify(value), {
        status,
        headers: { "Content-Type": "application/json" },
      }),
  );
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
afterEach(() => vi.unstubAllGlobals());
it("reads exact workplace names through the Global API with current account and cancellation", async () => {
  const fetch = serve();
  const signal = new AbortController().signal;
  expect(await getSupplierReferenceWorkplace(scope, signal)).toEqual(workplace);
  const [path, init] = fetch.mock.calls[0]!;
  expect(path).toBe(
    `/api/v1/supply/stock-owners/supply/organizations/${scope.organizationId}/locations/${scope.locationId}/supplier-reference-workplace`,
  );
  expect(init.cache).toBe("no-store");
  expect(init.signal).toBe(signal);
  const headers = new Headers(init.headers);
  expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});
it("keeps an independent pharmacy workplace distinct from a supplier premise", async () => {
  serve({ ...workplace, source_product: "pharmacy" });
  expect(await getSupplierReferenceWorkplace({ ...scope, product: "pharmacy" })).toEqual({
    ...workplace,
    source_product: "pharmacy",
  });
});
for (const [name, value] of [
  ["foreign organization", { ...workplace, source_organization_id: scope.locationId }],
  ["foreign location", { ...workplace, source_location_id: scope.organizationId }],
  ["different source product", { ...workplace, source_product: "pharmacy" }],
  ["missing employer name", { ...workplace, organization_name: "" }],
  ["missing location name", { ...workplace, location_name: "" }],
  ["blank location name", { ...workplace, location_name: "   " }],
  ["missing source version", { ...workplace, organization_version: 0 }],
  ["invalid timezone", { ...workplace, time_zone: "TEST/Unknown" }],
  ["local timezone", { ...workplace, time_zone: "Local" }],
  ["private Staff metadata", { ...workplace, staff_id: "TEST-private" }],
] as const) {
  it(`refuses ${name} without raw values or ID fallback`, async () => {
    serve(value);
    await expect(getSupplierReferenceWorkplace(scope)).rejects.toMatchObject({
      code: "supplier_reference_invalid",
      status: 503,
      message: "The supplier workplace response could not be verified.",
    });
  });
}
it("does not coerce a hospital source into an independent workplace", async () => {
  const fetch = serve();
  await expect(
    getSupplierReferenceWorkplace({
      ...scope,
      hospitalId: scope.tenantId,
      departmentId: scope.locationId,
    }),
  ).rejects.toMatchObject({ code: "supplier_reference_scope_unsupported", status: 404 });
  expect(fetch).not.toHaveBeenCalled();
});
it("preserves an unavailable owner or current-authority result", async () => {
  serve({ error: "supplier_reference_unavailable", message: "TEST unavailable" }, 503);
  await expect(getSupplierReferenceWorkplace(scope)).rejects.toMatchObject({
    code: "supplier_reference_unavailable",
    status: 503,
  });
});
it("sanitizes malformed private response bodies", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(new Response("TEST-private-provider-data", { status: 200 })),
  );
  await expect(getSupplierReferenceWorkplace(scope)).rejects.toMatchObject({
    code: "supplier_reference_invalid",
    status: 503,
    message: "The supplier workplace response could not be verified.",
  });
});
