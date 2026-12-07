import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "./client";
import * as templates from "./pharmacy-templates";
vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-editor",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
};
const product = () => ({
  id: "0199e000-0000-7000-8000-000000000004",
  outlet_id: scope.outletId,
  version: 2,
  sku: "TEST-LOCAL",
  brand_name: "TEST local item",
  generic_name: "TEST composition",
  dosage_form: "capsule",
  route: "oral",
  unit_of_issue: "capsule",
  status: "active",
});
const page = () => ({ data: [product()], page: { next_cursor: null, has_more: false } });
afterEach(() => vi.resetAllMocks());
it("reads a bounded active local catalogue through the current account without exposing extra fields", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ ...page(), data: [{ ...product(), mrp_minor: 999 }] });
  expect(await templates.readPharmacyTemplateProducts(scope, " TEST ")).toEqual(page());
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toContain("status=active");
  expect(path).toContain("limit=20");
  expect(path).toContain("q=TEST");
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  expect(options?.cache).toBe("no-store");
});
it.each([{ outlet_id: scope.pharmacyId }, { status: "withdrawn" }, { version: 0 }])(
  "rejects wrong scope or ineligible local choices: %j",
  async (change) => {
    vi.mocked(apiFetch).mockResolvedValue({ ...page(), data: [{ ...product(), ...change }] });
    await expect(templates.readPharmacyTemplateProducts(scope, "TEST")).rejects.toThrow();
  },
);
it("rejects duplicate choices and invalid continuation without pretending the search is complete", async () => {
  for (const invalid of [
    { ...page(), data: [product(), product()] },
    { ...page(), page: { next_cursor: null, has_more: true } },
    { ...page(), page: { next_cursor: "TEST-next", has_more: true } },
  ]) {
    vi.mocked(apiFetch).mockResolvedValue(invalid);
    await expect(
      templates.readPharmacyTemplateProducts(scope, "TEST", "TEST-next"),
    ).rejects.toThrow();
  }
});
it("uses canonical bounded prefix search for generic requirements and retains explicit truncation", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ data: [], matching: "prefix", truncated: true });
  expect(await templates.searchPharmacyTemplateFormulations(scope, " TEST ")).toEqual({
    data: [],
    matching: "prefix",
    truncated: true,
  });
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(
    "/catalogue/drugmaster?q=TEST&matching=prefix",
  );
  vi.mocked(apiFetch).mockResolvedValue({ data: [], matching: "similar", truncated: false });
  await expect(templates.searchPharmacyTemplateFormulations(scope, "TEST")).rejects.toThrow();
});
it("refuses invalid search input and cancellation before any request", async () => {
  for (const query of ["x", "x".repeat(201), "TEST\u0000bad"]) {
    await expect(templates.searchPharmacyTemplateFormulations(scope, query)).rejects.toThrow();
  }
  await expect(templates.readPharmacyTemplateProducts(scope, "😀".repeat(51))).rejects.toThrow();
  const abort = new AbortController();
  abort.abort();
  await expect(
    templates.readPharmacyTemplateProducts(scope, "TEST", null, abort.signal),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
