import { webcrypto } from "node:crypto";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCatalogueSourceUpload } from "./use-catalogue-source-upload";

const controls = vi.hoisted(() => ({
  prepare: vi.fn(),
  record: vi.fn(),
  upload: vi.fn(),
  recover: vi.fn(),
}));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  preparePharmacyCatalogueSourceInput: controls.prepare,
  recordPharmacyCatalogueSource: controls.record,
  uploadPharmacyCatalogueSource: controls.upload,
  recoverPharmacyCatalogueSource: controls.recover,
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-uploader",
};
const input = {
  file_id: "0199e000-0000-7000-8000-000000000005",
  filename: "TEST private.csv",
  content_type: "text/csv" as const,
  size: 3,
  sha256: "a".repeat(64),
};
const file = new File(["a,b"], input.filename, { type: input.content_type });
const current = {
  ...input,
  id: "0199e000-0000-7000-8000-000000000004",
  outlet_id: scope.outletId,
  actor_subject: scope.subject,
  source_status: "upload_pending" as const,
  source_version: 1,
  scan_attempt: 1,
  created_at: "2026-12-07T10:00:00Z",
  updated_at: "2026-12-07T10:00:00Z",
  sheet_names: null,
  uploaded_at: null,
  scanned_at: null,
  failure_code: null,
};
beforeEach(() => {
  vi.stubGlobal("crypto", webcrypto);
  sessionStorage.clear();
  controls.prepare.mockImplementation(async (fileId: string) => ({ ...input, file_id: fileId }));
  controls.record.mockResolvedValue(current);
  controls.recover.mockResolvedValue(current);
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  vi.unstubAllGlobals();
  sessionStorage.clear();
});
it("retains an opaque original reference before a lost response and only reads on recovery", async () => {
  controls.record.mockImplementationOnce(async () => {
    expect(sessionStorage.length).toBe(1);
    const saved = sessionStorage.getItem(sessionStorage.key(0)!)!;
    expect(saved).not.toContain(input.filename);
    expect(saved).not.toContain(input.sha256);
    throw new Error("PRIVATE trace");
  });
  const first = renderHook(() => useCatalogueSourceUpload(scope));
  await act(() => first.result.current.prepare(file, "text/csv"));
  expect(first.result.current.reference).not.toBeNull();
  expect(first.result.current.notice).not.toContain("PRIVATE");
  expect(controls.upload).not.toHaveBeenCalled();
  first.unmount();
  const next = renderHook(() => useCatalogueSourceUpload(scope));
  await act(() => next.result.current.recover());
  expect(controls.recover).toHaveBeenCalledTimes(1);
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(controls.upload).not.toHaveBeenCalled();
  expect(next.result.current.source?.source_status).toBe("upload_pending");
});
it("retries an exact original intent instead of inventing another source, and only uploads on a separate action", async () => {
  controls.record.mockRejectedValueOnce(new Error("TEST response lost"));
  const hook = renderHook(() => useCatalogueSourceUpload(scope));
  await act(() => hook.result.current.prepare(file, "text/csv"));
  const first = controls.record.mock.calls[0]!;
  await act(() => hook.result.current.prepare(file, "text/csv"));
  expect(controls.record.mock.calls[1]![1]).toBe(first[1]);
  expect(controls.record.mock.calls[1]![2]).toEqual(first[2]);
  expect(controls.upload).not.toHaveBeenCalled();
  controls.recover.mockResolvedValueOnce({
    ...current,
    source_status: "scan_pending",
    source_version: 3,
    scan_attempt: 1,
    uploaded_at: current.created_at,
  });
  await act(() => hook.result.current.upload(file, "text/csv"));
  expect(controls.upload).toHaveBeenCalledWith(
    scope,
    first[1],
    first[2],
    file,
    expect.any(AbortSignal),
  );
  expect(hook.result.current.source?.source_status).toBe("scan_pending");
  expect(hook.result.current.reference).toBeNull();
  expect(sessionStorage.length).toBe(0);
});
it("refuses another file before replay or upload and preserves the original marker", async () => {
  const hook = renderHook(() => useCatalogueSourceUpload(scope));
  await act(() => hook.result.current.prepare(file, "text/csv"));
  const marker = sessionStorage.getItem(sessionStorage.key(0)!)!;
  controls.prepare.mockImplementation(async (fileId: string) => ({
    ...input,
    file_id: fileId,
    sha256: "b".repeat(64),
  }));
  await act(() => hook.result.current.upload(file, "text/csv"));
  await act(() => hook.result.current.prepare(file, "text/csv"));
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(controls.upload).not.toHaveBeenCalled();
  expect(sessionStorage.getItem(sessionStorage.key(0)!)).toBe(marker);
});
it("makes no request if the original reference cannot be retained", async () => {
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new Error("PRIVATE storage path");
  });
  const hook = renderHook(() => useCatalogueSourceUpload(scope));
  await act(() => hook.result.current.prepare(file, "text/csv"));
  expect(controls.record).not.toHaveBeenCalled();
  expect(controls.upload).not.toHaveBeenCalled();
  expect(hook.result.current.notice).not.toContain("PRIVATE");
  vi.restoreAllMocks();
});
it("serializes duplicate clicks and aborts private hashing on account transition", async () => {
  const { beginTenantTransition, cancelTenantTransition } = await import("@helivanta/api");
  let finish!: (value: typeof input) => void;
  controls.prepare.mockReturnValue(
    new Promise((done) => {
      finish = done;
    }),
  );
  const hook = renderHook(() => useCatalogueSourceUpload(scope));
  let first!: Promise<void>;
  await act(async () => {
    first = hook.result.current.prepare(file, "text/csv");
    await hook.result.current.prepare(file, "text/csv");
  });
  expect(controls.prepare).toHaveBeenCalledTimes(1);
  const signal = controls.prepare.mock.calls[0]![3] as AbortSignal;
  beginTenantTransition();
  cancelTenantTransition();
  expect(signal.aborted).toBe(true);
  await act(async () => {
    finish(input);
    await first;
  });
  expect(controls.record).not.toHaveBeenCalled();
  expect(sessionStorage.length).toBe(0);
  expect(hook.result.current.busy).toBe(false);
  controls.prepare.mockImplementation(async (fileId: string) => ({ ...input, file_id: fileId }));
  await act(() => hook.result.current.prepare(file, "text/csv"));
  expect(controls.record).toHaveBeenCalledTimes(1);
});
it("retains an uncertain upload and confirms it by read without resending bytes", async () => {
  const hook = renderHook(() => useCatalogueSourceUpload(scope));
  await act(() => hook.result.current.prepare(file, "text/csv"));
  controls.upload.mockRejectedValueOnce(new Error("PRIVATE upload trace"));
  await act(() => hook.result.current.upload(file, "text/csv"));
  expect(hook.result.current.reference).not.toBeNull();
  controls.recover.mockResolvedValueOnce({
    ...current,
    source_status: "scan_pending",
    source_version: 3,
    scan_attempt: 1,
    uploaded_at: current.created_at,
  });
  await act(() => hook.result.current.recover());
  expect(controls.upload).toHaveBeenCalledTimes(1);
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(hook.result.current.reference).toBeNull();
  expect(hook.result.current.source?.source_status).toBe("scan_pending");
});
it("does not disclose a retained reference to another account and blocks malformed same-account storage", async () => {
  const first = renderHook(() => useCatalogueSourceUpload(scope));
  await act(() => first.result.current.prepare(file, "text/csv"));
  first.unmount();
  const other = renderHook(() => useCatalogueSourceUpload({ ...scope, subject: "TEST-other" }));
  expect(other.result.current.reference).toBeNull();
  await act(() => other.result.current.recover());
  expect(controls.recover).toHaveBeenCalledTimes(1);
  other.unmount();
  const key = sessionStorage.key(0)!;
  sessionStorage.setItem(key, '{"PRIVATE":"invalid"}');
  const invalid = renderHook(() => useCatalogueSourceUpload(scope));
  expect(invalid.result.current.blocked).toBe(true);
  await act(() => invalid.result.current.prepare(file, "text/csv"));
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(sessionStorage.getItem(key)).toContain("invalid");
  expect(invalid.result.current.notice).not.toContain("PRIVATE");
});
