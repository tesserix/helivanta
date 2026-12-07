import { afterEach, expect, it, vi } from "vitest";
import { apiFetch, ApiError } from "./client";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import {
  recordPharmacyCatalogueMapping,
  readPharmacyCatalogueMapping,
  readPharmacyCatalogueMappingHead,
  readPharmacyCatalogueMappingHeads,
  readPharmacyCatalogueMappingHistory,
} from "./pharmacy-catalogue-mappings";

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
const profile = "0199e000-0000-7000-8000-000000000004";
const command = "0199e000-0000-7000-8000-000000000005";
const input = {
  expected_version: 0,
  name: "TEST exact CSV mapping",
  state: "active" as const,
  content_type: "text/csv" as const,
  columns: [{ header: "Code", field: "local_code" }],
  reason: "TEST deliberate source mapping",
};
const receipt = {
  id: command,
  profile_id: profile,
  outlet_id: scope.outletId,
  version: 1,
  name: input.name,
  state: input.state,
  content_type: input.content_type,
  columns: input.columns,
  reason: input.reason,
  actor_subject: scope.subject,
  created_at: "2026-12-07T00:00:00Z",
};
afterEach(() => {
  vi.resetAllMocks();
  cancelTenantTransition();
});
it("records exact mapping intent through the account-bound Global API", async () => {
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  expect(await recordPharmacyCatalogueMapping(scope, profile, command, input)).toEqual(receipt);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/import-mappings/${profile}/revisions/${command}`,
  );
  expect(options?.method).toBe("PUT");
  expect(options?.cache).toBe("no-store");
  expect(JSON.parse(options!.body as string)).toEqual(input);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});
it("reads the original revision and current head under their exact origin scope", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, actor_subject: "TEST-original" });
  expect((await readPharmacyCatalogueMapping(scope, profile, command)).actor_subject).toBe(
    "TEST-original",
  );
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(
    `/import-mappings/${profile}/revisions/${command}`,
  );
  expect((await readPharmacyCatalogueMappingHead(scope, profile)).profile_id).toBe(profile);
  expect(vi.mocked(apiFetch).mock.calls[1]![0]).toContain(`/import-mappings/${profile}/latest`);
});
it("bounds mapping heads and history and escapes opaque cursors", async () => {
  const page = { data: [receipt], page: { has_more: false, next_cursor: null } };
  vi.mocked(apiFetch).mockResolvedValue(page);
  expect(await readPharmacyCatalogueMappingHeads(scope, "opaque+/=")).toEqual(page);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(
    "/import-mappings?limit=50&cursor=opaque%2B%2F%3D",
  );
  expect(await readPharmacyCatalogueMappingHistory(scope, profile)).toEqual(page);
  expect(vi.mocked(apiFetch).mock.calls[1]![0]).toContain(
    `/import-mappings/${profile}/revisions?limit=50`,
  );
});
it.each([
  { id: profile },
  { profile_id: command },
  { outlet_id: command },
  { actor_subject: "TEST-other" },
  { version: 2 },
  { state: "retired" },
  { content_type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" },
  { name: "TEST another mapping" },
  { reason: "TEST changed reason" },
  { columns: [{ header: "Changed", field: "local_code" }] },
  { created_at: "not-a-timestamp" },
])("refuses an acknowledgment of different intent: %j", async (change) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, ...change });
  await expect(recordPharmacyCatalogueMapping(scope, profile, command, input)).rejects.toThrow();
});
it("retains an uncertain outcome without replaying or replacing the command", async () => {
  const failure = new ApiError("catalogue_mapping_unavailable", "TEST uncertain", 503);
  vi.mocked(apiFetch).mockRejectedValue(failure);
  await expect(recordPharmacyCatalogueMapping(scope, profile, command, input)).rejects.toBe(
    failure,
  );
  expect(apiFetch).toHaveBeenCalledTimes(1);
});
it("refuses late mapping disclosure after an account transition", async () => {
  let resolve!: (value: unknown) => void;
  vi.mocked(apiFetch).mockReturnValue(
    new Promise((done) => {
      resolve = done;
    }),
  );
  const waiting = readPharmacyCatalogueMapping(scope, profile, command);
  beginTenantTransition();
  resolve(receipt);
  await expect(waiting).rejects.toThrow();
});
it.each([
  { data: [{ ...receipt, outlet_id: command }] },
  { data: [receipt, receipt] },
  { data: [{ ...receipt, columns: [{ header: "Code", field: "unsupported" }] }] },
])("refuses unscoped duplicate or invalid mapping heads", async ({ data }) => {
  vi.mocked(apiFetch).mockResolvedValue({ data, page: { has_more: false, next_cursor: null } });
  await expect(readPharmacyCatalogueMappingHeads(scope)).rejects.toThrow();
});
it("refuses a foreign profile in revision history and an unrelated exact receipt", async () => {
  vi.mocked(apiFetch).mockResolvedValue({
    data: [{ ...receipt, profile_id: command }],
    page: { has_more: false, next_cursor: null },
  });
  await expect(readPharmacyCatalogueMappingHistory(scope, profile)).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, id: profile });
  await expect(readPharmacyCatalogueMapping(scope, profile, command)).rejects.toThrow();
});
it.each([
  { data: [], page: { has_more: true, next_cursor: "next" } },
  { data: [receipt], page: { has_more: false, next_cursor: "next" } },
  { data: [receipt], page: { has_more: true, next_cursor: null } },
  { data: [receipt], page: { has_more: true, next_cursor: "original" } },
  { data: Array.from({ length: 51 }, () => receipt), page: { has_more: false, next_cursor: null } },
])("refuses malformed or non-progressing pages", async (page) => {
  vi.mocked(apiFetch).mockResolvedValue(page);
  await expect(readPharmacyCatalogueMappingHeads(scope, "original")).rejects.toThrow();
});
it.each([
  { columns: [{ header: "Code", field: "unsupported" }] },
  { columns: [{ header: "Code", field: "brand_name" }] },
  {
    columns: [
      { header: "Code", field: "local_code" },
      { header: "Code", field: "brand_name" },
    ],
  },
  {
    columns: [
      { header: "Code", field: "local_code" },
      { header: "Other", field: "local_code" },
    ],
  },
  { columns: [{ header: "Code\u0000", field: "local_code" }] },
  { name: "   " },
  { reason: "four" },
  { name: "TEST\u0000name" },
])("refuses invalid mapping input before sending bytes", async (change) => {
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  await expect(
    recordPharmacyCatalogueMapping(scope, profile, command, { ...input, ...change }),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
