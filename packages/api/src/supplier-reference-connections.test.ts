import { afterEach, expect, it, vi } from "vitest";
import { listSupplierReferenceConnections } from "./supplier-reference-connections";
import type { SupplierSourceOrderScope } from "./supplier-orders";

const scope: SupplierSourceOrderScope = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  subject: "TEST-reference-reader",
  product: "supply",
  organizationId: "019a55c0-1111-7111-8111-111111111112",
  locationId: "019a55c0-1111-7111-8111-111111111113",
};
const choice = {
  id: "019a55c0-1111-7111-8111-111111111114",
  synthetic: true,
  profile: "helivanta-synthetic-supplier.v1",
  name: "TEST counterparty",
  version: 2,
  valid_from: "2026-11-01T00:00:00Z",
  expires_at: "2026-12-01T00:00:00Z",
  recorded_at: "2026-11-01T00:00:00Z",
  observed_at: "2026-11-02T00:00:00Z",
};
const page = (data: unknown[] = [choice], more = false, cursor: string | null = null) => ({
  data,
  page: { has_more: more, next_cursor: cursor },
});
function serve(value: unknown, status = 200) {
  const fetch = vi.fn().mockResolvedValue(
    new Response(JSON.stringify(value), {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
afterEach(() => vi.unstubAllGlobals());

it("reads one bounded source page through the Global API with account headers and cancellation", async () => {
  const fetch = serve(page());
  const signal = new AbortController().signal;
  expect(
    await listSupplierReferenceConnections(
      scope,
      { limit: 1, cursor: "TEST-opaque-cursor" },
      signal,
    ),
  ).toEqual(page());
  const [path, init] = fetch.mock.calls[0]!;
  expect(path).toBe(
    `/api/v1/supply/stock-owners/supply/organizations/${scope.organizationId}/locations/${scope.locationId}/supplier-reference-connections?limit=1&cursor=TEST-opaque-cursor`,
  );
  expect(init.cache).toBe("no-store");
  expect(init.signal).toBe(signal);
  const headers = new Headers(init.headers);
  expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});
it("returns an actual empty connection page", async () => {
  const fetch = serve(page([]));
  expect(await listSupplierReferenceConnections(scope)).toEqual(page([]));
  expect(fetch).toHaveBeenCalledTimes(1);
});
for (const [name, value] of [
  ["non-synthetic profile", page([{ ...choice, synthetic: false }])],
  [
    "private endpoint leakage",
    page([{ ...choice, endpoint: "http://TEST-private-value.invalid" }]),
  ],
  ["duplicate connection IDs", page([choice, choice])],
  ["expired at observation", page([{ ...choice, expires_at: choice.observed_at }])],
  ["not effective at observation", page([{ ...choice, valid_from: "2026-11-03T00:00:00Z" }])],
  ["future configuration observation", page([{ ...choice, recorded_at: "2026-11-03T00:00:00Z" }])],
  ["missing continuation", page([choice], true, null)],
  ["empty continuation page", page([], true, "TEST-next")],
  [
    "overfilled requested page",
    page([choice, { ...choice, id: "019a55c0-1111-7111-8111-111111111115" }]),
  ],
] as const) {
  it(`refuses ${name} without exposing raw provider data`, async () => {
    serve(value);
    await expect(
      listSupplierReferenceConnections(scope, {
        limit: name === "duplicate connection IDs" ? 2 : 1,
      }),
    ).rejects.toMatchObject({
      code: "supplier_reference_invalid",
      status: 503,
      message: "The supplier connection response could not be verified.",
    });
  });
}
it("does not coerce a hospital source into an independent connection scope", async () => {
  const fetch = serve(page());
  await expect(
    listSupplierReferenceConnections({
      ...scope,
      product: "pharmacy",
      hospitalId: scope.tenantId,
      departmentId: scope.locationId,
    }),
  ).rejects.toMatchObject({ code: "supplier_reference_scope_unsupported", status: 404 });
  expect(fetch).not.toHaveBeenCalled();
});
it("validates request bounds before transport", async () => {
  const fetch = serve(page());
  for (const request of [{ limit: 0 }, { limit: 51 }, { cursor: "x".repeat(4097) }])
    await expect(listSupplierReferenceConnections(scope, request)).rejects.toThrow();
  expect(fetch).not.toHaveBeenCalled();
});
it("keeps supplier unavailability distinct from an empty catalogue", async () => {
  serve({ error: "supplier_reference_unavailable", message: "TEST owner unavailable" }, 503);
  await expect(listSupplierReferenceConnections(scope)).rejects.toMatchObject({
    code: "supplier_reference_unavailable",
    status: 503,
  });
});
