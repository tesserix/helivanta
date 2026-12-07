import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { NavigationGuardProvider } from "@helivanta/ui";
import { ApiError, type CatalogueProduct } from "@helivanta/api";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { CatalogueRowSelection } from "./catalogue-row-selection";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
const api = vi.hoisted(() => ({
  head: vi.fn(),
  history: vi.fn(),
  search: vi.fn(),
  record: vi.fn(),
  recover: vi.fn(),
  retry: vi.fn(),
  writable: true,
  readable: true,
  enabled: true,
}));
vi.mock("@helivanta/api", async (load) => ({
  ...(await load<typeof import("@helivanta/api")>()),
  readPharmacyCatalogueSelectionHead: api.head,
  readPharmacyCatalogueSelectionHistory: api.history,
  searchPharmacyCatalogueSelectionCandidates: api.search,
  recordPharmacyCatalogueSelection: api.record,
  recoverPharmacyCatalogueSelection: api.recover,
  retryPharmacyCatalogueSelection: api.retry,
  usePermissions: () => ({
    isLoading: false,
    tenantId: scope.tenantId,
    subject: scope.subject,
    can: (key: string) =>
      key === "pharmacy.catalogue.read"
        ? api.readable
        : key === "pharmacy.catalogue.write" && api.writable,
  }),
  useReleaseCapabilities: () => ({
    isLoading: false,
    isTransitioning: false,
    error: null,
    available: () => api.enabled,
  }),
}));
const id = (n: number) => `0199e000-0000-7000-8000-${String(n).padStart(12, "0")}`;
const scope = {
  tenantId: id(1),
  subject: "TEST-maker",
  pharmacyId: id(2),
  outletId: id(3),
  batchId: id(4),
  previewId: id(5),
  rowId: id(6),
};
const preview = {
  id: scope.previewId,
  batch_id: scope.batchId,
  file_id: id(7),
  actor_subject: scope.subject,
  preview_version: 1,
  source_version: 4,
  source_sha256: "a".repeat(64),
};
const candidate: CatalogueProduct = {
  product_id: id(8),
  version_id: id(9),
  formulation_id: id(10),
  formulation_version_id: id(11),
  release_id: id(12),
  source_name: "TEST source",
  source_version: "TEST-1",
  licence_ref: "TEST synthetic rights",
  brand_name: "TEST pack",
  manufacturer: "TEST maker",
  formulation_label: "TEST formulation",
  dose_form: "tablet",
  route: "oral",
  regulatory_class: "H",
  valid_from: "2026-01-01",
  pack_size: 10,
  unit_of_issue: "tablet",
  gtin: null,
  hsn_code: "0000",
  ndps: false,
  ingredients: [
    {
      molecule_id: id(13),
      inn_name: "TEST ingredient",
      strength_value: "5",
      strength_unit: "mg",
      per_value: null,
      per_unit: null,
    },
  ],
};
const receipt = {
  id: id(14),
  tenant_id: scope.tenantId,
  outlet_id: scope.outletId,
  batch_id: scope.batchId,
  preview_id: scope.previewId,
  row_id: scope.rowId,
  actor_subject: scope.subject,
  version: 1,
  state: "proposed",
  row_sha256: "b".repeat(64),
  upload_sha256: preview.source_sha256,
  input: {
    preview_version: 1,
    expected_version: 0,
    version_id: candidate.version_id,
    formulation_version_id: candidate.formulation_version_id,
    reason: "TEST deliberate reason",
  },
  source: candidate,
  created_at: "2026-12-07T00:00:00Z",
};
function mount(current = scope) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <NavigationGuardProvider>
        <CatalogueRowSelection
          scope={current}
          preview={preview}
          currentSourceVersion={4}
          sourceRow={2}
        />
      </NavigationGuardProvider>
    </QueryClientProvider>,
  );
}
beforeEach(() => {
  sessionStorage.clear();
  vi.resetAllMocks();
  api.writable = api.readable = api.enabled = true;
  api.head.mockResolvedValue({ selection: null });
  api.history.mockResolvedValue({ data: [], page: { has_more: false, next_cursor: null } });
  api.search.mockResolvedValue({ data: [candidate], matching: "prefix", truncated: false });
  api.record.mockResolvedValue(receipt);
  api.recover.mockResolvedValue(receipt);
});
afterEach(() => {
  cleanup();
  sessionStorage.clear();
});
async function choose() {
  await userEvent.type(await screen.findByLabelText("Published medicine name or barcode"), "TEST");
  await userEvent.click(screen.getByRole("button", { name: "Search published packs" }));
  await userEvent.click(await screen.findByRole("button", { name: /Choose TEST pack/ }));
  await userEvent.type(screen.getByLabelText("Proposal reason"), receipt.input.reason);
}
it("records a deliberate named pack as a proposal and displays exact provenance without adopting stock", async () => {
  mount();
  await choose();
  expect(screen.getByText(/TEST ingredient: 5 mg/)).toBeVisible();
  expect(screen.getByText(/TEST synthetic rights/)).toBeVisible();
  await userEvent.click(screen.getByRole("button", { name: "Record proposal" }));
  await waitFor(() =>
    expect(api.record).toHaveBeenCalledWith(
      scope,
      expect.any(String),
      receipt.input,
      expect.any(AbortSignal),
    ),
  );
  expect(
    await screen.findByText("Proposal recorded. Review and import are still required."),
  ).toBeVisible();
  expect(screen.getByText(/does not approve a medicine or change stock/)).toBeVisible();
  expect(sessionStorage.length).toBe(0);
});
it("removes stale candidates when search text changes and does not auto-select a pack", async () => {
  mount();
  await choose();
  await userEvent.type(screen.getByLabelText("Published medicine name or barcode"), " changed");
  expect(screen.queryByRole("button", { name: "Record proposal" })).toBeNull();
  expect(screen.queryByRole("button", { name: /Choose TEST pack/ })).toBeNull();
  expect(api.record).not.toHaveBeenCalled();
});
it("recovers an unknown original proposal after reload when editing permission is lost", async () => {
  api.record.mockRejectedValue(new TypeError("TEST response lost"));
  const view = mount();
  await choose();
  await userEvent.click(screen.getByRole("button", { name: "Record proposal" }));
  await screen.findByRole("button", { name: "Check original proposal" });
  const stored = sessionStorage.getItem(sessionStorage.key(0)!);
  expect(stored).not.toContain(receipt.input.reason);
  expect(stored).not.toContain(candidate.brand_name);
  view.unmount();
  api.writable = false;
  mount();
  expect(screen.queryByRole("button", { name: "Search published packs" })).toBeNull();
  await userEvent.click(await screen.findByRole("button", { name: "Check original proposal" }));
  expect(
    await screen.findByText("Proposal recorded. Review and import are still required."),
  ).toBeVisible();
  expect(api.recover).toHaveBeenCalledTimes(1);
  expect(api.record).toHaveBeenCalledTimes(1);
});
it("retains readable proposal history and hides new writes for an older source revision", async () => {
  api.head.mockResolvedValue({ selection: receipt });
  api.history.mockResolvedValue({ data: [receipt], page: { has_more: false, next_cursor: null } });
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <NavigationGuardProvider>
        <CatalogueRowSelection
          scope={scope}
          preview={preview}
          currentSourceVersion={5}
          sourceRow={2}
        />
      </NavigationGuardProvider>
    </QueryClientProvider>,
  );
  expect(await screen.findByText(/Source preparation changed/)).toBeVisible();
  expect(screen.queryByRole("button", { name: "Search published packs" })).toBeNull();
  await userEvent.click(screen.getByRole("button", { name: "Show proposal history" }));
  expect(await screen.findByText(receipt.input.reason)).toBeVisible();
});
it("mounts no private reads for disabled release, missing read access or another preview actor", () => {
  api.enabled = false;
  const first = mount();
  first.unmount();
  api.enabled = true;
  api.readable = false;
  const second = mount();
  second.unmount();
  api.readable = true;
  mount({ ...scope, subject: "TEST-other" });
  expect(api.head).not.toHaveBeenCalled();
  expect(api.history).not.toHaveBeenCalled();
  expect(api.search).not.toHaveBeenCalled();
});
it("hides retained private proposal details after a refused head refresh", async () => {
  api.head
    .mockResolvedValueOnce({ selection: receipt })
    .mockRejectedValueOnce(new ApiError("forbidden", "TEST private", 403));
  mount();
  await screen.findByText(/Latest proposal revision 1/);
  await userEvent.click(screen.getByRole("button", { name: "Refresh proposal" }));
  await screen.findByRole("alert");
  expect(screen.queryByText(/Latest proposal revision 1/)).toBeNull();
  expect(screen.queryByText(candidate.brand_name)).toBeNull();
});

it("holds draft refresh behind the shared leave guard", async () => {
  mount();
  await choose();
  const reads = api.head.mock.calls.length;
  await userEvent.click(screen.getByRole("button", { name: "Refresh proposal" }));
  expect(await screen.findByRole("dialog")).toHaveTextContent(
    "Discard changes to the catalogue row proposal?",
  );
  expect(api.head).toHaveBeenCalledTimes(reads);
  await userEvent.click(screen.getByRole("button", { name: "Keep editing" }));
  expect(screen.getByLabelText("Proposal reason")).toHaveValue(receipt.input.reason);
  expect(api.record).not.toHaveBeenCalled();
});

it("uses the retained original coordinates for retry after reload even if the row head advanced", async () => {
  api.record.mockRejectedValue(new TypeError("TEST response lost"));
  const view = mount();
  await choose();
  await userEvent.click(screen.getByRole("button", { name: "Record proposal" }));
  await screen.findByRole("button", { name: "Check original proposal" });
  view.unmount();
  api.head.mockResolvedValue({ selection: { ...receipt, version: 9 } });
  api.retry.mockResolvedValue(receipt);
  mount();
  await userEvent.type(
    await screen.findByLabelText("Original proposal reason"),
    receipt.input.reason,
  );
  await userEvent.click(screen.getByRole("button", { name: "Retry original proposal" }));
  await waitFor(() =>
    expect(api.retry).toHaveBeenCalledWith(
      scope,
      expect.objectContaining({ expected_version: 0 }),
      receipt.input,
      expect.any(AbortSignal),
    ),
  );
  expect(
    await screen.findByText("Proposal recorded. Review and import are still required."),
  ).toBeVisible();
  expect(api.record).toHaveBeenCalledTimes(1);
});

it("makes no private read for mismatched preview coordinates", () => {
  mount({ ...scope, previewId: id(99) });
  expect(api.head).not.toHaveBeenCalled();
});
