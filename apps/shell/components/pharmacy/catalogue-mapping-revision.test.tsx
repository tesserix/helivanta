import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { NavigationGuardProvider } from "@helivanta/ui";
import { afterEach, expect, it, vi } from "vitest";
import { CatalogueMappingRevision } from "./catalogue-mapping-revision";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
const controls = vi.hoisted(() => ({
  head: vi.fn(),
  save: vi.fn(),
  recover: vi.fn(),
  reset: vi.fn(),
  enabled: true,
  allowed: true,
  pending: false,
  refused: false,
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-editor",
};
const profile = {
  id: "0199e000-0000-7000-8000-000000000004",
  profile_id: "0199e000-0000-7000-8000-000000000005",
  outlet_id: scope.outletId,
  version: 3,
  name: "TEST original layout",
  state: "active" as const,
  content_type: "text/csv" as const,
  columns: [{ header: "Code", field: "local_code" }],
  reason: "TEST original reason",
  actor_subject: scope.subject,
  created_at: "2026-12-07T00:00:00Z",
};
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  usePermissions: () => ({
    isLoading: false,
    tenantId: scope.tenantId,
    subject: scope.subject,
    can: () => controls.allowed,
  }),
  useReleaseCapabilities: () => ({
    isLoading: false,
    isTransitioning: false,
    error: null,
    available: () => controls.enabled,
  }),
  readPharmacyCatalogueMappingHead: controls.head,
}));
vi.mock("./use-catalogue-mapping-save", () => ({
  useCatalogueMappingSave: () => ({
    saveRevision: controls.save,
    recover: controls.recover,
    resetRefused: controls.reset,
    reference: controls.pending ? { expected_version: 2 } : null,
    refused: controls.refused,
    receipt: null,
    notice: null,
    blocked: false,
    busy: false,
  }),
}));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  controls.enabled = true;
  controls.allowed = true;
  controls.pending = false;
  controls.refused = false;
});
function mount() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <NavigationGuardProvider>
        <CatalogueMappingRevision scope={scope} profileId={profile.profile_id} onClose={vi.fn()} />
      </NavigationGuardProvider>
    </QueryClientProvider>,
  );
}
it("rereads the current profile and explicitly records a renamed retired revision", async () => {
  controls.head.mockResolvedValue(profile);
  mount();
  const user = userEvent.setup();
  expect(await screen.findByRole("heading", { name: "Revise reusable mapping" })).toHaveFocus();
  expect(controls.head).toHaveBeenCalledWith(scope, profile.profile_id, expect.any(AbortSignal));
  expect(controls.save).not.toHaveBeenCalled();
  await user.clear(screen.getByLabelText("Mapping name", { exact: true }));
  await user.type(screen.getByLabelText("Mapping name", { exact: true }), "TEST renamed layout");
  await user.click(screen.getByRole("combobox", { name: "Mapping state" }));
  await user.click(screen.getByRole("option", { name: "Retired" }));
  await user.type(
    screen.getByLabelText("Reason for revision", { exact: true }),
    "TEST replaced legacy layout",
  );
  await user.click(screen.getByRole("button", { name: "Save mapping revision" }));
  await waitFor(() =>
    expect(controls.save).toHaveBeenCalledWith({
      expected_version: 3,
      name: "TEST renamed layout",
      state: "retired",
      content_type: "text/csv",
      columns: profile.columns,
      reason: "TEST replaced legacy layout",
    }),
  );
});
it("edits ordered headers while refusing duplicate target bindings", async () => {
  controls.head.mockResolvedValue(profile);
  mount();
  const user = userEvent.setup();
  await user.clear(await screen.findByLabelText("Header 1"));
  await user.type(screen.getByLabelText("Header 1"), "New code");
  await user.type(screen.getByLabelText("Reason for revision"), "TEST deliberate field changes");
  await user.click(screen.getByRole("button", { name: "Add mapping binding" }));
  await user.type(screen.getByLabelText("Header 2"), "Other code");
  await user.click(screen.getByRole("combobox", { name: "Target 2" }));
  await user.click(screen.getByRole("option", { name: "Local code" }));
  await user.click(screen.getByRole("button", { name: "Save mapping revision" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Local code is required and targets must be unique",
  );
  expect(controls.save).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Remove binding 2" }));
  await user.click(screen.getByRole("button", { name: "Save mapping revision" }));
  await waitFor(() =>
    expect(controls.save).toHaveBeenCalledWith(
      expect.objectContaining({ columns: [{ header: "New code", field: "local_code" }] }),
    ),
  );
});
it("retains an unknown original and offers exact recovery without an automatic write", async () => {
  controls.pending = true;
  controls.head.mockResolvedValue(profile);
  mount();
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Check original mapping revision" }));
  expect(controls.recover).toHaveBeenCalledTimes(1);
  expect(controls.save).not.toHaveBeenCalled();
  expect(screen.getByRole("button", { name: "Replay original mapping revision" })).toBeVisible();
});
it("does not invent an editable profile when its current read is unavailable", async () => {
  controls.head.mockRejectedValue(new Error("TEST private upstream"));
  mount();
  expect(
    await screen.findByText("The current mapping could not be read. Refresh before revising it."),
  ).toBeVisible();
  expect(screen.queryByLabelText("Mapping name")).not.toBeInTheDocument();
  expect(document.body.textContent).not.toContain("TEST private upstream");
});
it("refreshes the current head before resetting a definitively refused revision", async () => {
  controls.pending = true;
  controls.refused = true;
  controls.head
    .mockResolvedValueOnce(profile)
    .mockResolvedValue({ ...profile, version: 4, name: "TEST current head" });
  controls.reset.mockResolvedValue(true);
  mount();
  await userEvent.click(
    await screen.findByRole("button", { name: "Refresh and reset refused revision" }),
  );
  await waitFor(() => expect(controls.reset).toHaveBeenCalledTimes(1));
  expect(controls.head).toHaveBeenCalledTimes(2);
  expect(screen.getByLabelText("Mapping name", { exact: true })).toHaveValue("TEST current head");
  expect(controls.save).not.toHaveBeenCalled();
});
it("retains a refused reference when the required current head refresh fails", async () => {
  controls.pending = true;
  controls.refused = true;
  controls.head
    .mockResolvedValueOnce(profile)
    .mockRejectedValue(new Error("TEST private current head failure"));
  mount();
  await userEvent.click(
    await screen.findByRole("button", { name: "Refresh and reset refused revision" }),
  );
  expect(
    await screen.findByText(
      "The current mapping could not be refreshed. The original reference is retained.",
    ),
  ).toBeVisible();
  expect(controls.reset).not.toHaveBeenCalled();
  expect(controls.save).not.toHaveBeenCalled();
});
it.each(["permission", "release"])("does not read or edit without %s", (kind) => {
  if (kind === "permission") controls.allowed = false;
  else controls.enabled = false;
  mount();
  expect(controls.head).not.toHaveBeenCalled();
  expect(
    screen.queryByRole("heading", { name: "Revise reusable mapping" }),
  ).not.toBeInTheDocument();
});
