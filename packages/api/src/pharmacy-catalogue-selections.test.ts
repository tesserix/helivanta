import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "./client";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import {
  recordPharmacyCatalogueSelection,
  readPharmacyCatalogueSelection,
  readPharmacyCatalogueSelectionHead,
  readPharmacyCatalogueSelectionHistory,
  createPharmacyCatalogueSelectionRecovery,
  recoverPharmacyCatalogueSelection,
  retryPharmacyCatalogueSelection,
  preparePharmacyCatalogueSelectionInput,
  searchPharmacyCatalogueSelectionCandidates,
} from "./pharmacy-catalogue-selections";
import { CatalogueImportSelectionInputContract } from "./catalogue-import-selection-contract";

vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const id = (suffix: string) => `0199e000-0000-7000-8000-${suffix.padStart(12, "0")}`;
const scope = {
  tenantId: id("1"),
  pharmacyId: id("2"),
  outletId: id("3"),
  subject: "TEST-editor",
  batchId: id("4"),
  previewId: id("5"),
  rowId: id("6"),
};
const command = id("7");
const input = {
  preview_version: 1,
  expected_version: 0,
  version_id: id("8"),
  formulation_version_id: id("9"),
  reason: "TEST deliberate pending selection",
};
const source = {
  product_id: id("10"),
  version_id: input.version_id,
  formulation_id: id("11"),
  formulation_version_id: input.formulation_version_id,
  release_id: id("12"),
  source_name: "TEST synthetic source",
  source_version: "TEST-1",
  licence_ref: "TEST not licensed",
  brand_name: "TEST item",
  manufacturer: "TEST manufacturer",
  formulation_label: "TEST formulation",
  dose_form: "tablet",
  route: "oral",
  regulatory_class: "OTC",
  valid_from: "2026-01-01",
  pack_size: 10,
  unit_of_issue: "tablet",
  gtin: null,
  hsn_code: "0000",
  ndps: false,
  ingredients: [
    {
      molecule_id: id("13"),
      inn_name: "TEST ingredient",
      strength_value: "1",
      strength_unit: "mg",
      per_value: null,
      per_unit: null,
    },
  ],
};
const receipt = {
  id: command,
  tenant_id: scope.tenantId,
  outlet_id: scope.outletId,
  batch_id: scope.batchId,
  preview_id: scope.previewId,
  row_id: scope.rowId,
  actor_subject: scope.subject,
  version: 1,
  row_sha256: "a".repeat(64),
  upload_sha256: "b".repeat(64),
  state: "proposed",
  input,
  source,
  created_at: "2026-12-07T00:00:00Z",
};
const root = `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/imports/${scope.batchId}/previews/${scope.previewId}/rows/${scope.rowId}/selections`;
afterEach(() => {
  vi.resetAllMocks();
  vi.unstubAllGlobals();
  cancelTenantTransition();
});

it.each(["😀😀😀", "éééé", "😀".repeat(76)])(
  "rejects reasons outside five code points and 300 UTF-8 bytes before recovery retention: %s",
  async (reason) => {
    const value = { ...input, reason };
    expect(CatalogueImportSelectionInputContract.safeParse(value).success).toBe(false);
    expect(() => preparePharmacyCatalogueSelectionInput(value)).toThrow();
    await expect(createPharmacyCatalogueSelectionRecovery(scope, command, value)).rejects.toThrow();
    expect(apiFetch).not.toHaveBeenCalled();
  },
);

it.each(["😀😀😀😀😀", "é".repeat(150), "😀".repeat(75)])(
  "accepts normalized Unicode reasons within the owner bounds: %s",
  (reason) => {
    const value = { ...input, reason: `  ${reason}  ` };
    expect(CatalogueImportSelectionInputContract.parse(value).reason).toBe(reason);
    expect(preparePharmacyCatalogueSelectionInput(value).reason).toBe(reason);
  },
);

it("retains only a proposed exact-row source selection with expected account binding", async () => {
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  expect(await recordPharmacyCatalogueSelection(scope, command, input)).toEqual(receipt);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(`${root}/${command}`);
  expect(options?.method).toBe("PUT");
  expect(JSON.parse(String(options?.body))).toEqual(input);
  expect(options?.cache).toBe("no-store");
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  expect(apiFetch).toHaveBeenCalledTimes(1);
});

it("searches bounded canonical published packs under the expected account without adopting one", async () => {
  const result = { data: [source], matching: "prefix", truncated: false };
  vi.mocked(apiFetch).mockResolvedValue(result);
  expect(await searchPharmacyCatalogueSelectionCandidates(scope, " TEST item ")).toEqual(result);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/drugmaster?q=TEST+item`,
  );
  expect(options?.method).toBeUndefined();
  expect(options?.cache).toBe("no-store");
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  vi.mocked(apiFetch).mockResolvedValue({ ...result, matching: "similar" });
  await expect(searchPharmacyCatalogueSelectionCandidates(scope, "TEST item")).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({
    ...result,
    data: [{ ...source, private_token: "TEST withheld" }],
  });
  await expect(searchPharmacyCatalogueSelectionCandidates(scope, "TEST item")).rejects.toThrow();
  vi.mocked(apiFetch).mockClear();
  await expect(searchPharmacyCatalogueSelectionCandidates(scope, "T")).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});

it("reads original receipts and nullable heads without claiming source currentness", async () => {
  vi.mocked(apiFetch).mockResolvedValueOnce(receipt).mockResolvedValueOnce({
    tenant_id: scope.tenantId,
    outlet_id: scope.outletId,
    batch_id: scope.batchId,
    preview_id: scope.previewId,
    row_id: scope.rowId,
    selection: null,
  });
  expect(await readPharmacyCatalogueSelection(scope, command)).toEqual(receipt);
  expect((await readPharmacyCatalogueSelectionHead(scope)).selection).toBeNull();
  expect(vi.mocked(apiFetch).mock.calls.map(([path]) => path)).toEqual([
    `${root}/${command}`,
    `${root}/latest`,
  ]);
});

it.each([
  { ...receipt, tenant_id: id("99") },
  { ...receipt, outlet_id: id("99") },
  { ...receipt, batch_id: id("99") },
  { ...receipt, preview_id: id("99") },
  { ...receipt, row_id: id("99") },
  { ...receipt, actor_subject: "TEST-other" },
  { ...receipt, id: id("99") },
  { ...receipt, version: 2 },
  { ...receipt, state: "approved" },
  { ...receipt, private_body: "TEST withheld" },
  { ...receipt, source: { ...source, version_id: id("99") } },
  { ...receipt, source: { ...source, formulation_version_id: id("99") } },
  { ...receipt, source: { ...source, private_token: "TEST withheld" } },
  { ...receipt, row_sha256: "bad" },
  { ...receipt, input: { ...input, expected_version: Number.MAX_SAFE_INTEGER + 1 } },
])("withholds a foreign or unverifiable original selection %#", async (value) => {
  vi.mocked(apiFetch).mockResolvedValue(value);
  await expect(readPharmacyCatalogueSelection(scope, command)).rejects.toThrow();
});

it("keeps uncertain writes for explicit original recovery instead of automatically retrying", async () => {
  vi.mocked(apiFetch).mockRejectedValue(new TypeError("TEST response lost"));
  await expect(recordPharmacyCatalogueSelection(scope, command, input)).rejects.toThrow();
  expect(apiFetch).toHaveBeenCalledTimes(1);
});

it("uses opaque scope/input fingerprints for exact original recovery and retry", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const reference = await createPharmacyCatalogueSelectionRecovery(scope, command, input);
  const text = JSON.stringify(reference);
  expect(text).not.toContain(input.reason);
  expect(text).not.toContain(source.brand_name);
  expect(reference.version_id).toBe(input.version_id);
  expect(Object.keys(reference).sort()).toEqual(
    [
      "version",
      "command_id",
      "scope_sha256",
      "request_sha256",
      "preview_version",
      "expected_version",
      "version_id",
      "formulation_version_id",
    ].sort(),
  );
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  expect(await recoverPharmacyCatalogueSelection(scope, reference)).toEqual(receipt);
  expect(await retryPharmacyCatalogueSelection(scope, reference, input)).toEqual(receipt);
  const count = vi.mocked(apiFetch).mock.calls.length;
  await expect(
    retryPharmacyCatalogueSelection(scope, reference, { ...input, reason: "TEST changed choice" }),
  ).rejects.toThrow();
  await expect(
    retryPharmacyCatalogueSelection(scope, { ...reference, version_id: id("99") }, input),
  ).rejects.toThrow();
  await expect(
    recoverPharmacyCatalogueSelection({ ...scope, subject: "TEST-other" }, reference),
  ).rejects.toThrow();
  await expect(
    recoverPharmacyCatalogueSelection({ ...scope, tenantId: id("99") }, reference),
  ).rejects.toThrow();
  await expect(
    recoverPharmacyCatalogueSelection({ ...scope, rowId: id("99") }, reference),
  ).rejects.toThrow();
  expect(apiFetch).toHaveBeenCalledTimes(count);
});

it("paginates only exact-row private history and refuses inconsistent continuation", async () => {
  vi.mocked(apiFetch).mockResolvedValue({
    data: [receipt],
    page: { has_more: false, next_cursor: null },
  });
  expect((await readPharmacyCatalogueSelectionHistory(scope)).data).toEqual([receipt]);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toBe(`${root}?limit=20`);
  vi.mocked(apiFetch).mockResolvedValue({
    data: [{ ...receipt, row_id: id("99") }],
    page: { has_more: false, next_cursor: null },
  });
  await expect(readPharmacyCatalogueSelectionHistory(scope)).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({
    data: [],
    page: { has_more: true, next_cursor: "TEST-next" },
  });
  await expect(readPharmacyCatalogueSelectionHistory(scope)).rejects.toThrow();
  vi.mocked(apiFetch).mockResolvedValue({
    data: [receipt],
    page: { has_more: true, next_cursor: "TEST-same" },
  });
  await expect(readPharmacyCatalogueSelectionHistory(scope, "TEST-same")).rejects.toThrow();
});

it("refuses malformed or aborted intent before source transport", async () => {
  await expect(
    recordPharmacyCatalogueSelection(scope, command, { ...input, reason: "\u0000TEST" }),
  ).rejects.toThrow();
  await expect(
    recordPharmacyCatalogueSelection(scope, command, { ...input, reason: "😀".repeat(76) }),
  ).rejects.toThrow();
  const controller = new AbortController();
  controller.abort();
  await expect(
    recordPharmacyCatalogueSelection(scope, command, input, controller.signal),
  ).rejects.toThrow();
  beginTenantTransition();
  await expect(recordPharmacyCatalogueSelection(scope, command, input)).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});

it("refuses a swapped command even when a different receipt echoes the same original input", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const reference = await createPharmacyCatalogueSelectionRecovery(scope, command, input);
  const other = id("98");
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, id: other });
  await expect(
    recoverPharmacyCatalogueSelection(scope, { ...reference, command_id: other }),
  ).rejects.toThrow();
});

it("discards a response if workspace transition starts and finishes while it is in flight", async () => {
  let finish!: (value: unknown) => void;
  vi.mocked(apiFetch).mockReturnValue(
    new Promise((resolve) => {
      finish = resolve;
    }),
  );
  const pending = readPharmacyCatalogueSelection(scope, command);
  beginTenantTransition();
  cancelTenantTransition();
  finish(receipt);
  await expect(pending).rejects.toThrow();
});

it("does not produce recovery fingerprints across a completed account transition", async () => {
  const completions: Array<(value: ArrayBuffer) => void> = [];
  vi.stubGlobal("crypto", {
    subtle: {
      digest: vi.fn(
        () =>
          new Promise<ArrayBuffer>((resolve) => {
            completions.push(resolve);
          }),
      ),
    },
  });
  const pending = createPharmacyCatalogueSelectionRecovery(scope, command, input);
  expect(completions).toHaveLength(2);
  beginTenantTransition();
  cancelTenantTransition();
  for (const finish of completions) finish(new ArrayBuffer(32));
  await expect(pending).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});

it("retains opaque version references so reload can retry without reconstructing a source from current search", async () => {
  const { webcrypto } = await import("node:crypto");
  vi.stubGlobal("crypto", webcrypto);
  const reference = await createPharmacyCatalogueSelectionRecovery(scope, command, input);
  expect(reference).toMatchObject({
    preview_version: input.preview_version,
    expected_version: input.expected_version,
    version_id: input.version_id,
    formulation_version_id: input.formulation_version_id,
  });
  expect(JSON.stringify(reference)).not.toContain(input.reason);
  const recoveredInput = {
    preview_version: reference.preview_version,
    expected_version: reference.expected_version,
    version_id: reference.version_id,
    formulation_version_id: reference.formulation_version_id,
    reason: input.reason,
  };
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  expect(await retryPharmacyCatalogueSelection(scope, reference, recoveredInput)).toEqual(receipt);
});
