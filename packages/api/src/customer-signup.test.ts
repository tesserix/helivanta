import { afterEach, expect, it, vi } from "vitest";
import {
  getCustomerSignup,
  startCustomerSignup,
  getCustomerBusinessProfile,
  saveCustomerBusinessProfile,
  continueCustomerSignup,
  CustomerBusinessAddressContract,
  CustomerOrganizationProfileContract,
} from "./customer-signup";
import { ApiError } from "./client";

afterEach(() => vi.unstubAllGlobals());

it("sends only canonical new-owner intent through the same-origin Global API", async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ state: "provisioning" }), { status: 202 }));
  vi.stubGlobal("fetch", fetcher);
  const input = {
    name: "TEST Hospital",
    kind: "hospital" as const,
    countryCode: "IN" as const,
    stateCode: "MH" as const,
    owner: { givenName: "Test", familyName: "Owner", email: "owner@example.test" },
  };
  expect(await startCustomerSignup(input)).toEqual({ state: "provisioning" });
  expect(fetcher).toHaveBeenCalledWith(
    "/api/v1/auth/signup",
    expect.objectContaining({ method: "POST", body: JSON.stringify(input), cache: "no-store" }),
  );
  const malicious = { ...input, tenantId: "foreign" };
  expect(() => startCustomerSignup(malicious)).toThrow();
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it("refuses a ready receipt that has no completed tenant and business resource", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(new Response(JSON.stringify({ state: "ready" }), { status: 200 })),
  );
  await expect(getCustomerSignup()).rejects.toThrow();
});

it("loads owner business details through a tenant-bound Global API request", async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValue(
      new Response(JSON.stringify({ profile: null, version: 0 }), { status: 200 }),
    );
  vi.stubGlobal("fetch", fetcher);
  const tenant = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
  const id = "0199e000-0000-7000-8000-000000000010";
  expect(await getCustomerBusinessProfile(tenant, "pharmacy", id)).toEqual({
    profile: null,
    version: 0,
  });
  expect(fetcher).toHaveBeenCalledWith(
    `/api/v1/pharmacy/pharmacies/${id}/business-profile`,
    expect.objectContaining({
      cache: "no-store",
    }),
  );
  expect(new Headers(fetcher.mock.calls[0][1].headers).get("X-Helivanta-Expected-Tenant")).toBe(
    tenant,
  );
  fetcher.mockResolvedValue(new Response(JSON.stringify({}), { status: 200 }));
  await expect(getCustomerBusinessProfile(tenant, "hospital", id)).rejects.toThrow();
});

it("saves owner business details with their expected version through a tenant-bound PUT", async () => {
  const address = {
    line1: "10 Test Road",
    line2: "",
    city: "Pune",
    district: "Pune",
    postalCode: "411001",
    stateCode: "MH" as const,
    countryCode: "IN" as const,
  };
  const profile = {
    contact: { phone: "+919876543210", email: "office@example.test" },
    headOffice: address,
    mainBranch: { name: "Main branch", address },
  };
  const fetcher = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ profile, version: 1 }), { status: 200 }));
  vi.stubGlobal("fetch", fetcher);
  const tenant = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
  const id = "0199e000-0000-7000-8000-000000000010";
  expect(
    await saveCustomerBusinessProfile(tenant, "hospital", id, { profile, expectedVersion: 0 }),
  ).toEqual({ profile, version: 1 });
  const [path, init] = fetcher.mock.calls[0];
  expect(path).toBe(`/api/v1/workforce/hospitals/${id}/business-profile`);
  expect(init.method).toBe("PUT");
  expect(JSON.parse(init.body)).toEqual({ profile, expectedVersion: 0 });
  expect(new Headers(init.headers).get("X-Helivanta-Expected-Tenant")).toBe(tenant);
  await expect(
    saveCustomerBusinessProfile(tenant, "hospital", id, {
      profile: { ...profile, contact: { ...profile.contact, phone: "98765" } },
      expectedVersion: 0,
    }),
  ).rejects.toThrow();
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it("counts address lengths in Unicode code points and rejects unclean contacts", () => {
  const address = {
    line1: "10 Test Road",
    line2: "",
    city: "😀".repeat(100),
    district: "Pune",
    postalCode: "411001",
    stateCode: "MH",
    countryCode: "IN",
  };
  expect(CustomerBusinessAddressContract.safeParse(address).success).toBe(true);
  expect(
    CustomerBusinessAddressContract.safeParse({ ...address, city: address.city + "😀" }).success,
  ).toBe(false);
  expect(
    CustomerBusinessAddressContract.safeParse({ ...address, line1: "\ufeff10 Test Road" }).success,
  ).toBe(false);
  const profile = {
    contact: { phone: "+919876543210", email: "office@example" },
    headOffice: address,
    mainBranch: { name: "Main branch", address },
  };
  expect(CustomerOrganizationProfileContract.safeParse(profile).success).toBe(false);
  expect(
    CustomerOrganizationProfileContract.safeParse({
      ...profile,
      contact: { ...profile.contact, email: "office@example.test" },
    }).success,
  ).toBe(true);
});

it("submits native signup authentication through the receipt-bound Global API", async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ state: "provisioning" }), { status: 200 }));
  vi.stubGlobal("fetch", fetcher);
  expect(await continueCustomerSignup({ idToken: "native-proof" })).toEqual({
    state: "provisioning",
  });
  expect(fetcher).toHaveBeenCalledWith(
    "/api/v1/auth/signup/sign-in",
    expect.objectContaining({
      method: "POST",
      body: JSON.stringify({ idToken: "native-proof" }),
      cache: "no-store",
    }),
  );
  expect(() =>
    continueCustomerSignup({ idToken: "native-proof", subject: "foreign" } as never),
  ).toThrow();
  expect(fetcher).toHaveBeenCalledTimes(1);
});

// #1767 review M3: a read tolerates fields a newer API adds, and a view without a
// version (an older API mid-rollout) reads as temporarily unavailable, not malformed.
it("reads business profile views tolerantly across a rolling deploy", async () => {
  const tenant = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
  const id = "0199e000-0000-7000-8000-000000000010";
  const address = {
    line1: "10 Test Road",
    line2: "",
    city: "Pune",
    district: "Pune",
    postalCode: "411001",
    stateCode: "MH",
    countryCode: "IN",
  };
  const profile = {
    contact: { phone: "+919876543210", email: "office@example.test" },
    headOffice: address,
    mainBranch: { name: "Main branch", address },
  };
  const fetcher = vi.fn();
  vi.stubGlobal("fetch", fetcher);
  fetcher.mockResolvedValueOnce(
    Response.json({
      profile: { ...profile, contact: { ...profile.contact, fax: "x" }, website: "x" },
      version: 2,
      updatedAt: "later",
    }),
  );
  expect(await getCustomerBusinessProfile(tenant, "hospital", id)).toEqual({ profile, version: 2 });
  fetcher.mockResolvedValueOnce(Response.json({ profile }));
  const unavailable = await getCustomerBusinessProfile(tenant, "hospital", id).catch((e) => e);
  expect(unavailable).toBeInstanceOf(ApiError);
  expect(unavailable.status).toBe(503);
  fetcher.mockResolvedValueOnce(
    Response.json({ profile: { ...profile, contact: {} }, version: 1 }),
  );
  await expect(getCustomerBusinessProfile(tenant, "hospital", id)).rejects.not.toBeInstanceOf(
    ApiError,
  );
});

// #1767 CI: the e2e seed tenant 11111111-… is not an RFC 4122 UUID. Tenant ids are
// matched as GUIDs everywhere else (account-scoped requests), so the panel must not
// refuse them before asking the API.
it("addresses the business profile of a tenant whose id is a GUID but not an RFC 4122 UUID", async () => {
  const fetcher = vi.fn().mockResolvedValue(Response.json({ profile: null, version: 0 }));
  vi.stubGlobal("fetch", fetcher);
  const tenant = "11111111-1111-1111-1111-111111111111";
  const id = "1087acfd-8104-46a0-acdf-e9d3dbcab185";
  expect(await getCustomerBusinessProfile(tenant, "hospital", id)).toEqual({
    profile: null,
    version: 0,
  });
  expect(new Headers(fetcher.mock.calls[0][1].headers).get("X-Helivanta-Expected-Tenant")).toBe(
    tenant,
  );
});
