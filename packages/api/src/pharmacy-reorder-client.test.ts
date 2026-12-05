import { afterEach, expect, it, vi } from "vitest";
import {
  fetchLowStockPage,
  fetchReorderProductsPage,
  readLowStockOverview,
  readReorderProduct,
  saveReorderLevel,
  readConsumptionEvidence,
} from "./pharmacy-reorder";

const scope = {
  tenantId: "0199e000-0000-7000-8000-0000000000aa",
  pharmacyId: "0199e000-0000-7000-8000-000000000010",
  outletId: "0199e000-0000-7000-8000-000000000001",
};
const product = "0199e000-0000-7000-8000-000000000002";
const command = "0199e000-0000-7000-8000-000000000003";
const input = { minimum_units: 10, expected_version: 0, product_version: 1 };
const receipt = {
  ...input,
  id: command,
  product_id: product,
  outlet_id: scope.outletId,
  version: 1,
  unit_of_issue: "tablet",
  recorded_at: "2026-11-20T00:00:00Z",
};
const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 });
afterEach(() => vi.unstubAllGlobals());
it("reads narrow reorder products and rejects a foreign outlet projection", async () => {
  const row = {
    id: product,
    outlet_id: scope.outletId,
    sku: "TEST",
    brand_name: "TEST Product",
    unit_of_issue: "tablet",
    version: 1,
    status: "active",
  };
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(json({ data: [row], page: { has_more: false, next_cursor: null } }))
    .mockResolvedValueOnce(json(row))
    .mockResolvedValueOnce(json({ ...row, outlet_id: command }));
  vi.stubGlobal("fetch", fetch);
  expect((await fetchReorderProductsPage(scope, null)).data).toEqual([row]);
  expect(await readReorderProduct(scope, product)).toEqual(row);
  await expect(readReorderProduct(scope, product)).rejects.toThrow(/outlet/i);
  expect(fetch.mock.calls[0]?.[0]).toContain("/catalogue/reorder-products?");
});
it("reads an observed low-stock count without admitting another outlet or an invented zero", async () => {
  const summary = {
    outlet_id: scope.outletId,
    low_stock: 3,
    observed_at: "2026-11-20T00:00:00Z",
    local_date: "2026-11-20",
    time_zone: "Asia/Kolkata",
  };
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(json(summary))
    .mockResolvedValueOnce(json({ ...summary, outlet_id: command }))
    .mockResolvedValueOnce(json({ ...summary, low_stock: null }));
  vi.stubGlobal("fetch", fetch);
  expect(await readLowStockOverview(scope)).toEqual(summary);
  await expect(readLowStockOverview(scope)).rejects.toThrow(/outlet/i);
  await expect(readLowStockOverview(scope)).rejects.toThrow();
});
it("pins the command and scope and rejects a receipt for another product", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(json(receipt))
    .mockResolvedValueOnce(json({ ...receipt, product_id: command }));
  vi.stubGlobal("fetch", fetch);
  expect(await saveReorderLevel(scope, product, command, input)).toEqual(receipt);
  expect(fetch.mock.calls[0]?.[0]).toBe(
    `/api/v1/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/products/${product}/reorder-levels/${command}`,
  );
  const request = fetch.mock.calls[0]?.[1] as RequestInit;
  expect(new Headers(request.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(JSON.parse(request.body as string)).toEqual(input);
  await expect(saveReorderLevel(scope, product, command, input)).rejects.toThrow(/receipt/i);
});
it("keeps exact quantities and rejects a foreign outlet page", async () => {
  const row = {
    id: product,
    outlet_id: scope.outletId,
    sku: "TEST",
    brand_name: "TEST Product",
    unit_of_issue: "tablet",
    minimum_units: 10,
    available_units: "0",
    observed_at: "2026-11-20T00:00:00Z",
    local_date: "2026-11-20",
    time_zone: "Asia/Kolkata",
  };
  const page = { data: [row], page: { has_more: false, next_cursor: null } };
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(json(page))
    .mockResolvedValueOnce(json({ ...page, data: [{ ...row, outlet_id: command }] }));
  vi.stubGlobal("fetch", fetch);
  expect((await fetchLowStockPage(scope, null)).data[0]?.available_units).toBe("0");
  await expect(fetchLowStockPage(scope, null)).rejects.toThrow(/outlet/i);
});
it("rejects unsafe quantities before displaying a low-stock page", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      json({
        data: [
          {
            id: product,
            outlet_id: scope.outletId,
            sku: "TEST",
            brand_name: "TEST",
            unit_of_issue: "tablet",
            minimum_units: 10,
            available_units: -1,
            observed_at: "2026-11-20T00:00:00Z",
            local_date: "2026-11-20",
            time_zone: "Asia/Kolkata",
          },
        ],
        page: { has_more: false, next_cursor: null },
      }),
    ),
  );
  await expect(fetchLowStockPage(scope, null)).rejects.toThrow();
});

it("rejects a low-stock observation whose date disagrees with its outlet timezone", async () => {
  const row = {
    id: product,
    outlet_id: scope.outletId,
    sku: "TEST",
    brand_name: "TEST Product",
    unit_of_issue: "tablet",
    minimum_units: 10,
    available_units: "4",
    observed_at: "2026-11-20T20:00:00Z",
    local_date: "2026-11-20",
    time_zone: "Asia/Kolkata",
  };
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(json({ data: [row], page: { has_more: false, next_cursor: null } })),
  );
  await expect(fetchLowStockPage(scope, null)).rejects.toThrow(/observation date/i);
});

it.each([
  ["2026-11-20T20:00:00Z", "2026-11-21", "Asia/Kolkata"],
  ["2026-11-20T02:00:00Z", "2026-11-19", "America/New_York"],
])("accepts the actual outlet date at %s", async (observed_at, local_date, time_zone) => {
  const row = {
    id: product,
    outlet_id: scope.outletId,
    sku: "TEST",
    brand_name: "TEST Product",
    unit_of_issue: "tablet",
    minimum_units: 10,
    available_units: "0",
    observed_at,
    local_date,
    time_zone,
  };
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(json({ data: [row], page: { has_more: false, next_cursor: null } })),
  );
  expect((await fetchLowStockPage(scope, null)).data).toEqual([row]);
});

const consumption = {
  product: {
    id: product,
    outlet_id: scope.outletId,
    sku: "TEST",
    brand_name: "TEST Product",
    unit_of_issue: "capsule",
    version: 1,
    status: "active",
  },
  from_date: "2026-11-19",
  through_date: "2026-11-20",
  local_date: "2026-11-21",
  time_zone: "Asia/Kolkata",
  observed_at: "2026-11-21T00:00:00Z",
  window_start_at: "2026-11-18T18:30:00Z",
  window_end_at: "2026-11-20T18:30:00Z",
  sale_units: "9007199254740993",
  customer_return_units: "1",
  supplier_dispatch_units: "0",
  movement_count: 2,
};
const consumptionWindow = { from: consumption.from_date, through: consumption.through_date };
it("reads exact recorded consumption evidence without rounding cumulative units", async () => {
  const fetch = vi.fn().mockResolvedValue(json(consumption));
  vi.stubGlobal("fetch", fetch);
  expect(await readConsumptionEvidence(scope, product, consumptionWindow)).toEqual(consumption);
  expect(fetch.mock.calls[0]?.[0]).toContain(
    `/catalogue/reorder-products/${product}/consumption?from=2026-11-19&through=2026-11-20`,
  );
});
it("refuses recorded consumption for another outlet before display", async () => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValue(
        json({ ...consumption, product: { ...consumption.product, outlet_id: command } }),
      ),
  );
  await expect(readConsumptionEvidence(scope, product, consumptionWindow)).rejects.toThrow(
    /scope/i,
  );
});
it.each([
  { from_date: "2026-11-18" },
  { through_date: "2026-11-21" },
  { local_date: "2026-11-20" },
  { window_start_at: "2026-11-17T18:30:00Z" },
  { window_end_at: "2026-11-19T18:30:00Z" },
  { window_end_at: "2026-11-22T00:00:00Z" },
])("rejects a consumption response with inconsistent period evidence %j", async (change) => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json({ ...consumption, ...change })));
  await expect(readConsumptionEvidence(scope, product, consumptionWindow)).rejects.toThrow();
});
