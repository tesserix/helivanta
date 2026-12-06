import { afterEach, expect, it, vi } from "vitest";
import { apiFetch, ApiError } from "./client";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import {
  readPharmacyTemplateRevision,
  recordPharmacyTemplateRevision,
  readPharmacyTemplateHistory,
  readPharmacyTemplateList,
  readPharmacyTemplateSnapshot,
} from "./pharmacy-templates";
vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-author",
};
const template = "0199e000-0000-7000-8000-000000000004",
  command = "0199e000-0000-7000-8000-000000000006";
const input = () => ({
  expected_version: 0,
  name: "TEST preparation",
  state: "active" as const,
  surgery_kit: false,
  effective_from: "2099-01-01",
  reason: "TEST configuration",
  lines: [
    {
      kind: "product" as const,
      product_id: "0199e000-0000-7000-8000-000000000005",
      product_version: 1,
      quantity_units: 2,
      unit_of_issue: "piece",
    },
  ],
});
const receipt = () => {
  const { expected_version, ...fields } = input();
  return {
    ...fields,
    id: command,
    outlet_id: scope.outletId,
    template_id: template,
    version: expected_version + 1,
    actor_subject: scope.subject,
    created_at: "2026-12-06T00:00:00Z",
  };
};
afterEach(() => {
  vi.resetAllMocks();
  cancelTenantTransition();
});
it("records exact normalized intent and reauthorizes original-command recovery through Global API", async () => {
  vi.mocked(apiFetch).mockResolvedValue(receipt());
  const draft = input();
  draft.name = " TEST preparation ";
  draft.lines[0]!.product_id = draft.lines[0]!.product_id.toUpperCase();
  expect(
    await recordPharmacyTemplateRevision(
      scope,
      template.toUpperCase(),
      command.toUpperCase(),
      draft,
    ),
  ).toEqual(receipt());
  const [path, options] = vi.mocked(apiFetch).mock.calls[0]!;
  expect(path).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/templates/${template}/revisions/${command}`,
  );
  expect(options?.method).toBe("PUT");
  expect(options?.cache).toBe("no-store");
  expect(JSON.parse(options!.body as string)).toEqual(input());
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(new Headers(options?.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  expect(draft.name).toBe(" TEST preparation ");
  expect(await readPharmacyTemplateRevision(scope, template, command)).toEqual(receipt());
});
it.each([
  { id: template },
  { template_id: command },
  { outlet_id: template },
  { version: 2 },
  { actor_subject: "TEST-other" },
  { name: "TEST unrelated" },
  { lines: [{ ...input().lines[0]!, quantity_units: 3 }] },
])("does not acknowledge an unrelated receipt as this command", async (change) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt(), ...change });
  await expect(recordPharmacyTemplateRevision(scope, template, command, input())).rejects.toThrow();
});
it("permits an authorized reader to recover another original actor's receipt", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ ...receipt(), actor_subject: "TEST-original" });
  expect((await readPharmacyTemplateRevision(scope, template, command)).actor_subject).toBe(
    "TEST-original",
  );
});
it("preserves an uncertain command failure without retries or replacing its identity", async () => {
  const failure = new ApiError("internal", "TEST uncertain outcome", 500);
  vi.mocked(apiFetch).mockRejectedValue(failure);
  await expect(recordPharmacyTemplateRevision(scope, template, command, input())).rejects.toBe(
    failure,
  );
  expect(apiFetch).toHaveBeenCalledTimes(1);
});
it("refuses invalid intent or identifiers before contacting the owner", async () => {
  await expect(
    recordPharmacyTemplateRevision(scope, "../other", command, input()),
  ).rejects.toThrow();
  await expect(
    recordPharmacyTemplateRevision(scope, template, command, {
      ...input(),
      lines: [{ ...input().lines[0]!, quantity_units: 0 }],
    }),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
it("rejects a late receipt when the account begins switching", async () => {
  let resolve!: (value: unknown) => void;
  vi.mocked(apiFetch).mockReturnValue(
    new Promise((done) => {
      resolve = done;
    }),
  );
  const waiting = readPharmacyTemplateRevision(scope, template, command);
  beginTenantTransition();
  resolve(receipt());
  await expect(waiting).rejects.toThrow();
});
it("refuses a request during a workspace transition or after cancellation", async () => {
  beginTenantTransition();
  await expect(readPharmacyTemplateRevision(scope, template, command)).rejects.toThrow(/switching/);
  cancelTenantTransition();
  const cancelled = new AbortController();
  cancelled.abort();
  await expect(
    readPharmacyTemplateRevision(scope, template, command, cancelled.signal),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
it("reads bounded original history with an opaque continuation", async () => {
  const page = {
    data: [{ ...receipt(), actor_subject: "TEST-original" }],
    page: { has_more: false, next_cursor: null },
  };
  vi.mocked(apiFetch).mockResolvedValue(page);
  expect(await readPharmacyTemplateHistory(scope, template, "opaque+/=")).toEqual(page);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain("?limit=10&cursor=opaque%2B%2F%3D");
});
it.each([
  { data: [{ ...receipt(), template_id: command }], page: { has_more: false, next_cursor: null } },
  { data: [receipt(), receipt()], page: { has_more: false, next_cursor: null } },
  { data: [receipt()], page: { has_more: true, next_cursor: null } },
  { data: [], page: { has_more: true, next_cursor: "next" } },
  { data: [receipt()], page: { has_more: true, next_cursor: "same" } },
  { data: Array(11).fill(receipt()), page: { has_more: false, next_cursor: null } },
])("refuses misbound, duplicated or invalid history continuation", async (page) => {
  vi.mocked(apiFetch).mockResolvedValue(page);
  await expect(readPharmacyTemplateHistory(scope, template, "same")).rejects.toThrow();
});

it("accepts the owner's explicit nulls for unused product-line identity fields", async () => {
  const owner = {
    ...receipt(),
    lines: [{ ...input().lines[0]!, formulation_id: null, formulation_version_id: null }],
  };
  vi.mocked(apiFetch).mockResolvedValue(owner);
  expect(await recordPharmacyTemplateRevision(scope, template, command, input())).toEqual(owner);
});
it("accepts canonical generic intent without requiring a branded product", async () => {
  const generic = {
    ...input(),
    lines: [
      {
        kind: "generic" as const,
        formulation_id: template,
        formulation_version_id: command,
        quantity_units: 2,
        unit_of_issue: "piece",
      },
    ],
  };
  const owner = {
    ...receipt(),
    lines: [{ ...generic.lines[0]!, product_id: null, product_version: null }],
  };
  vi.mocked(apiFetch).mockResolvedValue(owner);
  expect(await recordPharmacyTemplateRevision(scope, template, command, generic)).toEqual(owner);
});

it("discovers latest configurations without manual IDs or assuming different templates share a version sequence", async () => {
  const page = {
    data: [receipt(), { ...receipt(), id: template, template_id: command }],
    page: { has_more: false, next_cursor: null },
  };
  vi.mocked(apiFetch).mockResolvedValue(page);
  expect(await readPharmacyTemplateList(scope)).toEqual(page);
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/templates?limit=10`,
  );
});
it("rejects duplicate templates or another outlet in a discovery page", async () => {
  for (const rows of [
    [receipt(), { ...receipt(), id: template }],
    [{ ...receipt(), outlet_id: template }],
  ]) {
    vi.mocked(apiFetch).mockResolvedValue({
      data: rows,
      page: { has_more: false, next_cursor: null },
    });
    await expect(readPharmacyTemplateList(scope)).rejects.toThrow();
  }
});

const retainedSnapshot = () => ({
  revision_id: command,
  template_id: template,
  outlet_id: scope.outletId,
  items: [
    {
      requirement: input().lines[0]!,
      label: "TEST original label",
      local_code: "TEST-OLD",
      dose_form: "tablet",
      route: "oral",
      composition: "TEST ingredient 500 mg",
    },
  ],
});
it("reads the original descriptions bound to a canonical receipt", async () => {
  vi.mocked(apiFetch).mockResolvedValue(retainedSnapshot());
  expect(await readPharmacyTemplateSnapshot(scope, receipt())).toEqual(retainedSnapshot());
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toBe(
    `/pharmacy/pharmacies/${scope.pharmacyId}/outlets/${scope.outletId}/catalogue/templates/${template}/revisions/${command}/sources`,
  );
});
it.each([
  { revision_id: template },
  { template_id: command },
  { outlet_id: template },
  { items: [] },
  {
    items: [
      { ...retainedSnapshot().items[0]!, requirement: { ...input().lines[0]!, quantity_units: 3 } },
    ],
  },
  { items: [{ ...retainedSnapshot().items[0]!, mrp_minor: 99999 }] },
])("rejects a misbound, altered or over-disclosed source snapshot", async (changed) => {
  vi.mocked(apiFetch).mockResolvedValue({ ...retainedSnapshot(), ...changed });
  await expect(readPharmacyTemplateSnapshot(scope, receipt())).rejects.toThrow();
});
