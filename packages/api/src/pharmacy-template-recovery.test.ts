import { afterEach, expect, it, vi } from "vitest";
import { createHash } from "node:crypto";
import { apiFetch } from "./client";
import * as templates from "./pharmacy-templates";
vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-editor",
};
const template = "0199e000-0000-7000-8000-000000000004";
const command = "0199e000-0000-7000-8000-000000000005";
const input = () => ({
  expected_version: 2,
  name: "TEST kit",
  state: "active" as const,
  surgery_kit: true,
  effective_from: "2099-01-01",
  reason: "TEST revision",
  lines: [
    {
      kind: "generic" as const,
      formulation_id: "0199e000-0000-7000-8000-00000000000a",
      formulation_version_id: "0199e000-0000-7000-8000-00000000000b",
      quantity_units: 3,
      unit_of_issue: "piece",
    },
  ],
});
const receipt = () => {
  const { expected_version, ...fields } = input();
  return {
    ...fields,
    id: command,
    template_id: template,
    outlet_id: scope.outletId,
    version: expected_version + 1,
    actor_subject: scope.subject,
    created_at: "2026-12-06T00:00:00Z",
  };
};
afterEach(() => vi.resetAllMocks());
it("retains only opaque IDs, expected version and the canonical SHA-256 intent", async () => {
  const expected = createHash("sha256").update(JSON.stringify(input())).digest("hex");
  expect(await templates.pharmacyTemplateIntentHash(input())).toBe(expected);
  expect(await templates.createPharmacyTemplateRecovery(template, command, input())).toEqual({
    template_id: template,
    command_id: command,
    expected_version: 2,
    intent_hash: expected,
  });
  const normalized = input();
  normalized.name = " TEST kit ";
  normalized.lines[0]!.formulation_id = normalized.lines[0]!.formulation_id.toUpperCase();
  expect(await templates.pharmacyTemplateIntentHash(normalized)).toBe(expected);
  expect(apiFetch).not.toHaveBeenCalled();
});
it.each([
  { name: "TEST other" },
  { expected_version: 3 },
  { state: "retired" as const },
  { surgery_kit: false },
  { effective_from: "2099-01-02" },
  { reason: "TEST different reason" },
  { lines: [{ ...input().lines[0]!, quantity_units: 4 }] },
  { lines: [{ ...input().lines[0]!, unit_of_issue: "capsule" }] },
  { lines: [{ ...input().lines[0]!, formulation_version_id: command }] },
])("binds recovery to every recorded intent field: %j", async (change) => {
  expect(await templates.pharmacyTemplateIntentHash({ ...input(), ...change })).not.toBe(
    await templates.pharmacyTemplateIntentHash(input()),
  );
});
it("recovers only the original actor and exact version/intent", async () => {
  const reference = await templates.createPharmacyTemplateRecovery(template, command, input());
  vi.mocked(apiFetch).mockResolvedValue(receipt());
  expect(await templates.recoverPharmacyTemplateCommand(scope, reference)).toEqual(receipt());
  expect(vi.mocked(apiFetch).mock.calls[0]![0]).toContain(`/${template}/revisions/${command}`);
  for (const change of [
    { actor_subject: "TEST-other" },
    { version: 4 },
    { name: "TEST other" },
    { lines: [{ ...input().lines[0]!, quantity_units: 4 }] },
  ]) {
    vi.mocked(apiFetch).mockResolvedValue({ ...receipt(), ...change });
    await expect(templates.recoverPharmacyTemplateCommand(scope, reference)).rejects.toThrow(
      /verified/,
    );
  }
});
it("rejects corrupt retained references and invalid intent before requests", async () => {
  const reference = await templates.createPharmacyTemplateRecovery(template, command, input());
  for (const change of [
    { command_id: "../other" },
    { intent_hash: "" },
    { expected_version: -1 },
    { private_draft: input() },
  ]) {
    await expect(
      templates.recoverPharmacyTemplateCommand(scope, { ...reference, ...change }),
    ).rejects.toThrow();
  }
  await expect(
    templates.createPharmacyTemplateRecovery(template, command, { ...input(), lines: [] }),
  ).rejects.toThrow();
  expect(apiFetch).not.toHaveBeenCalled();
});
