import { afterEach, expect, it, vi } from "vitest";
import { apiFetch, ApiError } from "./client";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import {
  recordPharmacyCatalogueMapping,
  readPharmacyCatalogueMapping,
  readPharmacyCatalogueMappingHead,
  readPharmacyCatalogueMappingHeads,
  readPharmacyCatalogueMappingHistory,
  readPharmacyCatalogueMappingOrigins,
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
  vi.unstubAllGlobals();
  cancelTenantTransition();
});
it("reads bounded visible origin outlets under the current account and pharmacy", async () => {
  const origin = {
    id: profile,
    pharmacy_id: scope.pharmacyId,
    code: "TEST-ORIGIN",
    name: "TEST origin",
  };
  vi.mocked(apiFetch).mockResolvedValue({
    data: [
      {
        ...origin,
        country_code: "IN",
        timezone: "Asia/Kolkata",
        regulatory_status: "pending_review",
        created_at: "2026-12-07T00:00:00Z",
      },
    ],
    page: { has_more: false, next_cursor: null },
  });
  expect(await readPharmacyCatalogueMappingOrigins(scope)).toEqual({
    data: [origin],
    page: { has_more: false, next_cursor: null },
  });
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(`/pharmacy/pharmacies/${scope.pharmacyId}/outlets?limit=50`);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  vi.mocked(apiFetch).mockResolvedValue({
    data: [{ ...origin, pharmacy_id: profile }],
    page: { has_more: false, next_cursor: null },
  });
  await expect(readPharmacyCatalogueMappingOrigins(scope)).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({
    data: [origin, origin],
    page: { has_more: false, next_cursor: null },
  });
  await expect(readPharmacyCatalogueMappingOrigins(scope)).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({
    data: [origin],
    page: { has_more: true, next_cursor: "TEST-cursor" },
  });
  await expect(readPharmacyCatalogueMappingOrigins(scope, "TEST-cursor")).rejects.toThrow();
});
it("retains an opaque mapping reference and recovers only its original revision", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-mappings");
  const reference = await client.createPharmacyCatalogueMappingRecovery(profile, command, input);
  expect(reference).toEqual({
    version: 1,
    profile_id: profile,
    revision_id: command,
    expected_version: 0,
    intent_hash: expect.stringMatching(/^[a-f0-9]{64}$/),
  });
  expect(JSON.stringify(reference)).not.toContain("TEST");
  expect(JSON.stringify(reference)).not.toContain("Code");
  expect(await client.verifyPharmacyCatalogueMappingRecoveryInput(reference, input)).toEqual(input);
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  expect(await client.recoverPharmacyCatalogueMapping(scope, reference)).toEqual(receipt);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(
    `/import-mappings/${profile}/revisions/${command}`,
  );
  expect(vi.mocked(apiFetch).mock.calls[0]![1]?.method).toBeUndefined();
});
it.each([
  { name: "TEST different name" },
  { state: "retired" as const },
  { reason: "TEST different reason" },
  { expected_version: 1 },
  { columns: [{ header: "Other", field: "local_code" }] },
])("refuses recovery of changed original mapping intent", async (change) => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-mappings");
  const reference = await client.createPharmacyCatalogueMappingRecovery(profile, command, input);
  await expect(
    client.verifyPharmacyCatalogueMappingRecoveryInput(reference, { ...input, ...change }),
  ).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, ...change });
  await expect(client.recoverPharmacyCatalogueMapping(scope, reference)).rejects.toThrow();
  expect(apiFetch).toHaveBeenCalledTimes(1);
});
it("does not recover another actor's receipt or leak extra values from a poisoned marker", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-mappings");
  const reference = await client.createPharmacyCatalogueMappingRecovery(profile, command, input);
  await expect(
    client.recoverPharmacyCatalogueMapping(scope, { ...reference, columns: input.columns }),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, actor_subject: "TEST-other" });
  await expect(client.recoverPharmacyCatalogueMapping(scope, reference)).rejects.toThrow();
});
it("retains an unavailable original without any recovery write or replacement identity", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-mappings");
  const reference = await client.createPharmacyCatalogueMappingRecovery(profile, command, input);
  for (const status of [404, 409, 503]) {
    const failure = new ApiError("TEST-unavailable", "TEST original unavailable", status);
    vi.mocked(apiFetch).mockRejectedValueOnce(failure);
    await expect(client.recoverPharmacyCatalogueMapping(scope, reference)).rejects.toBe(failure);
  }
  expect(apiFetch).toHaveBeenCalledTimes(3);
  expect(vi.mocked(apiFetch).mock.calls.every(([, options]) => options?.method === undefined)).toBe(
    true,
  );
});
it("binds recovery to exact ordered headers and canonical administrative text", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-mappings");
  const original = {
    ...input,
    columns: [...input.columns, { header: "Label", field: "brand_name" }],
  };
  const reference = await client.createPharmacyCatalogueMappingRecovery(profile, command, original);
  await expect(
    client.verifyPharmacyCatalogueMappingRecoveryInput(reference, {
      ...original,
      columns: original.columns.toReversed(),
    }),
  ).rejects.toThrow();
  expect(
    await client.verifyPharmacyCatalogueMappingRecoveryInput(reference, {
      ...original,
      name: `  ${original.name}  `,
    }),
  ).toEqual(original);
  expect(apiFetch).not.toHaveBeenCalled();
});
it("withdraws a recovered revision if the account changes during digest verification", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-mappings");
  const reference = await client.createPharmacyCatalogueMappingRecovery(profile, command, input);
  let finish!: (value: ArrayBuffer) => void;
  const digest = vi.fn(
    () =>
      new Promise<ArrayBuffer>((resolve) => {
        finish = resolve;
      }),
  );
  vi.stubGlobal("crypto", { subtle: { digest } });
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  const pending = client.recoverPharmacyCatalogueMapping(scope, reference);
  await vi.waitFor(() => expect(digest).toHaveBeenCalledTimes(1));
  beginTenantTransition();
  cancelTenantTransition();
  finish(new ArrayBuffer(32));
  await expect(pending).rejects.toMatchObject({ name: "AbortError" });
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
