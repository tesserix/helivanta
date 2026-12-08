import { afterEach, expect, it, vi } from "vitest";
import {
  getSupplierReferencePreparation,
  prepareSupplierReferenceTransmission,
  checkSupplierReferencePreparationAccess,
} from "./supplier-reference-preparation";
import type { SupplierSourceOrderScope } from "./supplier-orders";

const scope: SupplierSourceOrderScope = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  subject: "TEST-sender",
  product: "supply",
  organizationId: "019a55c0-1111-7111-8111-111111111112",
  locationId: "019a55c0-1111-7111-8111-111111111113",
};
const id = "019a55c0-1111-7111-8111-111111111114";
const order = "019a55c0-1111-7111-8111-111111111115";
const connection = "019a55c0-1111-7111-8111-111111111116";
const input = {
  synthetic: true,
  intent: {
    expected_order_version: 3,
    connection_id: connection,
    expected_connection_version: 2,
    reason: "TEST original preparation",
  },
};
const receipt = {
  id,
  synthetic: true,
  source_order_version: 3,
  connection_version: 2,
  document: {
    profile: "helivanta-synthetic-supplier.v1",
    connection_id: connection,
    order_id: order,
    revision: 1,
    lines: [
      {
        id: "11111111-1111-4111-8111-111111111117",
        supplier_sku: "TEST-SKU",
        units: "7",
        unit_code: "tablet",
      },
    ],
  },
  recorded_at: "2026-12-06T00:00:00.123456Z",
};
function serve(value: unknown = receipt, status = 200) {
  const fetch = vi.fn().mockImplementation(
    async () =>
      new Response(JSON.stringify(value), {
        status,
        headers: { "Content-Type": "application/json" },
      }),
  );
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
afterEach(() => vi.unstubAllGlobals());

it("checks current preparation duty at the exact order through the Global API without a command", async () => {
  const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetch);
  const controller = new AbortController();
  await expect(
    checkSupplierReferencePreparationAccess(scope, order, controller.signal),
  ).resolves.toBeUndefined();
  expect(fetch).toHaveBeenCalledTimes(1);
  const [path, init] = fetch.mock.calls[0]!;
  expect(path).toBe(
    `/api/v1/supply/stock-owners/supply/organizations/${scope.organizationId}/locations/${scope.locationId}/supplier-orders/${order}/transmission-preparation-access`,
  );
  expect(init.method ?? "GET").toBe("GET");
  expect(init.body).toBeUndefined();
  expect(init.cache).toBe("no-store");
  expect(init.signal).toBe(controller.signal);
  const headers = new Headers(init.headers);
  expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});

it("does not treat an ordinary success payload as current preparation access", async () => {
  serve({ can_prepare: true });
  await expect(checkSupplierReferencePreparationAccess(scope, order)).rejects.toMatchObject({
    code: "supplier_reference_invalid",
    status: 503,
  });
});

it("keeps denied current preparation access distinct from unavailable authority", async () => {
  const fetch = serve({ error: "not_found", message: "TEST denied" }, 404);
  await expect(checkSupplierReferencePreparationAccess(scope, order)).rejects.toMatchObject({
    code: "not_found",
    status: 404,
  });
  expect(fetch).toHaveBeenCalledTimes(1);
});

it("rejects unsupported preparation-access scope before any request", async () => {
  const fetch = serve();
  await expect(
    checkSupplierReferencePreparationAccess({ ...scope, hospitalId: scope.organizationId }, order),
  ).rejects.toMatchObject({ code: "supplier_reference_scope_unsupported", status: 404 });
  await expect(checkSupplierReferencePreparationAccess(scope, "not-an-order")).rejects.toThrow();
  expect(fetch).not.toHaveBeenCalled();
});

it("refuses duplicated commercial lines in retained preparation evidence", async () => {
  serve({
    ...receipt,
    document: {
      ...receipt.document,
      lines: [receipt.document.lines[0], receipt.document.lines[0]],
    },
  });
  await expect(getSupplierReferencePreparation(scope, order, id)).rejects.toMatchObject({
    code: "supplier_reference_invalid",
    status: 503,
  });
});

it.each([
  ["connection", { ...receipt.document, connection_id: "11111111-1111-1111-8111-111111111117" }],
  [
    "line",
    {
      ...receipt.document,
      lines: [{ ...receipt.document.lines[0], id: "11111111-1111-1111-8111-111111111117" }],
    },
  ],
])("refuses an unsupported %s UUID in retained evidence", async (_name, document) => {
  serve({ ...receipt, document });
  await expect(getSupplierReferencePreparation(scope, order, id)).rejects.toMatchObject({
    code: "supplier_reference_invalid",
    status: 503,
  });
});

it.each(["supply", "pharmacy"] as const)(
  "prepares and reads original synthetic intent for %s through the Global API",
  async (product) => {
    const fetch = serve();
    const source = { ...scope, product };
    const signal = new AbortController().signal;
    expect(await prepareSupplierReferenceTransmission(source, order, id, input, signal)).toEqual(
      receipt,
    );
    expect(await getSupplierReferencePreparation(source, order, id, signal)).toEqual(receipt);
    const path = `/api/v1/supply/stock-owners/${product}/organizations/${scope.organizationId}/locations/${scope.locationId}/supplier-orders/${order}/transmissions/${id}`;
    expect(fetch.mock.calls.map(([url]) => url)).toEqual([path, path]);
    expect(fetch.mock.calls[0]![1].method).toBe("PUT");
    expect(JSON.parse(fetch.mock.calls[0]![1].body)).toEqual(input);
    expect(fetch.mock.calls[1]![1].body).toBeUndefined();
    for (const [, init] of fetch.mock.calls) {
      expect(init.cache).toBe("no-store");
      expect(init.signal).toBe(signal);
      const headers = new Headers(init.headers);
      expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
      expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
    }
  },
);

for (const [name, value] of [
  ["foreign command", { ...receipt, id: connection }],
  ["foreign order", { ...receipt, document: { ...receipt.document, order_id: connection } }],
  ["implicit mode", { ...receipt, synthetic: undefined }],
  ["real mode", { ...receipt, synthetic: false }],
  ["credential", { ...receipt, credential_reference: "TEST-private" }],
  ["operator", { ...receipt, actor_subject: "TEST-private" }],
  ["invented dispatch", { ...receipt, status: "sent" }],
  ["private document", { ...receipt, document: { ...receipt.document, reason: "TEST-private" } }],
  [
    "fractional quantity",
    {
      ...receipt,
      document: { ...receipt.document, lines: [{ ...receipt.document.lines[0], units: "1.5" }] },
    },
  ],
  [
    "unbounded lines",
    {
      ...receipt,
      document: {
        ...receipt.document,
        lines: Array.from({ length: 101 }, () => receipt.document.lines[0]),
      },
    },
  ],
  ["invalid version", { ...receipt, source_order_version: 0 }],
  ["invalid timestamp", { ...receipt, recorded_at: "TEST-invalid" }],
] as const) {
  it(`withholds ${name} preparation evidence`, async () => {
    serve(value);
    for (const operation of [
      () => getSupplierReferencePreparation(scope, order, id),
      () => prepareSupplierReferenceTransmission(scope, order, id, input),
    ])
      await expect(operation()).rejects.toMatchObject({
        code: "supplier_reference_invalid",
        status: 503,
      });
  });
}
it("requires the original order/connection versions and connection identity on PUT replay", async () => {
  for (const value of [
    { ...receipt, source_order_version: 4 },
    { ...receipt, connection_version: 3 },
    { ...receipt, document: { ...receipt.document, connection_id: id } },
  ]) {
    serve(value);
    await expect(
      prepareSupplierReferenceTransmission(scope, order, id, input),
    ).rejects.toMatchObject({ code: "supplier_reference_invalid", status: 503 });
    expect(await getSupplierReferencePreparation(scope, order, id)).toEqual(value);
  }
});
it("rejects unsupported or ambiguous request scope before transport", async () => {
  const fetch = serve();
  for (const source of [
    { ...scope, hospitalId: scope.tenantId },
    { ...scope, departmentId: scope.locationId },
  ]) {
    await expect(getSupplierReferencePreparation(source, order, id)).rejects.toMatchObject({
      code: "supplier_reference_scope_unsupported",
      status: 404,
    });
    await expect(
      prepareSupplierReferenceTransmission(source, order, id, input),
    ).rejects.toMatchObject({ code: "supplier_reference_scope_unsupported", status: 404 });
  }
  for (const [source, targetOrder, targetId] of [
    [{ ...scope, tenantId: "TEST-invalid" }, order, id],
    [{ ...scope, subject: "" }, order, id],
    [{ ...scope, organizationId: scope.tenantId }, order, id],
    [scope, scope.tenantId, id],
    [scope, order, scope.tenantId],
    [scope, order, id.toUpperCase()],
  ] as const)
    await expect(getSupplierReferencePreparation(source, targetOrder, targetId)).rejects.toThrow();
  expect(fetch).not.toHaveBeenCalled();
});
it("rejects unknown authority, implicit mode and invalid intent before transport", async () => {
  const fetch = serve();
  for (const value of [
    { ...input, synthetic: false },
    { ...input, synthetic: undefined },
    { ...input, endpoint: "TEST-private" },
    { ...input, intent: { ...input.intent, actor_subject: "TEST-private" } },
    { ...input, intent: { ...input.intent, expected_order_version: 0 } },
    { ...input, intent: { ...input.intent, expected_connection_version: 1.5 } },
    { ...input, intent: { ...input.intent, connection_id: "TEST-invalid" } },
    { ...input, intent: { ...input.intent, reason: "TEST\ninvalid" } },
  ])
    await expect(
      prepareSupplierReferenceTransmission(scope, order, id, value as typeof input),
    ).rejects.toThrow();
  expect(fetch).not.toHaveBeenCalled();
});
it.each([
  [404, "not_found"],
  [409, "supplier_reference_transmission_changed"],
  [503, "supplier_reference_unavailable"],
] as const)(
  "preserves %s owner refusal without retry or fabricated receipt",
  async (status, error) => {
    const fetch = serve({ error, message: "TEST owner refusal" }, status);
    await expect(
      prepareSupplierReferenceTransmission(scope, order, id, input),
    ).rejects.toMatchObject({ code: error, status });
    expect(fetch).toHaveBeenCalledTimes(1);
  },
);
it("sanitizes malformed success and response loss without retrying the command", async () => {
  for (const response of [
    () => Promise.resolve(new Response("TEST-private-body", { status: 200 })),
    () => Promise.reject(new TypeError("TEST-private-network-detail")),
  ]) {
    const fetch = vi.fn().mockImplementation(response);
    vi.stubGlobal("fetch", fetch);
    await expect(
      prepareSupplierReferenceTransmission(scope, order, id, input),
    ).rejects.toMatchObject({
      code: "supplier_reference_invalid",
      status: 503,
      message:
        "The supplier preparation receipt could not be verified. Recover the original preparation.",
    });
    expect(fetch).toHaveBeenCalledTimes(1);
  }
});
it("propagates cancellation without private details or command retry", async () => {
  const fetch = vi.fn().mockRejectedValue(new DOMException("TEST-private-body", "AbortError"));
  vi.stubGlobal("fetch", fetch);
  await expect(
    prepareSupplierReferenceTransmission(scope, order, id, input, new AbortController().signal),
  ).rejects.toMatchObject({ name: "AbortError", message: "The request was cancelled." });
  expect(fetch).toHaveBeenCalledTimes(1);
});
it("allows explicit identical original PUT recovery after a lost response", async () => {
  const fetch = serve(receipt, 200);
  fetch.mockRejectedValueOnce(new TypeError("TEST dropped response"));
  const frozen = structuredClone(input);
  await expect(
    prepareSupplierReferenceTransmission(scope, order, id, frozen),
  ).rejects.toMatchObject({ status: 503 });
  expect(await prepareSupplierReferenceTransmission(scope, order, id, frozen)).toEqual(receipt);
  expect(fetch.mock.calls).toHaveLength(2);
  expect(fetch.mock.calls[0]![0]).toBe(fetch.mock.calls[1]![0]);
  expect(fetch.mock.calls[0]![1].body).toBe(fetch.mock.calls[1]![1].body);
  expect(frozen).toEqual(input);
});
