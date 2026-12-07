import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { webcrypto } from "node:crypto";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCataloguePreviewCommand } from "./use-catalogue-preview-command";

const controls = vi.hoisted(() => ({ record: vi.fn(), recover: vi.fn() }));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  recordPharmacyCataloguePreview: controls.record,
  recoverPharmacyCataloguePreview: controls.recover,
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-mapper",
};
const source = {
  id: "0199e000-0000-7000-8000-000000000004",
  file_id: "0199e000-0000-7000-8000-000000000005",
  sha256: "a".repeat(64),
  source_version: 4,
};
const input = {
  source_version: 4,
  expected_preview_version: 2,
  sheet_name: "TEST private worksheet",
  columns: [{ header: "TEST private code", field: "local_code" }],
};
const receipt = {
  id: "0199e000-0000-7000-8000-000000000006",
  batch_id: source.id,
  outlet_id: scope.outletId,
  file_id: source.file_id,
  actor_subject: scope.subject,
  source_version: source.source_version,
  source_sha256: source.sha256,
  parser_version: "catalogue-source-v1",
  staging_version: "catalogue-staging-v1",
  mapping_sha256: "b".repeat(64),
  preview_version: 3,
  sheet_name: input.sheet_name,
  columns: input.columns,
  row_count: 1,
  ignored_blank_rows: 0,
  blocking_row_count: 0,
  status: "staged" as const,
  created_at: "2026-12-07T00:00:00Z",
};
function mountHook() {
  const client = new QueryClient();
  return renderHook(() => useCataloguePreviewCommand(scope, source), {
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
}
beforeEach(() => {
  vi.stubGlobal("crypto", webcrypto);
  sessionStorage.clear();
  controls.record.mockResolvedValue(receipt);
  controls.recover.mockResolvedValue(receipt);
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  vi.unstubAllGlobals();
  sessionStorage.clear();
});
it("retains an opaque preview reference before a lost response and only reads on recovery after remount", async () => {
  controls.record.mockImplementationOnce(async () => {
    expect(sessionStorage.length).toBe(1);
    const saved = sessionStorage.getItem(sessionStorage.key(0)!)!;
    for (const privateValue of [input.sheet_name, input.columns[0]!.header, source.sha256])
      expect(saved).not.toContain(privateValue);
    throw new Error("PRIVATE response lost");
  });
  const first = mountHook();
  await act(() => first.result.current.stage(input));
  const original = first.result.current.reference;
  expect(original).not.toBeNull();
  expect(first.result.current.notice).not.toContain("PRIVATE");
  expect(first.result.current.receipt).toBeNull();
  first.unmount();
  const next = mountHook();
  expect(next.result.current.reference).toEqual(original);
  await act(() => next.result.current.recover());
  expect(controls.recover).toHaveBeenCalledWith(scope, original, expect.any(AbortSignal));
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(next.result.current.receipt).toEqual(receipt);
  expect(next.result.current.reference).toBeNull();
  expect(sessionStorage.length).toBe(0);
});
it("does not retain an invalid mapping or start its command", async () => {
  const hook = mountHook();
  await act(() =>
    hook.result.current.stage({ ...input, columns: [{ header: "Code", field: "brand_name" }] }),
  );
  expect(controls.record).not.toHaveBeenCalled();
  expect(hook.result.current.reference).toBeNull();
  expect(sessionStorage.length).toBe(0);
});
it("replays only the same original command and refuses a changed mapping", async () => {
  controls.record.mockRejectedValueOnce(new Error("TEST lost"));
  const hook = mountHook();
  await act(() => hook.result.current.stage(input));
  const original = hook.result.current.reference;
  await act(() =>
    hook.result.current.stage({ ...input, columns: [{ header: "Other", field: "local_code" }] }),
  );
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(hook.result.current.reference).toEqual(original);
  await act(() => hook.result.current.stage(input));
  expect(controls.record.mock.calls[1]![2]).toBe(controls.record.mock.calls[0]![2]);
  expect(controls.record.mock.calls[1]![3]).toEqual(input);
  expect(hook.result.current.receipt).toEqual(receipt);
  await act(() => hook.result.current.stage(input));
  expect(controls.record).toHaveBeenCalledTimes(2);
});
it("retains an unresolved original after a failed read and withholds a success result", async () => {
  controls.record.mockRejectedValueOnce(new Error("TEST lost"));
  const hook = mountHook();
  await act(() => hook.result.current.stage(input));
  const reference = hook.result.current.reference;
  controls.recover.mockRejectedValueOnce(new Error("PRIVATE absent original"));
  await act(() => hook.result.current.recover());
  expect(hook.result.current.reference).toEqual(reference);
  expect(hook.result.current.receipt).toBeNull();
  expect(hook.result.current.notice).not.toContain("PRIVATE");
  expect(controls.record).toHaveBeenCalledTimes(1);
});
it("blocks staging when opaque reference storage is unavailable", async () => {
  vi.spyOn(Storage.prototype, "setItem").mockImplementationOnce(() => {
    throw new Error("PRIVATE storage");
  });
  const hook = mountHook();
  await act(() => hook.result.current.stage(input));
  expect(controls.record).not.toHaveBeenCalled();
  expect(hook.result.current.receipt).toBeNull();
  expect(sessionStorage.length).toBe(0);
});
it("blocks malformed retained references without erasing them", async () => {
  const { pharmacyKey } = await import("@helivanta/api");
  const key = JSON.stringify(
    pharmacyKey(scope, "catalogue-preview-recovery", scope.subject, source.id),
  );
  sessionStorage.setItem(key, '{"invalid":"TEST"}');
  const hook = mountHook();
  expect(hook.result.current.blocked).toBe(true);
  await act(() => hook.result.current.stage(input));
  await act(() => hook.result.current.recover());
  expect(controls.record).not.toHaveBeenCalled();
  expect(controls.recover).not.toHaveBeenCalled();
  expect(sessionStorage.getItem(key)).toBe('{"invalid":"TEST"}');
});
it("deduplicates a pending stage and does not accept its late result after account switching", async () => {
  const { beginTenantTransition, cancelTenantTransition } = await import("@helivanta/api");
  let finish!: (value: unknown) => void;
  let sent!: () => void;
  const started = new Promise<void>((done) => {
    sent = done;
  });
  controls.record.mockImplementationOnce(() => {
    sent();
    return new Promise((done) => {
      finish = done;
    });
  });
  const hook = mountHook();
  let pending!: Promise<void>;
  await act(async () => {
    pending = hook.result.current.stage(input);
    await started;
  });
  await act(() => hook.result.current.stage(input));
  expect(controls.record).toHaveBeenCalledTimes(1);
  const signal = controls.record.mock.calls[0]![4] as AbortSignal;
  act(() => {
    beginTenantTransition();
    cancelTenantTransition();
  });
  expect(signal.aborted).toBe(true);
  await act(async () => {
    finish(receipt);
    await pending;
  });
  expect(hook.result.current.receipt).toBeNull();
  expect(hook.result.current.reference).not.toBeNull();
  expect(sessionStorage.length).toBe(1);
  await act(() => hook.result.current.recover());
  expect(hook.result.current.receipt).toEqual(receipt);
});
