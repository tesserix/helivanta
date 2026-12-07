import { NavigationGuardProvider } from "@helivanta/ui";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { CatalogueSourceHistoryPanel } from "./catalogue-source-history";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
const controls = vi.hoisted(() => ({
  read: vi.fn(),
  columns: vi.fn(),
  latest: vi.fn(),
  inspection: false,
  refresh: vi.fn(),
  allowed: true,
  loading: false,
  transitioning: false,
  enabled: true,
  availabilityError: false,
  tenant: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-source-reader",
}));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  readPharmacyCatalogueSources: controls.read,
  readPharmacyCatalogueSourceColumns: controls.columns,
  readPharmacyCatalogueLatestPreview: controls.latest,
  usePermissions: () => ({
    tenantId: controls.tenant,
    subject: controls.subject,
    isLoading: controls.loading,
    can: (permission: string) => controls.allowed && permission === "pharmacy.catalogue.read",
  }),
  useReleaseCapabilities: () => ({
    isLoading: controls.loading,
    isTransitioning: controls.transitioning,
    error: controls.availabilityError ? new Error("PRIVATE availability trace") : null,
    available: (key: string) =>
      controls.enabled &&
      (["pharmacy_catalogue", "baseline"].includes(key) ||
        (controls.inspection && key === "unreleased")),
    refresh: controls.refresh,
  }),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-source-reader",
};
const source = {
  id: "0199e000-0000-7000-8000-000000000004",
  outlet_id: scope.outletId,
  file_id: "0199e000-0000-7000-8000-000000000005",
  filename: "TEST retained catalogue.csv",
  content_type: "text/csv",
  size: 123,
  sha256: "a".repeat(64),
  source_status: "scan_pending",
  source_version: 3,
  scan_attempt: 1,
  actor_subject: "TEST-original-editor",
  created_at: "2026-12-06T10:00:00Z",
  updated_at: "2026-12-06T10:01:00Z",
};
const page = (data: unknown[], next: string | null = null) => ({
  data,
  page: { next_cursor: next, has_more: next !== null },
});
function mount(current = scope) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
  });
  const tree = (value = current) => (
    <QueryClientProvider client={client}>
      <NavigationGuardProvider>
        <CatalogueSourceHistoryPanel scope={value} timeZone="UTC" />
      </NavigationGuardProvider>
    </QueryClientProvider>
  );
  return { ...render(tree()), tree };
}
beforeEach(() => {
  controls.latest.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: null,
  });
  controls.inspection = false;
  controls.allowed = true;
  controls.loading = false;
  controls.transitioning = false;
  controls.enabled = true;
  controls.availabilityError = false;
  controls.tenant = scope.tenantId;
  controls.subject = scope.subject;
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

it("reads retained source preparation with its timezone and leaves identifiers private", async () => {
  controls.read.mockResolvedValue(page([source]));
  const view = mount();
  expect(await screen.findByText(source.filename)).toBeVisible();
  expect(screen.getByText("Scan pending")).toBeVisible();
  expect(screen.getByText(/123 bytes/)).toBeVisible();
  expect(screen.getByRole("columnheader", { name: "Created (UTC)" })).toBeVisible();
  expect(controls.read).toHaveBeenCalledWith(scope, null, expect.any(AbortSignal));
  expect(view.container.textContent).not.toContain(source.id);
  expect(view.container.textContent).not.toContain(source.sha256);
  expect(view.container.querySelector('input[type="file"]')).toBeNull();
});

it("distinguishes a known empty history from loading and unavailable reads", async () => {
  let resolve!: (value: unknown) => void;
  controls.read.mockReturnValue(
    new Promise((done) => {
      resolve = done;
    }),
  );
  mount();
  expect(screen.getByRole("status")).toHaveTextContent(/Loading import history/);
  expect(screen.queryByText(/No retained catalogue sources/)).toBeNull();
  await act(async () => resolve(page([])));
  expect(await screen.findByText(/No retained catalogue sources/)).toBeVisible();
});

it("hides cached rows on failed refresh and offers a bounded retry without private prose", async () => {
  controls.read
    .mockResolvedValueOnce(page([source]))
    .mockRejectedValueOnce(new Error("PRIVATE backend detail"))
    .mockResolvedValue(page([]));
  mount();
  await screen.findByText(source.filename);
  await userEvent.click(screen.getByRole("button", { name: "Refresh import history" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("Import history could not be loaded.");
  expect(screen.queryByText(source.filename)).toBeNull();
  expect(screen.queryByText(/No retained catalogue sources/)).toBeNull();
  expect(document.body.textContent).not.toContain("PRIVATE");
  await userEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText(/No retained catalogue sources/)).toBeVisible();
  expect(controls.read).toHaveBeenCalledTimes(3);
});

it("uses the server cursor and stops when the next page is complete", async () => {
  const second = {
    ...source,
    id: "0199e000-0000-7000-8000-000000000006",
    file_id: "0199e000-0000-7000-8000-000000000007",
    filename: "TEST next catalogue.csv",
  };
  controls.read
    .mockResolvedValueOnce(page([source], "TEST-next"))
    .mockResolvedValueOnce(page([second]));
  mount();
  await screen.findByText(source.filename);
  await userEvent.click(screen.getByRole("button", { name: "Load more import sources" }));
  expect(await screen.findByText(second.filename)).toBeVisible();
  expect(controls.read.mock.calls[1]![1]).toBe("TEST-next");
  expect(screen.queryByRole("button", { name: "Load more import sources" })).toBeNull();
});

it("rejects repeated source rows across pages rather than hiding duplicates", async () => {
  controls.read
    .mockResolvedValueOnce(page([source], "TEST-next"))
    .mockResolvedValueOnce(page([source]));
  mount();
  await screen.findByText(source.filename);
  await userEvent.click(screen.getByRole("button", { name: "Load more import sources" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Import history could not be verified.",
  );
  expect(screen.queryByText(source.filename)).toBeNull();
});

it("does not request or display rows for unbound, loading, transitioning or unavailable contexts", () => {
  const changes = [
    { tenant: "0199e000-0000-7000-8000-000000000099" },
    { subject: "TEST-foreign" },
    { allowed: false },
    { loading: true },
    { transitioning: true },
    { enabled: false },
  ];
  for (const change of changes) {
    const before = { ...controls };
    Object.assign(controls, change);
    const view = mount();
    expect(controls.read).not.toHaveBeenCalled();
    expect(view.container.textContent).toBe("");
    view.unmount();
    Object.assign(controls, before);
  }
});

it("availability failure is explicit and never exposes its private error", () => {
  controls.availabilityError = true;
  mount();
  expect(screen.getByRole("alert")).toHaveTextContent("Import availability could not be checked.");
  expect(controls.read).not.toHaveBeenCalled();
  expect(document.body.textContent).not.toContain("PRIVATE");
});

it("drops a late prior account result and aborts its query when scope changes", async () => {
  let old!: (value: unknown) => void;
  controls.read.mockReturnValueOnce(
    new Promise((resolve) => {
      old = resolve;
    }),
  );
  const view = mount();
  await waitFor(() => expect(controls.read).toHaveBeenCalledTimes(1));
  const signal = controls.read.mock.calls[0]![2] as AbortSignal;
  const next = {
    ...scope,
    subject: "TEST-next-reader",
    outletId: "0199e000-0000-7000-8000-000000000009",
  };
  controls.subject = next.subject;
  controls.read.mockResolvedValue(
    page([{ ...source, outlet_id: next.outletId, filename: "TEST current catalogue.csv" }]),
  );
  view.rerender(view.tree(next));
  expect(await screen.findByText("TEST current catalogue.csv")).toBeVisible();
  expect(signal.aborted).toBe(true);
  await act(async () => old(page([source])));
  expect(screen.queryByText(source.filename)).toBeNull();
});

it("renders untrusted file labels as text", async () => {
  const filename = "TEST <img src=x onerror=alert(1)>.csv";
  controls.read.mockResolvedValue(page([{ ...source, filename }]));
  const view = mount();
  expect(await screen.findByText(filename)).toBeVisible();
  expect(view.container.querySelector("img")).toBeNull();
});

it("opens only an available source for gated header inspection", async () => {
  controls.inspection = true;
  controls.read.mockResolvedValue(
    page([{ ...source, source_status: "available", sheet_names: [] }]),
  );
  controls.columns.mockResolvedValue({ columns: [{ position: 1, header: "TEST local code" }] });
  mount();
  await userEvent.click(await screen.findByRole("button", { name: `Inspect ${source.filename}` }));
  expect(await screen.findByText("TEST local code")).toBeVisible();
  expect(await screen.findByText("No retained preview for this source.")).toBeVisible();
  expect(controls.latest).toHaveBeenCalledWith(scope, source.id, expect.any(AbortSignal));
  expect(controls.columns).toHaveBeenCalledWith(
    scope,
    expect.objectContaining({ id: source.id }),
    "",
    expect.any(AbortSignal),
  );
});
