import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { webcrypto } from "node:crypto";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useCatalogueMappingSave } from "./use-catalogue-mapping-save";
import { ApiError, beginTenantTransition, cancelTenantTransition } from "@helivanta/api";

const controls = vi.hoisted(() => ({ record: vi.fn(), recover: vi.fn() }));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  recordPharmacyCatalogueMapping: controls.record,
  recoverPharmacyCatalogueMapping: controls.recover,
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-mapper",
};
const input = {
  expected_version: 0,
  name: "TEST private mapping",
  state: "active" as const,
  content_type: "text/csv" as const,
  columns: [{ header: "TEST private code", field: "local_code" }],
  reason: "TEST private reason",
};
const receipt = { id: "TEST verified original" };
function mountHook(profile?: string) {
  const client = new QueryClient();
  return renderHook(() => useCatalogueMappingSave(scope, profile), {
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
it("retains and recovers an uncertain revision at its original profile and expected version", async () => {
  const profile = "0199e000-0000-7000-8000-000000000099";
  const revised = { ...input, expected_version: 3, state: "retired" as const };
  controls.record.mockRejectedValueOnce(new Error("TEST uncertain retirement"));
  const first = mountHook(profile);
  await act(() => first.result.current.saveRevision(revised));
  const original = first.result.current.reference!;
  expect(original.profile_id).toBe(profile);
  expect(original.expected_version).toBe(3);
  await act(() => first.result.current.saveRevision({ ...revised, expected_version: 4 }));
  expect(controls.record).toHaveBeenCalledTimes(1);
  await act(() => first.result.current.saveNew(input));
  expect(controls.record).toHaveBeenCalledTimes(1);
  first.unmount();
  const next = mountHook(profile);
  expect(next.result.current.reference).toEqual(original);
  await act(() => next.result.current.saveRevision(revised));
  expect(controls.record).toHaveBeenLastCalledWith(
    scope,
    profile,
    original.revision_id,
    revised,
    expect.any(AbortSignal),
  );
  expect(next.result.current.receipt).toEqual(receipt);
  expect(sessionStorage.length).toBe(0);
});
it("keeps pending revisions isolated between profiles and from new mappings", async () => {
  const profile = "0199e000-0000-7000-8000-000000000099";
  controls.record.mockRejectedValueOnce(new Error("TEST uncertain retirement"));
  const first = mountHook(profile);
  await act(() => first.result.current.saveRevision({ ...input, expected_version: 1 }));
  const original = first.result.current.reference;
  const other = mountHook(scope.outletId);
  const create = mountHook();
  expect(other.result.current.reference).toBeNull();
  expect(create.result.current.reference).toBeNull();
  await act(() => create.result.current.saveRevision({ ...input, expected_version: 1 }));
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(first.result.current.reference).toEqual(original);
});
it.each([409, 404, 503])(
  "resets only an explicitly refused mapping revision, not an uncertain %s",
  async (status) => {
    const profile = "0199e000-0000-7000-8000-000000000099";
    controls.record.mockRejectedValueOnce(
      new ApiError("catalogue_mapping_conflict", "TEST", status),
    );
    const hook = mountHook(profile);
    await act(() => hook.result.current.saveRevision({ ...input, expected_version: 1 }));
    expect(hook.result.current.refused).toBe(status === 409);
    let reset = false;
    await act(async () => {
      reset = await hook.result.current.resetRefused();
    });
    expect(reset).toBe(status === 409);
    expect(hook.result.current.reference === null).toBe(status === 409);
  },
);
it("does not clear a replaced refused revision reference", async () => {
  controls.record.mockRejectedValueOnce(new ApiError("catalogue_mapping_conflict", "TEST", 409));
  const hook = mountHook(scope.outletId);
  await act(() => hook.result.current.saveRevision({ ...input, expected_version: 1 }));
  sessionStorage.setItem(sessionStorage.key(0)!, "TEST replaced pointer");
  let reset = true;
  await act(async () => {
    reset = await hook.result.current.resetRefused();
  });
  expect(reset).toBe(false);
  expect(hook.result.current.reference).not.toBeNull();
  expect(sessionStorage.getItem(sessionStorage.key(0)!)).toBe("TEST replaced pointer");
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  vi.unstubAllGlobals();
  sessionStorage.clear();
  cancelTenantTransition();
});
it("retains only opaque intent before sending and recovers a lost save after remount", async () => {
  controls.record.mockImplementationOnce(async () => {
    expect(sessionStorage.length).toBe(1);
    const stored = sessionStorage.getItem(sessionStorage.key(0)!)!;
    for (const value of [input.name, input.reason, input.columns[0]!.header])
      expect(stored).not.toContain(value);
    throw new Error("TEST private lost response");
  });
  const first = mountHook();
  await act(() => first.result.current.saveNew(input));
  const original = first.result.current.reference;
  expect(original).not.toBeNull();
  expect(first.result.current.receipt).toBeNull();
  expect(first.result.current.notice).not.toContain("TEST private");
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
it("replays only the exact retained input and original identities", async () => {
  controls.record.mockRejectedValueOnce(new Error("TEST uncertain"));
  const hook = mountHook();
  await act(() => hook.result.current.saveNew(input));
  const original = hook.result.current.reference!;
  await act(() => hook.result.current.saveNew({ ...input, reason: "TEST changed reason" }));
  expect(controls.record).toHaveBeenCalledTimes(1);
  await act(() => hook.result.current.saveNew(input));
  expect(controls.record).toHaveBeenCalledTimes(2);
  expect(controls.record).toHaveBeenLastCalledWith(
    scope,
    original.profile_id,
    original.revision_id,
    input,
    expect.any(AbortSignal),
  );
  expect(hook.result.current.receipt).toEqual(receipt);
});
it("blocks unreadable or poisoned references without a command or recovery request", async () => {
  controls.record.mockRejectedValueOnce(new Error("TEST uncertain"));
  const first = mountHook();
  await act(() => first.result.current.saveNew(input));
  first.unmount();
  sessionStorage.setItem(sessionStorage.key(0)!, '{"PRIVATE":"unexpected"}');
  const next = mountHook();
  expect(next.result.current.blocked).toBe(true);
  await act(() => next.result.current.saveNew(input));
  await act(() => next.result.current.recover());
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(controls.recover).not.toHaveBeenCalled();
});
it("does not clear a replaced reference or publish its older receipt", async () => {
  controls.recover.mockImplementationOnce(async () => {
    sessionStorage.setItem(sessionStorage.key(0)!, "TEST replacement marker");
    return receipt;
  });
  const hook = mountHook();
  await act(() => hook.result.current.saveNew(input));
  expect(hook.result.current.receipt).toBeNull();
  expect(hook.result.current.reference).not.toBeNull();
  expect(sessionStorage.getItem(sessionStorage.key(0)!)).toBe("TEST replacement marker");
});
it("ignores a late confirmation after an account transition and retains its original pointer", async () => {
  let finish!: (value: unknown) => void;
  controls.recover.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const hook = mountHook();
  let pending!: Promise<void>;
  await act(async () => {
    pending = hook.result.current.saveNew(input);
  });
  await vi.waitFor(() => expect(controls.recover).toHaveBeenCalledTimes(1));
  beginTenantTransition();
  await act(async () => {
    finish(receipt);
    await pending;
  });
  expect(hook.result.current.receipt).toBeNull();
  expect(hook.result.current.reference).not.toBeNull();
  expect(sessionStorage.length).toBe(1);
});
it("does not duplicate a completed save through a stale handler closure", async () => {
  const hook = mountHook();
  const save = hook.result.current.saveNew;
  await act(async () => {
    await save(input);
    await save(input);
  });
  expect(controls.record).toHaveBeenCalledTimes(1);
  expect(sessionStorage.length).toBe(0);
});
