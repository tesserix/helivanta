import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { NavigationGuardProvider } from "@helivanta/ui";
import { webcrypto } from "node:crypto";
import matched from "../../../../packages/api/src/__fixtures__/catalogue-validation/matched-row.json";
import lastChunk from "../../../../packages/api/src/__fixtures__/catalogue-validation/last-chunk.json";
import { beforeEach, afterEach, expect, it, vi } from "vitest";
import { CatalogueValidationPanel } from "./catalogue-validation-panel";
const controls = vi.hoisted(() => ({
  enabled: true,
  identityFixture: true,
  read: true,
  write: true,
  loading: false,
  transition: false,
  subject: "TEST-actor",
  tenant: "0199e000-0000-7000-8000-000000000001",
  head: vi.fn(),
  prepare: vi.fn(),
  recover: vi.fn(),
  progress: vi.fn(),
  chunk: vi.fn(),
  rows: vi.fn(),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  usePermissions: () => ({
    isLoading: controls.loading,
    tenantId: controls.tenant,
    subject: controls.subject,
    can: (key: string) => (key === "pharmacy.catalogue.read" ? controls.read : controls.write),
  }),
  useReleaseCapabilities: () => ({
    isLoading: controls.loading,
    isTransitioning: controls.transition,
    error: null,
    available: (key: string) =>
      controls.enabled && (key !== "pharmacy_catalogue_identity" || controls.identityFixture),
    refresh: vi.fn(),
  }),
  readPharmacyCatalogueValidationHead: controls.head,
  recordPharmacyCatalogueValidation: controls.prepare,
  recoverPharmacyCatalogueValidation: controls.recover,
  readPharmacyCatalogueValidationProgress: controls.progress,
  recordPharmacyCatalogueValidationChunk: controls.chunk,
  readPharmacyCatalogueValidationRows: controls.rows,
}));
const invalidRow = lastChunk.rows[0];
const page = (data: unknown[], next: string | null = null) => ({
  data,
  page: { has_more: next !== null, next_cursor: next },
});
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-actor",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  batchId: "0199e000-0000-7000-8000-000000000004",
  previewId: "0199e000-0000-7000-8000-000000000005",
};
const preview = {
  id: scope.previewId,
  batch_id: scope.batchId,
  outlet_id: scope.outletId,
  actor_subject: scope.subject,
  preview_version: 1,
  source_version: 1,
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
  row_count: 2,
  processed_row_count: 0,
  matched_row_count: 0,
  review_row_count: 0,
  rejected_row_count: 0,
  state: "prepared",
  input: { preview_version: 1, expected_version: 0 },
  created_at: "2026-12-08T00:00:00Z",
});
function status(id: string, done = false) {
  return {
    validation_id: id,
    outlet_id: scope.outletId,
    batch_id: scope.batchId,
    preview_id: scope.previewId,
    row_count: 2,
    processed_row_count: done ? 2 : 0,
    matched_row_count: done ? 1 : 0,
    review_row_count: 0,
    rejected_row_count: done ? 1 : 0,
    state: done ? "review_required" : "prepared",
    processing_complete: done,
  };
}
function mount(currentPreview = preview, sourceVersion = 1) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
  });
  const tree = () => (
    <QueryClientProvider client={client}>
      <NavigationGuardProvider>
        <CatalogueValidationPanel
          scope={scope}
          preview={currentPreview}
          currentSourceVersion={sourceVersion}
        />
      </NavigationGuardProvider>
    </QueryClientProvider>
  );
  return { ...render(tree()), tree };
}
beforeEach(() => {
  vi.stubGlobal("crypto", webcrypto);
  sessionStorage.clear();
  controls.head.mockResolvedValue({ version: 0, validation: null });
  controls.prepare.mockImplementation(async (current) => receipt(current.validationId));
  controls.recover.mockImplementation(async (current) => receipt(current.validationId));
  controls.progress.mockImplementation(async (current) => status(current.validationId));
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  vi.unstubAllGlobals();
  sessionStorage.clear();
  Object.assign(controls, {
    enabled: true,
    identityFixture: true,
    read: true,
    write: true,
    loading: false,
    transition: false,
    subject: scope.subject,
    tenant: scope.tenantId,
  });
});
it.each(["release", "identity", "read", "account", "actor", "loading", "transition"])(
  "hides the panel and requests when %s is unavailable",
  async (reason) => {
    if (reason === "release") controls.enabled = false;
    if (reason === "identity") controls.identityFixture = false;
    if (reason === "read") controls.read = false;
    if (reason === "account") controls.tenant = scope.pharmacyId;
    if (reason === "actor") controls.subject = "TEST-other";
    if (reason === "loading") controls.loading = true;
    if (reason === "transition") controls.transition = true;
    mount();
    expect(
      screen.queryByRole("region", { name: "Medicine identity check" }),
    ).not.toBeInTheDocument();
    expect(controls.head).not.toHaveBeenCalled();
  },
);
it("lets the original read-only actor load status without creating work", async () => {
  controls.write = false;
  mount();
  await userEvent.click(screen.getByRole("button", { name: "Check saved identity status" }));
  expect(await screen.findByText("No saved identity check for this preview.")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Prepare identity check" })).not.toBeInTheDocument();
  expect(controls.prepare).not.toHaveBeenCalled();
});

it("runs prepared work to review-required results without offering import approval", async () => {
  let done = false;
  controls.progress.mockImplementation(async (current) => status(current.validationId, done));
  controls.chunk.mockImplementation(async () => {
    done = true;
    return { next_offset: 2 };
  });
  mount();
  await userEvent.click(screen.getByRole("button", { name: "Prepare identity check" }));
  await userEvent.click(await screen.findByRole("button", { name: "Run identity check" }));
  expect(await screen.findByText("Identity check finished. Review required.")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /approve|commit|import/i })).not.toBeInTheDocument();
  controls.rows.mockResolvedValue(page([matched, invalidRow]));
  await userEvent.click(screen.getByRole("button", { name: "Show identity results" }));
  expect(await screen.findByText("TEST Stock")).toBeInTheDocument();
  expect(screen.getByText("Needs correction")).toBeInTheDocument();
  expect(screen.getByText("Identity matched; review required")).toBeInTheDocument();
});
it("shows unavailable status without a zero-progress report", async () => {
  const saved = receipt("0199e000-0000-7000-8000-000000000007");
  controls.head.mockResolvedValue({ version: 1, validation: saved });
  controls.progress.mockRejectedValue(new Error("PRIVATE dependency failed"));
  mount();
  await userEvent.click(screen.getByRole("button", { name: "Check saved identity status" }));
  expect(
    await screen.findByText(
      "Identity status could not be verified. The original check is retained.",
    ),
  ).toBeInTheDocument();
  expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
  expect(screen.queryByText(/PRIVATE/)).not.toBeInTheDocument();
});
it.each(["release", "read", "account", "actor"])(
  "removes visible results and queries when %s is withdrawn",
  async (reason) => {
    const saved = receipt("0199e000-0000-7000-8000-000000000007");
    controls.head.mockResolvedValue({ version: 1, validation: saved });
    controls.progress.mockImplementation(async (current) => status(current.validationId, true));
    controls.rows.mockResolvedValue(page([matched, invalidRow]));
    const mounted = mount();
    await userEvent.click(screen.getByRole("button", { name: "Check saved identity status" }));
    await userEvent.click(await screen.findByRole("button", { name: "Show identity results" }));
    await waitFor(() => expect(controls.rows).toHaveBeenCalled());
    if (reason === "release") controls.enabled = false;
    if (reason === "read") controls.read = false;
    if (reason === "account") controls.tenant = scope.pharmacyId;
    if (reason === "actor") controls.subject = "TEST-other";
    mounted.rerender(mounted.tree());
    expect(
      screen.queryByRole("region", { name: "Medicine identity check" }),
    ).not.toBeInTheDocument();
  },
);

it.each(["id", "batch_id", "outlet_id"] as const)("refuses a mismatched preview %s", (field) => {
  mount({ ...preview, [field]: scope.pharmacyId });
  expect(screen.queryByRole("region", { name: "Medicine identity check" })).not.toBeInTheDocument();
  expect(controls.head).not.toHaveBeenCalled();
});
it("keeps historical status readable while source preparation disables new work", async () => {
  mount(preview, 2);
  await userEvent.click(screen.getByRole("button", { name: "Check saved identity status" }));
  expect(await screen.findByText("No saved identity check for this preview.")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Prepare identity check" })).not.toBeInTheDocument();
  expect(controls.prepare).not.toHaveBeenCalled();
});
it("refuses duplicate rows across result pages instead of showing a completed report", async () => {
  const saved = receipt("0199e000-0000-7000-8000-000000000007");
  controls.head.mockResolvedValue({ version: 1, validation: saved });
  controls.progress.mockImplementation(async (current) => status(current.validationId, true));
  controls.rows
    .mockResolvedValueOnce(page([matched], "TEST-next"))
    .mockResolvedValueOnce(page([matched]));
  mount();
  await userEvent.click(screen.getByRole("button", { name: "Check saved identity status" }));
  await userEvent.click(await screen.findByRole("button", { name: "Show identity results" }));
  expect(await screen.findByText("TEST Stock")).toBeInTheDocument();
  await userEvent.click(screen.getByRole("button", { name: "Load more identity results" }));
  expect(
    await screen.findByText(
      "Identity results changed or could not be verified. Check saved status and reopen the results.",
    ),
  ).toBeInTheDocument();
  expect(screen.queryByText("TEST Stock")).not.toBeInTheDocument();
});
it("stops processing when write permission is withdrawn and preserves the uncertain result", async () => {
  let finish!: (value: { next_offset: number }) => void;
  let signal!: AbortSignal;
  controls.chunk.mockImplementation((_scope, _id, _input, currentSignal) => {
    signal = currentSignal;
    return new Promise((resolve) => {
      finish = resolve;
    });
  });
  const mounted = mount();
  await userEvent.click(screen.getByRole("button", { name: "Prepare identity check" }));
  await userEvent.click(await screen.findByRole("button", { name: "Run identity check" }));
  await waitFor(() => expect(controls.chunk).toHaveBeenCalledTimes(1));
  const reads = controls.progress.mock.calls.length;
  controls.write = false;
  mounted.rerender(mounted.tree());
  expect(signal.aborted).toBe(true);
  await act(async () => {
    finish({ next_offset: 2 });
  });
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Stop waiting" })).not.toBeInTheDocument(),
  );
  expect(controls.progress).toHaveBeenCalledTimes(reads);
  expect(screen.queryByRole("button", { name: "Run identity check" })).not.toBeInTheDocument();
  expect(
    screen.getByText("The original result needs confirmation before continuing."),
  ).toBeInTheDocument();
});

it("aborts a result query and ignores its late response after account binding is lost", async () => {
  const saved = receipt("0199e000-0000-7000-8000-000000000007");
  controls.head.mockResolvedValue({ version: 1, validation: saved });
  controls.progress.mockImplementation(async (current) => status(current.validationId, true));
  let signal!: AbortSignal;
  let finish!: (value: ReturnType<typeof page>) => void;
  controls.rows.mockImplementation((_scope, _cursor, currentSignal) => {
    signal = currentSignal;
    return new Promise((resolve) => {
      finish = resolve;
    });
  });
  const mounted = mount();
  await userEvent.click(screen.getByRole("button", { name: "Check saved identity status" }));
  await userEvent.click(await screen.findByRole("button", { name: "Show identity results" }));
  await waitFor(() => expect(controls.rows).toHaveBeenCalled());
  controls.subject = "TEST-other";
  mounted.rerender(mounted.tree());
  expect(signal.aborted).toBe(true);
  await act(async () => {
    finish(page([matched, invalidRow]));
  });
  expect(screen.queryByText("TEST Stock")).not.toBeInTheDocument();
});
