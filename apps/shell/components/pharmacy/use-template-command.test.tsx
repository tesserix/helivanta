import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  ApiError,
  createPharmacyTemplateRecovery,
  recordPharmacyTemplateRevision,
  recoverPharmacyTemplateCommand,
} from "@helivanta/api";
import { templateCommandKey, useTemplateCommand } from "./use-template-command";
vi.mock("@helivanta/api", async () => {
  const sdk = await import("../../../../packages/api/src/pharmacy-templates");
  const { ApiError } = await import("../../../../packages/api/src/client");
  return {
    ...sdk,
    ApiError,
    newPharmacyId: () => "0199e000-0000-7000-8000-000000000006",
    recordPharmacyTemplateRevision: vi.fn(),
    recoverPharmacyTemplateCommand: vi.fn(),
  };
});
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-editor",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
};
const template = "0199e000-0000-7000-8000-000000000004";
const input = () => ({
  expected_version: 0,
  name: "TEST private kit",
  state: "active" as const,
  surgery_kit: true,
  effective_from: "2099-01-01",
  reason: "TEST private reason",
  lines: [
    {
      kind: "product" as const,
      product_id: "0199e000-0000-7000-8000-000000000005",
      product_version: 1,
      quantity_units: 2,
      unit_of_issue: "piece",
    },
  ],
});
const onVerified = vi.fn();
const setup = (canWrite = true) =>
  renderHook(({ allowed }) => useTemplateCommand({ scope, canWrite: allowed, onVerified }), {
    initialProps: { allowed: canWrite },
  });
beforeEach(() => sessionStorage.clear());
afterEach(() => {
  vi.restoreAllMocks();
  vi.resetAllMocks();
});
it("retains only the scoped reference before writing and prevents double submit", async () => {
  vi.mocked(recordPharmacyTemplateRevision).mockImplementation(async () => {
    const retained = JSON.parse(sessionStorage.getItem(templateCommandKey(scope))!);
    expect(Object.keys(retained).sort()).toEqual([
      "command_id",
      "expected_version",
      "intent_hash",
      "template_id",
    ]);
    expect(JSON.stringify(retained)).not.toContain("TEST private");
    return new Promise(() => {});
  });
  const { result } = setup();
  await act(async () => {
    void result.current.submit(template, input());
    void result.current.submit(template, input());
  });
  await waitFor(() => expect(recordPharmacyTemplateRevision).toHaveBeenCalledTimes(1));
  expect(result.current.busy).toBe(true);
});
it("keeps an uncertain original, checks it and retries only the frozen exact input", async () => {
  vi.mocked(recordPharmacyTemplateRevision).mockRejectedValue(new Error("TEST lost response"));
  vi.mocked(recoverPharmacyTemplateCommand).mockRejectedValue(
    new ApiError("not_found", "TEST missing", 404),
  );
  const { result } = setup();
  const draft = input();
  await act(async () => result.current.submit(template, draft));
  draft.name = "TEST mutated later";
  await act(async () => result.current.check());
  expect(result.current.missing).toBe(true);
  await act(async () => result.current.retryExact());
  const calls = vi.mocked(recordPharmacyTemplateRevision).mock.calls;
  expect(calls).toHaveLength(2);
  expect(calls[1]!.slice(0, 4)).toEqual(calls[0]!.slice(0, 4));
  expect(calls[1]![3].name).toBe("TEST private kit");
  expect(onVerified).not.toHaveBeenCalled();
  expect(sessionStorage.getItem(templateCommandKey(scope))).not.toBeNull();
});
it("requires original intent re-entry after reload and refuses changed targets or hashes", async () => {
  const retained = await createPharmacyTemplateRecovery(
    template,
    "0199e000-0000-7000-8000-000000000006",
    input(),
  );
  sessionStorage.setItem(templateCommandKey(scope), JSON.stringify(retained));
  vi.mocked(recoverPharmacyTemplateCommand).mockRejectedValue(
    new ApiError("not_found", "TEST missing", 404),
  );
  const { result } = setup();
  await act(async () => result.current.submit(template, input()));
  expect(recordPharmacyTemplateRevision).not.toHaveBeenCalled();
  await act(async () => result.current.check());
  await act(async () => result.current.submit(template, { ...input(), name: "TEST changed" }));
  await act(async () => result.current.submit(scope.outletId, input()));
  expect(recordPharmacyTemplateRevision).not.toHaveBeenCalled();
  vi.mocked(recordPharmacyTemplateRevision).mockRejectedValue(new Error("TEST uncertain"));
  await act(async () => result.current.submit(template, input()));
  expect(vi.mocked(recordPharmacyTemplateRevision).mock.calls[0]![2]).toBe(retained.command_id);
});
it("clears the reference only after verification and notifies the current workspace", async () => {
  vi.mocked(recordPharmacyTemplateRevision).mockResolvedValue({} as never);
  const { result } = setup();
  await act(async () => result.current.submit(template, input()));
  expect(sessionStorage.getItem(templateCommandKey(scope))).toBeNull();
  expect(result.current.reference).toBeNull();
  expect(onVerified).toHaveBeenCalledTimes(1);
});
it("blocks corrupt or unavailable storage before sending", async () => {
  sessionStorage.setItem(templateCommandKey(scope), '{"private_draft":"TEST"}');
  const corrupted = setup();
  await act(async () => corrupted.result.current.submit(template, input()));
  expect(corrupted.result.current.storageError).toBeTruthy();
  corrupted.unmount();
  sessionStorage.clear();
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new Error("TEST storage blocked");
  });
  const unavailable = setup();
  await act(async () => unavailable.result.current.submit(template, input()));
  expect(recordPharmacyTemplateRevision).not.toHaveBeenCalled();
  expect(unavailable.result.current.notice).toMatch(/storage/i);
});
it("does not erase a reference or notify a new workspace after unmount", async () => {
  let complete!: (value: never) => void;
  vi.mocked(recordPharmacyTemplateRevision).mockImplementation(
    () =>
      new Promise((resolve) => {
        complete = resolve;
      }),
  );
  const { result, unmount } = setup();
  await act(async () => {
    void result.current.submit(template, input());
  });
  await waitFor(() => expect(recordPharmacyTemplateRevision).toHaveBeenCalledTimes(1));
  unmount();
  await act(async () => complete({} as never));
  expect(onVerified).not.toHaveBeenCalled();
  expect(sessionStorage.getItem(templateCommandKey(scope))).not.toBeNull();
});
it("blocks writes after permission loss and normalizes only scope UUIDs in storage keys", async () => {
  const { result, rerender } = setup();
  rerender({ allowed: false });
  await act(async () => result.current.submit(template, input()));
  expect(recordPharmacyTemplateRevision).not.toHaveBeenCalled();
  expect(templateCommandKey({ ...scope, pharmacyId: scope.pharmacyId.toUpperCase() })).toBe(
    templateCommandKey(scope),
  );
  expect(templateCommandKey({ ...scope, subject: "TEST-other" })).not.toBe(
    templateCommandKey(scope),
  );
  expect(templateCommandKey({ ...scope, outletId: template })).not.toBe(templateCommandKey(scope));
});
it("allows explicit release only after a definitive first refusal, never after an uncertain attempt", async () => {
  vi.mocked(recordPharmacyTemplateRevision).mockRejectedValue(
    new ApiError("conflict", "TEST stale source", 409),
  );
  const first = setup();
  await act(async () => first.result.current.submit(template, input()));
  expect(first.result.current.refused).toBe(true);
  act(() => first.result.current.dismissRefused());
  expect(sessionStorage.getItem(templateCommandKey(scope))).toBeNull();
  first.unmount();
  vi.mocked(recordPharmacyTemplateRevision).mockRejectedValueOnce(new Error("TEST unknown"));
  vi.mocked(recoverPharmacyTemplateCommand).mockRejectedValue(
    new ApiError("not_found", "TEST missing", 404),
  );
  const uncertain = setup();
  await act(async () => uncertain.result.current.submit(template, input()));
  await act(async () => uncertain.result.current.check());
  await act(async () => uncertain.result.current.retryExact());
  expect(uncertain.result.current.refused).toBe(false);
  act(() => uncertain.result.current.dismissRefused());
  expect(sessionStorage.getItem(templateCommandKey(scope))).not.toBeNull();
});
