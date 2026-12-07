import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { NavigationGuardProvider } from "@helivanta/ui";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { CatalogueMappingLibrary } from "./catalogue-mapping-library";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
const controls = vi.hoisted(() => ({
  list: vi.fn(),
  origins: vi.fn(),
  history: vi.fn(),
  head: vi.fn(),
  apply: vi.fn(),
  save: vi.fn(),
  saveScope: vi.fn(),
  enabled: true,
  allowed: true,
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-mapper",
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
  readPharmacyCatalogueMappingHeads: controls.list,
  readPharmacyCatalogueMappingOrigins: controls.origins,
  readPharmacyCatalogueMappingHistory: controls.history,
  readPharmacyCatalogueMappingHead: controls.head,
}));
beforeEach(() => {
  controls.origins.mockResolvedValue({ data: [], page: { has_more: false, next_cursor: null } });
});
vi.mock("./use-catalogue-mapping-save", () => ({
  useCatalogueMappingSave: (current: typeof scope) => {
    controls.saveScope(current);
    return {
      saveNew: controls.save,
      recover: vi.fn(),
      reference: null,
      receipt: null,
      notice: null,
      blocked: false,
      busy: false,
    };
  },
}));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  controls.enabled = true;
  controls.allowed = true;
});
function mount() {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <NavigationGuardProvider>
        <CatalogueMappingLibrary
          scope={scope}
          contentType="text/csv"
          columns={[{ header: "Code", field: "local_code" }]}
          ready
          headers={["Code", "Label"]}
          canApply
          onApply={controls.apply}
        />
      </NavigationGuardProvider>
    </QueryClientProvider>,
  );
}
it("browses and freshly verifies another outlet's mapping without moving the target save form", async () => {
  const origin = "0199e000-0000-7000-8000-000000000099";
  const mapping = {
    id: "0199e000-0000-7000-8000-000000000004",
    profile_id: "0199e000-0000-7000-8000-000000000005",
    outlet_id: origin,
    version: 1,
    name: "TEST origin layout",
    state: "active" as const,
    content_type: "text/csv" as const,
    columns: [{ header: "Code", field: "local_code" }],
    reason: "TEST origin headers",
    actor_subject: scope.subject,
    created_at: "2026-12-07T00:00:00Z",
  };
  controls.origins.mockResolvedValue({
    data: [{ id: origin, pharmacy_id: scope.pharmacyId, code: "TEST-B", name: "TEST branch" }],
    page: { has_more: false, next_cursor: null },
  });
  controls.list.mockImplementation((current) =>
    Promise.resolve({
      data: current.outletId === origin ? [mapping] : [],
      page: { has_more: false, next_cursor: null },
    }),
  );
  controls.head.mockResolvedValue(mapping);
  mount();
  const user = userEvent.setup();
  await user.click(await screen.findByRole("combobox", { name: "Mapping library outlet" }));
  await user.click(await screen.findByRole("option", { name: "TEST branch (TEST-B)" }));
  await user.click(await screen.findByRole("button", { name: "Use mapping TEST origin layout" }));
  await waitFor(() => expect(controls.apply).toHaveBeenCalledWith(mapping));
  expect(controls.head).toHaveBeenCalledWith(
    { ...scope, outletId: origin },
    mapping.profile_id,
    expect.any(AbortSignal),
  );
  expect(screen.getByLabelText("Mapping name", { exact: true })).toBeVisible();
  expect(controls.save).not.toHaveBeenCalled();
  expect(controls.saveScope).toHaveBeenLastCalledWith(scope);
  expect(
    screen.queryByRole("button", { name: "Revise mapping TEST origin layout" }),
  ).not.toBeInTheDocument();
  controls.origins.mockRejectedValue(new Error("TEST private origin failure"));
  await user.click(screen.getByRole("button", { name: "Refresh mapping outlets" }));
  expect(
    await screen.findByText(
      "Mapping outlets could not be read. Refresh before browsing another outlet.",
    ),
  ).toBeVisible();
  expect(
    screen.queryByRole("button", { name: "Use mapping TEST origin layout" }),
  ).not.toBeInTheDocument();
  expect(document.body.textContent).not.toContain("TEST private origin failure");
  await user.click(screen.getByRole("button", { name: "Browse current outlet mappings" }));
  expect(
    await screen.findByText("No reusable mappings have been saved for this outlet."),
  ).toBeVisible();
});
it("saves deliberately named current bindings without staging or applying a profile", async () => {
  controls.list.mockResolvedValue({ data: [], page: { has_more: false, next_cursor: null } });
  mount();
  expect(
    await screen.findByText("No reusable mappings have been saved for this outlet."),
  ).toBeVisible();
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Mapping name", { exact: true }), "TEST CSV layout");
  await user.type(
    screen.getByLabelText("Reason for saving", { exact: true }),
    "TEST reviewed legacy headers",
  );
  await user.click(screen.getByRole("button", { name: "Save new mapping" }));
  expect(controls.save).toHaveBeenCalledWith({
    expected_version: 0,
    name: "TEST CSV layout",
    state: "active",
    content_type: "text/csv",
    columns: [{ header: "Code", field: "local_code" }],
    reason: "TEST reviewed legacy headers",
  });
});
it("rereads a displayed profile before offering its bindings to the source mapper", async () => {
  const mapping = {
    id: "0199e000-0000-7000-8000-000000000004",
    profile_id: "0199e000-0000-7000-8000-000000000005",
    outlet_id: scope.outletId,
    version: 1,
    name: "TEST reusable CSV",
    state: "active" as const,
    content_type: "text/csv" as const,
    columns: [{ header: "Code", field: "local_code" }],
    reason: "TEST original headers",
    actor_subject: scope.subject,
    created_at: "2026-12-07T00:00:00Z",
  };
  controls.list.mockResolvedValue({
    data: [mapping],
    page: { has_more: false, next_cursor: null },
  });
  controls.head.mockResolvedValue(mapping);
  mount();
  await userEvent.click(
    await screen.findByRole("button", { name: "Use mapping TEST reusable CSV" }),
  );
  await waitFor(() => expect(controls.apply).toHaveBeenCalledWith(mapping));
  expect(controls.head).toHaveBeenCalledWith(scope, mapping.profile_id, expect.any(AbortSignal));
  expect(controls.save).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole("button", { name: "Revise mapping TEST reusable CSV" }));
  expect(await screen.findByRole("heading", { name: "Revise reusable mapping" })).toHaveFocus();
  expect(controls.head).toHaveBeenCalledTimes(2);
});
it.each(["permission", "release"])(
  "withdraws the library before reading when %s is unavailable",
  (kind) => {
    if (kind === "permission") controls.allowed = false;
    else controls.enabled = false;
    mount();
    expect(
      screen.queryByRole("region", { name: "Reusable catalogue mappings" }),
    ).not.toBeInTheDocument();
    expect(controls.list).not.toHaveBeenCalled();
    expect(controls.save).not.toHaveBeenCalled();
  },
);
it("shows an unavailable library instead of inventing an empty collection", async () => {
  controls.list.mockRejectedValue(new Error("TEST private storage failure"));
  mount();
  expect(
    await screen.findByText(
      "Saved mappings could not be read. Refresh to check the current library.",
    ),
  ).toBeVisible();
  expect(
    screen.queryByText("No reusable mappings have been saved for this outlet."),
  ).not.toBeInTheDocument();
  expect(document.body.textContent).not.toContain("TEST private storage failure");
});
it("shows scoped names and exact bindings and explicitly loads another bounded page", async () => {
  const mapping = {
    id: "0199e000-0000-7000-8000-000000000004",
    profile_id: "0199e000-0000-7000-8000-000000000005",
    outlet_id: scope.outletId,
    version: 1,
    name: "TEST current layout",
    state: "active",
    content_type: "text/csv",
    columns: [{ header: "Code", field: "local_code" }],
    reason: "TEST reviewed source headers",
    actor_subject: scope.subject,
    created_at: "2026-12-07T00:00:00Z",
  };
  controls.list
    .mockResolvedValueOnce({ data: [mapping], page: { has_more: true, next_cursor: "next-page" } })
    .mockResolvedValueOnce({
      data: [
        {
          ...mapping,
          profile_id: "0199e000-0000-7000-8000-000000000006",
          name: "TEST retired layout",
          state: "retired",
        },
      ],
      page: { has_more: false, next_cursor: null },
    });
  mount();
  const user = userEvent.setup();
  await user.click(await screen.findByText("TEST current layout — version 1 (Active)"));
  expect(screen.getByText("Code → Local code")).toBeVisible();
  expect(screen.getByText("Reason: TEST reviewed source headers")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Load more saved mappings" }));
  expect(await screen.findByText("TEST retired layout — version 1 (Retired)")).toBeVisible();
  expect(controls.list).toHaveBeenLastCalledWith(scope, "next-page", expect.any(AbortSignal));
  expect(document.body.textContent).not.toContain(mapping.profile_id);
  expect(
    screen.queryByRole("button", { name: "Load more saved mappings" }),
  ).not.toBeInTheDocument();
  controls.history.mockResolvedValue({
    data: [{ ...mapping, name: "TEST retained original name" }],
    page: { has_more: false, next_cursor: null },
  });
  await user.click(screen.getByRole("button", { name: "View history of TEST current layout" }));
  expect(
    await screen.findByRole("heading", { name: "History of TEST current layout" }),
  ).toBeVisible();
  expect(await screen.findByText("TEST retained original name — version 1 (Active)")).toBeVisible();
  expect(controls.history).toHaveBeenCalledWith(
    scope,
    mapping.profile_id,
    null,
    expect.any(AbortSignal),
  );
  expect(screen.getByRole("heading", { name: "History of TEST current layout" })).toHaveFocus();
  await user.click(screen.getByRole("button", { name: "Close mapping history" }));
  expect(
    screen.queryByRole("heading", { name: "History of TEST current layout" }),
  ).not.toBeInTheDocument();
  const opener = screen.getByRole("button", { name: "View history of TEST current layout" });
  expect(opener).toHaveFocus();
  controls.history.mockRejectedValue(new Error("TEST private revision failure"));
  await user.click(opener);
  expect(
    await screen.findByText(
      "Mapping revisions could not be read. Refresh to check the original history.",
    ),
  ).toBeVisible();
  expect(
    screen.queryByText("TEST retained original name — version 1 (Active)"),
  ).not.toBeInTheDocument();
  expect(document.body.textContent).not.toContain("TEST private revision failure");
});
