import { NavigationGuardProvider } from "@helivanta/ui";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApiError, type PharmacyCatalogueSource } from "@helivanta/api";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, expect, it, vi } from "vitest";
import { CatalogueSourceColumns } from "./catalogue-source-columns";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
const controls = vi.hoisted(() => ({
  read: vi.fn(),
  latest: vi.fn(),
  enabled: true,
  allowed: true,
  subject: "TEST-source-reader",
}));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  readPharmacyCatalogueSourceColumns: controls.read,
  readPharmacyCatalogueLatestPreview: controls.latest,
  usePermissions: () => ({
    tenantId: scope.tenantId,
    subject: controls.subject,
    isLoading: false,
    can: () => controls.allowed,
  }),
  useReleaseCapabilities: () => ({
    isLoading: false,
    isTransitioning: false,
    error: null,
    available: () => controls.enabled,
  }),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-source-reader",
};
const source: PharmacyCatalogueSource = {
  id: "0199e000-0000-7000-8000-000000000004",
  outlet_id: scope.outletId,
  file_id: "0199e000-0000-7000-8000-000000000005",
  filename: "TEST source.csv",
  content_type: "text/csv" as const,
  size: 123,
  sha256: "a".repeat(64),
  source_status: "available" as const,
  source_version: 4,
  scan_attempt: 1,
  actor_subject: scope.subject,
  created_at: "2026-12-06T10:00:00Z",
  updated_at: "2026-12-06T10:01:00Z",
  sheet_names: [],
  uploaded_at: "2026-12-06T10:00:30Z",
  scanned_at: "2026-12-06T10:01:00Z",
  failure_code: null,
};
function mount(current: PharmacyCatalogueSource = source, writable = false) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const tree = (value: PharmacyCatalogueSource) => (
    <QueryClientProvider client={client}>
      <NavigationGuardProvider>
        <CatalogueSourceColumns scope={scope} source={value} writable={writable} />
      </NavigationGuardProvider>
    </QueryClientProvider>
  );
  return { ...render(tree(current)), tree };
}
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  controls.enabled = true;
  controls.allowed = true;
  controls.subject = scope.subject;
});
it("reads exact clean CSV source columns without guessing a mapping or exposing source identifiers", async () => {
  controls.read.mockResolvedValue({ columns: [{ position: 1, header: "Local item code" }] });
  const view = mount();
  expect(await screen.findByText("Local item code")).toBeVisible();
  expect(controls.read).toHaveBeenCalledWith(scope, source, "", expect.any(AbortSignal));
  expect(view.container.textContent).not.toContain(source.sha256);
  expect(view.container.textContent).not.toContain(source.file_id);
  expect(screen.getByText(/does not approve medicines or change stock/i)).toBeVisible();
});

it("offers manufacturer evidence only after an explicit mapping choice", async () => {
  controls.latest.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: null,
  });
  controls.read.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    file_id: source.file_id,
    source_version: source.source_version,
    source_sha256: source.sha256,
    parser_version: "catalogue-source-v1",
    sheet_name: "",
    columns: [{ position: 1, header: "Maker" }],
  });
  mount(source, true);
  const choice = await screen.findByRole("combobox", { name: "Map Maker" });
  expect(choice).toHaveTextContent("Select an option");
  await userEvent.click(choice);
  await userEvent.click(await screen.findByRole("option", { name: "Manufacturer", exact: true }));
  expect(choice).toHaveTextContent("Manufacturer");
  expect(screen.getByRole("button", { name: "Stage preview", exact: true })).toBeDisabled();
});

it("requires an explicit scanned XLSX worksheet and aborts the previous sheet read", async () => {
  let old!: (value: unknown) => void;
  controls.read.mockReturnValueOnce(
    new Promise((done) => {
      old = done;
    }),
  );
  mount({
    ...source,
    content_type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    sheet_names: ["TEST first", "TEST second"],
  });
  expect(controls.read).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole("combobox", { name: "Worksheet" }));
  await userEvent.click(await screen.findByRole("option", { name: "TEST first" }));
  await waitFor(() => expect(controls.read).toHaveBeenCalledTimes(1));
  const signal = controls.read.mock.calls[0]![3] as AbortSignal;
  expect(controls.read.mock.calls[0]![2]).toBe("TEST first");
  controls.read.mockResolvedValue({ columns: [{ position: 1, header: "TEST current header" }] });
  await userEvent.click(screen.getByRole("combobox", { name: "Worksheet" }));
  await userEvent.click(await screen.findByRole("option", { name: "TEST second" }));
  expect(await screen.findByText("TEST current header")).toBeVisible();
  expect(signal.aborted).toBe(true);
  await act(async () => old({ columns: [{ position: 1, header: "TEST old header" }] }));
  expect(screen.queryByText("TEST old header")).toBeNull();
});

it("withholds cached headers after a refused refresh and offers no outage retry", async () => {
  controls.read
    .mockResolvedValueOnce({ columns: [{ position: 1, header: "TEST private header" }] })
    .mockRejectedValueOnce(new ApiError("forbidden", "PRIVATE owner trace", 403));
  mount();
  await screen.findByText("TEST private header");
  await userEvent.click(screen.getByRole("button", { name: "Refresh source columns" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(/don't have access/);
  expect(screen.queryByText("TEST private header")).toBeNull();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  expect(document.body.textContent).not.toContain("PRIVATE");
});

it("reports unavailable columns and retries only on explicit request", async () => {
  controls.read
    .mockRejectedValueOnce(new Error("PRIVATE parse trace"))
    .mockResolvedValue({ columns: [{ position: 1, header: "TEST recovered" }] });
  mount();
  expect(await screen.findByRole("alert")).toHaveTextContent("Source columns could not be loaded.");
  expect(controls.read).toHaveBeenCalledTimes(1);
  expect(document.body.textContent).not.toContain("PRIVATE");
  await userEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText("TEST recovered")).toBeVisible();
});

it("does not read a pending source, a locked capability, lost permission or a different actor", () => {
  const pending = mount({ ...source, source_status: "scan_pending", sheet_names: null });
  expect(screen.getByRole("status")).toHaveTextContent(/not ready/);
  pending.unmount();
  for (const change of [{ enabled: false }, { allowed: false }, { subject: "TEST-foreign" }]) {
    const before = { ...controls };
    Object.assign(controls, change);
    const view = mount();
    expect(view.container.textContent).toBe("");
    view.unmount();
    Object.assign(controls, before);
  }
  expect(controls.read).not.toHaveBeenCalled();
});

it("rechecks the new source version and discards late headers from the old version", async () => {
  let old!: (value: unknown) => void;
  controls.read.mockReturnValueOnce(
    new Promise((done) => {
      old = done;
    }),
  );
  const view = mount();
  await waitFor(() => expect(controls.read).toHaveBeenCalledTimes(1));
  const signal = controls.read.mock.calls[0]![3] as AbortSignal;
  controls.read.mockResolvedValue({ columns: [{ position: 1, header: "TEST <img src=x>" }] });
  const next = { ...source, source_version: source.source_version + 1 };
  view.rerender(view.tree(next));
  expect(await screen.findByText("TEST <img src=x>")).toBeVisible();
  expect(signal.aborted).toBe(true);
  expect(controls.read.mock.calls[1]![1]).toEqual(next);
  await act(async () => old({ columns: [{ position: 1, header: "TEST prior header" }] }));
  expect(screen.queryByText("TEST prior header")).toBeNull();
  expect(view.container.querySelector("img")).toBeNull();
});
it("keeps an edited mapping when worksheet change is cancelled and only reads the next sheet after explicit discard", async () => {
  const workbook: PharmacyCatalogueSource = {
    ...source,
    content_type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    sheet_names: ["TEST first", "TEST next"],
  };
  controls.latest.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: null,
  });
  controls.read.mockImplementation(async (_scope, _source, sheet_name) => ({
    batch_id: source.id,
    outlet_id: scope.outletId,
    file_id: source.file_id,
    source_version: source.source_version,
    source_sha256: source.sha256,
    parser_version: "catalogue-source-v1",
    sheet_name,
    columns: [{ position: 1, header: "Code" }],
  }));
  mount(workbook, true);
  await userEvent.click(screen.getByRole("combobox", { name: "Worksheet" }));
  await userEvent.click(await screen.findByRole("option", { name: "TEST first" }));
  await userEvent.click(await screen.findByRole("combobox", { name: "Map Code" }));
  await userEvent.click(await screen.findByRole("option", { name: "Local code" }));
  await userEvent.click(screen.getByRole("combobox", { name: "Worksheet" }));
  await userEvent.click(await screen.findByRole("option", { name: "TEST next" }));
  expect(await screen.findByRole("dialog")).toHaveTextContent(
    "Discard changes to the catalogue mapping?",
  );
  await userEvent.click(screen.getByRole("button", { name: "Keep editing" }));
  expect(screen.getByRole("combobox", { name: "Map Code" })).toHaveTextContent("Local code");
  expect(controls.read).toHaveBeenCalledTimes(1);
  await userEvent.click(screen.getByRole("combobox", { name: "Worksheet" }));
  await userEvent.click(await screen.findByRole("option", { name: "TEST next" }));
  await userEvent.click(await screen.findByRole("button", { name: "Discard" }));
  await waitFor(() => expect(controls.read).toHaveBeenCalledTimes(2));
  expect(controls.read.mock.calls[1]![2]).toBe("TEST next");
  expect(await screen.findByRole("combobox", { name: "Map Code" })).not.toHaveTextContent(
    "Local code",
  );
});
