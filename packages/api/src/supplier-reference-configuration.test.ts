import { afterEach, expect, it, vi } from "vitest";
import {
  getSupplierReferenceConfiguration,
  listSupplierReferenceConfigurations,
  configureSupplierReferenceConnection,
} from "./supplier-reference-configuration";
import type { SupplierSourceOrderScope } from "./supplier-orders";

const scope: SupplierSourceOrderScope = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  subject: "TEST-configurator",
  product: "supply",
  organizationId: "019a55c0-1111-7111-8111-111111111112",
  locationId: "019a55c0-1111-7111-8111-111111111113",
};
const id = "019a55c0-1111-7111-8111-111111111114";
const input = {
  synthetic: true as const,
  expected_version: 0,
  name: "TEST supplier configuration",
  endpoint: "http://127.0.0.1:12345",
  status: "active" as const,
  reason: "TEST reviewed configuration",
  valid_from: "2026-12-06T00:00:00Z",
  expires_at: "2026-12-07T00:00:00Z",
};
const configuration = {
  id,
  synthetic: true,
  profile: "helivanta-synthetic-supplier.v1",
  name: input.name,
  version: 1,
  status: input.status,
  endpoint: input.endpoint,
  valid_from: input.valid_from,
  expires_at: input.expires_at,
  recorded_at: input.valid_from,
};
function serve(value: unknown = configuration, status = 200) {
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
it("reads private current and exact revisions through the Global API with account context and cancellation", async () => {
  const fetch = serve();
  const signal = new AbortController().signal;
  expect(await getSupplierReferenceConfiguration(scope, id, undefined, signal)).toEqual(
    configuration,
  );
  expect(await getSupplierReferenceConfiguration(scope, id, 1, signal)).toEqual(configuration);
  const root = `/api/v1/supply/stock-owners/supply/organizations/${scope.organizationId}/locations/${scope.locationId}/supplier-reference-connections/${id}`;
  expect(fetch.mock.calls.map(([url]) => url)).toEqual([root, root + "/revisions/1"]);
  const init = fetch.mock.calls[0]![1];
  expect(init.cache).toBe("no-store");
  expect(init.signal).toBe(signal);
  const headers = new Headers(init.headers);
  expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});
it("submits the exact original configuration input without a client credential reference", async () => {
  const fetch = serve(configuration, 201);
  const signal = new AbortController().signal;
  expect(await configureSupplierReferenceConnection(scope, id, input, signal)).toEqual(
    configuration,
  );
  const init = fetch.mock.calls[0]![1];
  expect(init.method).toBe("PUT");
  expect(init.signal).toBe(signal);
  expect(JSON.parse(init.body)).toEqual(input);
  expect(init.body).not.toContain("credential_reference");
});
for (const [name, value] of [
  ["credential reference", { ...configuration, credential_reference: "TEST-private" }],
  ["operator provenance", { ...configuration, actor_subject: "TEST-private" }],
  ["wrong connection", { ...configuration, id: scope.locationId }],
  ["non synthetic", { ...configuration, synthetic: false }],
  ["non-loopback endpoint", { ...configuration, endpoint: "http://TEST-private.invalid:12345" }],
  ["endpoint credentials", { ...configuration, endpoint: "http://TEST-private@127.0.0.1:12345" }],
  ["invalid loopback octet", { ...configuration, endpoint: "http://127.999.0.1:12345" }],
  ["invalid endpoint port", { ...configuration, endpoint: "http://127.0.0.1:65536" }],
  ["invalid effective interval", { ...configuration, expires_at: configuration.valid_from }],
] as const) {
  it(`refuses ${name} in configuration responses without raw details`, async () => {
    serve(value);
    await expect(getSupplierReferenceConfiguration(scope, id)).rejects.toMatchObject({
      code: "supplier_reference_invalid",
      status: 503,
      message: "The supplier configuration response could not be verified.",
    });
  });
}
it("refuses a different exact revision and a stale command receipt", async () => {
  serve({ ...configuration, version: 2 });
  await expect(getSupplierReferenceConfiguration(scope, id, 1)).rejects.toMatchObject({
    code: "supplier_reference_invalid",
    status: 503,
  });
  await expect(configureSupplierReferenceConnection(scope, id, input)).rejects.toMatchObject({
    code: "supplier_reference_invalid",
    status: 503,
  });
});
it("does not coerce hospital scope or invalid IDs and revisions before transport", async () => {
  const fetch = serve();
  await expect(
    getSupplierReferenceConfiguration(
      { ...scope, hospitalId: scope.tenantId, departmentId: scope.locationId },
      id,
    ),
  ).rejects.toMatchObject({ code: "supplier_reference_scope_unsupported", status: 404 });
  for (const version of [0, -1, 1.5, 9007199254740992])
    await expect(getSupplierReferenceConfiguration(scope, id, version)).rejects.toThrow();
  await expect(getSupplierReferenceConfiguration(scope, scope.tenantId)).rejects.toThrow();
  expect(fetch).not.toHaveBeenCalled();
});
it("refuses unknown command authority, implicit mode and missing version before transport", async () => {
  const fetch = serve();
  for (const value of [
    { ...input, credential_reference: "TEST-private" },
    { ...input, synthetic: false },
    { ...input, expected_version: undefined },
    { ...input, expires_at: input.valid_from },
  ])
    await expect(
      configureSupplierReferenceConnection(scope, id, value as typeof input),
    ).rejects.toThrow();
  expect(fetch).not.toHaveBeenCalled();
});
it("keeps authority/storage unavailability separate from absent configuration", async () => {
  serve({ error: "supplier_reference_unavailable", message: "TEST unavailable" }, 503);
  await expect(getSupplierReferenceConfiguration(scope, id)).rejects.toMatchObject({
    code: "supplier_reference_unavailable",
    status: 503,
  });
  await expect(configureSupplierReferenceConnection(scope, id, input)).rejects.toMatchObject({
    code: "supplier_reference_unavailable",
    status: 503,
  });
});

it("does not expose malformed private response bodies in decoder errors", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(
      async () =>
        new Response("TEST-private-config-provider-payload", {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
  for (const operation of [
    () => getSupplierReferenceConfiguration(scope, id),
    () => configureSupplierReferenceConnection(scope, id, input),
  ])
    await expect(operation()).rejects.toMatchObject({
      code: "supplier_reference_invalid",
      status: 503,
      message: "The supplier configuration response could not be verified.",
    });
});

const privatePage = (
  data: unknown[] = [configuration],
  hasMore = false,
  cursor: string | null = null,
) => ({ data, page: { has_more: hasMore, next_cursor: cursor } });
it("lists latest private configurations including disabled and future-effective revisions", async () => {
  const disabled = {
    ...configuration,
    status: "disabled",
    valid_from: "2026-01-01T00:00:00Z",
    expires_at: "2026-01-02T00:00:00Z",
  };
  const fetch = serve(privatePage([disabled]));
  const signal = new AbortController().signal;
  expect(
    await listSupplierReferenceConfigurations(
      scope,
      { limit: 1, cursor: "TEST-private-cursor" },
      signal,
    ),
  ).toEqual(privatePage([disabled]));
  const [path, init] = fetch.mock.calls[0]!;
  expect(path).toBe(
    `/api/v1/supply/stock-owners/supply/organizations/${scope.organizationId}/locations/${scope.locationId}/supplier-reference-configurations?limit=1&cursor=TEST-private-cursor`,
  );
  expect(init.cache).toBe("no-store");
  expect(init.signal).toBe(signal);
  const headers = new Headers(init.headers);
  expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  const future = {
    ...configuration,
    valid_from: "2099-01-01T00:00:00Z",
    expires_at: "2099-01-02T00:00:00Z",
  };
  serve(privatePage([future]));
  expect((await listSupplierReferenceConfigurations(scope)).data).toEqual([future]);
});
it("returns a genuine empty private configuration page", async () => {
  serve(privatePage([]));
  expect(await listSupplierReferenceConfigurations(scope)).toEqual(privatePage([]));
});
for (const [name, value, limit] of [
  ["duplicate IDs", privatePage([configuration, configuration]), 2],
  ["overfilled page", privatePage([configuration, { ...configuration, id: scope.locationId }]), 1],
  ["unbounded response", privatePage(Array.from({ length: 51 }, () => configuration)), 50],
  ["missing continuation", privatePage([configuration], true), 1],
  ["empty continuation page", privatePage([], true, "TEST-cursor"), 1],
  [
    "private credential",
    privatePage([{ ...configuration, credential_reference: "TEST-private" }]),
    1,
  ],
  [
    "foreign endpoint",
    privatePage([{ ...configuration, endpoint: "http://TEST-private.invalid:12345" }]),
    1,
  ],
] as const) {
  it(`refuses ${name} in the private configuration index`, async () => {
    serve(value);
    await expect(listSupplierReferenceConfigurations(scope, { limit })).rejects.toMatchObject({
      code: "supplier_reference_invalid",
      status: 503,
      message: "The supplier configuration response could not be verified.",
    });
  });
}
it("validates private list request scope and bounds before transport", async () => {
  const fetch = serve(privatePage());
  await expect(
    listSupplierReferenceConfigurations({ ...scope, hospitalId: scope.tenantId }),
  ).rejects.toMatchObject({ code: "supplier_reference_scope_unsupported", status: 404 });
  for (const request of [{ limit: 0 }, { limit: 51 }, { cursor: "x".repeat(4097) }])
    await expect(listSupplierReferenceConfigurations(scope, request)).rejects.toThrow();
  expect(fetch).not.toHaveBeenCalled();
});
it("does not turn a private list authority outage into an empty success", async () => {
  serve({ error: "supplier_reference_unavailable", message: "TEST unavailable" }, 503);
  await expect(listSupplierReferenceConfigurations(scope)).rejects.toMatchObject({
    code: "supplier_reference_unavailable",
    status: 503,
  });
});
