import { afterEach, expect, it, vi } from "vitest";
import { createHash } from "node:crypto";
import { apiFetch, ApiError } from "./client";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import {
  recordPharmacyCatalogueSource,
  readPharmacyCatalogueSource,
  uploadPharmacyCatalogueSource,
  retryPharmacyCatalogueSourceScan,
} from "./pharmacy-catalogue-sources";
vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-source-editor",
};
const batch = "0199e000-0000-7000-8000-000000000004";
const file = "0199e000-0000-7000-8000-000000000005";
const payload = "Code,Label\nTEST-001,TEST private item\n";
const input = {
  file_id: file,
  filename: "TEST catalogue.csv",
  content_type: "text/csv" as const,
  size: new TextEncoder().encode(payload).length,
  sha256: createHash("sha256").update(payload).digest("hex"),
};
const receipt = {
  ...input,
  id: batch,
  outlet_id: scope.outletId,
  actor_subject: scope.subject,
  source_status: "upload_pending",
  source_version: 1,
  scan_attempt: 1,
  sheet_names: null,
  created_at: "2026-12-07T00:00:00Z",
  updated_at: "2026-12-07T00:00:00Z",
  uploaded_at: null,
  scanned_at: null,
  failure_code: null,
};
const admitted = {
  ...receipt,
  source_status: "scan_pending",
  source_version: 2,
  uploaded_at: receipt.created_at,
};
afterEach(() => {
  vi.resetAllMocks();
  cancelTenantTransition();
});
it("records the original normalized source intent and permits authorized recovery by a different reader", async () => {
  vi.mocked(apiFetch).mockResolvedValue(receipt);
  expect(
    await recordPharmacyCatalogueSource(scope, batch, {
      ...input,
      filename: ` ${input.filename} `,
    }),
  ).toEqual(receipt);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/imports/${batch}`,
  );
  expect(options?.method).toBe("PUT");
  expect(JSON.parse(options!.body as string)).toEqual(input);
  expect(options?.cache).toBe("no-store");
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, actor_subject: "TEST-original" });
  expect((await readPharmacyCatalogueSource(scope, batch)).actor_subject).toBe("TEST-original");
});
it.each([
  { id: file },
  { outlet_id: batch },
  { file_id: batch },
  { actor_subject: "TEST-other" },
  { sha256: "b".repeat(64) },
  { filename: "TEST other.csv" },
  { size: 39 },
  { content_type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" },
  { source_status: "available", sheet_names: [] },
])("does not acknowledge a rebound source intent", async (change) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt, ...change });
  await expect(recordPharmacyCatalogueSource(scope, batch, input)).rejects.toThrow();
});
it("uploads the exact selected private Blob with its canonical media type and account binding", async () => {
  const binary = new Blob([payload]);
  vi.mocked(apiFetch).mockResolvedValue(admitted);
  expect(await uploadPharmacyCatalogueSource(scope, batch, input, binary)).toEqual(admitted);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toContain(`/catalogue/imports/${batch}/source`);
  expect(options?.body).toBe(binary);
  expect(options?.method).toBe("PUT");
  expect(new Headers(options?.headers).get("Content-Type")).toBe("text/csv");
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
});
it("rejects a changed-length file and invalid metadata before sending private bytes", async () => {
  await expect(
    uploadPharmacyCatalogueSource(scope, batch, input, new Blob([payload + "x"])),
  ).rejects.toThrow();
  await expect(recordPharmacyCatalogueSource(scope, "../other", input)).rejects.toThrow();
  await expect(
    recordPharmacyCatalogueSource(scope, batch, { ...input, size: 0 }),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
it.each([
  { id: file },
  { file_id: batch },
  { sha256: "b".repeat(64) },
  { actor_subject: "TEST-other" },
  { source_status: "available", sheet_names: [] },
])("rejects an unrelated upload admission", async (change) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...admitted, ...change });
  await expect(
    uploadPharmacyCatalogueSource(scope, batch, input, new Blob([payload])),
  ).rejects.toThrow();
});
it("requests one explicit original scan attempt with no request body", async () => {
  const retry = { ...admitted, scan_attempt: 2, source_version: 5 };
  vi.mocked(apiFetch).mockResolvedValue(retry);
  expect(await retryPharmacyCatalogueSourceScan(scope, batch, 2)).toEqual(retry);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toContain(`/catalogue/imports/${batch}/source/retry/2`);
  expect(options?.method).toBe("POST");
  expect(options?.body).toBeUndefined();
  expect(apiFetch).toHaveBeenCalledTimes(1);
});
it.each([1, 2.5, Number.MAX_SAFE_INTEGER + 1])(
  "rejects an unsafe retry identity before contacting the owner: %s",
  async (attempt) => {
    await expect(retryPharmacyCatalogueSourceScan(scope, batch, attempt)).rejects.toThrow();
    expect(apiFetch).not.toHaveBeenCalled();
  },
);
it("refuses a receipt from a different retry attempt", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ ...admitted, scan_attempt: 3 });
  await expect(retryPharmacyCatalogueSourceScan(scope, batch, 2)).rejects.toThrow();
});
it("preserves an uncertain source command without retries or replacement IDs", async () => {
  const failure = new ApiError("internal", "TEST uncertain source", 503);
  vi.mocked(apiFetch).mockRejectedValue(failure);
  await expect(recordPharmacyCatalogueSource(scope, batch, input)).rejects.toBe(failure);
  expect(apiFetch).toHaveBeenCalledTimes(1);
});
it("discards late source progress when account switching starts", async () => {
  let resolve!: (value: unknown) => void;
  vi.mocked(apiFetch).mockReturnValue(
    new Promise((done) => {
      resolve = done;
    }),
  );
  const pending = readPharmacyCatalogueSource(scope, batch);
  beginTenantTransition();
  resolve(receipt);
  await expect(pending).rejects.toThrow();
});
