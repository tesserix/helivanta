import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "./client";
import {
  readPharmacyCatalogueSourceColumns,
  type PharmacyCatalogueSource,
} from "./pharmacy-catalogue-sources";
vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-reader",
};
const batch = "0199e000-0000-7000-8000-000000000004";
const file = "0199e000-0000-7000-8000-000000000005";
const source: PharmacyCatalogueSource = {
  id: batch,
  outlet_id: scope.outletId,
  file_id: file,
  filename: "TEST source.csv",
  content_type: "text/csv",
  size: 38,
  sha256: "a".repeat(64),
  actor_subject: "TEST-original-maker",
  source_version: 4,
  source_status: "available",
  scan_attempt: 1,
  sheet_names: [],
  created_at: "2026-12-07T00:00:00Z",
  updated_at: "2026-12-07T00:00:00Z",
  uploaded_at: "2026-12-07T00:00:00Z",
  scanned_at: "2026-12-07T00:00:00Z",
  failure_code: null,
};
const description = {
  batch_id: batch,
  outlet_id: scope.outletId,
  file_id: file,
  source_version: 4,
  source_sha256: source.sha256,
  parser_version: "catalogue-source-v1",
  sheet_name: "",
  columns: [
    { position: 1, header: "Code" },
    { position: 2, header: "Label" },
  ],
};
afterEach(() => vi.resetAllMocks());
it("reads headers only for the exact available CSV source version under the current reader", async () => {
  vi.mocked(apiFetch).mockResolvedValue(description);
  expect(await readPharmacyCatalogueSourceColumns(scope, source, "")).toEqual(description);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toContain(`/catalogue/imports/${batch}/source/columns?source_version=4&sheet_name=`);
  expect(options?.body).toBeUndefined();
  expect(options?.cache).toBe("no-store");
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});
it("escapes an explicitly selected scanned worksheet without guessing a default", async () => {
  const workbook = {
    ...source,
    filename: "TEST source.xlsx",
    content_type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" as const,
    sheet_names: ["Stock α"],
  };
  vi.mocked(apiFetch).mockResolvedValue({ ...description, sheet_name: "Stock α" });
  expect((await readPharmacyCatalogueSourceColumns(scope, workbook, "Stock α")).sheet_name).toBe(
    "Stock α",
  );
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain("sheet_name=Stock+%CE%B1");
});
it.each([
  { batch_id: file },
  { outlet_id: batch },
  { file_id: batch },
  { source_version: 5 },
  { source_sha256: "b".repeat(64) },
  { sheet_name: "other" },
  { columns: [{ position: 2, header: "Code" }] },
  {
    columns: [
      { position: 1, header: "Code" },
      { position: 1, header: "Label" },
    ],
  },
  {
    columns: [
      { position: 1, header: "Code" },
      { position: 2, header: "Code" },
    ],
  },
])("rejects a misbound or ambiguous source description", async (change) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...description, ...change });
  await expect(readPharmacyCatalogueSourceColumns(scope, source, "")).rejects.toThrow();
});
it("does not read unscanned, foreign-outlet or unselected source headers", async () => {
  await expect(
    readPharmacyCatalogueSourceColumns(
      scope,
      { ...source, source_status: "scan_pending", sheet_names: null },
      "",
    ),
  ).rejects.toThrow();
  await expect(
    readPharmacyCatalogueSourceColumns(scope, { ...source, outlet_id: batch }, ""),
  ).rejects.toThrow();
  await expect(readPharmacyCatalogueSourceColumns(scope, source, "CSV")).rejects.toThrow();
  await expect(
    readPharmacyCatalogueSourceColumns(
      scope,
      {
        ...source,
        content_type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        sheet_names: ["Stock"],
      },
      "",
    ),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
