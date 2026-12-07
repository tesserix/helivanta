import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createHash, webcrypto } from "node:crypto";
import { File as NodeFile } from "node:buffer";
import { apiFetch, ApiError } from "./client";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import {
  preparePharmacyCatalogueSourceInput,
  recordPharmacyCatalogueSource,
  readPharmacyCatalogueSource,
  readPharmacyCatalogueSources,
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
beforeEach(() => vi.stubGlobal("crypto", webcrypto));
afterEach(() => {
  vi.unstubAllGlobals();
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

it("prepares a bounded fingerprint from the exact local file without sending it", async () => {
  const selected = new NodeFile([payload], " TEST catalogue.csv ");
  expect(await preparePharmacyCatalogueSourceInput(file, selected, "text/csv")).toEqual(input);
  expect(selected.name).toBe(" TEST catalogue.csv ");
  expect(apiFetch).not.toHaveBeenCalled();
});
it("rejects invalid file metadata before reading private bytes", async () => {
  for (const invalid of [
    { id: file, name: "../TEST.csv", size: 38, mime: "text/csv" },
    { id: file, name: "TEST.csv", size: 0, mime: "text/csv" },
    { id: file, name: "TEST.csv", size: 5242881, mime: "text/csv" },
    { id: file, name: "TEST.csv", size: 38, mime: "image/png" },
    { id: "0199e000-0000-4000-8000-000000000005", name: "TEST.csv", size: 38, mime: "text/csv" },
  ]) {
    const read = vi.fn(async () => new TextEncoder().encode(payload).buffer);
    await expect(
      preparePharmacyCatalogueSourceInput(
        invalid.id,
        { name: invalid.name, size: invalid.size, arrayBuffer: read },
        invalid.mime,
      ),
    ).rejects.toThrow();
    expect(read).not.toHaveBeenCalled();
  }
  expect(apiFetch).not.toHaveBeenCalled();
});
it("honors cancellation before and during file reading", async () => {
  const cancelled = new AbortController();
  cancelled.abort();
  const read = vi.fn(async () => new TextEncoder().encode(payload).buffer);
  await expect(
    preparePharmacyCatalogueSourceInput(
      file,
      { name: input.filename, size: input.size, arrayBuffer: read },
      "text/csv",
      cancelled.signal,
    ),
  ).rejects.toBe(cancelled.signal.reason);
  expect(read).not.toHaveBeenCalled();
  const interrupted = new AbortController();
  await expect(
    preparePharmacyCatalogueSourceInput(
      file,
      {
        name: input.filename,
        size: input.size,
        arrayBuffer: async () => {
          interrupted.abort();
          return new TextEncoder().encode(payload).buffer;
        },
      },
      "text/csv",
      interrupted.signal,
    ),
  ).rejects.toBe(interrupted.signal.reason);
  expect(apiFetch).not.toHaveBeenCalled();
});
it("does not fingerprint a partial file or expose a private read error", async () => {
  const read = vi.fn(async () => new TextEncoder().encode(payload.slice(1)).buffer);
  await expect(
    preparePharmacyCatalogueSourceInput(
      file,
      { name: input.filename, size: input.size, arrayBuffer: read },
      "text/csv",
    ),
  ).rejects.toThrow(/could not be read/);
  expect(read).toHaveBeenCalledTimes(1);
  const unreadable = {
    name: input.filename,
    size: input.size,
    arrayBuffer: async (): Promise<ArrayBuffer> => {
      throw new Error("PRIVATE file path");
    },
  };
  await expect(preparePharmacyCatalogueSourceInput(file, unreadable, "text/csv")).rejects.toThrow(
    "The selected catalogue file could not be read. Choose it again.",
  );
});

it("withholds private digest errors and honors cancellation during hashing", async () => {
  const selected = new NodeFile([payload], input.filename);
  vi.stubGlobal("crypto", {
    subtle: {
      digest: vi.fn(async () => {
        throw new Error("PRIVATE digest context");
      }),
    },
  });
  await expect(preparePharmacyCatalogueSourceInput(file, selected, "text/csv")).rejects.toThrow(
    "This browser could not check the selected catalogue file. Try again.",
  );
  expect(apiFetch).not.toHaveBeenCalled();
  const cancelled = new AbortController();
  const reason = new DOMException("TEST hashing cancelled", "AbortError");
  vi.stubGlobal("crypto", {
    subtle: {
      digest: vi.fn(async () => {
        cancelled.abort(reason);
        return new ArrayBuffer(32);
      }),
    },
  });
  await expect(
    preparePharmacyCatalogueSourceInput(file, selected, "text/csv", cancelled.signal),
  ).rejects.toBe(reason);
  expect(apiFetch).not.toHaveBeenCalled();
});

it("reads bounded source history with the captured reader and opaque continuation", async () => {
  const viewer = { ...scope, subject: "TEST-source-reader" };
  const page = { data: [receipt], page: { next_cursor: "TEST-next-cursor", has_more: true } };
  vi.mocked(apiFetch).mockResolvedValue(page);
  expect(await readPharmacyCatalogueSources(viewer, "TEST-previous-cursor")).toEqual(page);
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/imports?limit=50&cursor=TEST-previous-cursor`,
  );
  expect(options?.cache).toBe("no-store");
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(viewer.subject);
  expect(vi.mocked(apiFetch).mock.calls[0]![1]?.method).toBeUndefined();
  vi.mocked(apiFetch).mockResolvedValue({ data: [], page: { next_cursor: null, has_more: false } });
  expect((await readPharmacyCatalogueSources(viewer)).data).toEqual([]);
});

it("refuses foreign, duplicate, oversized and inconsistent source pages without private error prose", async () => {
  const page = { data: [receipt], page: { next_cursor: null, has_more: false } };
  const other = { ...receipt, id: "0199e000-0000-7000-8000-000000000099" };
  const many = Array.from({ length: 51 }, (_, i) => ({
    ...receipt,
    id: `0199e000-0000-7000-8000-${(i + 100).toString(16).padStart(12, "0")}`,
    file_id: `0199e000-0000-7000-8000-${(i + 1000).toString(16).padStart(12, "0")}`,
  }));
  for (const invalid of [
    { ...page, data: [{ ...receipt, outlet_id: "0199e000-0000-7000-8000-000000000099" }] },
    { ...page, data: [receipt, receipt] },
    { ...page, data: [receipt, other] },
    { ...page, data: many },
    { ...page, data: null },
    { ...page, data: [{ ...receipt, source_status: "PRIVATE unsupported state" }] },
    { ...page, page: { next_cursor: null, has_more: true } },
    { ...page, page: { next_cursor: "TEST-next", has_more: false } },
    { data: [], page: { next_cursor: "TEST-next", has_more: true } },
    { ...page, page: { next_cursor: "TEST-previous", has_more: true } },
    { ...page, PRIVATE: "private source data" },
  ]) {
    vi.mocked(apiFetch).mockResolvedValue(invalid);
    await expect(readPharmacyCatalogueSources(scope, "TEST-previous")).rejects.toThrow(
      "Catalogue import history could not be verified. Reload it before continuing.",
    );
  }
});

it("bounds history continuation before transport and discards late account results", async () => {
  for (const cursor of ["", "x".repeat(4097)])
    await expect(readPharmacyCatalogueSources(scope, cursor)).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
  let complete!: (value: unknown) => void;
  vi.mocked(apiFetch).mockReturnValue(
    new Promise((resolve) => {
      complete = resolve;
    }),
  );
  const pending = readPharmacyCatalogueSources(scope);
  beginTenantTransition();
  complete({ data: [receipt], page: { next_cursor: null, has_more: false } });
  await expect(pending).rejects.toMatchObject({ name: "AbortError" });
});

it("never converts unavailable source history to an empty page", async () => {
  const unavailable = new ApiError("catalogue_import_unavailable", "TEST history unavailable", 503);
  vi.mocked(apiFetch).mockRejectedValue(unavailable);
  await expect(readPharmacyCatalogueSources(scope)).rejects.toBe(unavailable);
  expect(apiFetch).toHaveBeenCalledTimes(1);
});

it("retains only opaque source identity and exact intent fingerprint for original-command recovery", async () => {
  const sources = await import("./pharmacy-catalogue-sources");
  const reference = await sources.createPharmacyCatalogueSourceRecovery(batch, input);
  expect(reference).toEqual({
    batch_id: batch,
    file_id: file,
    intent_hash: expect.stringMatching(/^[a-f0-9]{64}$/),
  });
  expect(JSON.stringify(reference)).not.toContain(input.filename);
  expect(JSON.stringify(reference)).not.toContain(input.sha256);
  vi.mocked(apiFetch).mockResolvedValue(admitted);
  expect(await sources.recoverPharmacyCatalogueSource(scope, reference)).toEqual(admitted);
  expect(vi.mocked(apiFetch).mock.calls[0]![1]?.method).toBeUndefined();
});

it.each([
  { file_id: batch },
  { actor_subject: "TEST-other" },
  { filename: "TEST changed.csv" },
  { size: input.size + 1 },
  { sha256: "b".repeat(64) },
])("rejects recovery of another original intent: %j", async (change) => {
  const sources = await import("./pharmacy-catalogue-sources");
  const reference = await sources.createPharmacyCatalogueSourceRecovery(batch, input);
  vi.mocked(apiFetch).mockResolvedValue({ ...admitted, ...change });
  await expect(sources.recoverPharmacyCatalogueSource(scope, reference)).rejects.toThrow(
    /could not be verified/,
  );
});
it("rejects a changed reconstructed input before any request", async () => {
  const sources = await import("./pharmacy-catalogue-sources");
  const reference = await sources.createPharmacyCatalogueSourceRecovery(batch, input);
  await expect(
    sources.verifyPharmacyCatalogueSourceRecoveryInput(reference, {
      ...input,
      filename: "TEST different.csv",
    }),
  ).rejects.toThrow(/could not be verified/);
  expect(await sources.verifyPharmacyCatalogueSourceRecoveryInput(reference, input)).toEqual(input);
  expect(apiFetch).not.toHaveBeenCalled();
});
it("drops recovery if the account switches while the receipt fingerprint is being checked", async () => {
  const sources = await import("./pharmacy-catalogue-sources");
  const reference = await sources.createPharmacyCatalogueSourceRecovery(batch, input);
  let complete!: (value: ArrayBuffer) => void;
  let started!: () => void;
  const hashing = new Promise<void>((resolve) => {
    started = resolve;
  });
  vi.stubGlobal("crypto", {
    subtle: {
      digest: vi.fn(() => {
        started();
        return new Promise<ArrayBuffer>((resolve) => {
          complete = resolve;
        });
      }),
    },
  });
  vi.mocked(apiFetch).mockResolvedValue(admitted);
  const pending = sources.recoverPharmacyCatalogueSource(scope, reference);
  await hashing;
  beginTenantTransition();
  cancelTenantTransition();
  complete(new Uint8Array(32).buffer);
  await expect(pending).rejects.toMatchObject({ name: "AbortError" });
});
