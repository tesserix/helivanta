import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { webcrypto } from "node:crypto";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError, cancelTenantTransition } from "@helivanta/api";
import { useCatalogueValidationCommand } from "./use-catalogue-validation-command";

const controls = vi.hoisted(() => ({
  head: vi.fn(),
  prepare: vi.fn(),
  recover: vi.fn(),
  retry: vi.fn(),
  progress: vi.fn(),
  chunk: vi.fn(),
  recoverChunk: vi.fn(),
  retryChunk: vi.fn(),
}));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  readPharmacyCatalogueValidationHead: controls.head,
  recordPharmacyCatalogueValidation: controls.prepare,
  recoverPharmacyCatalogueValidation: controls.recover,
  retryPharmacyCatalogueValidation: controls.retry,
  readPharmacyCatalogueValidationProgress: controls.progress,
  recordPharmacyCatalogueValidationChunk: controls.chunk,
  recoverPharmacyCatalogueValidationChunk: controls.recoverChunk,
  retryPharmacyCatalogueValidationChunk: controls.retryChunk,
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  batchId: "0199e000-0000-7000-8000-000000000004",
  previewId: "0199e000-0000-7000-8000-000000000005",
  subject: "TEST-mapper",
};
const receipt = (id: string) => ({
  id,
  tenant_id: scope.tenantId,
  outlet_id: scope.outletId,
  batch_id: scope.batchId,
  preview_id: scope.previewId,
  actor_subject: scope.subject,
  version: 1,
  preview_sha256: "a".repeat(64),
  upload_sha256: "b".repeat(64),
  row_count: 101,
  processed_row_count: 0,
  matched_row_count: 0,
  review_row_count: 0,
  rejected_row_count: 0,
  state: "prepared" as const,
  input: { preview_version: 1, expected_version: 0 },
  created_at: "2026-12-08T00:00:00Z",
});
const progress = (id: string, processed = 0) => ({
  validation_id: id,
  outlet_id: scope.outletId,
  batch_id: scope.batchId,
  preview_id: scope.previewId,
  row_count: 101,
  processed_row_count: processed,
  matched_row_count: processed,
  review_row_count: 0,
  rejected_row_count: 0,
  state: processed === 101 ? "review_required" : processed ? "processing" : "prepared",
  processing_complete: processed === 101,
});
function mountHook(initialScope = scope) {
  const client = new QueryClient();
  return renderHook(({ current }) => useCatalogueValidationCommand(current, 1), {
    initialProps: { current: initialScope },
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
}
beforeEach(() => {
  vi.stubGlobal("crypto", webcrypto);
  sessionStorage.clear();
  controls.head.mockResolvedValue({ version: 0, validation: null });
  controls.prepare.mockImplementation(async (current) => receipt(current.validationId));
  controls.recover.mockImplementation(async (current) => receipt(current.validationId));
  controls.progress.mockImplementation(async (current) => progress(current.validationId));
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.resetAllMocks();
  vi.unstubAllGlobals();
  sessionStorage.clear();
  cancelTenantTransition();
});
it("retains preparation before an uncertain write and recovers only that command after remount", async () => {
  controls.prepare.mockImplementationOnce(async () => {
    expect(sessionStorage.length).toBe(1);
    throw new Error("PRIVATE lost response");
  });
  const first = mountHook();
  await act(() => first.result.current.prepare());
  const original = first.result.current.reference;
  expect(original?.prepared).toBe(false);
  expect(first.result.current.notice).not.toContain("PRIVATE");
  expect(first.result.current.receipt).toBeNull();
  first.unmount();
  const next = mountHook();
  await act(() => next.result.current.recover());
  expect(controls.prepare).toHaveBeenCalledTimes(1);
  expect(controls.recover).toHaveBeenCalledWith(
    { ...scope, validationId: original!.validation_id },
    original!.preparation,
    expect.any(AbortSignal),
  );
  expect(next.result.current.receipt?.id).toBe(original!.validation_id);
  expect(next.result.current.reference?.prepared).toBe(true);
  expect(next.result.current.progress?.processed_row_count).toBe(0);
  const saved = sessionStorage.getItem(sessionStorage.key(0)!)!;
  expect(saved).not.toContain("a".repeat(64));
  expect(saved).not.toContain("b".repeat(64));
});

it("retains a lost chunk, recovers it by GET and resumes at the owner's offset", async () => {
  let processed = 0;
  controls.progress.mockImplementation(async (current) =>
    progress(current.validationId, processed),
  );
  controls.chunk.mockImplementationOnce(async () => {
    const saved = JSON.parse(sessionStorage.getItem(sessionStorage.key(0)!)!);
    expect(saved.chunk.expected_offset).toBe(0);
    processed = 100;
    throw new Error("PRIVATE lost chunk reply");
  });
  const first = mountHook();
  await act(() => first.result.current.prepare());
  await act(() => first.result.current.process());
  const pending = first.result.current.reference!;
  expect(pending.chunk).not.toBeNull();
  await act(() => first.result.current.process());
  expect(controls.chunk).toHaveBeenCalledTimes(1);
  first.unmount();
  const next = mountHook();
  controls.recoverChunk.mockResolvedValue({ next_offset: 100 });
  await act(() => next.result.current.recover());
  expect(controls.recoverChunk).toHaveBeenCalledWith(
    { ...scope, validationId: pending.validation_id },
    pending.chunk,
    expect.any(AbortSignal),
  );
  expect(next.result.current.reference?.chunk).toBeNull();
  expect(next.result.current.progress?.processed_row_count).toBe(100);
  controls.chunk.mockImplementationOnce(async (_current, _id, input) => {
    expect(input.expected_offset).toBe(100);
    processed = 101;
    return { next_offset: 101 };
  });
  await act(() => next.result.current.process());
  expect(next.result.current.progress?.state).toBe("review_required");
  expect(next.result.current.loaded).toBe(true);
  expect(controls.chunk).toHaveBeenCalledTimes(2);
  expect(controls.prepare).toHaveBeenCalledTimes(1);
});

it("does not write when retaining the original reference fails", async () => {
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new Error("storage unavailable");
  });
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  expect(controls.prepare).not.toHaveBeenCalled();
  expect(controls.chunk).not.toHaveBeenCalled();
});
it("refuses malformed retained state without requests", async () => {
  const first = mountHook();
  await act(() => first.result.current.prepare());
  const key = sessionStorage.key(0)!;
  first.unmount();
  sessionStorage.setItem(key, "{bad");
  const next = mountHook();
  const before = controls.head.mock.calls.length;
  await act(() => next.result.current.prepare());
  await act(() => next.result.current.recover());
  expect(next.result.current.blocked).toBe(true);
  expect(controls.head).toHaveBeenCalledTimes(before);
});
it("adopts the owner's latest receipt instead of guessing zero and creating a replacement", async () => {
  const found = receipt("0199e000-0000-7000-8000-000000000007");
  controls.head.mockResolvedValue({ version: found.version, validation: found });
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  expect(controls.prepare).not.toHaveBeenCalled();
  expect(hook.result.current.receipt?.id).toBe(found.id);
});
it("hides retained state and refuses requests after an unmounted account binding changes", async () => {
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  const before = controls.head.mock.calls.length;
  hook.rerender({ current: { ...scope, subject: "TEST-other" } });
  expect(hook.result.current.receipt).toBeNull();
  expect(hook.result.current.reference).toBeNull();
  await act(() => hook.result.current.prepare());
  await act(() => hook.result.current.recover());
  expect(controls.head).toHaveBeenCalledTimes(before);
});
it("refuses a late acknowledgement after a transition starts and ends", async () => {
  const { beginTenantTransition, cancelTenantTransition } = await import("@helivanta/api");
  controls.prepare.mockImplementationOnce(async (current) => {
    beginTenantTransition();
    cancelTenantTransition();
    return receipt(current.validationId);
  });
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  expect(hook.result.current.receipt).toBeNull();
  expect(controls.recover).not.toHaveBeenCalled();
  expect(hook.result.current.reference?.prepared).toBe(false);
});

it("retries only the retained preparation after a confirmed missing response", async () => {
  controls.prepare.mockRejectedValueOnce(new Error("reply lost"));
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  const original = hook.result.current.reference!;
  controls.retry.mockResolvedValue(receipt(original.validation_id));
  controls.recover.mockRejectedValueOnce(new ApiError("not_found", "TEST original not found", 404));
  await act(() => hook.result.current.retryOriginal());
  expect(controls.retry).toHaveBeenCalledWith(
    { ...scope, validationId: original.validation_id },
    original.preparation,
    expect.any(AbortSignal),
  );
  expect(controls.prepare).toHaveBeenCalledTimes(1);
  expect(hook.result.current.reference?.prepared).toBe(true);
});
it("keeps an acknowledged chunk unresolved when progress does not confirm it", async () => {
  controls.chunk.mockResolvedValue({ next_offset: 100 });
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  await act(() => hook.result.current.process());
  expect(hook.result.current.reference?.chunk?.expected_offset).toBe(0);
  expect(controls.chunk).toHaveBeenCalledTimes(1);
});
it("does not process an invalidated source", async () => {
  controls.progress.mockImplementation(async (current) => ({
    ...progress(current.validationId),
    state: "source_changed",
  }));
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  await act(() => hook.result.current.process());
  expect(controls.chunk).not.toHaveBeenCalled();
});
it("refuses a chunk write if another stored reference replaced this tab's reference", async () => {
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  const key = sessionStorage.key(0)!;
  sessionStorage.setItem(key, "TEST replacement");
  await act(() => hook.result.current.process());
  expect(controls.chunk).not.toHaveBeenCalled();
  expect(sessionStorage.getItem(key)).toBe("TEST replacement");
});
it("does not overlap writes during repeated actions", async () => {
  let finish!: (value: ReturnType<typeof receipt>) => void;
  controls.prepare.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const hook = mountHook();
  let pending!: Promise<void>;
  await act(async () => {
    pending = hook.result.current.prepare();
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
  await act(() => hook.result.current.prepare());
  expect(controls.prepare).toHaveBeenCalledTimes(1);
  await act(async () => {
    finish(receipt(hook.result.current.reference!.validation_id));
    await pending;
  });
});
it("stops waiting without abandoning the uncertain chunk", async () => {
  let finish!: (value: { next_offset: number }) => void;
  controls.chunk.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  let pending!: Promise<void>;
  await act(async () => {
    pending = hook.result.current.process();
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
  const original = hook.result.current.reference?.chunk;
  await act(async () => {
    hook.result.current.pause();
    finish({ next_offset: 100 });
    await pending;
  });
  expect(hook.result.current.reference?.chunk).toEqual(original);
  expect(hook.result.current.progress?.processed_row_count).toBe(0);
});

it("retains a definite preparation refusal until absence and current access are verified", async () => {
  controls.prepare.mockRejectedValueOnce(
    new ApiError("catalogue_import_conflict", "PRIVATE conflict", 409),
  );
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  const original = hook.result.current.reference!;
  expect(original.refused).toBe("preparation");
  controls.recover.mockRejectedValueOnce(new ApiError("not_found", "TEST missing", 404));
  let reset = false;
  await act(async () => {
    reset = await hook.result.current.resetRefused();
  });
  expect(reset).toBe(true);
  expect(hook.result.current.reference).toBeNull();
  await act(() => hook.result.current.prepare());
  expect(hook.result.current.receipt?.id).not.toBe(original.validation_id);
});
it("does not discard uncertain work or a refusal whose access cannot be reconfirmed", async () => {
  controls.prepare.mockRejectedValueOnce(new Error("uncertain"));
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  const original = hook.result.current.reference;
  await act(() => hook.result.current.resetRefused());
  expect(hook.result.current.reference).toEqual(original);
  hook.unmount();
  sessionStorage.clear();
  controls.prepare.mockRejectedValueOnce(
    new ApiError("catalogue_import_conflict", "TEST refused", 409),
  );
  const refused = mountHook();
  await act(() => refused.result.current.prepare());
  const held = refused.result.current.reference;
  controls.recover.mockRejectedValueOnce(new ApiError("not_found", "TEST missing", 404));
  controls.head.mockRejectedValueOnce(new ApiError("forbidden", "TEST access withdrawn", 403));
  await act(() => refused.result.current.resetRefused());
  expect(refused.result.current.reference).toEqual(held);
});
it("reconciles a refused stale offset before continuing at the winning offset", async () => {
  let processed = 0;
  controls.progress.mockImplementation(async (current) =>
    progress(current.validationId, processed),
  );
  controls.chunk.mockImplementationOnce(async () => {
    processed = 100;
    throw new ApiError("catalogue_import_conflict", "TEST another chunk won", 409);
  });
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  await act(() => hook.result.current.process());
  expect(hook.result.current.reference?.refused).toBe("chunk");
  controls.recoverChunk.mockRejectedValueOnce(
    new ApiError("not_found", "TEST original absent", 404),
  );
  await act(() => hook.result.current.resetRefused());
  expect(hook.result.current.reference?.chunk).toBeNull();
  expect(hook.result.current.progress?.processed_row_count).toBe(100);
  controls.chunk.mockImplementationOnce(async (_scope, _id, input) => {
    expect(input.expected_offset).toBe(100);
    processed = 101;
    return { next_offset: 101 };
  });
  await act(() => hook.result.current.process());
  expect(hook.result.current.progress?.state).toBe("review_required");
});

it.each([401, 403, 409, 503])(
  "does not replay when original status returns %i instead of absence",
  async (status) => {
    controls.prepare.mockRejectedValueOnce(new Error("unknown outcome"));
    const hook = mountHook();
    await act(() => hook.result.current.prepare());
    const original = hook.result.current.reference;
    controls.recover.mockRejectedValueOnce(new ApiError("TEST refusal", "PRIVATE refusal", status));
    await act(() => hook.result.current.retryOriginal());
    expect(controls.retry).not.toHaveBeenCalled();
    expect(controls.retryChunk).not.toHaveBeenCalled();
    expect(hook.result.current.reference).toEqual(original);
  },
);
it("keeps its pending preparation if confirmation cannot be retained after acceptance", async () => {
  const originalSet = Storage.prototype.setItem;
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(function (this: Storage, key, value) {
    if (JSON.parse(value).prepared) throw new Error("storage full");
    return originalSet.call(this, key, value);
  });
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  expect(controls.prepare).toHaveBeenCalledTimes(1);
  expect(hook.result.current.reference?.prepared).toBe(false);
  expect(hook.result.current.receipt).toBeNull();
});

it("does not lock an idle controller when a stale stop action arrives", async () => {
  const hook = mountHook();
  await act(async () => hook.result.current.pause());
  await act(() => hook.result.current.prepare());
  expect(controls.prepare).toHaveBeenCalledTimes(1);
});

it("starts an explicit recheck from a fresh owner version after source invalidation", async () => {
  const original = receipt("0199e000-0000-7000-8000-000000000007");
  controls.head.mockResolvedValue({ version: 1, validation: original });
  controls.progress.mockImplementation(async (current) => ({
    ...progress(current.validationId, 100),
    state: "source_changed",
  }));
  const hook = mountHook();
  await act(() => hook.result.current.prepare());
  controls.prepare.mockImplementationOnce(async (current, input) => {
    expect(input).toEqual({ preview_version: 1, expected_version: 1 });
    return { ...receipt(current.validationId), version: 2, input };
  });
  controls.recover.mockImplementationOnce(async (current, reference) => ({
    ...receipt(current.validationId),
    version: 2,
    input: {
      preview_version: reference.preview_version,
      expected_version: reference.expected_version,
    },
  }));
  controls.progress.mockImplementationOnce(async (current) => progress(current.validationId));
  await act(() => hook.result.current.prepare());
  expect(hook.result.current.receipt?.id).not.toBe(original.id);
  expect(hook.result.current.receipt?.version).toBe(2);
});

it("loads saved status without creating a preparation, including an empty history", async () => {
  const hook = mountHook();
  expect(hook.result.current.loaded).toBe(false);
  await act(() => hook.result.current.load());
  expect(hook.result.current.loaded).toBe(true);
  expect(controls.prepare).not.toHaveBeenCalled();
  expect(sessionStorage.length).toBe(0);
  const found = receipt("0199e000-0000-7000-8000-000000000007");
  controls.head.mockResolvedValue({ version: 1, validation: found });
  await act(() => hook.result.current.load());
  expect(controls.prepare).not.toHaveBeenCalled();
  expect(hook.result.current.receipt?.id).toBe(found.id);
});
