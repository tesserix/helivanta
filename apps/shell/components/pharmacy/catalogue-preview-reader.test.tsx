import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ApiError } from "@helivanta/api";
import { afterEach, expect, it, vi } from "vitest";
import { CataloguePreviewReader } from "./catalogue-preview-reader";
import { NavigationGuardProvider } from "@helivanta/ui";
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("./catalogue-row-selection", () => ({
  CatalogueRowSelection: ({
    scope,
    sourceRow,
  }: {
    scope: { rowId: string };
    sourceRow: number;
  }) => (
    <p>
      TEST proposal row {sourceRow}: {scope.rowId}
    </p>
  ),
}));
const controls = vi.hoisted(() => ({
  head: vi.fn(),
  rows: vi.fn(),
  allowed: true,
  enabled: true,
  validationEnabled: false,
  subject: "TEST-reader",
}));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  readPharmacyCatalogueLatestPreview: controls.head,
  readPharmacyCataloguePreviewRows: controls.rows,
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
    available: (key: string) =>
      key === "pharmacy_catalogue_identity"
        ? controls.validationEnabled
        : key !== "unreleased" && controls.enabled,
  }),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-reader",
};
const source = {
  id: "0199e000-0000-7000-8000-000000000004",
  file_id: "0199e000-0000-7000-8000-000000000005",
  sha256: "a".repeat(64),
  source_version: 4,
};
const receipt = {
  id: "0199e000-0000-7000-8000-000000000006",
  batch_id: source.id,
  outlet_id: scope.outletId,
  file_id: source.file_id,
  actor_subject: "TEST-original",
  source_version: 4,
  source_sha256: source.sha256,
  parser_version: "catalogue-source-v1",
  staging_version: "catalogue-staging-v1",
  mapping_sha256: "b".repeat(64),
  preview_version: 1,
  sheet_name: "",
  columns: [{ header: "Code", field: "local_code" }],
  row_count: 1,
  ignored_blank_rows: 2,
  blocking_row_count: 0,
  status: "staged",
  created_at: "2026-12-07T00:00:00Z",
};
const row = {
  id: "0199e000-0000-7000-8000-000000000007",
  preview_id: receipt.id,
  source_row: 2,
  local_code: "TEST-code",
  fields: [{ field: "local_code", kind: "text", text: "TEST private item" }],
  source_issues: [],
  concerns: [],
  created_at: receipt.created_at,
};
const page = (data: unknown[], next: string | null = null) => ({
  data,
  page: { next_cursor: next, has_more: next !== null },
});
function mount() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
  });
  const tree = (current = source, account = scope) => (
    <QueryClientProvider client={client}>
      <NavigationGuardProvider>
        <CataloguePreviewReader scope={account} source={current} />
      </NavigationGuardProvider>
    </QueryClientProvider>
  );
  return { ...render(tree()), tree };
}
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  controls.allowed = true;
  controls.enabled = true;
  controls.validationEnabled = false;
  controls.subject = scope.subject;
});
it("opens a named row proposal without removing its original concerns", async () => {
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: { ...receipt, actor_subject: scope.subject },
  });
  controls.rows.mockResolvedValue(
    page([{ ...row, concerns: [{ code: "missing_name", field: "local_code" }] }]),
  );
  mount();
  await userEvent.click(await screen.findByRole("button", { name: "Show retained rows" }));
  await userEvent.click(
    await screen.findByRole("button", { name: "Review source proposal for row 2" }),
  );
  expect(await screen.findByText(`TEST proposal row 2: ${row.id}`)).toBeVisible();
  expect(screen.getByText(/Mapping: missing name/)).toBeVisible();
});
it("shows a verified empty retained preview without inventing rows or staging a command", async () => {
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: null,
  });
  mount();
  expect(await screen.findByText("No retained preview for this source.")).toBeVisible();
  expect(controls.head).toHaveBeenCalledWith(scope, source.id, expect.any(AbortSignal));
  expect(controls.rows).not.toHaveBeenCalled();
});
it("opens only the requested preview's bounded original rows and keeps source text inert", async () => {
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: receipt,
  });
  controls.rows.mockResolvedValue(
    page([
      {
        ...row,
        fields: [{ field: "local_code", kind: "text", text: "TEST <img src=x> =SUM(A1)" }],
      },
    ]),
  );
  const view = mount();
  expect(await screen.findByText("Retained preview revision 1")).toBeVisible();
  expect(controls.rows).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole("button", { name: "Show retained rows" }));
  expect(await screen.findByText("TEST <img src=x> =SUM(A1)")).toBeVisible();
  expect(screen.getByRole("columnheader", { name: "Source row" })).toBeVisible();
  expect(controls.rows).toHaveBeenCalledWith(
    scope,
    source.id,
    receipt.id,
    null,
    expect.any(AbortSignal),
  );
  expect(view.container.querySelector("img")).toBeNull();
  expect(view.container.textContent).not.toContain(source.sha256);
  expect(view.container.textContent).not.toContain(receipt.mapping_sha256);
  expect(screen.getByText(/does not approve medicines or change stock/)).toBeVisible();
});
it("hides cached private rows after a refused latest-preview refresh", async () => {
  controls.head
    .mockResolvedValueOnce({ batch_id: source.id, outlet_id: scope.outletId, preview: receipt })
    .mockRejectedValueOnce(new ApiError("forbidden", "PRIVATE owner error", 403));
  controls.rows.mockResolvedValue(page([row]));
  mount();
  await userEvent.click(await screen.findByRole("button", { name: "Show retained rows" }));
  await screen.findByText("TEST private item");
  await userEvent.click(screen.getByRole("button", { name: "Refresh retained preview" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(/don't have access/);
  expect(screen.queryByText("TEST private item")).toBeNull();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  expect(document.body.textContent).not.toContain("PRIVATE");
});
it("refuses overlapping rows across cursor pages instead of quietly deduplicating them", async () => {
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: { ...receipt, row_count: 2 },
  });
  controls.rows
    .mockResolvedValueOnce(page([row], "TEST-next"))
    .mockResolvedValueOnce(page([{ ...row, id: source.id }]));
  mount();
  await userEvent.click(await screen.findByRole("button", { name: "Show retained rows" }));
  await screen.findByText("TEST private item");
  await userEvent.click(screen.getByRole("button", { name: "Load more retained rows" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Retained rows could not be verified.",
  );
  expect(screen.queryByText("TEST private item")).toBeNull();
  expect(controls.rows.mock.calls[1]![3]).toBe("TEST-next");
});
it.each([
  { row_count: 2, rows: [row] },
  {
    row_count: 1,
    rows: [
      { ...row, fields: [{ field: "unpublished_field", kind: "text", text: "PRIVATE invalid" }] },
    ],
  },
  { row_count: 1, rows: [{ ...row, fields: [...row.fields, ...row.fields] }] },
])("does not display incomplete or ambiguous mapped row data", async (value) => {
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: { ...receipt, row_count: value.row_count },
  });
  controls.rows.mockResolvedValue(page(value.rows));
  mount();
  await userEvent.click(await screen.findByRole("button", { name: "Show retained rows" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Retained rows could not be verified.",
  );
  expect(document.body.textContent).not.toContain("PRIVATE");
  expect(screen.queryByText("TEST private item")).toBeNull();
});
it("distinguishes unavailable history from a verified empty head and retries explicitly", async () => {
  let fail!: (value: Error) => void;
  controls.head
    .mockReturnValueOnce(
      new Promise((_done, reject) => {
        fail = reject;
      }),
    )
    .mockResolvedValue({ batch_id: source.id, outlet_id: scope.outletId, preview: null });
  mount();
  expect(screen.getByRole("status")).toHaveTextContent("Loading retained preview");
  expect(screen.queryByText("No retained preview for this source.")).toBeNull();
  await act(async () => fail(new Error("PRIVATE history trace")));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Retained preview could not be verified.",
  );
  expect(controls.head).toHaveBeenCalledTimes(1);
  expect(document.body.textContent).not.toContain("PRIVATE");
  await userEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText("No retained preview for this source.")).toBeVisible();
});
it("discards late rows when the selected source revision changes", async () => {
  let finish!: (value: unknown) => void;
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: receipt,
  });
  controls.rows.mockReturnValueOnce(
    new Promise((done) => {
      finish = done;
    }),
  );
  const view = mount();
  await userEvent.click(await screen.findByRole("button", { name: "Show retained rows" }));
  await waitFor(() => expect(controls.rows).toHaveBeenCalledTimes(1));
  const signal = controls.rows.mock.calls[0]![4] as AbortSignal;
  view.rerender(view.tree({ ...source, source_version: 5 }));
  expect(await screen.findByText(/Source preparation changed since this preview/)).toBeVisible();
  expect(signal.aborted).toBe(true);
  await act(async () => finish(page([row])));
  expect(screen.queryByText("TEST private item")).toBeNull();
  expect(screen.getByRole("button", { name: "Show retained rows" })).toHaveAttribute(
    "aria-expanded",
    "false",
  );
});
it.each(["permission", "release", "account"])(
  "withholds all preview reads when %s is unavailable",
  (kind) => {
    if (kind === "permission") controls.allowed = false;
    if (kind === "release") controls.enabled = false;
    if (kind === "account") controls.subject = "TEST-foreign";
    const view = mount();
    expect(view.container.textContent).toBe("");
    expect(controls.head).not.toHaveBeenCalled();
    expect(controls.rows).not.toHaveBeenCalled();
  },
);

it("drops pending private row results when the reader account changes", async () => {
  let finish!: (value: unknown) => void;
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: receipt,
  });
  controls.rows.mockReturnValueOnce(
    new Promise((done) => {
      finish = done;
    }),
  );
  const view = mount();
  await userEvent.click(await screen.findByRole("button", { name: "Show retained rows" }));
  await waitFor(() => expect(controls.rows).toHaveBeenCalledTimes(1));
  const signal = controls.rows.mock.calls[0]![4] as AbortSignal;
  controls.subject = "TEST-new-reader";
  view.rerender(view.tree(source, { ...scope, subject: controls.subject }));
  expect(await screen.findByRole("button", { name: "Show retained rows" })).toHaveAttribute(
    "aria-expanded",
    "false",
  );
  expect(signal.aborted).toBe(true);
  await act(async () => finish(page([row])));
  expect(screen.queryByText("TEST private item")).toBeNull();
});
it.each([{ file_id: source.id }, { source_sha256: "c".repeat(64) }])(
  "refuses a retained preview that does not match the immutable selected file",
  async (change) => {
    controls.head.mockResolvedValue({
      batch_id: source.id,
      outlet_id: scope.outletId,
      preview: { ...receipt, ...change },
    });
    const view = mount();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Retained preview could not be verified.",
    );
    expect(screen.queryByRole("button", { name: "Show retained rows" })).toBeNull();
    expect(controls.rows).not.toHaveBeenCalled();
    expect(view.container.textContent).not.toContain(source.sha256);
  },
);

it("places the classified identity check beside the original actor's retained preview", async () => {
  controls.subject = scope.subject;
  controls.validationEnabled = true;
  controls.head.mockResolvedValue({
    batch_id: source.id,
    outlet_id: scope.outletId,
    preview: { ...receipt, actor_subject: scope.subject },
  });
  mount();
  expect(
    await screen.findByRole("region", { name: "Medicine identity check" }),
  ).toBeInTheDocument();
});
