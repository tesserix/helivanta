import { act, screen, within, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { NavigationGuardProvider } from "@helivanta/ui";
import { renderWithProviders } from "@helivanta/api/testing";
import { focusManager } from "@tanstack/react-query";
import { LowStockPanel } from "./low-stock-panel";
import { ConsumptionEvidence } from "./consumption-evidence";
import { useState } from "react";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
const scope = {
  tenantId: "0199e000-0000-7000-8000-0000000000aa",
  pharmacyId: "0199e000-0000-7000-8000-000000000010",
  outletId: "0199e000-0000-7000-8000-000000000001",
};
const product = {
  id: "0199e000-0000-7000-8000-000000000002",
  version: 1,
  outlet_id: scope.outletId,
  brand_name: "TEST Medicine",
  sku: "TEST-MED",
  unit_of_issue: "capsule",
  status: "active",
};
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const page = (data: unknown[]) => ({ data, page: { has_more: false, next_cursor: null } });
afterEach(() => {
  vi.unstubAllGlobals();
  focusManager.setFocused(undefined);
});
function renderPanel(configure = false, consumption = false) {
  return renderWithProviders(
    <NavigationGuardProvider>
      <LowStockPanel
        scope={scope}
        subject="TEST-reader"
        canConfigure={configure}
        canReviewConsumption={consumption}
      />
    </NavigationGuardProvider>,
  );
}
it("configures a minimum through the narrow product choices while the general catalogue is locked", async () => {
  const fetch = vi.fn(async (url: string) => {
    if (url.includes("/catalogue/reorder-products")) return json(page([product]));
    if (url.endsWith("/reorder-level")) return json({ level: null });
    if (url.includes("/stock/low-products")) return json(page([]));
    return json({ error: "feature_unavailable" }, 404);
  });
  vi.stubGlobal("fetch", fetch);
  const { user } = renderPanel(true);
  await user.click(await screen.findByRole("combobox", { name: "Product" }));
  await user.click(await screen.findByRole("option", { name: "TEST Medicine · TEST-MED" }));
  expect(await screen.findByRole("textbox", { name: "Minimum (capsule)" })).toBeVisible();
  expect(fetch.mock.calls.some(([url]) => url.includes("/catalogue/reorder-products"))).toBe(true);
});
it("shows an inline error and sends no write for a minimum over 1,000,000,000", async () => {
  const fetch = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>(async (url) => {
    if (url.includes("/catalogue/reorder-products")) return json(page([product]));
    if (url.endsWith("/reorder-level")) return json({ level: null });
    if (url.includes("/stock/low-products")) return json(page([]));
    return json({ error: "feature_unavailable" }, 404);
  });
  vi.stubGlobal("fetch", fetch);
  const { user } = renderPanel(true);
  await user.click(await screen.findByRole("combobox", { name: "Product" }));
  await user.click(await screen.findByRole("option", { name: "TEST Medicine · TEST-MED" }));
  // Enable first: a disabled input drops the paste, which would test an empty value instead.
  const enable = await screen.findByRole("checkbox", { name: "Enable low-stock warning" });
  if (!(enable as HTMLInputElement).checked) await user.click(enable);
  const minimum = screen.getByRole("textbox", { name: "Minimum (capsule)" });
  await user.clear(minimum);
  await user.click(minimum);
  await user.paste("12345678901");
  expect(minimum).toHaveValue("12345678901");
  await user.click(screen.getByRole("button", { name: "Save reorder level" }));
  expect(await screen.findByText("Enter a whole number from 0 to 1,000,000,000.")).toBeVisible();
  expect(fetch.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
});
it("keeps unavailable stock distinct from an empty list and never fetches configuration for a reader", async () => {
  const fetch = vi.fn().mockResolvedValue(json({ error: "unavailable" }, 503));
  vi.stubGlobal("fetch", fetch);
  renderPanel();
  expect(await screen.findByText("Low-stock availability could not be loaded.")).toBeVisible();
  expect(screen.queryByText(/No low-stock warnings/)).not.toBeInTheDocument();
  expect(screen.queryByRole("region", { name: "Configure reorder level" })).not.toBeInTheDocument();
  expect(fetch.mock.calls.every(([url]) => String(url).includes("/stock/low-products"))).toBe(true);
});
it("hides an editing baseline when its product projection becomes unavailable and retains the draft for recovery", async () => {
  let available = true;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url.includes("/catalogue/reorder-products"))
        return available ? json(page([product])) : json({ error: "unavailable" }, 503);
      if (url.endsWith("/reorder-level")) return json({ level: null });
      return json(page([]));
    }),
  );
  const { user } = renderPanel(true);
  await user.click(await screen.findByRole("combobox", { name: "Product" }));
  await user.click(await screen.findByRole("option", { name: "TEST Medicine · TEST-MED" }));
  await user.click(await screen.findByRole("checkbox", { name: "Enable low-stock warning" }));
  await user.type(screen.getByRole("textbox", { name: "Minimum (capsule)" }), "9");
  available = false;
  await act(async () => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  expect(await screen.findByText("Products could not be loaded.")).toBeVisible();
  expect(screen.queryByRole("textbox", { name: "Minimum (capsule)" })).not.toBeInTheDocument();
  available = true;
  await user.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() =>
    expect(screen.getByRole("textbox", { name: "Minimum (capsule)" })).toHaveValue("9"),
  );
});
it("distinguishes unconfigured products from a zero-availability warning", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(page([]))));
  renderPanel();
  expect(await screen.findByText(/Products without a minimum are not counted/)).toBeVisible();
});
it("withholds low-stock evidence with an inconsistent outlet date and recovers after refresh", async () => {
  let localDate = "2026-11-20";
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      json(
        page([
          {
            id: product.id,
            outlet_id: scope.outletId,
            sku: product.sku,
            brand_name: product.brand_name,
            unit_of_issue: product.unit_of_issue,
            minimum_units: 10,
            available_units: "4",
            observed_at: "2026-11-20T20:00:00Z",
            local_date: localDate,
            time_zone: "Asia/Kolkata",
          },
        ]),
      ),
    ),
  );
  const { user } = renderPanel();
  expect(await screen.findByText("Low-stock availability could not be loaded.")).toBeVisible();
  expect(screen.queryByText(product.brand_name)).not.toBeInTheDocument();
  expect(screen.queryByText(/No low-stock warnings/)).not.toBeInTheDocument();
  localDate = "2026-11-21";
  await user.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText(product.brand_name)).toBeVisible();
  expect(screen.getByText("4 capsule")).toBeVisible();
});
it("recovers an uncertain committed save by the original command, without a second write", async () => {
  let receipt: Record<string, unknown> | null = null;
  let latest: Record<string, unknown> | null = null;
  let levelReads = 0;
  let productOnPage = true;
  const writes: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      if (init?.method === "PUT") {
        writes.push(url);
        receipt = {
          ...JSON.parse(String(init.body)),
          id: url.split("/").at(-1),
          product_id: product.id,
          outlet_id: scope.outletId,
          version: 1,
          unit_of_issue: product.unit_of_issue,
          recorded_at: "2026-11-20T00:00:00Z",
        };
        latest = receipt;
        throw new TypeError("TEST connection lost after commit");
      }
      if (url.includes("/reorder-levels/")) return json(receipt);
      if (url.endsWith("/reorder-level")) {
        levelReads++;
        return json({ level: latest });
      }
      if (url.endsWith(`/catalogue/reorder-products/${product.id}`)) return json(product);
      if (url.includes("/catalogue/reorder-products"))
        return json(page(productOnPage ? [product] : []));
      if (url.includes("/stock/low-products"))
        return json(
          page(
            receipt
              ? [
                  {
                    id: product.id,
                    outlet_id: scope.outletId,
                    sku: product.sku,
                    brand_name: product.brand_name,
                    unit_of_issue: product.unit_of_issue,
                    minimum_units: Number(latest?.minimum_units ?? 0),
                    available_units: "0",
                    observed_at: "2026-11-20T00:00:00Z",
                    local_date: "2026-11-20",
                    time_zone: "Asia/Kolkata",
                  },
                ]
              : [],
          ),
        );
      throw new Error(`Unexpected request: ${url}`);
    }),
  );
  const { user } = renderPanel(true);
  await user.click(await screen.findByRole("combobox", { name: "Product" }));
  await user.click(await screen.findByRole("option", { name: "TEST Medicine · TEST-MED" }));
  const enabled = await screen.findByRole("checkbox", { name: "Enable low-stock warning" });
  await user.click(enabled);
  await user.type(screen.getByRole("textbox", { name: "Minimum (capsule)" }), "0");
  await user.click(screen.getByRole("button", { name: "Save reorder level" }));
  expect(await screen.findByText(/save could not be confirmed/)).toBeVisible();
  expect(enabled).toBeDisabled();
  latest = Object.assign({}, receipt, {
    id: "0199e000-0000-7000-8000-000000000009",
    minimum_units: 8,
    expected_version: 1,
    version: 2,
  });
  productOnPage = false;
  await act(async () => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  await waitFor(() => expect(levelReads).toBeGreaterThan(1));
  await user.click(await screen.findByRole("button", { name: "Check saved result" }));
  const list = within(screen.getByRole("region", { name: "Low stock" }));
  expect(await list.findByText("TEST Medicine")).toBeVisible();
  expect(list.getAllByText("0 capsule")).toHaveLength(1);
  expect(list.getByText("8 capsule")).toBeVisible();
  await waitFor(() =>
    expect(screen.getByRole("checkbox", { name: "Enable low-stock warning" })).toBeEnabled(),
  );
  expect(await screen.findByText(/Newer product or reorder values/)).toBeVisible();
  expect(screen.getByRole("button", { name: "Save reorder level" })).toBeDisabled();
  await user.click(screen.getByRole("button", { name: "Reload current values" }));
  await waitFor(() =>
    expect(screen.getByRole("textbox", { name: "Minimum (capsule)" })).toHaveValue("8"),
  );
  expect(writes).toHaveLength(1);
});

it("refreshes availability explicitly when stock changes outside this page", async () => {
  let calls = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      calls++;
      return json(
        page(
          calls === 1
            ? []
            : [
                {
                  id: product.id,
                  outlet_id: scope.outletId,
                  sku: product.sku,
                  brand_name: product.brand_name,
                  unit_of_issue: product.unit_of_issue,
                  minimum_units: 10,
                  available_units: "4",
                  observed_at: "2026-11-20T00:00:00Z",
                  local_date: "2026-11-20",
                  time_zone: "Asia/Kolkata",
                },
              ],
        ),
      );
    }),
  );
  const { user } = renderPanel();
  expect(await screen.findByText(/No low-stock warnings/)).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Refresh low-stock warnings" }));
  const list = within(screen.getByRole("region", { name: "Low stock" }));
  expect(await list.findByText("TEST Medicine")).toBeVisible();
  expect(list.getByText("4 capsule")).toBeVisible();
});

it("reviews recorded sales and returns separately and recovers a failed evidence read", async () => {
  let available = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url.includes("/consumption?"))
        return available
          ? json({
              product,
              from_date: "2026-11-20",
              through_date: "2026-11-20",
              local_date: "2026-11-21",
              time_zone: "Asia/Kolkata",
              observed_at: "2026-11-21T00:00:00Z",
              window_start_at: "2026-11-19T18:30:00Z",
              window_end_at: "2026-11-20T18:30:00Z",
              sale_units: "7",
              customer_return_units: "2",
              supplier_dispatch_units: "1",
              movement_count: 3,
            })
          : json({ error: "consumption_evidence_unavailable" }, 503);
      return json(
        page([
          {
            id: product.id,
            outlet_id: scope.outletId,
            sku: product.sku,
            brand_name: product.brand_name,
            unit_of_issue: product.unit_of_issue,
            minimum_units: 10,
            available_units: "4",
            observed_at: "2026-11-20T00:00:00Z",
            local_date: "2026-11-20",
            time_zone: "Asia/Kolkata",
          },
        ]),
      );
    }),
  );
  const { user } = renderPanel(false, true);
  await user.click(
    await screen.findByRole("button", { name: "Review sales and returns for TEST Medicine" }),
  );
  const evidence = within(
    await screen.findByRole("region", { name: "Recorded sales and returns" }),
  );
  expect(
    await evidence.findByText("Recorded sales and returns could not be loaded."),
  ).toBeVisible();
  available = true;
  await user.click(evidence.getByRole("button", { name: "Try again" }));
  expect(await evidence.findByText("7 capsule")).toBeVisible();
  expect(evidence.getByText("2 capsule")).toBeVisible();
  expect(
    evidence.getByText(/not clinical consumption or a purchase recommendation/i),
  ).toBeVisible();
  await user.clear(evidence.getByLabelText("From date"));
  expect(evidence.queryByText("7 capsule")).not.toBeInTheDocument();
});

it("clears recorded evidence when the verified account subject changes", async () => {
  const fetch = vi.fn().mockResolvedValue(
    json({
      product,
      from_date: "2026-11-20",
      through_date: "2026-11-20",
      local_date: "2026-11-21",
      time_zone: "Asia/Kolkata",
      observed_at: "2026-11-21T00:00:00Z",
      window_start_at: "2026-11-19T18:30:00Z",
      window_end_at: "2026-11-20T18:30:00Z",
      sale_units: "7",
      customer_return_units: "2",
      supplier_dispatch_units: "1",
      movement_count: 3,
    }),
  );
  vi.stubGlobal("fetch", fetch);
  function Accounts() {
    const [subject, setSubject] = useState("TEST-first");
    return (
      <>
        <button onClick={() => setSubject("TEST-second")}>Switch test account</button>
        <ConsumptionEvidence
          scope={scope}
          product={product.id}
          subject={subject}
          initialDate="2026-11-20"
          onClose={() => {}}
        />
      </>
    );
  }
  const { user } = renderWithProviders(<Accounts />);
  expect(await screen.findByText("7 capsule")).toBeVisible();
  fetch.mockImplementation(() => new Promise(() => {}));
  await user.click(screen.getByRole("button", { name: "Switch test account" }));
  expect(screen.queryByText("7 capsule")).not.toBeInTheDocument();
  expect(await screen.findByText("Loading recorded sales and returns…")).toBeVisible();
});
