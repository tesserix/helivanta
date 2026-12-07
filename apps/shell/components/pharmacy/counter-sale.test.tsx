import { act, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { chooseOption } from "../../test/select";
import type { PharmacySaleCharge, PharmacyServiceCharge } from "@helivanta/api";
import { CounterSale } from "./counter-sale";

const nav = vi.hoisted(() => ({ indent: null as string | null, indentFails: false }));
vi.mock("next/navigation", () => ({
  useSearchParams: () => (nav.indent ? new URLSearchParams({ indent: nav.indent }) : null),
}));
const indentId = "0199e000-0000-7000-8000-0000000000d1";
const openIndent = (status = "open") => ({
  id: indentId,
  outlet_id: "0199e000-0000-7000-8000-000000000002",
  hospital_id: "22222222-2222-4222-8222-222222222222",
  department_id: "0199e000-0000-7000-8000-0000000000d2",
  kind: "patient",
  ward_code: "W-A",
  room_code: "R-1",
  bed_code: "A-1",
  hospital_name: "TEST General",
  department_name: "TEST Ward",
  line_count: 1,
  status,
  version: 1,
  close_reason: null,
  raised_at: "2026-11-26T04:00:00Z",
  closed_at: null,
  occupancy_id: "0199e000-0000-7000-8000-0000000000c1",
  lines: [
    {
      line_number: 1,
      product_id: "0199e000-0000-7000-8000-000000000003",
      brand_name: "TEST Brand",
      generic_name: "TEST generic",
      requested_units: 10,
      issued_units: 2,
      returned_units: 0,
    },
  ],
});

const scope = {
  tenantId: "11111111-1111-1111-1111-111111111111",
  pharmacyId: "0199e000-0000-7000-8000-000000000010",
  outletId: "0199e000-0000-7000-8000-000000000001",
};
const productId = "0199e000-0000-7000-8000-000000000003";
const rxId = "0199e000-0000-7000-8000-000000000040";
const page = (data: unknown[]) => ({
  data,
  page: { has_more: false, next_cursor: null, total: data.length, offset: 0 },
});
const profile = {
  id: "0199e000-0000-7000-8000-000000000020",
  legal_name: "TEST Main Pharmacy LLP",
  address: "TEST 1 Market Road",
  invoice_prefix: "TS",
  recorded_by: "user-owner",
  created_at: "2026-11-01T06:30:00Z",
};
const line = {
  line_number: 1,
  product_id: productId,
  batch_id: "0199e000-0000-7000-8000-000000000005",
  location_id: "0199e000-0000-7000-8000-000000000004",
  lot_number: "TEST-LOT",
  expires_on: "2027-03-31",
  regulatory_class: "none",
  classification_code: "30049099",
  supply_nature: "taxable",
  rate_ppm: 120000,
  mrp_minor: 12500,
  pack_size: 10,
  quantity_units: 8,
  amount_minor: 10000,
  taxable_minor: 8928,
  cgst_minor: 536,
  sgst_minor: 536,
  igst_minor: 0,
};
const totals = {
  currency: "INR",
  total_minor: 10000,
  taxable_minor: 8928,
  cgst_minor: 536,
  sgst_minor: 536,
  igst_minor: 0,
  nppa_ceiling_checked: false,
  charges: [] as PharmacySaleCharge[],
};

afterEach(() => {
  nav.indent = null;
  nav.indentFails = false;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function fixture(
  options: {
    profile?: typeof profile | null;
    quote?: () => Response | Promise<Response>;
    sale?: (init: RequestInit) => Response;
    saveProfile?: (init: RequestInit) => Response;
    rxClass?: string;
    ceilingBps?: number;
    saveCeiling?: (init: RequestInit) => Response;
    saleLine?: typeof line & { prescription_id?: string; prescription_line?: number };
    /** Every line of the posted sale, when it has more than one. */
    saleLines?: (typeof line & { prescription_id?: string; line_number?: number })[];
    /** The status every counter-payment read answers (#1386 C-4b). */
    counterPayment?: { status: string };
    /** The outlet's service charges (#1388); "fail" answers 500, "refuse" 403. */
    serviceCharges?: PharmacyServiceCharge[] | "fail" | "refuse";
    /** The confirmed patient's citable OPD visits (#987); "fail" answers 500. */
    visits?: { encounter_id: string; status: string; opened_at: string }[] | "fail";
  } = {},
) {
  const fetcher = vi.fn(async (url: string, init: RequestInit = {}) => {
    if (url.endsWith("/counter-payments")) return new Response(JSON.stringify(page([])));
    if (url.includes("/opd-encounters?"))
      return options.visits === "fail"
        ? new Response(JSON.stringify({ message: "down" }), { status: 500 })
        : new Response(JSON.stringify({ data: options.visits ?? [] }));
    if (url.endsWith("/service-charges"))
      return options.serviceCharges === "fail"
        ? new Response(JSON.stringify({ message: "down" }), { status: 500 })
        : options.serviceCharges === "refuse"
          ? new Response(JSON.stringify({ error: "forbidden" }), { status: 403 })
          : new Response(JSON.stringify({ items: options.serviceCharges ?? [] }));
    if (url.endsWith("/hospital-affiliations"))
      return new Response(
        JSON.stringify(
          page([
            {
              id: "a1",
              pharmacy_id: scope.pharmacyId,
              hospital_id: "22222222-2222-4222-8222-222222222222",
              relationship: "owner",
              verification_status: "verified",
              verification_request_id: "r1",
              verified_at: "",
              created_at: "",
            },
          ]),
        ),
      );
    if (url.includes("/admission-occupant"))
      return new Response(
        JSON.stringify({
          occupancy_id: "0199e000-0000-7000-8000-0000000000c1",
          admission_id: "0199e000-0000-7000-8000-0000000000c2",
          patient_id: "33333333-3333-4333-8333-333333333333",
          hospital_id: "22222222-2222-4222-8222-222222222222",
          ward_code: "W-A",
          room_code: "R-1",
          bed_code: "A-1",
          started_at: "",
        }),
      );
    if (url.includes("/patients/pharmacy-lookup"))
      return new Response(
        JSON.stringify({
          patient_id: "33333333-3333-4333-8333-333333333333",
          name: "TEST Asha Rao",
          age_years: 41,
          age_estimated: false,
          sex: "female",
        }),
      );
    if (/\/counter-payments\/[0-9a-f-]{36}$/.test(url))
      return new Response(
        JSON.stringify({
          id: url.slice(-36),
          purpose: "counter_sale",
          amount_minor: 10000,
          currency: "INR",
          status: options.counterPayment?.status ?? "awaiting_payment",
          qr_image_url: "https://rzp.io/i/qr1",
          expires_at: new Date(Date.now() + 300_000).toISOString(),
          failure_reason: null,
          provider_payment_id: null,
          rrn: "123",
          paid_at: null,
          late: false,
          created_at: new Date().toISOString(),
        }),
        { status: init.method === "PUT" ? 201 : 200 },
      );
    if (url.includes("/invoice-profile/") && init.method === "PUT")
      return options.saveProfile?.(init) ?? new Response(JSON.stringify(profile), { status: 201 });
    if (url.endsWith("/invoice-profile"))
      return new Response(
        JSON.stringify({ profile: options.profile === undefined ? profile : options.profile }),
      );
    if (url.includes("/catalogue/barcodes/"))
      return new Response(
        JSON.stringify({
          id: productId,
          sku: "TEST-PCM-500",
          pack_size: 10,
          brand_name: "TEST Paracetamol",
          status: "active",
          currency: "INR",
        }),
      );
    if (url.includes("/catalogue/products"))
      return new Response(
        JSON.stringify(
          page([
            {
              id: productId,
              sku: "TEST-PCM-500",
              brand_name: "TEST Paracetamol",
              status: "active",
              currency: "INR",
            },
            {
              id: "0199e000-0000-7000-8000-000000000009",
              sku: "TEST-OLD",
              brand_name: "TEST Withdrawn",
              status: "withdrawn",
            },
          ]),
        ),
      );
    if (url.includes("/sales/availability"))
      return new Response(
        JSON.stringify({
          product_id: productId,
          sellable_units: 105,
          nearest_expiry: "2027-03-31",
          regulatory_class: options.rxClass ?? "none",
        }),
      );
    if (url.includes("/discount-ceiling/") && init.method === "PUT")
      return options.saveCeiling?.(init) ?? new Response(JSON.stringify({}), { status: 201 });
    if (url.endsWith("/discount-ceiling"))
      return new Response(
        JSON.stringify({
          ceiling:
            options.ceilingBps === undefined
              ? null
              : {
                  id: "0199e000-0000-7000-8000-000000000060",
                  max_bps: options.ceilingBps,
                  reason: "TEST owner decision",
                  recorded_by: "user-owner",
                  created_at: "2026-11-01T06:30:00Z",
                },
        }),
      );
    if (url.includes("/prescriptions/open-lines"))
      return new Response(
        JSON.stringify({
          lines: [
            {
              prescription_id: rxId,
              line_number: 1,
              prescribed_as: "Amoxicillin 500 mg",
              product_id: productId,
              quantity_units: 20,
              dispensings_allowed: 2,
              units_remaining: 20,
              dispensings_remaining: 2,
              prescribed_on: "2026-10-30",
              prescriber_name: "TEST Dr Asha Rao",
              patient_name: "TEST Ravi Kumar",
              addresses_on_file: true,
            },
          ],
        }),
      );
    if (url.endsWith("/sales/quote"))
      return (
        options.quote?.() ??
        new Response(JSON.stringify({ ...totals, place_of_supply: "27", lines: [line] }))
      );
    if (/\/sales\/[0-9a-f-]{36}$/.test(url) && init.method === "PUT")
      return (
        options.sale?.(init) ??
        new Response(
          JSON.stringify({
            ...totals,
            id: "0199e000-0000-7000-8000-000000000030",
            invoice_number: "TS/2627/1",
            financial_year: "2627",
            sale_date: "2026-11-01",
            seller_legal_name: profile.legal_name,
            seller_address: profile.address,
            seller_gstin: "27PQRST5678K2Z1",
            place_of_supply: "27",
            actor_subject: "user-pharmacist",
            created_at: "2026-11-01T06:30:00Z",
            class_origin: "declared_by_outlet",
            lines: options.saleLines ?? [options.saleLine ?? line],
            tenders: [
              {
                tender_number: 1,
                kind: "cash",
                amount_minor: 10000,
                tendered_minor: 20000,
                change_minor: 10000,
                reference: null,
              },
            ],
          }),
          { status: 201 },
        )
      );
    if (url.endsWith(`/ward-indents/${indentId}`))
      return nav.indentFails
        ? new Response(JSON.stringify({ message: "down" }), { status: 500 })
        : new Response(JSON.stringify(openIndent()));
    return new Response(JSON.stringify({ message: `unexpected ${url}` }), { status: 500 });
  });
  vi.stubGlobal("fetch", fetcher);
  return fetcher;
}

async function basketOfEight(user: ReturnType<typeof renderWithProviders>["user"]) {
  await chooseOption(user, await screen.findByLabelText("Product"), /TEST-PCM-500/);
  expect(await screen.findByText("105 units sellable, nearest expiry 2027-03-31")).toBeVisible();
  const units = screen.getByLabelText("Units");
  await user.clear(units);
  await user.type(units, "8");
  await user.click(screen.getByRole("button", { name: "Add to basket" }));
}

describe("CounterSale", () => {
  it("shows UTGST separately from SGST for a union territory quote", async () => {
    fixture({
      quote: () =>
        new Response(
          JSON.stringify({
            ...totals,
            place_of_supply: "04",
            sgst_minor: 0,
            utgst_minor: 536,
            lines: [{ ...line, sgst_minor: 0, utgst_minor: 536 }],
          }),
        ),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await chooseOption(user, screen.getByLabelText("Recipient state"), "Chandigarh");
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    const label = await screen.findByText("UTGST", { selector: "dt" });
    expect(label.nextElementSibling).toHaveTextContent("INR 5.36");
    expect(screen.getByText("SGST", { selector: "dt" }).nextElementSibling).toHaveTextContent(
      "INR 0.00",
    );
    expect(screen.getByRole("columnheader", { name: "UTGST" })).toBeVisible();
  });

  it("prices an Odisha recipient with IGST and sends the destination on posting", async () => {
    const fetcher = fixture({
      quote: () =>
        new Response(
          JSON.stringify({
            ...totals,
            place_of_supply: "21",
            taxable_minor: 8929,
            cgst_minor: 0,
            sgst_minor: 0,
            igst_minor: 1071,
            lines: [
              { ...line, taxable_minor: 8929, cgst_minor: 0, sgst_minor: 0, igst_minor: 1071 },
            ],
          }),
        ),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("combobox", { name: "Recipient state" }));
    await user.click(screen.getByRole("option", { name: "Odisha" }));
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    expect(await screen.findByText("IGST", { selector: "dt" })).toBeVisible();
    expect(screen.getByText("INR 10.71", { selector: "dd" })).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" });
    expect(screen.getByRole("columnheader", { name: "GST rate" })).toBeVisible();
    const quote = fetcher.mock.calls.find(([url]) => url.endsWith("/sales/quote"));
    const post = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    expect(JSON.parse(String(quote?.[1]?.body))).toMatchObject({ place_of_supply: "21" });
    expect(JSON.parse(String(post?.[1]?.body))).toMatchObject({ place_of_supply: "21" });
  });

  it("prices the basket on the server, takes cash and shows the invoice", async () => {
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    expect(await screen.findByText(/Invoices print as TEST Main Pharmacy LLP/)).toBeVisible();
    expect(await screen.findByText(/with no price control declared sells at/)).toBeVisible();
    await user.click(await screen.findByLabelText("Product"));
    expect(screen.queryByRole("option", { name: /TEST-OLD/ })).toBeNull();
    await user.keyboard("{Escape}");

    await basketOfEight(user);
    expect(
      screen.queryByRole("link", { name: "Manage prescription images (opens in a new tab)" }),
    ).not.toBeInTheDocument();
    expect(
      within(screen.getByRole("list", { name: "Basket" })).getByText(
        "TEST-PCM-500 · TEST Paracetamol × 8",
      ),
    ).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    expect(await screen.findByText("INR 100.00", { selector: "dd" })).toBeVisible();
    expect(screen.getByText("TEST-LOT")).toBeVisible();

    const received = screen.getByLabelText("Amount received (INR)");
    await user.clear(received);
    await user.type(received, "200");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" })).toBeVisible();
    expect(screen.getByText(/change INR 100.00/)).toBeVisible();

    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    expect(JSON.parse(String(put?.[1]?.body))).toEqual({
      lines: [{ product_id: productId, quantity_units: 8 }],
      tenders: [{ kind: "cash", amount_minor: 10000, tendered_minor: 20000 }],
    });
    await user.click(screen.getByRole("button", { name: "New sale" }));
    expect(await screen.findByRole("heading", { name: "Counter sale" })).toBeVisible();
  });

  it("shows which lines the NPPA ceiling priced and whether every line was checked", async () => {
    fixture({
      quote: () =>
        new Response(
          JSON.stringify({
            ...totals,
            nppa_ceiling_checked: true,
            lines: [
              {
                ...line,
                price_declaration_id: "0199e000-0000-7000-8000-0000000000d1",
                ceiling_minor: 1000,
                price_limit: "ceiling",
              },
            ],
          }),
        ),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    expect(await screen.findByText(/Invoices print as TEST Main Pharmacy LLP/)).toBeVisible();
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    expect(await screen.findByText("NPPA ceiling INR 10.00/unit + GST")).toBeVisible();
  });

  it("refuses cash below the total and asks UPI for a reference", async () => {
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    const received = await screen.findByLabelText("Amount received (INR)");
    await user.clear(received);
    await user.type(received, "50");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(screen.getByText("Collect at least INR 100.00")).toBeVisible();
    expect(
      await screen.findByText("Enter a valid amount within the supported limit."),
    ).toBeVisible();

    await chooseOption(user, screen.getByLabelText("Paid by"), "UPI (reference only)");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText("Enter the payment reference")).toBeVisible();
    expect(fetcher.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
  });

  it("posts verified UPI only once Razorpay has confirmed the payment", async () => {
    const counterPayment = { status: "awaiting_payment" };
    const fetcher = fixture({ counterPayment });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} canRefund />,
    );
    await basketOfEight(user);
    await user.click(await screen.findByRole("button", { name: "Price basket" }));
    await chooseOption(user, await screen.findByLabelText("Paid by"), "UPI (verified)");
    await user.click(await screen.findByRole("button", { name: /Show UPI QR for/ }));
    expect(await screen.findByText(/Waiting for payment of/)).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText("Wait for the UPI payment to be confirmed")).toBeVisible();
    const salePut = () =>
      fetcher.mock.calls.filter(
        ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
      );
    expect(salePut()).toHaveLength(0);

    counterPayment.status = "paid";
    expect(await screen.findByText(/^Paid .*RRN 123/, {}, { timeout: 6000 })).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    await waitFor(() => expect(salePut()).toHaveLength(1));
    const body = JSON.parse(String(salePut()[0][1]?.body));
    expect(body.tenders).toEqual([
      {
        kind: "upi_verified",
        amount_minor: 10000,
        payment_request_id: expect.stringMatching(/^[0-9a-f-]{36}$/),
      },
    ]);
  });

  it("shows the server's reason when a basket cannot be sold", async () => {
    fixture({
      quote: () =>
        new Response(
          JSON.stringify({
            error: "not_sellable",
            message:
              "TEST-PCM-500 is Schedule H and needs prescription evidence, which the counter does not record yet",
          }),
          { status: 409 },
        ),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("needs prescription evidence");
    expect(screen.queryByRole("button", { name: "Post sale" })).toBeNull();
  });

  it("lets an owner record invoice details before anyone sells", async () => {
    const saves: string[] = [];
    fixture({
      profile: null,
      saveProfile: (init) => {
        saves.push(String(init.body));
        return new Response(JSON.stringify(profile), { status: 201 });
      },
    });
    const { user } = renderWithProviders(<CounterSale scope={scope} canSell canManageProfile />);
    expect(await screen.findByRole("heading", { name: "Invoice details" })).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Counter sale" })).toBeNull();
    await user.type(screen.getByLabelText("Legal name"), "TEST Main Pharmacy LLP");
    await user.type(screen.getByLabelText("Address"), "TEST 1 Market Road");
    await user.type(screen.getByLabelText("Invoice prefix"), "ts");
    await user.click(screen.getByRole("button", { name: "Record invoice details" }));
    expect(await screen.findByText("1 to 4 capital letters or digits")).toBeVisible();
    await user.clear(screen.getByLabelText("Invoice prefix"));
    await user.type(screen.getByLabelText("Invoice prefix"), "TS");
    await user.click(screen.getByRole("button", { name: "Record invoice details" }));
    await waitFor(() => expect(saves).toHaveLength(1));
    expect(JSON.parse(saves[0])).toEqual({
      legal_name: "TEST Main Pharmacy LLP",
      address: "TEST 1 Market Road",
      invoice_prefix: "TS",
    });
  });

  it("refuses a 5-character invoice prefix inline without saving", async () => {
    const saves: string[] = [];
    fixture({
      profile: null,
      saveProfile: (init) => {
        saves.push(String(init.body));
        return new Response(JSON.stringify(profile), { status: 201 });
      },
    });
    const { user } = renderWithProviders(<CounterSale scope={scope} canSell canManageProfile />);
    await user.type(await screen.findByLabelText("Legal name"), "TEST Main Pharmacy LLP");
    await user.type(screen.getByLabelText("Address"), "TEST 1 Market Road");
    await user.type(screen.getByLabelText("Invoice prefix"), "ABCDE");
    await user.click(screen.getByRole("button", { name: "Record invoice details" }));
    expect(await screen.findByText("1 to 4 capital letters or digits")).toBeVisible();
    expect(saves).toHaveLength(0);
  });

  it("refuses an overlong payment reference and buyer name inline without posting", async () => {
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await user.click(await screen.findByLabelText("Buyer name (optional)"));
    await user.paste("n".repeat(201));
    await chooseOption(user, await screen.findByLabelText("Paid by"), "UPI (reference only)");
    await user.click(screen.getByLabelText("Payment reference"));
    await user.paste("r".repeat(65));
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText("At most 200 characters")).toBeVisible();
    expect(screen.getByText("At most 64 characters")).toBeVisible();
    expect(fetcher.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
  });

  it("tells a seller without invoice details whom to ask, and a non-seller that they cannot sell", async () => {
    fixture({ profile: null });
    const first = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    expect(await screen.findByRole("heading", { name: "No invoice details yet" })).toBeVisible();
    expect(screen.queryByLabelText("Product")).toBeNull();
    first.unmount();

    fixture();
    renderWithProviders(<CounterSale scope={scope} canSell={false} canManageProfile={false} />);
    expect(await screen.findByText(/Selling here needs the pharmacist role/)).toBeVisible();
    expect(screen.queryByLabelText("Product")).toBeNull();
  });

  it("retries an unclear failure with the same sale id, never a new one", async () => {
    let attempts = 0;
    const fetcher = fixture({
      sale: () => {
        attempts++;
        return attempts === 1
          ? new Response(JSON.stringify({ error: "bad_gateway", message: "Upstream timed out" }), {
              status: 502,
            })
          : new Response(
              JSON.stringify({ error: "not_sellable", message: "not enough sellable stock" }),
              {
                status: 409,
              },
            );
      },
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await user.click(await screen.findByRole("button", { name: "Post sale" }));
    expect(await screen.findByText(/The sale may have been posted/)).toBeVisible();
    expect(screen.queryByRole("button", { name: "Price the basket again" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("button", { name: "Price the basket again" })).toBeVisible();
    const ids = fetcher.mock.calls
      .filter(([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT")
      .map(([url]) => url);
    expect(ids).toHaveLength(2);
    expect(ids[1]).toBe(ids[0]);
  });

  it("holds the basket and tender after an unclear failure, and retries what was sent (#1533)", async () => {
    let attempts = 0;
    const fetcher = fixture({
      sale: () => {
        attempts++;
        return new Response(
          JSON.stringify({ error: "bad_gateway", message: "Upstream timed out" }),
          {
            status: 502,
          },
        );
      },
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    const received = await screen.findByLabelText("Amount received (INR)");
    await user.clear(received);
    await user.type(received, "200");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText(/The sale may have been posted/)).toBeVisible();

    // Nothing that would change the sale can be touched until its outcome is known.
    expect(screen.getByRole("button", { name: "Remove TEST-PCM-500" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Add to basket" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "Paid by" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "Customer" })).toBeDisabled();
    expect(screen.getByLabelText("Amount received (INR)")).toBeDisabled();
    expect(screen.getByLabelText("Buyer name (optional)")).toBeDisabled();
    expect(screen.getByText(/Until it is, this sale cannot be changed/)).toBeVisible();

    await user.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(attempts).toBe(2));
    const puts = fetcher.mock.calls.filter(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    expect(puts[1][0]).toBe(puts[0][0]);
    expect(puts[1][1]?.body).toBe(puts[0][1]?.body);
  });

  it("dispenses a Schedule H line only against a chosen prescription and reminds to endorse it", async () => {
    const rxLine = { ...line, regulatory_class: "H", prescription_id: rxId, prescription_line: 1 };
    const fetcher = fixture({
      rxClass: "H",
      saleLine: rxLine,
      quote: () => new Response(JSON.stringify({ ...totals, lines: [rxLine] })),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await chooseOption(user, await screen.findByLabelText("Product"), /TEST-PCM-500/);
    const units = screen.getByLabelText("Units");
    await user.clear(units);
    await user.type(units, "8");
    await user.click(screen.getByRole("button", { name: "Add to basket" }));
    expect(
      await screen.findByText("Schedule H: choose the prescription this is dispensed against"),
    ).toBeVisible();
    expect(screen.queryByRole("list", { name: "Basket" })).toBeNull();

    await chooseOption(
      user,
      screen.getByLabelText("Prescription (Schedule H)"),
      /TEST Ravi Kumar · TEST Dr Asha Rao · 2026-10-30 · 20 units, 2 dispensings left/,
    );
    await user.click(screen.getByRole("button", { name: "Add to basket" }));
    expect(await screen.findByText(/× 8 · on prescription/)).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await user.click(await screen.findByRole("button", { name: "Post sale" }));
    expect(await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" })).toBeVisible();
    expect(screen.getByRole("note")).toHaveTextContent(
      "Endorse the prescription: note TEST Main Pharmacy LLP, TEST 1 Market Road and 2026-11-01",
    );
    // Rule 65(3)(1): the register serial goes on the prescription (#1062).
    expect(screen.getByRole("note")).toHaveTextContent(
      "The prescription for line 1: TS/2627/1 · line 1",
    );

    const cited = {
      product_id: productId,
      quantity_units: 8,
      prescription: { prescription_id: rxId, line_number: 1 },
    };
    const quote = fetcher.mock.calls.find(([url]) => String(url).endsWith("/sales/quote"));
    expect(JSON.parse(String(quote?.[1]?.body))).toEqual({ lines: [cited] });
    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    expect(JSON.parse(String(put?.[1]?.body)).lines).toEqual([cited]);
  });

  it("retains a prescription basket and offers scoped evidence recovery before retrying its quote", async () => {
    const rxLine = { ...line, regulatory_class: "H", prescription_id: rxId, prescription_line: 1 };
    let released = false;
    const fetcher = fixture({
      rxClass: "H",
      quote: () =>
        released
          ? new Response(JSON.stringify({ ...totals, lines: [rxLine] }))
          : new Response(
              JSON.stringify({
                error: "not_sellable",
                message: "Schedule H needs a released prescription image",
              }),
              { status: 409 },
            ),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await chooseOption(user, await screen.findByLabelText("Product"), /TEST-PCM-500/);
    await chooseOption(
      user,
      await screen.findByLabelText("Prescription (Schedule H)"),
      /TEST Ravi Kumar/,
    );
    await user.click(screen.getByRole("button", { name: "Add to basket" }));
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("released prescription image");
    const recovery = screen.getByRole("link", {
      name: "Manage prescription images (opens in a new tab)",
    });
    expect(recovery).toHaveAttribute(
      "href",
      `/pharmacy/prescriptions?pharmacy=${scope.pharmacyId}&outlet=${scope.outletId}`,
    );
    expect(recovery).toHaveAttribute("target", "_blank");
    expect(recovery).toHaveAttribute("rel", "noopener noreferrer");
    expect(screen.getByRole("list", { name: "Basket" })).toHaveTextContent("on prescription");
    expect(screen.queryByRole("button", { name: "Post sale" })).not.toBeInTheDocument();
    released = true;
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    expect(await screen.findByRole("button", { name: "Post sale" })).toBeEnabled();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    const quotes = fetcher.mock.calls.filter(([url]) => String(url).endsWith("/sales/quote"));
    expect(quotes).toHaveLength(2);
    expect(quotes[1][1]?.body).toBe(quotes[0][1]?.body);
    expect(
      fetcher.mock.calls.some(
        ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
      ),
    ).toBe(false);
  });

  it("tells which register serial goes on which prescription (#1062)", async () => {
    const rxA = "0199e000-0000-7000-8000-0000000000a1";
    const rxB = "0199e000-0000-7000-8000-0000000000b1";
    fixture({
      saleLines: [
        { ...line, line_number: 1, prescription_id: rxA },
        { ...line, line_number: 2 },
        { ...line, line_number: 3, prescription_id: rxB },
        { ...line, line_number: 4, prescription_id: rxA },
      ],
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await user.click(await screen.findByRole("button", { name: "Post sale" }));
    const note = await screen.findByRole("note");
    const items = within(note).getAllByRole("listitem");
    expect(items).toHaveLength(2);
    expect(items[0]).toHaveTextContent(
      "The prescription for lines 1 and 4: TS/2627/1 · line 1, TS/2627/1 · line 4",
    );
    expect(items[1]).toHaveTextContent("The prescription for line 3: TS/2627/1 · line 3");
  });

  it("records a walk-in buyer only when given, and asks no endorsement for OTC", async () => {
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    expect(screen.queryByLabelText(/Prescription/)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await screen.findByLabelText("Buyer name (optional)");
    await user.type(screen.getByLabelText("Buyer phone (optional)"), "12");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText("Use 6 to 15 digits, with an optional +")).toBeVisible();
    await user.clear(screen.getByLabelText("Buyer phone (optional)"));
    await user.type(screen.getByLabelText("Buyer name (optional)"), "TEST Walk In");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" })).toBeVisible();
    expect(screen.queryByRole("note")).toBeNull();
    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    expect(JSON.parse(String(put?.[1]?.body)).buyer).toEqual({ name: "TEST Walk In" });
  });

  it("names a registered patient only once the pharmacist confirms them", async () => {
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    // A buyer typed before choosing a patient is not sent.
    await user.type(await screen.findByLabelText("Buyer name (optional)"), "TEST Walk In");
    await chooseOption(
      user,
      await screen.findByRole("combobox", { name: "Customer" }),
      "Registered patient",
    );
    expect(screen.queryByLabelText("Buyer name (optional)")).toBeNull();
    // Enter in the MRN looks the patient up; it never submits the sale.
    await user.type(await screen.findByLabelText("MRN"), "MRN-42{Enter}");
    expect(await screen.findByText("TEST Asha Rao")).toBeVisible();
    expect(screen.queryByText("Find the patient and confirm it is them")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText("Find the patient and confirm it is them")).toBeVisible();
    const puts = () =>
      fetcher.mock.calls.filter(
        ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
      );
    expect(puts()).toHaveLength(0);
    await user.click(await screen.findByRole("button", { name: "This is the patient" }));
    // With no visit to cite, the counter says so and sends none.
    expect(await screen.findByText(/No OPD visit of this patient to cite/)).toBeVisible();
    expect(screen.queryByRole("combobox", { name: "For the OPD visit" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" });
    const body = JSON.parse(String(puts()[0][1]?.body));
    expect(body.patient).toEqual({
      patient_id: "33333333-3333-4333-8333-333333333333",
      hospital_id: "22222222-2222-4222-8222-222222222222",
    });
    expect(body.buyer).toBeUndefined();
    expect(body.encounter).toBeUndefined();
  });

  it("cites the confirmed patient's OPD visit when the pharmacist picks one (#987)", async () => {
    const visit = "0199e000-0000-7000-8000-0000000000e1";
    const fetcher = fixture({
      visits: [{ encounter_id: visit, status: "closed", opened_at: "2026-11-04T05:00:00Z" }],
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} timeZone="Asia/Kolkata" canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await chooseOption(
      user,
      await screen.findByRole("combobox", { name: "Customer" }),
      "Registered patient",
    );
    expect(fetcher.mock.calls.some(([url]) => String(url).includes("/opd-encounters?"))).toBe(
      false,
    );
    await user.type(await screen.findByLabelText("MRN"), "MRN-42{Enter}");
    await user.click(await screen.findByRole("button", { name: "This is the patient" }));
    const visits = await screen.findByRole("combobox", { name: "For the OPD visit" });
    expect(visits).toHaveTextContent("Not for a visit");
    // When the visit opened, in the outlet's time zone (05:00 UTC is 10:30 IST).
    await chooseOption(user, visits, /Visit opened 4 Nov 2026, 10:30 am, consultation over/i);
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" });
    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    const body = JSON.parse(String(put?.[1]?.body));
    expect(body.encounter).toEqual({ encounter_id: visit });
    expect(body.patient.patient_id).toBe("33333333-3333-4333-8333-333333333333");
  });

  it("never carries a visit over to another patient (#987)", async () => {
    const fetcher = fixture({
      visits: [
        {
          encounter_id: "0199e000-0000-7000-8000-0000000000e1",
          status: "arrived",
          opened_at: "2026-11-04T05:00:00Z",
        },
      ],
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await chooseOption(
      user,
      await screen.findByRole("combobox", { name: "Customer" }),
      "Registered patient",
    );
    await user.type(await screen.findByLabelText("MRN"), "MRN-42{Enter}");
    await user.click(await screen.findByRole("button", { name: "This is the patient" }));
    await chooseOption(
      user,
      await screen.findByRole("combobox", { name: "For the OPD visit" }),
      /arrived/,
    );
    await user.click(screen.getByRole("button", { name: "Change patient" }));
    await user.type(await screen.findByLabelText("MRN"), "MRN-42{Enter}");
    await user.click(await screen.findByRole("button", { name: "This is the patient" }));
    expect(await screen.findByRole("combobox", { name: "For the OPD visit" })).toHaveTextContent(
      "Not for a visit",
    );
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" });
    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    expect(JSON.parse(String(put?.[1]?.body)).encounter).toBeUndefined();
  });

  it("lets the sale go ahead when the visits cannot be loaded (#987)", async () => {
    fixture({ visits: "fail" });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await chooseOption(
      user,
      await screen.findByRole("combobox", { name: "Customer" }),
      "Registered patient",
    );
    await user.type(await screen.findByLabelText("MRN"), "MRN-42{Enter}");
    await user.click(await screen.findByRole("button", { name: "This is the patient" }));
    expect(
      await screen.findByText(
        "Could not load the patient's visits. The sale can go ahead without one.",
      ),
    ).toBeVisible();
    expect(screen.getByRole("button", { name: "Post sale" })).toBeEnabled();
  });

  it("bills a confirmed admission and collects nothing", async () => {
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await chooseOption(
      user,
      await screen.findByRole("combobox", { name: "Customer" }),
      "Bill to admission",
    );
    expect(screen.getByText(/Billed to the admission account. Nothing is collected/)).toBeVisible();
    expect(screen.queryByRole("combobox", { name: "Paid by" })).toBeNull();
    const puts = () =>
      fetcher.mock.calls.filter(
        ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
      );
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText("Find the admission and confirm the patient")).toBeVisible();
    expect(puts()).toHaveLength(0);
    await user.type(screen.getByLabelText("Code"), "A-1{Enter}");
    await user.click(await screen.findByRole("button", { name: "Bill this admission" }));
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" });
    const body = JSON.parse(String(puts()[0][1]?.body));
    expect(body.admission).toEqual({ occupancy_id: "0199e000-0000-7000-8000-0000000000c1" });
    expect(body.tenders).toEqual([
      { kind: "admission_account", amount_minor: body.tenders[0].amount_minor },
    ]);
    expect(body.patient).toBeUndefined();
    expect(body.buyer).toBeUndefined();
  });

  it("issues a ward indent: billed to its admission with the indent id, no customer choice", async () => {
    nav.indent = indentId;
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    expect(await screen.findByText("TEST Brand: 2 of 10 issued")).toBeVisible();
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    expect(await screen.findByText(/Issuing a ward indent for room R-1, bed A-1/)).toBeVisible();
    expect(screen.queryByRole("combobox", { name: "Customer" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" });
    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    const body = JSON.parse(String(put?.[1]?.body));
    expect(body.ward_indent_id).toBe(indentId);
    expect(body.admission).toEqual({ occupancy_id: "0199e000-0000-7000-8000-0000000000c1" });
    expect(body.tenders).toEqual([
      { kind: "admission_account", amount_minor: body.tenders[0].amount_minor },
    ]);
  });

  it("never sells as a walk-in when the ward indent cannot be loaded", async () => {
    nav.indent = indentId;
    nav.indentFails = true;
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    expect(await screen.findByText("Could not load the ward indent to issue.")).toBeVisible();
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    expect(screen.queryByRole("button", { name: "Post sale" })).toBeNull();
    expect(fetcher.mock.calls.filter(([, init]) => init?.method === "PUT").length).toBe(0);
  });

  it("bills service charges of one channel as their own lines (#1388)", async () => {
    const version = {
      tax_basis: "TEST accountant note",
      effective_from: "2026-11-01",
      declared_by: "user-owner",
      created_at: "2026-11-01T06:30:00Z",
      decision: "approved" as const,
      decision_reason: "checked",
      reviewed_by: "user-manager",
      reviewed_at: "2026-11-01T07:00:00Z",
      exemption_basis: null,
      status: "available" as const,
    };
    const delivery = "0199e000-0000-7000-8000-0000000000e1";
    const handling = "0199e000-0000-7000-8000-0000000000e2";
    const serviceCharges: PharmacyServiceCharge[] = [
      {
        id: delivery,
        code: "DELIVERY",
        today: "2026-11-01",
        latest: null,
        in_force: {
          ...version,
          id: "0199e000-0000-7000-8000-0000000000e3",
          charge_id: delivery,
          code: "DELIVERY",
          name: "Ward delivery",
          channel: "ward_delivery",
          amount_minor: 5000,
          tax_treatment: "own_service",
          sac_code: "996812",
          supply_nature: "taxable",
          rate_ppm: 180000,
        },
      },
      {
        id: handling,
        code: "HANDLING",
        today: "2026-11-01",
        latest: null,
        in_force: {
          ...version,
          id: "0199e000-0000-7000-8000-0000000000e4",
          charge_id: handling,
          code: "HANDLING",
          name: "Handling",
          channel: "counter",
          amount_minor: 2000,
          tax_treatment: "principal_supply",
          sac_code: null,
          supply_nature: null,
          rate_ppm: null,
        },
      },
    ];
    const handlingLine: PharmacySaleCharge = {
      charge_number: 1,
      charge_id: handling,
      version_id: "0199e000-0000-7000-8000-0000000000e4",
      code: "HANDLING",
      name: "Handling",
      tax_treatment: "principal_supply",
      sac_code: null,
      supply_nature: "taxable",
      rate_ppm: 120000,
      amount_minor: 2000,
      taxable_minor: 1786,
      cgst_minor: 107,
      sgst_minor: 107,
      igst_minor: 0,
      credited_minor: 0,
    };
    const priced = { ...totals, total_minor: 12000, charges: [handlingLine], lines: [line] };
    const fetcher = fixture({
      serviceCharges,
      quote: () => new Response(JSON.stringify(priced)),
      sale: () =>
        new Response(
          JSON.stringify({
            ...priced,
            id: "0199e000-0000-7000-8000-000000000030",
            invoice_number: "TS/2627/1",
            financial_year: "2627",
            sale_date: "2026-11-01",
            seller_legal_name: profile.legal_name,
            seller_address: profile.address,
            seller_gstin: "27PQRST5678K2Z1",
            place_of_supply: "27",
            actor_subject: "user-pharmacist",
            created_at: "2026-11-01T06:30:00Z",
            class_origin: "declared_by_outlet",
            tenders: [],
          }),
          { status: 201 },
        ),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    const wardBox = await screen.findByRole("checkbox", { name: /Ward delivery · INR 50.00/ });
    const counterBox = screen.getByRole("checkbox", { name: /Handling · INR 20.00 · counter/ });

    // A ward charge bills an admission, so only that customer is offered.
    await user.click(wardBox);
    expect(counterBox).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await user.click(await screen.findByRole("combobox", { name: "Customer" }));
    expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual(["Bill to admission"]);
    await user.keyboard("{Escape}");

    await user.click(wardBox);
    await user.click(counterBox);
    expect(wardBox).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    const quotes = fetcher.mock.calls.filter(([url]) => String(url).endsWith("/sales/quote"));
    expect(JSON.parse(String(quotes.at(-1)?.[1]?.body))).toEqual({
      lines: [{ product_id: productId, quantity_units: 8 }],
      charges: [{ charge_id: handling }],
      channel: "counter",
    });
    expect(await screen.findByRole("table", { name: "Service charges" })).toBeVisible();
    expect(screen.getByText("With the medicines")).toBeVisible();
    expect(screen.getByText(/taxed at their rate \(CGST Act s.8\(a\)\)/)).toBeVisible();
    await user.click(screen.getByRole("combobox", { name: "Customer" }));
    expect(screen.queryByRole("option", { name: "Bill to admission" })).toBeNull();
    await user.keyboard("{Escape}");

    const received = screen.getByLabelText("Amount received (INR)");
    await user.clear(received);
    await user.type(received, "120");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" })).toBeVisible();
    expect(screen.getByRole("table", { name: "Service charges" })).toBeVisible();
    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    expect(JSON.parse(String(put?.[1]?.body))).toEqual({
      lines: [{ product_id: productId, quantity_units: 8 }],
      charges: [{ charge_id: handling, version_id: "0199e000-0000-7000-8000-0000000000e4" }],
      tenders: [{ kind: "cash", amount_minor: 12000, tendered_minor: 12000 }],
    });
  });

  it("drops a picked charge that stops being offered", async () => {
    const counterCharge = (id: string, code: string): PharmacyServiceCharge => ({
      id,
      code,
      today: "2026-11-01",
      latest: null,
      in_force: {
        id: id.replace(/.$/, "f"),
        charge_id: id,
        code,
        name: code,
        channel: "counter",
        amount_minor: 1000,
        status: "available",
        tax_treatment: "principal_supply",
        sac_code: null,
        supply_nature: null,
        rate_ppm: null,
        exemption_basis: null,
        tax_basis: "TEST basis",
        effective_from: "2026-11-01",
        declared_by: "user-owner",
        created_at: "2026-11-01T06:30:00Z",
        decision: "approved",
        decision_reason: "checked",
        reviewed_by: "user-manager",
        reviewed_at: "2026-11-01T07:00:00Z",
      },
    });
    const a = counterCharge("0199e000-0000-7000-8000-0000000000a1", "WRAP");
    const b = counterCharge("0199e000-0000-7000-8000-0000000000b1", "BAG");
    const list = [a, b];
    const fetcher = fixture({ serviceCharges: list });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(await screen.findByRole("checkbox", { name: /^WRAP/ }));
    // A new version of WRAP awaits review: it is no longer offered.
    list.splice(0, 1);
    // The cashier comes back to the tab: the list refetches.
    act(() => {
      window.dispatchEvent(new Event("visibilitychange"));
    });
    await waitFor(() => expect(screen.queryByRole("checkbox", { name: /^WRAP/ })).toBeNull());
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    const quote = fetcher.mock.calls.filter(([url]) => String(url).endsWith("/sales/quote")).at(-1);
    expect(JSON.parse(String(quote?.[1]?.body)).charges).toBeUndefined();
  });

  it("says when service charges cannot load", async () => {
    fixture({ serviceCharges: "fail" });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    expect(
      await screen.findByText(/Could not load the service charges; none can be added/),
    ).toBeVisible();
  });

  it("shows refused service charges as a refusal, with no retry", async () => {
    fixture({ serviceCharges: "refuse" });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    expect(
      await screen.findByText("No service charges can be added: you don't have access to them."),
    ).toBeVisible();
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  });

  it("adds no line before the product's class is known", async () => {
    let releaseAvailability!: () => void;
    const gate = new Promise<void>((resolve) => {
      releaseAvailability = resolve;
    });
    const base = fixture({ rxClass: "H" });
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        if (url.includes("/sales/availability")) await gate;
        return base(url, init);
      }),
    );
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await chooseOption(user, await screen.findByLabelText("Product"), /TEST-PCM-500/);
    expect(screen.getByRole("button", { name: "Add to basket" })).toBeDisabled();
    releaseAvailability();
    expect(await screen.findByLabelText("Prescription (Schedule H)")).toBeVisible();
    expect(screen.getByRole("button", { name: "Add to basket" })).toBeEnabled();
  });

  it("gives a holder's discount within the ceiling, with a reason, and shows it on the invoice", async () => {
    const discounted = {
      ...line,
      list_amount_minor: 10000,
      discount_bps: 1000,
      discount_minor: 1000,
      amount_minor: 9000,
    };
    const fetcher = fixture({
      ceilingBps: 1000,
      quote: () =>
        new Response(JSON.stringify({ ...totals, total_minor: 9000, lines: [discounted] })),
      sale: () =>
        new Response(
          JSON.stringify({
            ...totals,
            total_minor: 9000,
            id: "0199e000-0000-7000-8000-000000000030",
            invoice_number: "TS/2627/1",
            financial_year: "2627",
            sale_date: "2026-11-01",
            seller_legal_name: profile.legal_name,
            seller_address: profile.address,
            seller_gstin: "27PQRST5678K2Z1",
            place_of_supply: "27",
            actor_subject: "user-manager",
            created_at: "2026-11-01T06:30:00Z",
            class_origin: "declared_by_outlet",
            buyer_name: null,
            buyer_phone: null,
            discount_reason: "TEST senior citizen",
            discount_minor: 1000,
            lines: [discounted],
            tenders: [
              {
                tender_number: 1,
                kind: "upi",
                amount_minor: 9000,
                tendered_minor: null,
                change_minor: null,
                reference: "TEST-UPI",
              },
            ],
          }),
          { status: 201 },
        ),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} canDiscount />,
    );
    await chooseOption(user, await screen.findByLabelText("Product"), /TEST-PCM-500/);
    await screen.findByText("105 units sellable, nearest expiry 2027-03-31");
    const units = screen.getByLabelText("Units");
    await user.clear(units);
    await user.type(units, "8");
    const discount = await screen.findByLabelText("Discount % (up to 10%)");
    await user.type(discount, "12");
    await user.click(screen.getByRole("button", { name: "Add to basket" }));
    expect(await screen.findByText("This outlet's ceiling is 10%")).toBeVisible();
    await user.clear(discount);
    await user.type(discount, "10");
    await user.click(screen.getByRole("button", { name: "Add to basket" }));
    expect(await screen.findByText(/× 8 · 10% off/)).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    // Decision 5: each line shows its list amount and discount before payment.
    expect(await screen.findByRole("columnheader", { name: "Discount" })).toBeVisible();
    expect(screen.getByText("INR 100.00", { selector: "td" })).toBeVisible();
    expect(screen.getByText("10% · INR 10.00")).toBeVisible();
    await chooseOption(user, await screen.findByLabelText("Paid by"), "UPI (reference only)");
    await user.type(screen.getByLabelText("Payment reference"), "TEST-UPI");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(
      await screen.findByText("Give the reason for the discount, at least 5 characters"),
    ).toBeVisible();
    expect(fetcher.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
    await user.type(screen.getByLabelText("Reason for the discount"), "TEST senior citizen");
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText(/Discount INR 10.00 · TEST senior citizen/)).toBeVisible();
    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    const body = JSON.parse(String(put?.[1]?.body));
    expect(body.lines).toEqual([{ product_id: productId, quantity_units: 8, discount_bps: 1000 }]);
    expect(body.discount_reason).toBe("TEST senior citizen");
  });

  it("refuses an overlong discount reason inline without posting", async () => {
    const discounted = {
      ...line,
      list_amount_minor: 10000,
      discount_bps: 1000,
      discount_minor: 1000,
      amount_minor: 9000,
    };
    const fetcher = fixture({
      ceilingBps: 1000,
      quote: () =>
        new Response(JSON.stringify({ ...totals, total_minor: 9000, lines: [discounted] })),
    });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} canDiscount />,
    );
    await chooseOption(user, await screen.findByLabelText("Product"), /TEST-PCM-500/);
    await screen.findByText("105 units sellable, nearest expiry 2027-03-31");
    const units = screen.getByLabelText("Units");
    await user.clear(units);
    await user.type(units, "8");
    await user.type(await screen.findByLabelText("Discount % (up to 10%)"), "10");
    await user.click(screen.getByRole("button", { name: "Add to basket" }));
    await user.click(await screen.findByRole("button", { name: "Price basket" }));
    await chooseOption(user, await screen.findByLabelText("Paid by"), "UPI (reference only)");
    await user.type(screen.getByLabelText("Payment reference"), "TEST-UPI");
    await user.click(screen.getByLabelText("Reason for the discount"));
    await user.paste("d".repeat(201));
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    expect(await screen.findByText("At most 200 characters")).toBeVisible();
    expect(fetcher.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
  });

  it("offers no discount without the permission", async () => {
    fixture({ ceilingBps: 1000 });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    expect(screen.queryByLabelText(/Discount %/)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await screen.findByLabelText("Paid by");
    expect(screen.queryByLabelText("Reason for the discount")).toBeNull();
  });

  it("lets the owner record the ceiling, with a reason", async () => {
    const fetcher = fixture();
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell={false} canManageProfile={false} canManageDiscount />,
    );
    expect(
      await screen.findByText(/None recorded, so no discount can be given at this outlet./),
    ).toBeVisible();
    await user.type(screen.getByLabelText("Ceiling %"), "100.5");
    await user.click(screen.getByRole("button", { name: "Record discount ceiling" }));
    expect(
      await screen.findAllByText("Enter a percentage from 0 to 100, at most two decimals"),
    ).not.toHaveLength(0);
    await user.clear(screen.getByLabelText("Ceiling %"));
    await user.type(screen.getByLabelText("Ceiling %"), "7.5");
    await user.click(screen.getByRole("button", { name: "Record discount ceiling" }));
    expect(await screen.findByText("Give the reason, at least 5 characters")).toBeVisible();
    await user.click(screen.getByLabelText("Reason"));
    await user.paste("c".repeat(201));
    await user.click(screen.getByRole("button", { name: "Record discount ceiling" }));
    expect(await screen.findByText("At most 200 characters")).toBeVisible();
    expect(fetcher.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
    await user.clear(screen.getByLabelText("Reason"));
    await user.type(screen.getByLabelText("Reason"), "TEST loyalty scheme");
    await user.click(screen.getByRole("button", { name: "Record discount ceiling" }));
    expect(await screen.findByText("Discount ceiling recorded")).toBeVisible();
    const put = fetcher.mock.calls.find(
      ([url, init]) => String(url).includes("/discount-ceiling/") && init?.method === "PUT",
    );
    expect(JSON.parse(String(put?.[1]?.body))).toEqual({
      max_bps: 750,
      reason: "TEST loyalty scheme",
    });
  });
  it("keeps a paid UPI payment attached when the cashier tries to change customer or tender", async () => {
    const fetcher = fixture({ counterPayment: { status: "paid" } });
    const { user } = renderWithProviders(
      <CounterSale scope={scope} canSell canManageProfile={false} />,
    );
    await basketOfEight(user);
    await user.click(screen.getByRole("button", { name: "Price basket" }));
    await chooseOption(
      user,
      await screen.findByRole("combobox", { name: "Paid by" }),
      "UPI (verified)",
    );
    await user.click(await screen.findByRole("button", { name: /Show UPI QR for/ }));
    await screen.findByText(/Paid .*RRN 123/);
    expect(screen.getByRole("combobox", { name: "Customer" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "Paid by" })).toBeDisabled();
    expect(
      screen.getByText(/Finish the sale or record the completed refund before changing/),
    ).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Post sale" }));
    await screen.findByRole("heading", { name: "Tax invoice TS/2627/1" });
    const put = fetcher.mock.calls.find(
      ([url, init]) => /\/sales\/[0-9a-f-]{36}$/.test(url) && init?.method === "PUT",
    );
    expect(JSON.parse(String(put?.[1]?.body)).tenders[0].kind).toBe("upi_verified");
  });
});

it("adds keyboard scans to the basket, increments repeats and invalidates the quote", async () => {
  const fetcher = fixture();
  const { user } = renderWithProviders(
    <CounterSale scope={scope} canSell canManageProfile={false} />,
  );
  const input = await screen.findByLabelText("Barcode");
  await user.type(input, "4006381333931{Enter}");
  expect(await screen.findByRole("list", { name: "Basket" })).toHaveTextContent(
    "TEST Paracetamol × 10",
  );
  await user.click(screen.getByRole("button", { name: "Price basket" }));
  expect(await screen.findByText("INR 100.00", { selector: "dd" })).toBeVisible();
  await user.type(input, "4006381333931{Enter}");
  await waitFor(() =>
    expect(screen.getByRole("list", { name: "Basket" })).toHaveTextContent("TEST Paracetamol × 20"),
  );
  expect(screen.queryByRole("button", { name: "Post sale" })).toBeNull();
  expect(fetcher.mock.calls.filter(([, init]) => init?.method === "PUT")).toHaveLength(0);
});

it("requires the existing prescription choice for a scanned Schedule H product", async () => {
  fixture({ rxClass: "H" });
  const { user } = renderWithProviders(
    <CounterSale scope={scope} canSell canManageProfile={false} />,
  );
  await user.type(await screen.findByLabelText("Barcode"), "4006381333931{Enter}");
  expect(await screen.findByLabelText("Prescription (Schedule H)")).toBeVisible();
  expect(screen.getByLabelText("Units")).toHaveValue(10);
  expect(screen.queryByRole("list", { name: "Basket" })).toBeNull();
  await user.click(screen.getByRole("button", { name: "Add to basket" }));
  expect(
    await screen.findByText("Schedule H: choose the prescription this is dispensed against"),
  ).toBeVisible();
});

it("does not restore an older quote when another pack is scanned during pricing", async () => {
  let finish!: (response: Response) => void;
  fixture({
    quote: () =>
      new Promise<Response>((resolve) => {
        finish = resolve;
      }),
  });
  const { user } = renderWithProviders(
    <CounterSale scope={scope} canSell canManageProfile={false} />,
  );
  const input = await screen.findByLabelText("Barcode");
  await user.type(input, "4006381333931{Enter}");
  await screen.findByRole("list", { name: "Basket" });
  await user.click(screen.getByRole("button", { name: "Price basket" }));
  await user.type(input, "4006381333931{Enter}");
  await waitFor(() =>
    expect(screen.getByRole("list", { name: "Basket" })).toHaveTextContent("× 20"),
  );
  await act(async () => finish(new Response(JSON.stringify({ ...totals, lines: [line] }))));
  expect(screen.queryByRole("button", { name: "Post sale" })).toBeNull();
  expect(screen.getByRole("button", { name: "Price basket" })).toBeEnabled();
});

it("adds repeat packs against the prescription already chosen for that basket line", async () => {
  const fetcher = fixture({ rxClass: "H" });
  const { user } = renderWithProviders(
    <CounterSale scope={scope} canSell canManageProfile={false} />,
  );
  const input = await screen.findByLabelText("Barcode");
  await user.type(input, "4006381333931{Enter}");
  const prescription = await screen.findByLabelText("Prescription (Schedule H)");
  await chooseOption(user, prescription, /TEST Ravi Kumar/);
  await user.click(screen.getByRole("button", { name: "Add to basket" }));
  expect(await screen.findByRole("list", { name: "Basket" })).toHaveTextContent(
    "× 10 · on prescription",
  );
  await user.type(input, "4006381333931{Enter}");
  await waitFor(() =>
    expect(screen.getByRole("list", { name: "Basket" })).toHaveTextContent(
      "× 20 · on prescription",
    ),
  );
  await user.click(screen.getByRole("button", { name: "Price basket" }));
  const quote = fetcher.mock.calls.filter(([url]) => url.endsWith("/sales/quote")).at(-1);
  expect(JSON.parse(String(quote?.[1]?.body)).lines).toEqual([
    {
      product_id: productId,
      quantity_units: 20,
      prescription: { prescription_id: rxId, line_number: 1 },
    },
  ]);
});

it("adds an exact barcode match outside the currently loaded catalogue page", async () => {
  const otherProduct = "0199e000-0000-7000-8000-000000000099";
  const fetcher = fixture({
    quote: () =>
      new Response(
        JSON.stringify({
          ...totals,
          lines: [{ ...line, product_id: otherProduct, quantity_units: 10 }],
        }),
      ),
  });
  const read = fetcher.getMockImplementation()!;
  fetcher.mockImplementation(async (url, init) => {
    if (url.includes("/catalogue/barcodes/"))
      return new Response(
        JSON.stringify({
          id: otherProduct,
          sku: "TEST-SPECIAL",
          brand_name: "Test special pack",
          pack_size: 10,
          status: "active",
          currency: "INR",
        }),
      );
    if (url.includes("/sales/availability"))
      return new Response(
        JSON.stringify({ product_id: otherProduct, sellable_units: 100, regulatory_class: "none" }),
      );
    return read(url, init);
  });
  const { user } = renderWithProviders(
    <CounterSale scope={scope} canSell canManageProfile={false} />,
  );
  await user.type(await screen.findByLabelText("Barcode"), "4006381333931{Enter}");
  expect(await screen.findByRole("list", { name: "Basket" })).toHaveTextContent(
    "Test special pack × 10",
  );
  await user.click(screen.getByRole("button", { name: "Price basket" }));
  const quoted = fetcher.mock.calls.filter(([url]) => url.endsWith("/sales/quote")).at(-1);
  expect(JSON.parse(String(quoted?.[1]?.body)).lines).toEqual([
    { product_id: otherProduct, quantity_units: 10 },
  ]);
});

it("preserves the barcode and adds nothing when current sale availability cannot be checked", async () => {
  const fetcher = fixture();
  const read = fetcher.getMockImplementation()!;
  fetcher.mockImplementation(async (url, init) =>
    url.includes("/sales/availability")
      ? new Response(
          JSON.stringify({ error: "unavailable", message: "Availability unavailable; retry" }),
          { status: 503 },
        )
      : read(url, init),
  );
  const { user } = renderWithProviders(
    <CounterSale scope={scope} canSell canManageProfile={false} />,
  );
  await user.type(await screen.findByLabelText("Barcode"), "4006381333931{Enter}");
  expect(await screen.findByRole("alert")).toHaveTextContent("Availability unavailable");
  expect(screen.getByLabelText("Barcode")).toHaveValue("4006381333931");
  expect(screen.queryByRole("list", { name: "Basket" })).toBeNull();
});
