import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { beginTenantTransition, cancelTenantTransition } from "@helivanta/api";
import { useCatalogueMappingSelection } from "./use-catalogue-mapping-selection";

const controls = vi.hoisted(() => ({ head: vi.fn(), apply: vi.fn() }));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  readPharmacyCatalogueMappingHead: controls.head,
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-mapper",
};
const profile = {
  id: "0199e000-0000-7000-8000-000000000004",
  profile_id: "0199e000-0000-7000-8000-000000000005",
  outlet_id: scope.outletId,
  version: 1,
  name: "TEST exact CSV mapping",
  state: "active" as const,
  content_type: "text/csv" as const,
  columns: [{ header: "Code", field: "local_code" }],
  reason: "TEST original headers",
  actor_subject: scope.subject,
  created_at: "2026-12-07T00:00:00Z",
};
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  cancelTenantTransition();
});
function mount(overrides: Partial<Parameters<typeof useCatalogueMappingSelection>[0]> = {}) {
  const client = new QueryClient();
  const options: Parameters<typeof useCatalogueMappingSelection>[0] = {
    scope,
    contentType: "text/csv",
    headers: ["Code", "Label"],
    canApply: true,
    onApply: controls.apply,
    ...overrides,
  };
  const hook = renderHook((value) => useCatalogueMappingSelection(value), {
    initialProps: options,
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
  return { ...hook, options };
}
it("rereads the chosen current revision before applying exact compatible source bindings", async () => {
  controls.head.mockResolvedValue(profile);
  const hook = mount();
  await act(() => hook.result.current.select(profile));
  expect(controls.head).toHaveBeenCalledWith(scope, profile.profile_id, expect.any(AbortSignal));
  expect(controls.apply).toHaveBeenCalledWith(profile);
  expect(hook.result.current.notice).toBeNull();
});
it.each([
  { version: 2 },
  { state: "retired" as const },
  { id: scope.outletId },
  { columns: [{ header: "Label", field: "local_code" }] },
])("refuses a changed current revision", async (change) => {
  controls.head.mockResolvedValue({ ...profile, ...change });
  const hook = mount();
  await act(() => hook.result.current.select(profile));
  expect(controls.apply).not.toHaveBeenCalled();
  expect(hook.result.current.notice).toContain("mapping changed");
});
it.each([
  { columns: [{ header: "Missing", field: "local_code" }] },
  {
    columns: [
      { header: "Label", field: "brand_name" },
      { header: "Code", field: "local_code" },
    ],
  },
])("refuses missing or differently ordered saved headers", async (change) => {
  const selected = { ...profile, ...change };
  controls.head.mockResolvedValue(selected);
  const hook = mount();
  await act(() => hook.result.current.select(selected));
  expect(controls.apply).not.toHaveBeenCalled();
  expect(hook.result.current.notice).toContain("same order");
});
it("does not guess between repeated source headers", async () => {
  controls.head.mockResolvedValue(profile);
  const hook = mount({ headers: ["Code", "Code"] });
  await act(() => hook.result.current.select(profile));
  expect(controls.apply).not.toHaveBeenCalled();
});
it("withdraws a late chosen revision after an account transition", async () => {
  let finish!: (value: unknown) => void;
  controls.head.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const hook = mount();
  let pending!: Promise<void>;
  await act(async () => {
    pending = hook.result.current.select(profile);
  });
  await vi.waitFor(() => expect(controls.head).toHaveBeenCalledTimes(1));
  beginTenantTransition();
  cancelTenantTransition();
  await act(async () => {
    finish(profile);
    await pending;
  });
  expect(controls.apply).not.toHaveBeenCalled();
  expect(hook.result.current.notice).toBeNull();
});
it("does not apply after the current preview locks selection", async () => {
  let finish!: (value: unknown) => void;
  controls.head.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const hook = mount();
  let pending!: Promise<void>;
  await act(async () => {
    pending = hook.result.current.select(profile);
  });
  hook.rerender({ ...hook.options, canApply: false });
  await act(async () => {
    finish(profile);
    await pending;
  });
  expect(controls.apply).not.toHaveBeenCalled();
});
it("does not read while selection is locked or turn unavailability into a chosen profile", async () => {
  const hook = mount({ canApply: false });
  await act(() => hook.result.current.select(profile));
  expect(controls.head).not.toHaveBeenCalled();
  hook.rerender({ ...hook.options, canApply: true });
  controls.head.mockRejectedValue(new Error("TEST private upstream failure"));
  await act(() => hook.result.current.select(profile));
  expect(controls.apply).not.toHaveBeenCalled();
  expect(hook.result.current.notice).not.toContain("TEST private");
});
