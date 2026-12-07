import { act, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { DrugCataloguePicker } from "./drug-catalogue-picker";

const scope = {
  tenantId: "11111111-1111-1111-1111-111111111111",
  subject: "TEST-catalogue-pharmacist",
  pharmacyId: "0199e000-0000-7000-8000-000000000010",
  outletId: "0199e000-0000-7000-8000-000000000001",
};
const id = "0199e000-0000-7000-8000-000000000030";
const medicine = {
  product_id: id,
  version_id: id,
  formulation_id: id,
  formulation_version_id: id,
  release_id: id,
  source_name: "TEST licensed source",
  source_version: "TEST-v1",
  licence_ref: "TEST-LICENCE",
  brand_name: "TEST medicine",
  manufacturer: "TEST manufacturer",
  formulation_label: "TEST molecule 500 mg capsule",
  dose_form: "capsule",
  route: "oral",
  regulatory_class: "H",
  valid_from: "2026-01-01",
  pack_size: 10,
  unit_of_issue: "capsule",
  gtin: null,
  hsn_code: "30041010",
  ndps: false,
  ingredients: [
    {
      molecule_id: id,
      inn_name: "TEST molecule",
      strength_value: "500",
      strength_unit: "mg",
      per_value: null,
      per_unit: null,
    },
  ],
};
afterEach(() => vi.unstubAllGlobals());

it("imports a deliberately selected pack using its exact product/formulation versions and local MRP", async () => {
  const saved = vi.fn();
  const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.includes("/catalogue/drugmaster?q="))
      return new Response(
        JSON.stringify({ data: [medicine], matching: "prefix", truncated: false }),
      );
    expect(url).toContain("/from-drugmaster");
    expect(init?.method).toBe("PUT");
    expect(JSON.parse(init?.body as string)).toEqual({
      version_id: id,
      formulation_version_id: id,
      currency: "INR",
      mrp_minor: 0,
    });
    return new Response(JSON.stringify({ id, drug_master: medicine }));
  });
  vi.stubGlobal("fetch", fetcher);
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={saved} />);
  const user = userEvent.setup();
  expect(screen.queryByRole("button", { name: "Add selected medicine" })).not.toBeInTheDocument();
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  await user.click(await screen.findByRole("button", { name: /TEST medicine ·/ }));
  expect(screen.getByText(/HSN: 30041010/)).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
  await waitFor(() => expect(saved).toHaveBeenCalledWith({ id, drug_master: medicine }));
});

it("reports an empty published catalogue without fabricating medicine choices", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () => new Response(JSON.stringify({ data: [], matching: "prefix", truncated: false })),
    ),
  );
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={vi.fn()} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "missing");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  expect(await screen.findByRole("status")).toHaveTextContent("No published medicines match");
  expect(screen.queryByRole("button", { name: "Add selected medicine" })).not.toBeInTheDocument();
});

it("shows every exact ingredient strength and denominator plus form and route before a pack is selected", async () => {
  const combination = {
    ...medicine,
    formulation_label: "TEST combination liquid",
    dose_form: "solution",
    route: "oral",
    pack_size: 100,
    unit_of_issue: "ml",
    ingredients: [
      {
        ...medicine.ingredients[0],
        inn_name: "TEST ingredient alpha",
        strength_value: "125.5",
        per_value: "5",
        per_unit: "ml",
      },
      {
        ...medicine.ingredients[0],
        molecule_id: "0199e000-0000-7000-8000-000000000031",
        inn_name: "TEST ingredient beta",
        strength_value: "0.25",
        per_value: "5",
        per_unit: "ml",
      },
    ],
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify({ data: [combination], matching: "prefix", truncated: false })),
    ),
  );
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={vi.fn()} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  expect(await screen.findByText("TEST ingredient alpha: 125.5 mg per 5 ml")).toBeVisible();
  expect(screen.getByText("TEST ingredient beta: 0.25 mg per 5 ml")).toBeVisible();
  expect(screen.getByText("Form: solution · Route: oral")).toBeVisible();
  expect(
    screen.getByRole("button", { name: /TEST medicine · TEST combination liquid · 100 ml/ }),
  ).toBeVisible();
  expect(screen.queryByRole("button", { name: "Add selected medicine" })).not.toBeInTheDocument();
});

it("shows an inline error and sends nothing for a search over 200 characters", async () => {
  const fetcher = vi.fn(
    async () => new Response(JSON.stringify({ data: [], matching: "prefix", truncated: false })),
  );
  vi.stubGlobal("fetch", fetcher);
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={vi.fn()} />);
  const user = userEvent.setup();
  const box = screen.getByLabelText("Medicine name, composition or barcode");
  await user.click(box);
  await user.paste("m".repeat(201));
  expect(await screen.findByText("At most 200 characters")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  expect(fetcher).not.toHaveBeenCalled();
});

it("sends the selected form and exact strength and denominator as source search filters", async () => {
  const fetcher = vi.fn<(url: string) => Promise<Response>>(
    async () => new Response(JSON.stringify({ data: [], matching: "prefix", truncated: false })),
  );
  vi.stubGlobal("fetch", fetcher);
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={vi.fn()} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST");
  await user.click(screen.getByRole("combobox", { name: "Dose form" }));
  await user.click(await screen.findByRole("option", { name: "solution" }));
  await user.type(screen.getByLabelText("Strength value", { exact: true }), "125.5");
  await user.click(screen.getByRole("combobox", { name: "Strength unit" }));
  await user.click(await screen.findByRole("option", { name: "mg" }));
  await user.type(screen.getByLabelText("Per quantity", { exact: true }), "5");
  await user.click(screen.getByRole("combobox", { name: "Per unit" }));
  await user.click(await screen.findByRole("option", { name: "mL" }));
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(1));
  expect(
    Object.fromEntries(new URL(fetcher.mock.calls[0]![0], "https://example.test").searchParams),
  ).toEqual({
    q: "TEST",
    form: "solution",
    strength_value: "125.5",
    strength_unit: "mg",
    per_value: "5",
    per_unit: "mL",
  });
});

it("keeps incomplete and non-positive filters local and lets the user correct them", async () => {
  const fetcher = vi.fn(
    async () => new Response(JSON.stringify({ data: [], matching: "prefix", truncated: false })),
  );
  vi.stubGlobal("fetch", fetcher);
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={vi.fn()} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST");
  const strength = screen.getByLabelText("Strength value", { exact: true });
  await user.type(strength, "125.5");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  expect(await screen.findByText("Enter both a strength value and its unit.")).toBeVisible();
  expect(fetcher).not.toHaveBeenCalled();
  await user.click(screen.getByRole("combobox", { name: "Strength unit" }));
  await user.click(await screen.findByRole("option", { name: "mg" }));
  await user.clear(strength);
  await user.type(strength, "0");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  expect(await screen.findByText("Enter a positive strength.")).toBeVisible();
  expect(fetcher).not.toHaveBeenCalled();
  await user.clear(strength);
  await user.type(strength, "125.5");
  await user.type(screen.getByLabelText("Per quantity", { exact: true }), "5");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  expect(await screen.findByText("Enter both the per quantity and its unit.")).toBeVisible();
  expect(fetcher).not.toHaveBeenCalled();
  await user.click(screen.getByRole("combobox", { name: "Per unit" }));
  await user.click(await screen.findByRole("option", { name: "mL" }));
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(1));
  expect(await screen.findByRole("status")).toHaveTextContent("No published medicines match");
});

it("hides a prior choice when the draft no longer matches the submitted search", async () => {
  const fetcher = vi.fn(
    async () =>
      new Response(JSON.stringify({ data: [medicine], matching: "prefix", truncated: false })),
  );
  vi.stubGlobal("fetch", fetcher);
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={vi.fn()} />);
  const user = userEvent.setup();
  const query = screen.getByLabelText("Medicine name, composition or barcode");
  await user.type(query, "TEST");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  await user.click(await screen.findByRole("button", { name: /TEST medicine/ }));
  expect(screen.getByRole("button", { name: "Add selected medicine" })).toBeVisible();
  await user.clear(query);
  await user.type(query, "different query");
  expect(screen.queryByRole("button", { name: "Add selected medicine" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /TEST medicine/ })).not.toBeInTheDocument();
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it("requires opt-in for similar spellings and keeps ambiguous packs unselected", async () => {
  const fetcher = vi.fn<(url: string) => Promise<Response>>(
    async () =>
      new Response(JSON.stringify({ data: [medicine], matching: "similar", truncated: true })),
  );
  vi.stubGlobal("fetch", fetcher);
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={vi.fn()} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST medcine");
  await user.click(screen.getByRole("combobox", { name: "Name matching" }));
  await user.click(await screen.findByRole("option", { name: "Include similar spellings" }));
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  expect(await screen.findByRole("button", { name: /TEST medicine ·/ })).toBeVisible();
  expect(
    new URL(fetcher.mock.calls[0]![0], "https://example.test").searchParams.get("matching"),
  ).toBe("similar");
  expect(screen.getByText(/Similar spellings are not equivalent medicines/)).toBeVisible();
  expect(screen.getByRole("status")).toHaveTextContent("More than 20 packs match");
  expect(screen.queryByRole("button", { name: "Add selected medicine" })).not.toBeInTheDocument();
  await user.click(screen.getByRole("combobox", { name: "Name matching" }));
  await user.click(await screen.findByRole("option", { name: "Starts with the name" }));
  expect(screen.queryByRole("button", { name: /TEST medicine ·/ })).not.toBeInTheDocument();
});

it.each([
  { name: "unverified mode", response: { data: [medicine] } },
  {
    name: "silently downgraded mode",
    response: { data: [medicine], matching: "prefix", truncated: false },
  },
])("refuses choices from a $name response", async ({ response }) => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response(JSON.stringify(response))),
  );
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={vi.fn()} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST medcine");
  await user.click(screen.getByRole("combobox", { name: "Name matching" }));
  await user.click(await screen.findByRole("option", { name: "Include similar spellings" }));
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Could not search the published medicine master",
  );
  expect(screen.queryByRole("button", { name: /TEST medicine ·/ })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Add selected medicine" })).not.toBeInTheDocument();
});

it("preserves an entered local item code when adopting the deliberately selected medicine", async () => {
  const saved = vi.fn();
  const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.includes("/catalogue/drugmaster?"))
      return new Response(
        JSON.stringify({ data: [medicine], matching: "prefix", truncated: false }),
      );
    expect(url).toContain("/from-drugmaster");
    expect(JSON.parse(init?.body as string)).toEqual({
      version_id: id,
      formulation_version_id: id,
      currency: "INR",
      mrp_minor: 0,
      sku: "TEST.MOX-500",
    });
    return new Response(JSON.stringify({ id, sku: "TEST.MOX-500", drug_master: medicine }));
  });
  vi.stubGlobal("fetch", fetcher);
  renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={saved} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  await user.click(await screen.findByRole("button", { name: /TEST medicine ·/ }));
  await user.type(screen.getByLabelText("Local item code (optional)"), " test.mox-500 ");
  await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
  await waitFor(() =>
    expect(saved).toHaveBeenCalledWith({ id, sku: "TEST.MOX-500", drug_master: medicine }),
  );
});

it.each(["bad code", ".CODE", "A".repeat(41)])(
  "refuses invalid local code %s before a request and allows correction",
  async (invalidCode) => {
    const saved = vi.fn();
    const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
      if (url.includes("/catalogue/drugmaster?"))
        return new Response(
          JSON.stringify({ data: [medicine], matching: "prefix", truncated: false }),
        );
      expect(JSON.parse(init?.body as string).sku).toBe("TEST.CORRECTED");
      return new Response(JSON.stringify({ id, sku: "TEST.CORRECTED", drug_master: medicine }));
    });
    vi.stubGlobal("fetch", fetcher);
    renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={saved} />);
    const user = userEvent.setup();
    await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST");
    await user.click(screen.getByRole("button", { name: "Search medicines" }));
    await user.click(await screen.findByRole("button", { name: /TEST medicine ·/ }));
    const code = screen.getByLabelText("Local item code (optional)");
    await user.type(code, invalidCode);
    await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Use up to 40 letters");
    expect(code).toHaveAttribute("aria-invalid", "true");
    expect(code).toHaveAccessibleDescription(/Use up to 40 letters/);
    expect(fetcher).toHaveBeenCalledTimes(1);
    expect(saved).not.toHaveBeenCalled();

    await user.clear(code);
    await user.type(code, " test.corrected ");
    await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
    await waitFor(() =>
      expect(saved).toHaveBeenCalledWith({ id, sku: "TEST.CORRECTED", drug_master: medicine }),
    );
  },
);

async function selectTestMedicine(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText("Medicine name, composition or barcode"), "TEST");
  await user.click(screen.getByRole("button", { name: "Search medicines" }));
  await user.click(await screen.findByRole("button", { name: /TEST medicine ·/ }));
}

it("locks the selected command, including price, while its response is pending", async () => {
  let finishWrite: ((response: Response) => void) | undefined;
  const saved = vi.fn();
  const fetcher = vi.fn(async (url: string) => {
    if (url.includes("/catalogue/drugmaster?"))
      return new Response(
        JSON.stringify({ data: [medicine], matching: "prefix", truncated: false }),
      );
    return new Promise<Response>((resolve) => {
      finishWrite = resolve;
    });
  });
  vi.stubGlobal("fetch", fetcher);
  const { user } = renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={saved} />);
  await selectTestMedicine(user);
  await user.type(screen.getByLabelText("Local item code (optional)"), "TEST.PENDING");
  await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
  await waitFor(() => expect(finishWrite).toBeDefined());
  try {
    expect(screen.getByLabelText("Pack MRP (INR)")).toBeDisabled();
    expect(screen.getByLabelText("Local item code (optional)")).toBeDisabled();
    expect(screen.getByLabelText("Medicine name, composition or barcode")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Search medicines" })).toBeDisabled();
    expect(saved).not.toHaveBeenCalled();
  } finally {
    finishWrite?.(new Response(JSON.stringify({ id, sku: "TEST.PENDING" })));
  }
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
});

it.each(["network", "gateway"])(
  "retries the original %s-uncertain command, retaining it after a later refusal",
  async (failure) => {
    const saved = vi.fn();
    let writes = 0;
    const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
      if (url.includes("/catalogue/drugmaster?"))
        return new Response(
          JSON.stringify({ data: [medicine], matching: "prefix", truncated: false }),
        );
      expect(init?.method).toBe("PUT");
      writes++;
      if (writes === 1) {
        if (failure === "network") throw new TypeError("TEST response lost");
        return new Response(
          JSON.stringify({ error: "unavailable", message: "TEST gateway lost response" }),
          { status: 502 },
        );
      }
      if (writes === 2)
        return new Response(
          JSON.stringify({ error: "forbidden", message: "TEST access changed" }),
          { status: 403 },
        );
      return new Response(JSON.stringify({ id, sku: "TEST.ORIGINAL" }));
    });
    vi.stubGlobal("fetch", fetcher);
    const { user } = renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={saved} />);
    await selectTestMedicine(user);
    await user.type(screen.getByLabelText("Local item code (optional)"), " test.original ");
    await user.clear(screen.getByLabelText("Pack MRP (INR)"));
    await user.type(screen.getByLabelText("Pack MRP (INR)"), "12.50");
    await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
    await screen.findByRole("button", { name: "Retry original addition" });
    expect(screen.getByRole("alert")).toHaveTextContent(/unconfirmed/i);
    expect(screen.getByLabelText("Pack MRP (INR)")).toBeDisabled();
    expect(screen.getByLabelText("Local item code (optional)")).toBeDisabled();
    expect(screen.getByLabelText("Medicine name, composition or barcode")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Search medicines" })).toBeDisabled();
    expect(saved).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Retry original addition" }));
    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("TEST access changed"));
    expect(screen.getByLabelText("Local item code (optional)")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Retry original addition" })).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Retry original addition" }));
    await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));

    const commands = fetcher.mock.calls.filter(([, init]) => init?.method === "PUT");
    expect(commands).toHaveLength(3);
    for (const [url, init] of commands) {
      expect(url).toBe(commands[0]?.[0]);
      expect(init?.body).toBe(commands[0]?.[1]?.body);
      expect(JSON.parse(init?.body as string)).toEqual({
        version_id: id,
        formulation_version_id: id,
        currency: "INR",
        mrp_minor: 1250,
        sku: "TEST.ORIGINAL",
      });
      const headers = new Headers(init?.headers);
      expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
      expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
    }
  },
);

it("preserves editable inputs after a definite first refusal and submits the correction", async () => {
  const saved = vi.fn();
  let writes = 0;
  const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.includes("/catalogue/drugmaster?"))
      return new Response(
        JSON.stringify({ data: [medicine], matching: "prefix", truncated: false }),
      );
    writes++;
    if (writes === 1)
      return new Response(JSON.stringify({ error: "validation", message: "TEST code refused" }), {
        status: 422,
      });
    expect(JSON.parse(init?.body as string).sku).toBe("TEST.CORRECTED");
    return new Response(JSON.stringify({ id, sku: "TEST.CORRECTED" }));
  });
  vi.stubGlobal("fetch", fetcher);
  const { user } = renderWithProviders(<DrugCataloguePicker scope={scope} onSaved={saved} />);
  await selectTestMedicine(user);
  const code = screen.getByLabelText("Local item code (optional)");
  await user.type(code, "TEST.REFUSED");
  await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("TEST code refused");
  expect(code).toBeEnabled();
  expect(code).toHaveValue("TEST.REFUSED");
  expect(screen.queryByRole("button", { name: "Retry original addition" })).not.toBeInTheDocument();
  await user.clear(code);
  await user.type(code, "TEST.CORRECTED");
  await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
});

it.each([
  { name: "actor", next: { ...scope, subject: "TEST-next-pharmacist" } },
  { name: "tenant", next: { ...scope, tenantId: "22222222-2222-2222-2222-222222222222" } },
  { name: "outlet", next: { ...scope, outletId: "0199e000-0000-7000-8000-000000000099" } },
])("hides the previous $name context and ignores its late write response", async ({ next }) => {
  const saved = vi.fn();
  let finishWrite: ((response: Response) => void) | undefined;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url.includes("/catalogue/drugmaster?"))
        return new Response(
          JSON.stringify({ data: [medicine], matching: "prefix", truncated: false }),
        );
      return new Promise<Response>((resolve) => {
        finishWrite = resolve;
      });
    }),
  );
  function ContextSwitch() {
    const [activeScope, setActiveScope] = useState(scope);
    return (
      <>
        <button onClick={() => setActiveScope(next)}>Switch test context</button>
        <DrugCataloguePicker scope={activeScope} onSaved={saved} />
      </>
    );
  }
  const { user } = renderWithProviders(<ContextSwitch />);
  await selectTestMedicine(user);
  await user.type(screen.getByLabelText("Local item code (optional)"), "TEST.PRIVATE");
  await user.click(screen.getByRole("button", { name: "Add selected medicine" }));
  await waitFor(() => expect(finishWrite).toBeDefined());
  try {
    await user.click(screen.getByRole("button", { name: "Switch test context" }));
    expect(screen.getByLabelText("Medicine name, composition or barcode")).toHaveValue("");
    expect(screen.queryByRole("button", { name: /TEST medicine ·/ })).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Local item code (optional)")).not.toBeInTheDocument();
  } finally {
    await act(async () => {
      finishWrite?.(new Response(JSON.stringify({ id, sku: "TEST.PRIVATE" })));
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
  }
  expect(saved).not.toHaveBeenCalled();
});
