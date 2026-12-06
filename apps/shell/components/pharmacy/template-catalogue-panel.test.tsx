import { useState } from "react";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { ApiError } from "@helivanta/api";
import { TemplateCataloguePanel } from "./template-catalogue-panel";

const state = vi.hoisted(() => ({
  feature: true,
  transition: false,
  read: true,
  subject: "TEST-reader",
  tenantId: "0199e000-0000-7000-8000-000000000001",
  list: vi.fn(),
  history: vi.fn(),
  sources: vi.fn(),
}));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  usePermissions: () => ({
    tenantId: state.tenantId,
    subject: state.subject,
    isLoading: false,
    can: () => state.read,
  }),
  useReleaseCapabilities: () => ({
    isLoading: false,
    isTransitioning: state.transition,
    error: null,
    available: (key: string) => key !== "unreleased" || state.feature,
    refresh: vi.fn(),
  }),
  readPharmacyTemplateList: (...args: unknown[]) => state.list(...args),
  readPharmacyTemplateHistory: (...args: unknown[]) => state.history(...args),
  readPharmacyTemplateSnapshot: (...args: unknown[]) => state.sources(...args),
}));
vi.mock("./template-editor", () => ({
  TemplateEditor: ({ onSourceError }: { onSourceError: (error: unknown) => void }) => (
    <div>
      <p>TEST editor mounted</p>
      <button
        type="button"
        onClick={() => onSourceError(new ApiError("forbidden", "TEST revoked", 403))}
      >
        TEST revoke source access
      </button>
    </div>
  ),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-reader",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
};
const id = (n: number) => `0199e000-0000-7000-8000-00000000000${n}`;
const row = (version = 2, template = id(4)) => ({
  id: id(4 + version),
  outlet_id: scope.outletId,
  template_id: template,
  version,
  name: "TEST kit",
  state: "active" as const,
  surgery_kit: true,
  effective_from: "2099-01-01",
  reason: `TEST reason ${version}`,
  actor_subject: "TEST-original-writer",
  created_at: "2026-12-06T00:00:00Z",
  lines: [
    {
      kind: "product" as const,
      product_id: id(8),
      product_version: 1,
      quantity_units: 2,
      unit_of_issue: "piece",
    },
  ],
});
const page = (data: ReturnType<typeof row>[], next: string | null = null) => ({
  data,
  page: { has_more: next !== null, next_cursor: next },
});
const source = (version = 2) => ({
  revision_id: row(version).id,
  template_id: id(4),
  outlet_id: scope.outletId,
  items: [
    {
      requirement: row(version).lines[0],
      label: `TEST original item ${version}`,
      local_code: "TEST-CODE",
      dose_form: "device",
      route: "not applicable",
      composition: "TEST retained composition",
    },
  ],
});
function ready() {
  state.list.mockResolvedValue(page([row()]));
  state.history.mockResolvedValue(page([row(), row(1)]));
  state.sources.mockImplementation(async (_scope: unknown, record: ReturnType<typeof row>) =>
    source(record.version),
  );
}
afterEach(() => {
  state.feature = true;
  state.transition = false;
  state.read = true;
  state.subject = scope.subject;
  state.tenantId = scope.tenantId;
  vi.clearAllMocks();
  state.list.mockReset();
  state.history.mockReset();
  state.sources.mockReset();
});
it.each(["off", "transition", "wrong-account", "no-permission"])(
  "does not request private configurations when %s",
  async (mode) => {
    state.feature = mode !== "off";
    state.transition = mode === "transition";
    state.subject = mode === "wrong-account" ? "TEST-other" : scope.subject;
    state.read = mode !== "no-permission";
    renderWithProviders(<TemplateCataloguePanel scope={scope} />);
    expect(state.list).not.toHaveBeenCalled();
    expect(state.history).not.toHaveBeenCalled();
    expect(state.sources).not.toHaveBeenCalled();
    expect(screen.queryByText("TEST kit")).not.toBeInTheDocument();
  },
);
it("distinguishes unavailable data from an authorized empty collection", async () => {
  state.list.mockRejectedValue(new ApiError("unavailable", "TEST unavailable", 503));
  renderWithProviders(<TemplateCataloguePanel scope={scope} />);
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Template configurations could not be loaded",
  );
  expect(
    screen.queryByText("No template configurations have been recorded."),
  ).not.toBeInTheDocument();
});
it("loads canonical original requirements and lets the reader select a prior version", async () => {
  ready();
  renderWithProviders(<TemplateCataloguePanel scope={scope} timeZone="Asia/Kolkata" />);
  fireEvent.click(await screen.findByRole("button", { name: "Open TEST kit" }));
  expect(await screen.findByText("TEST original item 2")).toBeInTheDocument();
  expect(screen.getByText("2 piece")).toBeInTheDocument();
  fireEvent.click(await screen.findByRole("button", { name: "View version 1" }));
  expect(await screen.findByText("TEST original item 1")).toBeInTheDocument();
  expect(screen.queryByText("TEST original item 2")).not.toBeInTheDocument();
  expect(state.sources).toHaveBeenLastCalledWith(
    scope,
    expect.objectContaining({ id: row(1).id }),
    expect.any(AbortSignal),
  );
});
it("does not let a late description overwrite the newly selected version", async () => {
  ready();
  let late!: (value: unknown) => void;
  state.sources.mockImplementation(async (_scope: unknown, record: ReturnType<typeof row>) =>
    record.version === 2
      ? new Promise((resolve) => {
          late = resolve;
        })
      : source(1),
  );
  renderWithProviders(<TemplateCataloguePanel scope={scope} />);
  fireEvent.click(await screen.findByRole("button", { name: "Open TEST kit" }));
  fireEvent.click(await screen.findByRole("button", { name: "View version 1" }));
  expect(await screen.findByText("TEST original item 1")).toBeInTheDocument();
  await act(async () => {
    late(source(2));
  });
  expect(screen.queryByText("TEST original item 2")).not.toBeInTheDocument();
  expect(screen.getByText("TEST original item 1")).toBeInTheDocument();
});
it("continues discovery with the owner's cursor", async () => {
  ready();
  state.list.mockImplementation(async (_scope: unknown, cursor: string | null) =>
    cursor === null
      ? page([row()], "TEST-next")
      : page([{ ...row(1, id(9)), name: "TEST second kit" }]),
  );
  renderWithProviders(<TemplateCataloguePanel scope={scope} />);
  fireEvent.click(await screen.findByRole("button", { name: "Load more templates" }));
  expect(await screen.findByRole("button", { name: "Open TEST second kit" })).toBeInTheDocument();
  expect(state.list).toHaveBeenCalledWith(scope, "TEST-next", expect.any(AbortSignal));
});
it("clears descriptions while checking access and after an outlet grant is revoked", async () => {
  ready();
  let refuse!: (error: unknown) => void;
  renderWithProviders(<TemplateCataloguePanel scope={scope} />);
  fireEvent.click(await screen.findByRole("button", { name: "Open TEST kit" }));
  await screen.findByText("TEST original item 2");
  state.list.mockImplementation(
    () =>
      new Promise((_resolve, reject) => {
        refuse = reject;
      }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Refresh templates" }));
  await waitFor(() => expect(screen.queryByText("TEST original item 2")).not.toBeInTheDocument());
  await act(async () => {
    refuse(new ApiError("not_found", "TEST unavailable", 404));
  });
  expect(await screen.findByRole("alert")).toHaveTextContent("Template records are not available");
  expect(screen.queryByText("TEST kit")).not.toBeInTheDocument();
  expect(screen.queryByText("TEST original item 2")).not.toBeInTheDocument();
});
it("removes a previous outlet's descriptions before another outlet finishes loading", async () => {
  ready();
  let changeScope!: (value: typeof scope) => void;
  function OutletFixture() {
    const [current, setCurrent] = useState(scope);
    changeScope = setCurrent;
    return <TemplateCataloguePanel scope={current} />;
  }
  renderWithProviders(<OutletFixture />);
  fireEvent.click(await screen.findByRole("button", { name: "Open TEST kit" }));
  await screen.findByText("TEST original item 2");
  state.list.mockReturnValue(new Promise(() => {}));
  act(() => changeScope({ ...scope, outletId: id(9) }));
  expect(screen.queryByText("TEST original item 2")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Open TEST kit" })).not.toBeInTheDocument();
});

it.each(["off", "transition", "wrong-account", "no-permission"])(
  "removes already loaded facts on %s",
  async (mode) => {
    ready();
    let rerenderScope!: (value: typeof scope) => void;
    function AccountFixture() {
      const [current, setCurrent] = useState(scope);
      rerenderScope = setCurrent;
      return <TemplateCataloguePanel scope={current} />;
    }
    renderWithProviders(<AccountFixture />);
    fireEvent.click(await screen.findByRole("button", { name: "Open TEST kit" }));
    await screen.findByText("TEST original item 2");
    state.feature = mode !== "off";
    state.transition = mode === "transition";
    state.subject = mode === "wrong-account" ? "TEST-next" : scope.subject;
    state.read = mode !== "no-permission";
    act(() => rerenderScope({ ...scope }));
    expect(screen.queryByText("TEST original item 2")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Open TEST kit" })).not.toBeInTheDocument();
  },
);

it("rechecks restored access without reopening a stale private selection", async () => {
  ready();
  state.sources.mockRejectedValue(new ApiError("not_found", "TEST unavailable", 404));
  renderWithProviders(<TemplateCataloguePanel scope={scope} />);
  fireEvent.click(await screen.findByRole("button", { name: "Open TEST kit" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("Template records are not available");
  expect(screen.queryByRole("button", { name: "Open TEST kit" })).not.toBeInTheDocument();
  state.sources.mockResolvedValue(source());
  fireEvent.click(screen.getByRole("button", { name: "Check current template access" }));
  expect(await screen.findByRole("button", { name: "Open TEST kit" })).toBeInTheDocument();
  expect(screen.queryByText("TEST original item 2")).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Open TEST kit" }));
  expect(await screen.findByText("TEST original item 2")).toBeInTheDocument();
});

it("opens the editor only with explicit outlet write access and drops it on authority loss", async () => {
  state.list.mockResolvedValue(page([]));
  function Authority() {
    const [writable, setWritable] = useState(false);
    return (
      <>
        <button type="button" onClick={() => setWritable((value) => !value)}>
          TEST toggle editor authority
        </button>
        <TemplateCataloguePanel scope={scope} writable={writable} />
      </>
    );
  }
  renderWithProviders(<Authority />);
  expect(screen.queryByRole("button", { name: "New or recover template" })).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "TEST toggle editor authority" }));
  fireEvent.click(screen.getByRole("button", { name: "New or recover template" }));
  expect(screen.getByText("TEST editor mounted")).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "TEST toggle editor authority" }));
  expect(screen.queryByText("TEST editor mounted")).not.toBeInTheDocument();
});
it("hides the entire private workspace after a source lookup scope refusal", async () => {
  state.list.mockResolvedValue(page([row()]));
  renderWithProviders(<TemplateCataloguePanel scope={scope} writable />);
  await screen.findByRole("button", { name: "Open TEST kit" });
  fireEvent.click(screen.getByRole("button", { name: "New or recover template" }));
  fireEvent.click(screen.getByRole("button", { name: "TEST revoke source access" }));
  expect(screen.queryByText("TEST editor mounted")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Open TEST kit" })).not.toBeInTheDocument();
  expect(screen.getByRole("alert")).toHaveTextContent("current account");
});
