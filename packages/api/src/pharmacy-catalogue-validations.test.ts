// @vitest-environment node
import { readFileSync } from "node:fs";
import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "./client";
import { cancelTenantTransition } from "./tenant-transition";
import { recordPharmacyCatalogueValidationChunk } from "./pharmacy-catalogue-validations";

vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const chunk = JSON.parse(
  readFileSync(
    new URL("./__fixtures__/catalogue-validation/last-chunk.json", import.meta.url),
    "utf8",
  ),
);
const scope = {
  tenantId: chunk.tenant_id as string,
  subject: chunk.actor_subject as string,
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: chunk.outlet_id as string,
  batchId: chunk.batch_id as string,
  previewId: chunk.preview_id as string,
  validationId: chunk.validation_id as string,
};
afterEach(() => {
  vi.resetAllMocks();
  vi.unstubAllGlobals();
  cancelTenantTransition();
});

it("records the exact retained-row offset through the account-bound Global API", async () => {
  vi.mocked(apiFetch).mockResolvedValue(chunk);
  expect(await recordPharmacyCatalogueValidationChunk(scope, chunk.id, chunk.input)).toEqual(chunk);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/imports/${scope.batchId}/previews/${scope.previewId}/validations/${scope.validationId}/chunks/${chunk.id}`,
  );
  expect(options?.method).toBe("PUT");
  expect(JSON.parse(options!.body as string)).toEqual({ expected_offset: 100 });
  expect(options?.cache).toBe("no-store");
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});

it.each([
  ["start differs from intent", { start_offset: 99 }],
  ["next skips a retained row", { next_offset: 102 }],
  ["count exceeds returned rows", { row_count: 2 }],
  ["classified counts omit an outcome", { rejected_row_count: 0 }],
  ["classified counts contradict row statuses", { matched_row_count: 1, rejected_row_count: 0 }],
  [
    "repeated row identity",
    { next_offset: 102, row_count: 2, rejected_row_count: 2, rows: [chunk.rows[0], chunk.rows[0]] },
  ],
])("refuses inconsistent accounting: %s", async (_name, changed) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...chunk, ...changed });
  await expect(
    recordPharmacyCatalogueValidationChunk(scope, chunk.id, chunk.input),
  ).rejects.toThrow();
});

it("recovers an uncertain chunk by its original command without issuing another write", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-validations");
  const reference = await client.createPharmacyCatalogueValidationChunkRecovery(
    scope,
    chunk.id,
    chunk.input,
  );
  vi.mocked(apiFetch).mockRejectedValueOnce(new Error("response lost"));
  await expect(
    recordPharmacyCatalogueValidationChunk(scope, chunk.id, chunk.input),
  ).rejects.toThrow("response lost");
  vi.mocked(apiFetch).mockResolvedValue(chunk);
  expect(await client.recoverPharmacyCatalogueValidationChunk(scope, reference)).toEqual(chunk);
  expect(vi.mocked(apiFetch).mock.calls.map(([, options]) => options?.method ?? "GET")).toEqual([
    "PUT",
    "GET",
  ]);
  expect(vi.mocked(apiFetch).mock.calls[1]![0]).toContain(`/chunks/${chunk.id}`);
  vi.mocked(apiFetch).mockClear();
  await expect(
    client.recoverPharmacyCatalogueValidationChunk({ ...scope, subject: "TEST-other" }, reference),
  ).rejects.toThrow();
  await expect(
    client.recoverPharmacyCatalogueValidationChunk(
      { ...scope, outletId: scope.pharmacyId },
      reference,
    ),
  ).rejects.toThrow();
  await expect(
    client.recoverPharmacyCatalogueValidationChunk(
      { ...scope, validationId: scope.previewId },
      reference,
    ),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});

it.each([
  "tenant_id",
  "actor_subject",
  "outlet_id",
  "batch_id",
  "preview_id",
  "validation_id",
  "id",
])("refuses a chunk from another %s", async (field) => {
  vi.mocked(apiFetch).mockResolvedValue({
    ...chunk,
    [field]: field === "actor_subject" ? "TEST-other" : scope.pharmacyId,
  });
  await expect(
    recordPharmacyCatalogueValidationChunk(scope, chunk.id, chunk.input),
  ).rejects.toThrow();
});

it("requires the original offset before accepting recovered evidence", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-validations");
  const reference = await client.createPharmacyCatalogueValidationChunkRecovery(scope, chunk.id, {
    expected_offset: 99,
  });
  vi.mocked(apiFetch).mockResolvedValue(chunk);
  await expect(client.recoverPharmacyCatalogueValidationChunk(scope, reference)).rejects.toThrow();
});

it("does not accept a late chunk after an account transition", async () => {
  const { beginTenantTransition } = await import("./tenant-transition");
  vi.mocked(apiFetch).mockImplementation(async () => {
    beginTenantTransition();
    cancelTenantTransition();
    return chunk;
  });
  await expect(
    recordPharmacyCatalogueValidationChunk(scope, chunk.id, chunk.input),
  ).rejects.toThrow();
});

const progress = JSON.parse(
  readFileSync(
    new URL("./__fixtures__/catalogue-validation/progress.json", import.meta.url),
    "utf8",
  ),
);
it("reads completed identity processing as review required and preserves source invalidation", async () => {
  const client = await import("./pharmacy-catalogue-validations");
  vi.mocked(apiFetch).mockResolvedValue(progress);
  expect(await client.readPharmacyCatalogueValidationProgress(scope)).toEqual(progress);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(
    `/validations/${scope.validationId}/progress`,
  );
  vi.mocked(apiFetch).mockResolvedValue({ ...progress, state: "source_changed" });
  expect((await client.readPharmacyCatalogueValidationProgress(scope)).state).toBe(
    "source_changed",
  );
});
it.each([
  { processed_row_count: 100 },
  { processing_complete: false },
  { state: "processing" },
  { state: "prepared" },
  { outlet_id: scope.pharmacyId },
  { source_snapshot: undefined },
])("refuses inconsistent progress %j", async (changed) => {
  const client = await import("./pharmacy-catalogue-validations");
  vi.mocked(apiFetch).mockResolvedValue({ ...progress, ...changed });
  await expect(client.readPharmacyCatalogueValidationProgress(scope)).rejects.toThrow();
});
it("reads bounded ordered outcomes with an opaque cursor", async () => {
  const client = await import("./pharmacy-catalogue-validations");
  const page = { data: chunk.rows, page: { has_more: true, next_cursor: "TEST-next" } };
  vi.mocked(apiFetch).mockResolvedValue(page);
  expect(await client.readPharmacyCatalogueValidationRows(scope, "TEST-prior")).toEqual(page);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(
    `/validations/${scope.validationId}/rows?limit=100&cursor=TEST-prior`,
  );
  vi.mocked(apiFetch).mockResolvedValue({ ...page, data: [chunk.rows[0], chunk.rows[0]] });
  await expect(client.readPharmacyCatalogueValidationRows(scope)).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue(page);
  await expect(client.readPharmacyCatalogueValidationRows(scope, "TEST-next")).rejects.toThrow();
});

const manifest = {
  id: scope.validationId,
  tenant_id: scope.tenantId,
  outlet_id: scope.outletId,
  batch_id: scope.batchId,
  preview_id: scope.previewId,
  actor_subject: scope.subject,
  version: 3,
  preview_sha256: "a".repeat(64),
  upload_sha256: "b".repeat(64),
  row_count: 101,
  processed_row_count: 0,
  matched_row_count: 0,
  review_row_count: 0,
  rejected_row_count: 0,
  state: "prepared",
  input: { preview_version: 1, expected_version: 2 },
  created_at: chunk.created_at,
};
it("retains preparation intent and recovers the immutable zero-progress receipt", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-validations");
  const reference = await client.createPharmacyCatalogueValidationRecovery(scope, manifest.input);
  vi.mocked(apiFetch).mockResolvedValue(manifest);
  expect(await client.recordPharmacyCatalogueValidation(scope, manifest.input)).toEqual(manifest);
  expect(JSON.parse(vi.mocked(apiFetch).mock.calls[0]![1]!.body as string)).toEqual(manifest.input);
  expect(await client.recoverPharmacyCatalogueValidation(scope, reference)).toEqual(manifest);
  expect(vi.mocked(apiFetch).mock.calls[1]![1]?.method).toBeUndefined();
  vi.mocked(apiFetch).mockResolvedValue({ ...manifest, version: 4 });
  await expect(client.recoverPharmacyCatalogueValidation(scope, reference)).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({
    ...manifest,
    version: 4,
    input: { ...manifest.input, expected_version: 3 },
  });
  await expect(client.recoverPharmacyCatalogueValidation(scope, reference)).rejects.toThrow();
  vi.mocked(apiFetch).mockClear();
  await expect(
    client.recoverPharmacyCatalogueValidation({ ...scope, subject: "TEST-other" }, reference),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
it("retries the original chunk intent explicitly without allocating a new command", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-validations");
  const reference = await client.createPharmacyCatalogueValidationChunkRecovery(
    scope,
    chunk.id,
    chunk.input,
  );
  vi.mocked(apiFetch).mockResolvedValue(chunk);
  expect(await client.retryPharmacyCatalogueValidationChunk(scope, reference)).toEqual(chunk);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(`/chunks/${chunk.id}`);
  expect(JSON.parse(vi.mocked(apiFetch).mock.calls[0]![1]!.body as string)).toEqual(chunk.input);
});
it.each([
  { expected_offset: -1 },
  { expected_offset: 0.5 },
  { expected_offset: 10000 },
  { expected_offset: 0, tenant_id: scope.tenantId },
])("refuses invalid chunk intent before I/O %j", async (input) => {
  await expect(recordPharmacyCatalogueValidationChunk(scope, chunk.id, input)).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});

const matched = JSON.parse(
  readFileSync(
    new URL("./__fixtures__/catalogue-validation/matched-row.json", import.meta.url),
    "utf8",
  ),
);
it.each([
  { source: undefined },
  { candidate_version_ids: [] },
  { truncated: true },
  { lookup_status: "not_attempted" },
])("refuses unsupported matched identity %j", async (changed) => {
  vi.mocked(apiFetch).mockResolvedValue({
    ...chunk,
    matched_row_count: 1,
    rejected_row_count: 0,
    rows: [{ ...matched, ...changed }],
  });
  await expect(
    recordPharmacyCatalogueValidationChunk(scope, chunk.id, chunk.input),
  ).rejects.toThrow();
});
it("accepts a real matched row while preserving sparse original source positions", async () => {
  const client = await import("./pharmacy-catalogue-validations");
  const rows = [matched, chunk.rows[0]];
  const page = { data: rows, page: { has_more: false, next_cursor: null } };
  vi.mocked(apiFetch).mockResolvedValue(page);
  expect(await client.readPharmacyCatalogueValidationRows(scope)).toEqual(page);
  vi.mocked(apiFetch).mockResolvedValue({
    ...progress,
    row_count: 0,
    processed_row_count: 0,
    matched_row_count: 0,
    rejected_row_count: 0,
    processing_complete: false,
    source_snapshot: undefined,
    state: "empty",
  });
  expect((await client.readPharmacyCatalogueValidationProgress(scope)).state).toBe("empty");
});

it("preserves a deliberate proposal match outside the bounded candidate list", async () => {
  const row = {
    ...matched,
    match_method: "proposal",
    proposal_version: 1,
    candidate_version_ids: [],
    lookup_status: "not_attempted",
    truncated: true,
  };
  const accepted = { ...chunk, matched_row_count: 1, rejected_row_count: 0, rows: [row] };
  vi.mocked(apiFetch).mockResolvedValue(accepted);
  expect(await recordPharmacyCatalogueValidationChunk(scope, chunk.id, chunk.input)).toEqual(
    accepted,
  );
});

it("retries only retained preparation intent and refuses a changed account before writing", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-validations");
  const reference = await client.createPharmacyCatalogueValidationRecovery(scope, manifest.input);
  vi.mocked(apiFetch).mockResolvedValue(manifest);
  expect(await client.retryPharmacyCatalogueValidation(scope, reference)).toEqual(manifest);
  expect(JSON.parse(vi.mocked(apiFetch).mock.calls[0]![1]!.body as string)).toEqual(manifest.input);
  vi.mocked(apiFetch).mockClear();
  await expect(
    client.retryPharmacyCatalogueValidation({ ...scope, subject: "TEST-other" }, reference),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});

it("discovers the latest immutable validation without a retained command reference", async () => {
  const client = await import("./pharmacy-catalogue-validations");
  const { validationId, ...previewScope } = scope;
  const head = {
    tenant_id: scope.tenantId,
    outlet_id: scope.outletId,
    batch_id: scope.batchId,
    preview_id: scope.previewId,
    actor_subject: scope.subject,
    version: manifest.version,
    validation: manifest,
  };
  vi.mocked(apiFetch).mockResolvedValue(head);
  expect(await client.readPharmacyCatalogueValidationHead(previewScope)).toEqual(head);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(
    `/previews/${scope.previewId}/validations/latest`,
  );
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).not.toContain(validationId);
  expect(vi.mocked(apiFetch).mock.calls[0]![1]?.method).toBeUndefined();
  const empty = { ...head, version: 0, validation: null };
  vi.mocked(apiFetch).mockResolvedValue(empty);
  expect(await client.readPharmacyCatalogueValidationHead(previewScope)).toEqual(empty);
  for (const changed of [
    { version: 2 },
    { validation: null },
    { version: 0 },
    { tenant_id: scope.pharmacyId },
    { actor_subject: "TEST-other" },
  ]) {
    vi.mocked(apiFetch).mockResolvedValue({ ...head, ...changed });
    await expect(client.readPharmacyCatalogueValidationHead(previewScope)).rejects.toThrow();
  }
});
