import type { PharmacyCataloguePreviewRecovery, PharmacyCatalogueMapping } from "@helivanta/api";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { NavigationGuardProvider } from "@helivanta/ui";
import { CataloguePreviewMapper } from "./catalogue-preview-mapper";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("./catalogue-mapping-library", () => ({
  CatalogueMappingLibrary: (props: { onApply: (mapping: PharmacyCatalogueMapping) => void }) => {
    controls.library(props);
    return controls.applyProfile ? (
      <button type="button" onClick={() => props.onApply(controls.applyProfile!)}>
        Use saved test mapping
      </button>
    ) : null;
  },
}));
const controls = vi.hoisted(() => ({
  stage: vi.fn(),
  library: vi.fn(),
  applyProfile: null as PharmacyCatalogueMapping | null,
  head: vi.fn(),
  enabled: true,
  allowed: true,
  reference: null as PharmacyCataloguePreviewRecovery | null,
  busy: false,
  refused: false,
  resetRefused: vi.fn(),
}));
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
  readPharmacyCatalogueLatestPreview: controls.head,
}));
vi.mock("./use-catalogue-preview-command", () => ({
  useCataloguePreviewCommand: () => ({
    stage: controls.stage,
    reference: controls.reference,
    receipt: null,
    notice: null,
    error: null,
    busy: controls.busy,
    blocked: false,
    refused: controls.refused,
    resetRefused: controls.resetRefused,
    recover: vi.fn(),
    startAnother: vi.fn(),
  }),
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
  content_type: "text/csv" as const,
};
const description = {
  batch_id: source.id,
  outlet_id: scope.outletId,
  file_id: source.file_id,
  source_version: 4,
  source_sha256: source.sha256,
  parser_version: "catalogue-source-v1" as const,
  sheet_name: "",
  columns: [
    { position: 1, header: "Code" },
    { position: 2, header: "__proto__.private" },
  ],
};
function mount(writable = true) {
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: null,
  });
  return render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <NavigationGuardProvider>
        <CataloguePreviewMapper
          scope={scope}
          source={source}
          description={description}
          writable={writable}
        />
      </NavigationGuardProvider>
    </QueryClientProvider>,
  );
}
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  controls.enabled = true;
  controls.allowed = true;
  controls.reference = null;
  controls.busy = false;
  controls.refused = false;
  controls.applyProfile = null;
});
it("applies exact saved bindings without guessing ignores and stages their immutable provenance", async () => {
  controls.applyProfile = {
    id: "0199e000-0000-7000-8000-000000000006",
    profile_id: "0199e000-0000-7000-8000-000000000007",
    outlet_id: scope.outletId,
    version: 1,
    name: "TEST reviewed CSV",
    state: "active",
    content_type: "text/csv",
    columns: [{ header: "Code", field: "local_code" }],
    reason: "TEST exact headers",
    actor_subject: scope.subject,
    created_at: "2026-12-07T00:00:00Z",
  };
  mount();
  await userEvent.click(await screen.findByRole("button", { name: "Use saved test mapping" }));
  expect(screen.getByRole("combobox", { name: "Map Code" })).toHaveTextContent("Local code");
  await userEvent.click(screen.getByRole("button", { name: "Stage preview" }));
  expect(controls.stage).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole("combobox", { name: "Map __proto__.private" }));
  await userEvent.click(await screen.findByRole("option", { name: "Ignore column" }));
  await userEvent.click(screen.getByRole("button", { name: "Stage preview" }));
  expect(controls.stage).toHaveBeenCalledWith({
    source_version: 4,
    expected_preview_version: 0,
    sheet_name: "",
    columns: [{ header: "Code", field: "local_code" }],
    mapping_profile: {
      outlet_id: scope.outletId,
      profile_id: controls.applyProfile.profile_id,
      revision_id: controls.applyProfile.id,
      version: 1,
    },
  });
});
it("reconstructs original saved-profile provenance from a retained preview marker after reload", async () => {
  const mapping_profile = {
    outlet_id: scope.outletId,
    profile_id: "0199e000-0000-7000-8000-000000000007",
    revision_id: "0199e000-0000-7000-8000-000000000008",
    version: 3,
  };
  controls.reference = {
    version: 1,
    batch_id: source.id,
    preview_id: "0199e000-0000-7000-8000-000000000006",
    source_version: 4,
    expected_preview_version: 2,
    intent_hash: "a".repeat(64),
    mapping_profile,
  };
  mount();
  expect(await screen.findByText(/original preview retains saved mapping version 3/)).toBeVisible();
  await userEvent.click(screen.getByRole("combobox", { name: "Map Code" }));
  await userEvent.click(await screen.findByRole("option", { name: "Local code" }));
  await userEvent.click(screen.getByRole("combobox", { name: "Map __proto__.private" }));
  await userEvent.click(await screen.findByRole("option", { name: "Ignore column" }));
  await userEvent.click(screen.getByRole("button", { name: "Replay original preview" }));
  expect(controls.stage).toHaveBeenCalledWith({
    source_version: 4,
    expected_preview_version: 2,
    sheet_name: "",
    columns: [{ header: "Code", field: "local_code" }],
    mapping_profile,
  });
  expect(controls.library).toHaveBeenLastCalledWith(expect.objectContaining({ canApply: false }));
});
it("requires explicit detachment before changed saved bindings can stage as a manual mapping", async () => {
  controls.applyProfile = {
    id: "0199e000-0000-7000-8000-000000000006",
    profile_id: "0199e000-0000-7000-8000-000000000007",
    outlet_id: scope.outletId,
    version: 1,
    name: "TEST original CSV",
    state: "active",
    content_type: "text/csv",
    columns: [{ header: "Code", field: "local_code" }],
    reason: "TEST original bindings",
    actor_subject: scope.subject,
    created_at: "2026-12-07T00:00:00Z",
  };
  mount();
  await userEvent.click(await screen.findByRole("button", { name: "Use saved test mapping" }));
  await userEvent.click(screen.getByRole("combobox", { name: "Map Code" }));
  await userEvent.click(await screen.findByRole("option", { name: "Brand name" }));
  expect(screen.getByRole("button", { name: "Stage preview" })).toBeDisabled();
  expect(await screen.findByText(/bindings differ from the saved revision/)).toBeVisible();
  await userEvent.click(screen.getByRole("button", { name: "Use manual mapping" }));
  expect(screen.getByRole("combobox", { name: "Map Code" })).toHaveTextContent("Brand name");
  await userEvent.click(screen.getByRole("combobox", { name: "Map __proto__.private" }));
  await userEvent.click(await screen.findByRole("option", { name: "Local code" }));
  await userEvent.click(screen.getByRole("button", { name: "Stage preview" }));
  expect(controls.stage).toHaveBeenCalledWith({
    source_version: 4,
    expected_preview_version: 0,
    sheet_name: "",
    columns: [
      { header: "Code", field: "brand_name" },
      { header: "__proto__.private", field: "local_code" },
    ],
  });
});
it("requires explicit mapping or ignore for every header and stages original ordered bindings against verified empty head", async () => {
  mount();
  const first = await screen.findByRole("combobox", { name: "Map Code" });
  await userEvent.click(screen.getByRole("button", { name: "Stage preview" }));
  expect(controls.stage).not.toHaveBeenCalled();
  await userEvent.click(first);
  await userEvent.click(await screen.findByRole("option", { name: "Local code" }));
  await userEvent.click(screen.getByRole("combobox", { name: "Map __proto__.private" }));
  await userEvent.click(await screen.findByRole("option", { name: "Ignore column" }));
  await userEvent.click(screen.getByRole("button", { name: "Stage preview" }));
  expect(controls.stage).toHaveBeenCalledWith({
    source_version: 4,
    expected_preview_version: 0,
    sheet_name: "",
    columns: [{ header: "Code", field: "local_code" }],
  });
  expect(document.body.textContent).not.toContain(source.sha256);
  expect(controls.library).toHaveBeenLastCalledWith(
    expect.objectContaining({
      contentType: "text/csv",
      columns: [{ header: "Code", field: "local_code" }],
      ready: true,
    }),
  );
});
it("refuses duplicate targets with an inline correction and keeps the draft", async () => {
  mount();
  for (const name of ["Map Code", "Map __proto__.private"]) {
    await userEvent.click(await screen.findByRole("combobox", { name }));
    await userEvent.click(await screen.findByRole("option", { name: "Local code" }));
  }
  await userEvent.click(screen.getByRole("button", { name: "Stage preview" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("Map local code once");
  expect(controls.stage).not.toHaveBeenCalled();
  expect(screen.getByRole("combobox", { name: "Map Code" })).toHaveTextContent("Local code");
});
it("does not turn an unavailable latest-preview read into expected version zero", async () => {
  controls.head.mockRejectedValueOnce(new Error("PRIVATE head outage"));
  mount();
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Current preview version could not be verified",
  );
  expect(screen.getByRole("button", { name: "Stage preview" })).toBeDisabled();
  expect(controls.stage).not.toHaveBeenCalled();
  expect(document.body.textContent).not.toContain("PRIVATE");
});
it("requires parent writable state and current read/write/release access before fetching a preview head", () => {
  mount(false);
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(controls.head).not.toHaveBeenCalled();
  cleanup();
  controls.allowed = false;
  mount();
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(controls.head).not.toHaveBeenCalled();
  cleanup();
  controls.allowed = true;
  controls.enabled = false;
  mount();
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(controls.head).not.toHaveBeenCalled();
});
it("stages exact header order against an existing owner version without guessing conversions", async () => {
  controls.head.mockResolvedValueOnce({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: {
      file_id: source.file_id,
      source_sha256: source.sha256,
      preview_version: 7,
    },
  });
  mount();
  await userEvent.click(await screen.findByRole("combobox", { name: "Map __proto__.private" }));
  await userEvent.click(await screen.findByRole("option", { name: "Brand name" }));
  await userEvent.click(screen.getByRole("combobox", { name: "Map Code" }));
  await userEvent.click(await screen.findByRole("option", { name: "Local code" }));
  await userEvent.click(screen.getByRole("button", { name: "Stage preview" }));
  expect(controls.stage).toHaveBeenCalledWith({
    source_version: 4,
    expected_preview_version: 7,
    sheet_name: "",
    columns: [
      { header: "Code", field: "local_code" },
      { header: "__proto__.private", field: "brand_name" },
    ],
  });
});
it("uses the retained original expectation for an explicit replay even when another preview is latest", async () => {
  controls.reference = {
    version: 1,
    batch_id: source.id,
    preview_id: source.file_id,
    source_version: 4,
    expected_preview_version: 2,
    intent_hash: "b".repeat(64),
  };
  controls.head.mockResolvedValueOnce({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: { file_id: source.file_id, source_sha256: source.sha256, preview_version: 9 },
  });
  mount();
  expect(await screen.findByRole("button", { name: "Check original preview" })).toBeEnabled();
  await userEvent.click(screen.getByRole("combobox", { name: "Map Code" }));
  await userEvent.click(await screen.findByRole("option", { name: "Local code" }));
  await userEvent.click(screen.getByRole("combobox", { name: "Map __proto__.private" }));
  await userEvent.click(await screen.findByRole("option", { name: "Ignore column" }));
  await userEvent.click(screen.getByRole("button", { name: "Replay original preview" }));
  expect(controls.stage).toHaveBeenCalledWith({
    source_version: 4,
    expected_preview_version: 2,
    sheet_name: "",
    columns: [{ header: "Code", field: "local_code" }],
  });
});
it("does not stage against a latest preview bound to a different immutable file", async () => {
  controls.head.mockResolvedValueOnce({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: { file_id: source.id, source_sha256: source.sha256, preview_version: 7 },
  });
  mount();
  expect(await screen.findByRole("alert")).toHaveTextContent("could not be verified");
  expect(screen.getByRole("button", { name: "Stage preview" })).toBeDisabled();
  expect(controls.stage).not.toHaveBeenCalled();
});
it("freezes mapping and staging while the original command is pending", async () => {
  controls.busy = true;
  mount();
  expect(await screen.findByRole("combobox", { name: "Map Code" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Stage preview" })).toBeDisabled();
  expect(
    screen.getByText("Checking the original preview command. Keep this tab open."),
  ).toHaveAttribute("role", "status");
});
it("freezes an explicitly refused mapping and refreshes the owner head before requesting a reset", async () => {
  controls.reference = {
    version: 1,
    batch_id: source.id,
    preview_id: source.file_id,
    source_version: 4,
    expected_preview_version: 2,
    intent_hash: "b".repeat(64),
  };
  controls.refused = true;
  controls.resetRefused.mockResolvedValueOnce(true);
  mount();
  const reset = await screen.findByRole("button", { name: "Refresh and reset refused mapping" });
  expect(screen.getByRole("button", { name: "Replay original preview" })).toBeDisabled();
  expect(screen.getByRole("combobox", { name: "Map Code" })).toBeDisabled();
  await userEvent.click(reset);
  expect(controls.head).toHaveBeenCalledTimes(2);
  expect(controls.resetRefused).toHaveBeenCalledTimes(1);
  expect(controls.stage).not.toHaveBeenCalled();
});
it("does not clear a known refusal when the current preview head cannot be refreshed", async () => {
  controls.reference = {
    version: 1,
    batch_id: source.id,
    preview_id: source.file_id,
    source_version: 4,
    expected_preview_version: 2,
    intent_hash: "b".repeat(64),
  };
  controls.refused = true;
  controls.head
    .mockResolvedValueOnce({ batch_id: source.id, outlet_id: scope.outletId, preview: null })
    .mockRejectedValueOnce(new Error("PRIVATE unavailable"));
  mount();
  await userEvent.click(
    await screen.findByRole("button", { name: "Refresh and reset refused mapping" }),
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Current preview version could not be verified",
  );
  expect(controls.resetRefused).not.toHaveBeenCalled();
  expect(controls.stage).not.toHaveBeenCalled();
  expect(screen.getByRole("button", { name: "Replay original preview" })).toBeDisabled();
});
it("offers no refusal reset for an uncertain retained original", async () => {
  controls.reference = {
    version: 1,
    batch_id: source.id,
    preview_id: source.file_id,
    source_version: 4,
    expected_preview_version: 2,
    intent_hash: "b".repeat(64),
  };
  mount();
  expect(await screen.findByRole("button", { name: "Check original preview" })).toBeEnabled();
  expect(screen.queryByRole("button", { name: "Refresh and reset refused mapping" })).toBeNull();
  expect(controls.resetRefused).not.toHaveBeenCalled();
});
