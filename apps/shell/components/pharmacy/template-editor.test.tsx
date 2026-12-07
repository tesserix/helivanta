import userEvent from "@testing-library/user-event";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { TemplateEditor } from "./template-editor";
const state = vi.hoisted(() => ({ products: vi.fn(), formulations: vi.fn(), submit: vi.fn() }));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  readPharmacyTemplateProducts: (...args: unknown[]) => state.products(...args),
  searchPharmacyTemplateFormulations: (...args: unknown[]) => state.formulations(...args),
}));
vi.mock("./use-template-command", () => ({
  useTemplateCommand: () => ({
    reference: null,
    storageError: "",
    notice: "",
    busy: false,
    missing: false,
    hasIntent: false,
    submit: state.submit,
  }),
}));
vi.mock("@helivanta/ui", async (original) => ({
  ...(await original<typeof import("@helivanta/ui")>()),
  useLeaveGuard: vi.fn(),
  useConfirmLeave: () => (go: () => void) => go(),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-editor",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
};
const product = {
  id: "0199e000-0000-7000-8000-000000000004",
  outlet_id: scope.outletId,
  version: 2,
  sku: "TEST-CODE",
  brand_name: "TEST preparation",
  generic_name: "TEST composition",
  dosage_form: "capsule",
  route: "oral",
  unit_of_issue: "capsule",
  status: "active" as const,
};
afterEach(() => vi.resetAllMocks());
it("lets an editor explicitly choose a current local item and saves its exact version and issue unit", async () => {
  state.products.mockResolvedValue({
    data: [product],
    page: { next_cursor: null, has_more: false },
  });
  renderWithProviders(
    <TemplateEditor scope={scope} canWrite onVerified={vi.fn()} onClose={vi.fn()} />,
  );
  fireEvent.change(await screen.findByLabelText("Template name"), {
    target: { value: "TEST kit" },
  });
  fireEvent.change(screen.getByLabelText("Requested start date"), {
    target: { value: "2099-01-01" },
  });
  fireEvent.change(screen.getByLabelText("Reason for this version"), {
    target: { value: "TEST configuration" },
  });
  fireEvent.change(screen.getByLabelText("Find a requirement"), { target: { value: "TEST" } });
  fireEvent.click(screen.getByRole("button", { name: "Search requirements" }));
  fireEvent.click(await screen.findByRole("button", { name: /Choose TEST preparation/ }));
  fireEvent.change(screen.getByLabelText("Quantity for TEST preparation"), {
    target: { value: "3" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Record template version" }));
  await waitFor(() => expect(state.submit).toHaveBeenCalledTimes(1));
  expect(state.submit.mock.calls[0]![1]).toMatchObject({
    expected_version: 0,
    name: "TEST kit",
    lines: [
      {
        kind: "product",
        product_id: product.id,
        product_version: 2,
        quantity_units: 3,
        unit_of_issue: "capsule",
      },
    ],
  });
  expect(screen.queryByLabelText("Issue unit for TEST preparation")).not.toBeInTheDocument();
});
it("does not query or allow a write without current editor authority", async () => {
  renderWithProviders(
    <TemplateEditor scope={scope} canWrite={false} onVerified={vi.fn()} onClose={vi.fn()} />,
  );
  expect(screen.queryByRole("button", { name: "Record template version" })).not.toBeInTheDocument();
  expect(state.products).not.toHaveBeenCalled();
  expect(state.formulations).not.toHaveBeenCalled();
});
it("keeps generic formulation identity without adopting a branded pack and requires an explicit issue unit", async () => {
  const generic = {
    product_id: product.id,
    version_id: product.id,
    formulation_id: scope.pharmacyId,
    formulation_version_id: scope.outletId,
    formulation_label: "TEST generic formulation",
    brand_name: "TEST hidden brand",
    dose_form: "capsule",
    route: "oral",
    ingredients: [
      {
        inn_name: "TEST molecule",
        strength_value: "5",
        strength_unit: "mg",
        per_value: null,
        per_unit: null,
      },
    ],
  };
  state.formulations.mockResolvedValue({
    data: [generic, { ...generic, product_id: scope.tenantId }],
    matching: "prefix",
    truncated: true,
  });
  renderWithProviders(
    <TemplateEditor scope={scope} canWrite onVerified={vi.fn()} onClose={vi.fn()} />,
  );
  fireEvent.change(await screen.findByLabelText("Template name"), {
    target: { value: "TEST generic kit" },
  });
  fireEvent.change(screen.getByLabelText("Requested start date"), {
    target: { value: "2099-01-01" },
  });
  fireEvent.change(screen.getByLabelText("Reason for this version"), {
    target: { value: "TEST configuration" },
  });
  const user = userEvent.setup();
  await user.click(screen.getByRole("combobox", { name: "Requirement type" }));
  await user.click(screen.getByRole("option", { name: "Generic formulation" }));
  fireEvent.change(screen.getByLabelText("Find a requirement"), { target: { value: "TEST" } });
  fireEvent.click(screen.getByRole("button", { name: "Search requirements" }));
  const choice = await screen.findAllByRole("button", { name: "Choose TEST generic formulation" });
  expect(choice).toHaveLength(1);
  expect(screen.queryByText("TEST hidden brand")).not.toBeInTheDocument();
  expect(screen.getByText(/Only the first source matches/)).toBeVisible();
  fireEvent.click(choice[0]!);
  fireEvent.change(screen.getByLabelText("Find a requirement"), {
    target: { value: "TEST another" },
  });
  expect(screen.getByText("TEST molecule 5 mg")).toBeVisible();
  fireEvent.change(screen.getByLabelText("Quantity for TEST generic formulation"), {
    target: { value: "2" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Record template version" }));
  expect(await screen.findByRole("alert")).toBeVisible();
  expect(state.submit).not.toHaveBeenCalled();
  fireEvent.change(screen.getByLabelText("Issue unit for TEST generic formulation"), {
    target: { value: "capsule" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Record template version" }));
  await waitFor(() => expect(state.submit).toHaveBeenCalledTimes(1));
  expect(state.submit.mock.calls[0]![1].lines).toEqual([
    {
      kind: "generic",
      formulation_id: scope.pharmacyId,
      formulation_version_id: scope.outletId,
      quantity_units: 2,
      unit_of_issue: "capsule",
    },
  ]);
});
it("hides stale search matches as soon as the query changes", async () => {
  state.products.mockResolvedValue({
    data: [product],
    page: { next_cursor: null, has_more: false },
  });
  renderWithProviders(
    <TemplateEditor scope={scope} canWrite onVerified={vi.fn()} onClose={vi.fn()} />,
  );
  fireEvent.change(await screen.findByLabelText("Find a requirement"), {
    target: { value: "TEST" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Search requirements" }));
  expect(await screen.findByRole("button", { name: /Choose TEST preparation/ })).toBeVisible();
  fireEvent.change(screen.getByLabelText("Find a requirement"), { target: { value: "different" } });
  expect(screen.queryByRole("button", { name: /Choose TEST preparation/ })).not.toBeInTheDocument();
});
it("revises the exact retained source version without relabelling it from the current catalogue", async () => {
  const line = {
    kind: "product" as const,
    product_id: product.id,
    product_version: 1,
    quantity_units: 4,
    unit_of_issue: "piece",
  };
  const revision = {
    id: scope.tenantId,
    template_id: scope.pharmacyId,
    outlet_id: scope.outletId,
    version: 2,
    actor_subject: scope.subject,
    created_at: "2026-12-06T00:00:00Z",
    name: "TEST prior template",
    state: "active" as const,
    surgery_kit: false,
    effective_from: "2026-12-06",
    reason: "TEST prior reason",
    lines: [line],
  };
  const snapshot = {
    revision_id: revision.id,
    template_id: revision.template_id,
    outlet_id: scope.outletId,
    items: [
      {
        requirement: line,
        label: "TEST original item",
        local_code: "TEST-OLD",
        dose_form: "tablet",
        route: "oral",
        composition: "TEST original composition",
      },
    ],
  };
  renderWithProviders(
    <TemplateEditor
      scope={scope}
      canWrite
      revision={revision}
      snapshot={snapshot}
      onVerified={vi.fn()}
      onClose={vi.fn()}
    />,
  );
  expect(await screen.findByText("TEST original item")).toBeVisible();
  fireEvent.change(screen.getByLabelText("Requested start date"), {
    target: { value: "2099-01-01" },
  });
  fireEvent.change(screen.getByLabelText("Reason for this version"), {
    target: { value: "TEST new reason" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Record template version" }));
  await waitFor(() => expect(state.submit).toHaveBeenCalledTimes(1));
  expect(state.submit.mock.calls[0]![0]).toBe(revision.template_id);
  expect(state.submit.mock.calls[0]![1]).toMatchObject({ expected_version: 2, lines: [line] });
  expect(state.products).not.toHaveBeenCalled();
});
it("reports a source access refusal to the owning workspace", async () => {
  const refusal = new Error("TEST source unavailable");
  state.products.mockRejectedValue(refusal);
  const sourceError = vi.fn();
  renderWithProviders(
    <TemplateEditor
      scope={scope}
      canWrite
      onSourceError={sourceError}
      onVerified={vi.fn()}
      onClose={vi.fn()}
    />,
  );
  fireEvent.change(await screen.findByLabelText("Find a requirement"), {
    target: { value: "TEST" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Search requirements" }));
  await waitFor(() => expect(sourceError).toHaveBeenCalledWith(refusal));
  expect(screen.getByRole("alert")).toHaveTextContent("Local items could not be loaded");
});
