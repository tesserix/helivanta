import { afterEach, expect, it, vi } from "vitest";
import { apiFetch, ApiError } from "./client";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import {
  recordPharmacyCataloguePreview,
  readPharmacyCataloguePreview,
  readPharmacyCataloguePreviewRows,
} from "./pharmacy-catalogue-previews";
vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-editor",
};
const batch = "0199e000-0000-7000-8000-000000000004";
const preview = "0199e000-0000-7000-8000-000000000005";
const input = {
  source_version: 4,
  expected_preview_version: 0,
  sheet_name: "",
  columns: [{ header: "Code", field: "local_code" }],
};
const receipt = {
  id: preview,
  batch_id: batch,
  outlet_id: scope.outletId,
  file_id: batch,
  actor_subject: scope.subject,
  source_version: 4,
  source_sha256: "a".repeat(64),
  parser_version: "catalogue-source-v1",
  staging_version: "catalogue-staging-v1",
  mapping_sha256: "b".repeat(64),
  preview_version: 1,
  sheet_name: "",
  columns: input.columns,
  row_count: 1,
  ignored_blank_rows: 0,
  blocking_row_count: 0,
  status: "staged",
  created_at: "2026-12-07T00:00:00Z",
};
const row = {
  id: batch,
  preview_id: preview,
  source_row: 2,
  local_code: "TEST-001",
  fields: [{ field: "local_code", kind: "text", text: "TEST-001" }],
  source_issues: [],
  concerns: [],
  created_at: receipt.created_at,
};
afterEach(() => {
  vi.resetAllMocks();
  cancelTenantTransition();
});
it("records exact preview intent through the account-bound Global API and recovers its original receipt", async () => {
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  expect(await recordPharmacyCataloguePreview(scope, batch, preview, input)).toEqual(receipt);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/imports/${batch}/previews/${preview}`,
  );
  expect(options?.method).toBe("PUT");
  expect(options?.cache).toBe("no-store");
  expect(JSON.parse(options!.body as string)).toEqual(input);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, actor_subject: "TEST-original" });
  expect((await readPharmacyCataloguePreview(scope, batch, preview)).actor_subject).toBe(
    "TEST-original",
  );
});
it.each([
  { id: batch },
  { batch_id: preview },
  { outlet_id: batch },
  { actor_subject: "TEST-other" },
  { source_version: 5 },
  { preview_version: 2 },
  { sheet_name: "unexpected" },
  { columns: [{ header: "Code", field: "brand_name" }] },
])("refuses an unrelated command acknowledgment", async (change) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, ...change });
  await expect(recordPharmacyCataloguePreview(scope, batch, preview, input)).rejects.toThrow();
});
it("refuses unsafe identifiers and malformed input before sending bytes", async () => {
  await expect(recordPharmacyCataloguePreview(scope, "../other", preview, input)).rejects.toThrow();
  await expect(
    recordPharmacyCataloguePreview(scope, batch, preview, { ...input, source_version: 0 }),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
it("preserves uncertain outcomes without automatic replay or a new command", async () => {
  const failure = new ApiError("internal", "TEST uncertain outcome", 503);
  vi.mocked(apiFetch).mockRejectedValue(failure);
  await expect(recordPharmacyCataloguePreview(scope, batch, preview, input)).rejects.toBe(failure);
  expect(apiFetch).toHaveBeenCalledTimes(1);
});
it("rejects a late private receipt after account switching starts", async () => {
  let resolve!: (value: unknown) => void;
  vi.mocked(apiFetch).mockReturnValue(
    new Promise((done) => {
      resolve = done;
    }),
  );
  const waiting = readPharmacyCataloguePreview(scope, batch, preview);
  beginTenantTransition();
  resolve(receipt);
  await expect(waiting).rejects.toThrow();
});
it("bounds raw-row pages and escapes opaque cursors", async () => {
  const page = { data: [row], page: { has_more: false, next_cursor: null } };
  vi.mocked(apiFetch).mockResolvedValue(page);
  expect(await readPharmacyCataloguePreviewRows(scope, batch, preview, "opaque+/=")).toEqual(page);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain("/rows?limit=50&cursor=opaque%2B%2F%3D");
});
it.each([
  { data: [{ ...row, preview_id: batch }], page: { has_more: false, next_cursor: null } },
  { data: [row, row], page: { has_more: false, next_cursor: null } },
  { data: [row], page: { has_more: true, next_cursor: null } },
  { data: [], page: { has_more: true, next_cursor: "next" } },
  { data: [row], page: { has_more: true, next_cursor: "same" } },
  { data: Array(51).fill(row), page: { has_more: false, next_cursor: null } },
])("refuses misbound, duplicate and invalid row pages", async (page) => {
  vi.mocked(apiFetch).mockResolvedValue(page);
  await expect(readPharmacyCataloguePreviewRows(scope, batch, preview, "same")).rejects.toThrow();
});

it("reads the bound latest preview or an explicit verified empty head without issuing writes", async () => {
  const previews = await import("./pharmacy-catalogue-previews");
  const empty = { batch_id: batch, outlet_id: scope.outletId, preview: null };
  vi.mocked(apiFetch)
    .mockResolvedValueOnce(empty)
    .mockResolvedValueOnce({ ...empty, preview: receipt });
  expect(await previews.readPharmacyCatalogueLatestPreview(scope, batch)).toEqual(empty);
  expect((await previews.readPharmacyCatalogueLatestPreview(scope, batch)).preview).toEqual(
    receipt,
  );
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toMatch(/\/previews\/latest$/);
  expect(vi.mocked(apiFetch).mock.calls[0]![1]?.method).toBeUndefined();
  expect(vi.mocked(apiFetch).mock.calls[0]![1]?.cache).toBe("no-store");
});
it.each([
  { batch_id: preview, outlet_id: scope.outletId, preview: null },
  { batch_id: batch, outlet_id: batch, preview: null },
  { batch_id: batch, outlet_id: scope.outletId, preview: { ...receipt, batch_id: preview } },
  { batch_id: batch, outlet_id: scope.outletId, preview: { ...receipt, outlet_id: batch } },
  { batch_id: batch, outlet_id: scope.outletId, preview: null, raw_trace: "PRIVATE" },
])("refuses an unbound or unpublished latest-preview reply", async (value) => {
  const previews = await import("./pharmacy-catalogue-previews");
  vi.mocked(apiFetch).mockResolvedValue(value);
  await expect(previews.readPharmacyCatalogueLatestPreview(scope, batch)).rejects.toThrow(
    /could not be verified/,
  );
});
it("preserves unavailable and absent latest-preview reads instead of fabricating a null head", async () => {
  const previews = await import("./pharmacy-catalogue-previews");
  for (const status of [404, 503]) {
    const failure = new ApiError("test_failure", "TEST unavailable", status);
    vi.mocked(apiFetch).mockRejectedValueOnce(failure);
    await expect(previews.readPharmacyCatalogueLatestPreview(scope, batch)).rejects.toBe(failure);
  }
});
it("aborts late latest-preview data across an account switch", async () => {
  const previews = await import("./pharmacy-catalogue-previews");
  let finish!: (value: unknown) => void;
  vi.mocked(apiFetch).mockImplementationOnce(
    () =>
      new Promise((done) => {
        finish = done;
      }),
  );
  const pending = previews.readPharmacyCatalogueLatestPreview(scope, batch);
  beginTenantTransition();
  cancelTenantTransition();
  finish({ batch_id: batch, outlet_id: scope.outletId, preview: receipt });
  await expect(pending).rejects.toMatchObject({ name: "AbortError" });
});
it("rejects unpublished mapping targets before sending the staging command", async () => {
  const columns = [{ header: "Code", field: "PRIVATE unsupported-target" }];
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, columns });
  await expect(
    recordPharmacyCataloguePreview(scope, batch, preview, { ...input, columns }),
  ).rejects.toThrow("Choose a supported catalogue import field before staging.");
  expect(apiFetch).not.toHaveBeenCalled();
});
