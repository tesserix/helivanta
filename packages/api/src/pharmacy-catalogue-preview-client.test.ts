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
  vi.unstubAllGlobals();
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
it("retains a separately authorized origin while binding writes and recovery to the target outlet", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-previews");
  const mapping_profile = {
    outlet_id: "0199e000-0000-7000-8000-000000000099",
    profile_id: batch,
    revision_id: preview,
    version: 1,
  };
  const original = { ...input, mapping_profile };
  const accepted = { ...receipt, mapping_profile };
  vi.mocked(apiFetch).mockResolvedValue(accepted);
  expect(await recordPharmacyCataloguePreview(scope, batch, preview, original)).toEqual(accepted);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(`/outlets/${scope.outletId}/`);
  expect(JSON.parse(vi.mocked(apiFetch).mock.calls[0]![1]!.body as string)).toEqual(original);
  expect(await readPharmacyCataloguePreview(scope, batch, preview)).toEqual(accepted);
  const source = {
    id: batch,
    file_id: receipt.file_id,
    sha256: receipt.source_sha256,
    source_version: receipt.source_version,
  };
  const reference = await client.createPharmacyCataloguePreviewRecovery(source, preview, original);
  expect(await client.recoverPharmacyCataloguePreview(scope, reference)).toEqual(accepted);
  vi.mocked(apiFetch).mockResolvedValue({
    ...accepted,
    mapping_profile: { ...mapping_profile, outlet_id: scope.outletId },
  });
  await expect(recordPharmacyCataloguePreview(scope, batch, preview, original)).rejects.toThrow();
  await expect(client.recoverPharmacyCataloguePreview(scope, reference)).rejects.toThrow();
});
it("refuses an acknowledgment bound to a different saved mapping revision", async () => {
  const mapping_profile = {
    outlet_id: scope.outletId,
    profile_id: batch,
    revision_id: preview,
    version: 1,
  };
  vi.mocked(apiFetch).mockResolvedValue({
    ...receipt,
    mapping_profile: { ...mapping_profile, version: 2 },
  });
  await expect(
    recordPharmacyCataloguePreview(scope, batch, preview, { ...input, mapping_profile }),
  ).rejects.toThrow();
});
it("binds opaque preview recovery to its original saved profile revision", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-previews");
  const source = {
    id: batch,
    file_id: receipt.file_id,
    sha256: receipt.source_sha256,
    source_version: receipt.source_version,
  };
  const mapping_profile = {
    outlet_id: scope.outletId,
    profile_id: batch,
    revision_id: preview,
    version: 1,
  };
  const original = { ...input, mapping_profile };
  const reference = await client.createPharmacyCataloguePreviewRecovery(source, preview, original);
  expect(reference.mapping_profile).toEqual(mapping_profile);
  await expect(
    client.verifyPharmacyCataloguePreviewRecoveryInput(reference, source, {
      ...original,
      mapping_profile: { ...mapping_profile, version: 2 },
    }),
  ).rejects.toThrow();
  await expect(
    client.verifyPharmacyCataloguePreviewRecoveryInput(reference, source, input),
  ).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, mapping_profile });
  expect((await client.recoverPharmacyCataloguePreview(scope, reference)).mapping_profile).toEqual(
    mapping_profile,
  );
});
it("preserves the original v1 manual-mapping fingerprint across profile support", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-previews");
  const source = {
    id: batch,
    file_id: receipt.file_id,
    sha256: receipt.source_sha256,
    source_version: receipt.source_version,
  };
  const legacy = {
    version: 1,
    batch_id: batch,
    preview_id: preview,
    source_version: 4,
    expected_preview_version: 0,
    intent_hash: "c9f1000ad70a91106e2086185f915acbb18fd64b75fc672063fb44cc34f29398",
  };
  expect(await client.verifyPharmacyCataloguePreviewRecoveryInput(legacy, source, input)).toEqual(
    input,
  );
  expect(
    await client.createPharmacyCataloguePreviewRecovery(source, preview, {
      ...input,
      mapping_profile: null,
    }),
  ).toEqual(legacy);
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
it("refuses a control character in an inspected header before staging bytes", async () => {
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  await expect(
    recordPharmacyCataloguePreview(scope, batch, preview, {
      ...input,
      columns: [{ header: "Code\u0000", field: "local_code" }],
    }),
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

it("retains a private-content-free exact preview reference and recovers only that original command", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-previews");
  const source = {
    id: batch,
    file_id: receipt.file_id,
    sha256: receipt.source_sha256,
    source_version: receipt.source_version,
  };
  const reference = await client.createPharmacyCataloguePreviewRecovery(source, preview, input);
  expect(reference).toEqual({
    version: 1,
    batch_id: batch,
    preview_id: preview,
    source_version: 4,
    expected_preview_version: 0,
    intent_hash: expect.stringMatching(/^[a-f0-9]{64}$/),
  });
  expect(JSON.stringify(reference)).not.toContain(input.columns[0]!.header);
  expect(JSON.stringify(reference)).not.toContain(source.sha256);
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  expect(await client.recoverPharmacyCataloguePreview(scope, reference)).toEqual(receipt);
  expect(vi.mocked(apiFetch).mock.calls[0]![1]?.method).toBeUndefined();
});
async function previewRecovery() {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const client = await import("./pharmacy-catalogue-previews");
  const source = {
    id: batch,
    file_id: receipt.file_id,
    sha256: receipt.source_sha256,
    source_version: receipt.source_version,
  };
  return {
    client,
    source,
    reference: await client.createPharmacyCataloguePreviewRecovery(source, preview, input),
  };
}
it.each([
  { actor_subject: "TEST-other" },
  { file_id: preview },
  { source_sha256: "c".repeat(64) },
  { source_version: 5 },
  { preview_version: 2 },
  { sheet_name: "Other worksheet" },
  { columns: [{ header: "Different source column", field: "local_code" }] },
])("does not adopt an unrelated preview as the retained command: %j", async (change) => {
  const { client, reference } = await previewRecovery();
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, ...change });
  await expect(client.recoverPharmacyCataloguePreview(scope, reference)).rejects.toThrow(
    /could not be verified/,
  );
});
it("verifies an exact reconstructed mapping before replay without sending a request", async () => {
  const { client, reference, source } = await previewRecovery();
  expect(
    await client.verifyPharmacyCataloguePreviewRecoveryInput(reference, source, input),
  ).toEqual(input);
  await expect(
    client.verifyPharmacyCataloguePreviewRecoveryInput(reference, source, {
      ...input,
      columns: [{ header: "Code", field: "brand_name" }],
    }),
  ).rejects.toThrow(/could not be verified/);
  await expect(
    client.verifyPharmacyCataloguePreviewRecoveryInput(
      reference,
      { ...source, sha256: "f".repeat(64) },
      input,
    ),
  ).rejects.toThrow(/could not be verified/);
  expect(apiFetch).not.toHaveBeenCalled();
});
it("does not leak a private crypto failure or start an API request", async () => {
  const { client, source } = await previewRecovery();
  vi.stubGlobal("crypto", {
    subtle: {
      digest: vi.fn(async () => {
        throw new Error("PRIVATE crypto cause");
      }),
    },
  });
  await expect(
    client.createPharmacyCataloguePreviewRecovery(source, preview, input),
  ).rejects.toThrow("The original catalogue preview could not be checked. Try again.");
  expect(apiFetch).not.toHaveBeenCalled();
});
it("aborts preview recovery if account switching occurs during post-response fingerprint verification", async () => {
  const { client, reference } = await previewRecovery();
  let finish!: (value: ArrayBuffer) => void;
  let hashing!: () => void;
  const started = new Promise<void>((done) => {
    hashing = done;
  });
  vi.stubGlobal("crypto", {
    subtle: {
      digest: vi.fn(() => {
        hashing();
        return new Promise<ArrayBuffer>((done) => {
          finish = done;
        });
      }),
    },
  });
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  const pending = client.recoverPharmacyCataloguePreview(scope, reference);
  await started;
  beginTenantTransition();
  cancelTenantTransition();
  finish(new Uint8Array(32).buffer);
  await expect(pending).rejects.toMatchObject({ name: "AbortError" });
});
it("preserves an absent or unavailable original preview as unresolved", async () => {
  const { client, reference } = await previewRecovery();
  for (const status of [404, 503]) {
    const failure = new ApiError("test_unavailable", "TEST unavailable", status);
    vi.mocked(apiFetch).mockRejectedValueOnce(failure);
    await expect(client.recoverPharmacyCataloguePreview(scope, reference)).rejects.toBe(failure);
  }
});

it.each(
  [
    [{ header: "Code", field: "brand_name" }],
    [
      { header: "Code", field: "local_code" },
      { header: "Other code", field: "local_code" },
    ],
    [
      { header: "Code", field: "local_code" },
      { header: "Code", field: "brand_name" },
    ],
  ].map((columns) => ({ columns })),
)("rejects ambiguous or incomplete mappings before sending a command: %j", async ({ columns }) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, columns });
  await expect(
    recordPharmacyCataloguePreview(scope, batch, preview, { ...input, columns }),
  ).rejects.toThrow("Map local code once and use each source header and target only once.");
  expect(apiFetch).not.toHaveBeenCalled();
});
