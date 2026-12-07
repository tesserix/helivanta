import { ApiError } from "@helivanta/api";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { webcrypto } from "node:crypto";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCataloguePreviewCommand } from "./use-catalogue-preview-command";

const controls = vi.hoisted(() => ({ record: vi.fn(), recover: vi.fn(), readSource: vi.fn() }));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  recordPharmacyCataloguePreview: controls.record,
  recoverPharmacyCataloguePreview: controls.recover,
  readPharmacyCatalogueSource: controls.readSource,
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
  controls.readSource.mockResolvedValue({ ...source, source_status: "available" });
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
it("retains an explicit same-command refusal across reload and only resets it after an explicit current-source check", async () => {
  controls.record.mockRejectedValueOnce(
    new ApiError("catalogue_import_conflict", "PRIVATE conflict", 409),
  );
  const first = mountHook();
  await act(() => first.result.current.stage(input));
  expect(first.result.current.refused).toBe(true);
  const original = first.result.current.reference;
  expect(original).not.toBeNull();
  expect(first.result.current.notice).not.toContain("PRIVATE");
  expect(sessionStorage.length).toBe(1);
  first.unmount();
  const next = mountHook();
  expect(next.result.current.refused).toBe(true);
  expect(next.result.current.reference).toEqual(original);
  await act(() => next.result.current.stage(input));
  expect(controls.record).toHaveBeenCalledTimes(1);
  let reset = false;
  await act(async () => {
    reset = await next.result.current.resetRefused();
  });
  expect(reset).toBe(true);
  expect(controls.readSource).toHaveBeenCalledWith(scope, source.id, expect.any(AbortSignal));
  expect(next.result.current.reference).toBeNull();
  expect(next.result.current.refused).toBe(false);
  expect(sessionStorage.length).toBe(0);
  expect(controls.record).toHaveBeenCalledTimes(1);
});
it.each([
  new Error("TEST lost response"),
  new ApiError("catalogue_import_unavailable", "TEST unavailable", 503),
  new ApiError("other_conflict", "TEST unrelated conflict", 409),
  new ApiError("forbidden", "TEST refused access", 403),
])(
  "does not reset an uncertain command after an unrecognized write outcome: %s",
  async (failure) => {
    controls.record.mockRejectedValueOnce(failure);
    const hook = mountHook();
    await act(() => hook.result.current.stage(input));
    const original = hook.result.current.reference;
    expect(original).not.toBeNull();
    expect(hook.result.current.refused).toBe(false);
    let reset = true;
    await act(async () => {
      reset = await hook.result.current.resetRefused();
    });
    expect(reset).toBe(false);
    expect(hook.result.current.reference).toEqual(original);
    expect(controls.readSource).not.toHaveBeenCalled();
    expect(sessionStorage.length).toBe(1);
  },
);
it("does not classify a recovery-read conflict as an authoritative write refusal", async () => {
  controls.record.mockRejectedValueOnce(new Error("TEST lost"));
  controls.recover.mockRejectedValueOnce(
    new ApiError("catalogue_import_conflict", "TEST read conflict", 409),
  );
  const hook = mountHook();
  await act(() => hook.result.current.stage(input));
  await act(() => hook.result.current.recover());
  expect(hook.result.current.refused).toBe(false);
  expect(hook.result.current.reference).not.toBeNull();
  await act(() => hook.result.current.resetRefused());
  expect(controls.readSource).not.toHaveBeenCalled();
});
it("keeps a refused reference until the selected source is current and available", async () => {
  controls.record.mockRejectedValueOnce(
    new ApiError("catalogue_import_conflict", "TEST stale", 409),
  );
  const hook = mountHook();
  await act(() => hook.result.current.stage(input));
  const original = hook.result.current.reference;
  for (const changed of [
    { ...source, source_status: "scan_pending" },
    { ...source, source_status: "available", source_version: 5 },
    { ...source, source_status: "available", sha256: "b".repeat(64) },
  ]) {
    controls.readSource.mockResolvedValueOnce(changed);
    let reset = true;
    await act(async () => {
      reset = await hook.result.current.resetRefused();
    });
    expect(reset).toBe(false);
    expect(hook.result.current.refused).toBe(true);
    expect(hook.result.current.reference).toEqual(original);
  }
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(sessionStorage.length).toBe(1);
});
it("never clears a replaced browser marker when resetting an explicit refusal", async () => {
  controls.record.mockRejectedValueOnce(
    new ApiError("catalogue_import_conflict", "TEST stale", 409),
  );
  const hook = mountHook();
  await act(() => hook.result.current.stage(input));
  const key = sessionStorage.key(0)!;
  sessionStorage.setItem(key, "TEST changed marker");
  let reset = true;
  await act(async () => {
    reset = await hook.result.current.resetRefused();
  });
  expect(reset).toBe(false);
  expect(sessionStorage.getItem(key)).toBe("TEST changed marker");
  expect(hook.result.current.reference).not.toBeNull();
  expect(hook.result.current.refused).toBe(true);
});
it("does not persist a late refusal from a cancelled account operation", async () => {
  const { beginTenantTransition, cancelTenantTransition } = await import("@helivanta/api");
  let fail!: (error: unknown) => void;
  let sent!: () => void;
  const started = new Promise<void>((done) => {
    sent = done;
  });
  controls.record.mockImplementationOnce(() => {
    sent();
    return new Promise((_resolve, reject) => {
      fail = reject;
    });
  });
  const hook = mountHook();
  let pending!: Promise<void>;
  await act(async () => {
    pending = hook.result.current.stage(input);
    await started;
  });
  act(() => {
    beginTenantTransition();
    cancelTenantTransition();
  });
  await act(async () => {
    fail(new ApiError("catalogue_import_conflict", "TEST stale", 409));
    await pending;
  });
  expect(hook.result.current.refused).toBe(false);
  expect(hook.result.current.reference).not.toBeNull();
  expect(sessionStorage.getItem(sessionStorage.key(0)!)).not.toContain('"state":"refused"');
});
