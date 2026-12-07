import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError, type PharmacyCatalogueSelectionScope } from "@helivanta/api";
import { useCatalogueSelectionCommand } from "./use-catalogue-selection-command";

const api = vi.hoisted(() => ({
  record: vi.fn(),
  retry: vi.fn(),
  recover: vi.fn(),
  head: vi.fn(),
  source: vi.fn(),
  transition: undefined as (() => void) | undefined,
}));
vi.mock("@helivanta/api", async (load) => ({
  ...(await load<typeof import("@helivanta/api")>()),
  recordPharmacyCatalogueSelection: api.record,
  retryPharmacyCatalogueSelection: api.retry,
  recoverPharmacyCatalogueSelection: api.recover,
  readPharmacyCatalogueLatestPreview: api.head,
  readPharmacyCatalogueSource: api.source,
  onTenantTransition: vi.fn((listener: () => void) => {
    api.transition = listener;
    return () => {
      api.transition = undefined;
    };
  }),
}));

const scope: PharmacyCatalogueSelectionScope = {
  tenantId: "00000000-0000-4000-8000-000000000001",
  subject: "TEST-maker",
  pharmacyId: "01900000-0000-7000-8000-000000000001",
  outletId: "01900000-0000-7000-8000-000000000002",
  batchId: "01900000-0000-7000-8000-000000000003",
  previewId: "01900000-0000-7000-8000-000000000004",
  rowId: "01900000-0000-7000-8000-000000000005",
};
const version = "01900000-0000-7000-8000-000000000006";
const formulation = "01900000-0000-7000-8000-000000000007";
const preview = {
  id: scope.previewId,
  batch_id: scope.batchId,
  file_id: "01900000-0000-7000-8000-000000000008",
  actor_subject: scope.subject,
  source_version: 4,
  preview_version: 1,
  source_sha256: "a".repeat(64),
};
const input = {
  preview_version: 1,
  expected_version: 0,
  version_id: version,
  formulation_version_id: formulation,
  reason: "PRIVATE deliberate reason",
};
const source = {
  id: scope.batchId,
  file_id: preview.file_id,
  sha256: preview.source_sha256,
  source_version: preview.source_version,
  source_status: "available",
};
const receipt = {
  id: "01900000-0000-7000-8000-000000000009",
  state: "proposed",
  version: 1,
  input,
  source: { brand_name: "PRIVATE medicine" },
};

function values() {
  return Array.from({ length: sessionStorage.length }, (_, i) =>
    sessionStorage.getItem(sessionStorage.key(i)!)!,
  );
}
function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

describe("private staged row proposal recovery", () => {
  beforeEach(() => {
    sessionStorage.clear();
    vi.clearAllMocks();
    api.record.mockReset();
    api.retry.mockReset();
    api.recover.mockReset();
    api.head.mockResolvedValue({ preview });
    api.source.mockResolvedValue(source);
    api.record.mockResolvedValue(receipt);
    api.retry.mockResolvedValue(receipt);
    api.recover.mockResolvedValue(receipt);
  });
  afterEach(() => sessionStorage.clear());

  it("durably retains opaque identity before recording, then clears only after verified success", async () => {
    api.record.mockImplementation(async () => {
      expect(sessionStorage.length).toBe(1);
      const retained = JSON.parse(values()[0]);
      expect(Object.keys(retained).sort()).toEqual(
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
      expect(values().join()).not.toContain(input.reason);
      expect(values().join()).not.toContain(receipt.source.brand_name);
      return receipt;
    });
    const hook = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    await act(() => hook.result.current.stage(input));
    expect(api.record).toHaveBeenCalledTimes(1);
    expect(hook.result.current.receipt).toEqual(receipt);
    expect(hook.result.current.reference).toBeNull();
    expect(sessionStorage.length).toBe(0);
  });

  it("refuses any write when opaque reference persistence fails", async () => {
    const set = vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("TEST storage unavailable");
    });
    try {
      const hook = renderHook(() => useCatalogueSelectionCommand(scope, preview));
      await act(() => hook.result.current.stage(input));
      expect(api.record).not.toHaveBeenCalled();
      expect(api.retry).not.toHaveBeenCalled();
      expect(hook.result.current.notice).toMatch(/could not|cannot/i);
    } finally {
      set.mockRestore();
    }
  });

  it("retains an uncertain command across reload without retaining reason or candidate content", async () => {
    api.record.mockRejectedValue(new Error("TEST connection lost"));
    const first = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    await act(() => first.result.current.stage(input));
    const reference = first.result.current.reference;
    expect(reference).not.toBeNull();
    expect(first.result.current.notice).toMatch(/original/i);
    first.unmount();
    api.recover.mockResolvedValue(receipt);
    const second = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    expect(second.result.current.reference).toEqual(reference);
    expect(api.recover).not.toHaveBeenCalled();
    await act(() => second.result.current.recover());
    expect(api.recover.mock.calls[0][1]).toEqual(reference);
    expect(second.result.current.receipt).toEqual(receipt);
    expect(sessionStorage.length).toBe(0);
  });

  it("retries only the same retained command with reason re-entry, even if the source no longer appears", async () => {
    api.record.mockRejectedValue(new Error("TEST unknown outcome"));
    const hook = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    await act(() => hook.result.current.stage(input));
    const reference = hook.result.current.reference;
    api.record.mockClear();
    await act(() => hook.result.current.stage(input));
    expect(api.record).not.toHaveBeenCalled();
    expect(api.retry.mock.calls[0][1]).toEqual(reference);
    expect(api.retry.mock.calls[0][2]).toEqual(input);
    expect(hook.result.current.receipt).toEqual(receipt);
  });

  it("does not erase an uncertain command when current read scope returns404", async () => {
    api.record.mockRejectedValue(new Error("TEST uncertain outcome"));
    const hook = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    await act(() => hook.result.current.stage(input));
    const reference = hook.result.current.reference;
    api.recover.mockRejectedValue(new ApiError("not_found", "TEST current scope unavailable", 404));
    await act(() => hook.result.current.recover());
    expect(hook.result.current.reference).toEqual(reference);
    expect(sessionStorage.length).toBe(1);
    expect(hook.result.current.receipt).toBeUndefined();
  });

  it("requires refreshed source and preview before explicitly resetting a refused version conflict", async () => {
    api.record.mockRejectedValue(
      new ApiError("catalogue_import_conflict", "TEST stale version", 409),
    );
    const first = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    await act(() => first.result.current.stage(input));
    expect(first.result.current.refused).toBe(true);
    const original = first.result.current.reference;
    first.unmount();
    const restored = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    expect(restored.result.current.refused).toBe(true);
    api.head.mockResolvedValue({ preview: { ...preview, preview_version: 2 } });
    await act(() => restored.result.current.resetRefused());
    expect(restored.result.current.reference).toEqual(original);
    api.head.mockResolvedValue({ preview });
    await act(() => restored.result.current.resetRefused());
    expect(api.source).toHaveBeenCalled();
    expect(restored.result.current.reference).toBeNull();
    expect(restored.result.current.refused).toBe(false);
    expect(api.retry).not.toHaveBeenCalled();
  });

  it("keeps successful-but-uncleared evidence held rather than allowing another command", async () => {
    const remove = vi.spyOn(Storage.prototype, "removeItem").mockImplementation(() => {
      throw new Error("TEST clear failure");
    });
    try {
      const hook = renderHook(() => useCatalogueSelectionCommand(scope, preview));
      await act(() => hook.result.current.stage(input));
      expect(hook.result.current.reference).not.toBeNull();
      expect(hook.result.current.receipt).toBeUndefined();
      expect(sessionStorage.length).toBe(1);
    } finally {
      remove.mockRestore();
    }
  });

  it("ignores a late result and retains original recovery across an account transition", async () => {
    const late = deferred<typeof receipt>();
    api.record.mockReturnValue(late.promise);
    const hook = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    let pending!: Promise<void>;
    act(() => {
      pending = hook.result.current.stage(input);
    });
    await waitFor(() => expect(api.record).toHaveBeenCalledTimes(1));
    await act(async () => {
      api.transition?.();
      late.resolve(receipt);
      await pending;
    });
    expect(hook.result.current.receipt).toBeUndefined();
    expect(hook.result.current.reference).not.toBeNull();
    expect(sessionStorage.length).toBe(1);
    expect(api.retry).not.toHaveBeenCalled();
  });

  it("never prepares a command from a different preview or original actor", async () => {
    const hook = renderHook(() =>
      useCatalogueSelectionCommand(scope, { ...preview, actor_subject: "TEST-another-maker" }),
    );
    await act(() => hook.result.current.stage(input));
    expect(hook.result.current.blocked).toBe(true);
    expect(api.record).not.toHaveBeenCalled();
    expect(api.retry).not.toHaveBeenCalled();
    expect(sessionStorage.length).toBe(0);
  });

  it("preserves a changed recovery reference even if the old request later succeeds", async () => {
    const late = deferred<typeof receipt>();
    api.record.mockReturnValue(late.promise);
    const hook = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    let pending!: Promise<void>;
    act(() => {
      pending = hook.result.current.stage(input);
    });
    await waitFor(() => expect(api.record).toHaveBeenCalledTimes(1));
    const key = sessionStorage.key(0)!;
    sessionStorage.setItem(key, "TEST different retained command");
    await act(async () => {
      late.resolve(receipt);
      await pending;
    });
    expect(sessionStorage.getItem(key)).toBe("TEST different retained command");
    expect(hook.result.current.reference).not.toBeNull();
    expect(hook.result.current.receipt).toBeUndefined();
  });

  it("blocks malformed recovery storage after reload without overwriting or sending it", async () => {
    api.record.mockRejectedValue(new Error("TEST unknown result"));
    const first = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    await act(() => first.result.current.stage(input));
    const key = sessionStorage.key(0)!;
    first.unmount();
    const raw = JSON.stringify({
      ...JSON.parse(sessionStorage.getItem(key)!),
      reason: "PRIVATE injected reason",
    });
    sessionStorage.setItem(key, raw);
    api.record.mockClear();
    const second = renderHook(() => useCatalogueSelectionCommand(scope, preview));
    expect(second.result.current.blocked).toBe(true);
    await act(() => second.result.current.stage(input));
    await act(() => second.result.current.recover());
    expect(api.record).not.toHaveBeenCalled();
    expect(api.recover).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(key)).toBe(raw);
  });

  it("keeps the original held command private when a mounted caller changes rows", async () => {
    const late = deferred<typeof receipt>();
    api.record.mockReturnValue(late.promise);
    const hook = renderHook(
      ({ rowId }) => useCatalogueSelectionCommand({ ...scope, rowId }, preview),
      {
        initialProps: { rowId: scope.rowId },
      },
    );
    let pending!: Promise<void>;
    act(() => {
      pending = hook.result.current.stage(input);
    });
    await waitFor(() => expect(api.record).toHaveBeenCalledTimes(1));
    hook.rerender({ rowId: "01900000-0000-7000-8000-000000000099" });
    await act(async () => {
      late.resolve(receipt);
      await pending;
    });
    expect(hook.result.current.blocked).toBe(true);
    expect(hook.result.current.reference).toBeNull();
    expect(hook.result.current.receipt).toBeUndefined();
    expect(sessionStorage.length).toBe(1);
    await act(() => hook.result.current.stage(input));
    expect(api.record).toHaveBeenCalledTimes(1);
    expect(api.retry).not.toHaveBeenCalled();
  });
});
