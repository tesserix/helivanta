import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { pharmacyRoot, type PharmacyScope } from "./pharmacy";
import {
  pharmacyCatalogueTemplateInputSchema,
  pharmacyCatalogueTemplateRevisionSchema,
  pharmacyCatalogueTemplateSnapshotSchema,
  pharmacyProductFieldsSchema,
} from "./pharmacy-contract";
import { CatalogueSearchContract, CatalogueSearchResultContract } from "./stock-product-contract";
import type { Page } from "./paged";

export type PharmacyTemplateScope = PharmacyScope & AccountRequestScope;
export type PharmacyTemplateInput = z.infer<typeof pharmacyCatalogueTemplateInputSchema>;
export type PharmacyTemplateRevision = z.infer<typeof pharmacyCatalogueTemplateRevisionSchema>;
export type PharmacyTemplateSnapshot = z.infer<typeof pharmacyCatalogueTemplateSnapshotSchema>;
const identifier = pharmacyCatalogueTemplateRevisionSchema.shape.id;
const cursorSchema = z.string().min(1).max(4096);
const historyPage = z
  .object({
    data: z.array(pharmacyCatalogueTemplateRevisionSchema).max(10),
    page: z.object({ next_cursor: cursorSchema.nullable(), has_more: z.boolean() }).strict(),
  })
  .strict();
const sourceProduct = pharmacyProductFieldsSchema
  .pick({
    sku: true,
    brand_name: true,
    generic_name: true,
    dosage_form: true,
    route: true,
    unit_of_issue: true,
    status: true,
  })
  .extend({
    id: identifier,
    outlet_id: identifier,
    version: pharmacyCatalogueTemplateRevisionSchema.shape.version,
  })
  .strip();
export type PharmacyTemplateProduct = z.infer<typeof sourceProduct>;
const sourcePage = historyPage.extend({ data: z.array(sourceProduct).max(20) });

export async function readPharmacyTemplateProducts(
  scope: PharmacyTemplateScope,
  query: string,
  cursor: string | null = null,
  signal?: AbortSignal,
): Promise<Page<PharmacyTemplateProduct>> {
  const q = z
    .string()
    .trim()
    .refine((value) => new TextEncoder().encode(value).length <= 200)
    .parse(query);
  const params = new URLSearchParams({ status: "active", limit: "20", q });
  if (cursor !== null) params.set("cursor", cursorSchema.parse(cursor));
  const page = sourcePage.parse(
    await accountScopedRequest(
      scope,
      `${pharmacyRoot(scope)}/catalogue/products?${params}`,
      requestSignal(signal),
    ),
  );
  if (
    page.data.some(
      (row) => id(row.outlet_id) !== scope.outletId.toLowerCase() || row.status !== "active",
    ) ||
    new Set(page.data.map((row) => id(row.id))).size !== page.data.length ||
    page.page.has_more !== Boolean(page.page.next_cursor) ||
    (page.page.has_more && page.data.length === 0) ||
    (cursor !== null && page.page.next_cursor === cursor)
  )
    return mismatch();
  return page;
}

export async function searchPharmacyTemplateFormulations(
  scope: PharmacyTemplateScope,
  query: string,
  signal?: AbortSignal,
) {
  const input = CatalogueSearchContract.parse({ q: query.trim(), matching: "prefix" });
  const params = new URLSearchParams({ q: input.q, matching: "prefix" });
  const result = CatalogueSearchResultContract.parse(
    await accountScopedRequest(
      scope,
      `${pharmacyRoot(scope)}/catalogue/drugmaster?${params}`,
      requestSignal(signal),
    ),
  );
  if (result.matching !== "prefix" && result.matching !== "gtin") return mismatch();
  return result;
}
function mismatch(): never {
  throw new Error(
    "The template receipt could not be verified. Recover the original command before saving again.",
  );
}
function id(value: string) {
  return identifier.parse(value).toLowerCase();
}
function root(scope: PharmacyTemplateScope, template: string) {
  return `${pharmacyRoot(scope)}/catalogue/templates/${id(template)}/revisions`;
}
function requestSignal(signal?: AbortSignal) {
  const deadline = AbortSignal.timeout(30000);
  return signal ? AbortSignal.any([signal, deadline]) : deadline;
}
function normalizedInput(input: PharmacyTemplateInput) {
  const parsed = pharmacyCatalogueTemplateInputSchema.parse(input);
  return {
    ...parsed,
    lines: parsed.lines.map((line) => {
      const units = { quantity_units: line.quantity_units, unit_of_issue: line.unit_of_issue };
      return line.kind === "product"
        ? {
            kind: line.kind,
            product_id: id(line.product_id),
            product_version: line.product_version,
            ...units,
          }
        : {
            kind: line.kind,
            formulation_id: id(line.formulation_id),
            formulation_version_id: id(line.formulation_version_id),
            ...units,
          };
    }),
  };
}
export const pharmacyTemplateRecoverySchema = z
  .object({
    template_id: identifier,
    command_id: identifier,
    expected_version: pharmacyCatalogueTemplateInputSchema.shape.expected_version,
    intent_hash: z.string().regex(/^[0-9a-f]{64}$/),
  })
  .strict();
export type PharmacyTemplateRecovery = z.infer<typeof pharmacyTemplateRecoverySchema>;

export async function pharmacyTemplateIntentHash(input: PharmacyTemplateInput): Promise<string> {
  const bytes = new TextEncoder().encode(JSON.stringify(normalizedInput(input)));
  const digest = await globalThis.crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

export async function createPharmacyTemplateRecovery(
  template: string,
  command: string,
  input: PharmacyTemplateInput,
): Promise<PharmacyTemplateRecovery> {
  return pharmacyTemplateRecoverySchema.parse({
    template_id: id(template),
    command_id: id(command),
    expected_version: input.expected_version,
    intent_hash: await pharmacyTemplateIntentHash(input),
  });
}

export async function recoverPharmacyTemplateCommand(
  scope: PharmacyTemplateScope,
  reference: unknown,
  signal?: AbortSignal,
): Promise<PharmacyTemplateRevision> {
  const retained = pharmacyTemplateRecoverySchema.parse(reference);
  const receipt = await readPharmacyTemplateRevision(
    scope,
    retained.template_id,
    retained.command_id,
    signal,
  );
  const input = pharmacyCatalogueTemplateInputSchema
    .strip()
    .parse({ ...receipt, expected_version: retained.expected_version });
  if (
    receipt.actor_subject !== scope.subject ||
    receipt.version !== retained.expected_version + 1 ||
    (await pharmacyTemplateIntentHash(input)) !== retained.intent_hash
  )
    return mismatch();
  return receipt;
}
function checked(
  scope: PharmacyTemplateScope,
  template: string,
  command: string | null,
  value: unknown,
) {
  const receipt = pharmacyCatalogueTemplateRevisionSchema.parse(value);
  if (
    id(receipt.outlet_id) !== scope.outletId.toLowerCase() ||
    id(receipt.template_id) !== id(template) ||
    (command !== null && id(receipt.id) !== id(command))
  )
    return mismatch();
  return receipt;
}
export async function readPharmacyTemplateRevision(
  scope: PharmacyTemplateScope,
  template: string,
  command: string,
  signal?: AbortSignal,
) {
  const path = `${root(scope, template)}/${id(command)}`;
  return checked(
    scope,
    template,
    command,
    await accountScopedRequest(scope, path, requestSignal(signal)),
  );
}
export async function recordPharmacyTemplateRevision(
  scope: PharmacyTemplateScope,
  template: string,
  command: string,
  input: PharmacyTemplateInput,
  signal?: AbortSignal,
) {
  const path = `${root(scope, template)}/${id(command)}`;
  const body = normalizedInput(input);
  const receipt = checked(
    scope,
    template,
    command,
    await accountScopedRequest(scope, path, requestSignal(signal), { method: "PUT", body }),
  );
  const acknowledged = normalizedInput(
    pharmacyCatalogueTemplateInputSchema
      .strip()
      .parse({ ...receipt, expected_version: body.expected_version }),
  );
  if (
    receipt.actor_subject !== scope.subject ||
    receipt.version !== body.expected_version + 1 ||
    JSON.stringify(acknowledged) !== JSON.stringify(body)
  )
    return mismatch();
  return receipt;
}
async function readTemplatePage(
  scope: PharmacyTemplateScope,
  path: string,
  template: string | null,
  cursor: string | null = null,
  signal?: AbortSignal,
): Promise<Page<PharmacyTemplateRevision>> {
  const query = new URLSearchParams({ limit: "10" });
  if (cursor !== null) query.set("cursor", cursorSchema.parse(cursor));
  const page = historyPage.parse(
    await accountScopedRequest(scope, `${path}?${query}`, requestSignal(signal)),
  );
  for (const row of page.data) checked(scope, template ?? row.template_id, null, row);
  if (
    new Set(page.data.map((row) => id(template === null ? row.template_id : row.id))).size !==
      page.data.length ||
    (template !== null && new Set(page.data.map((row) => row.version)).size !== page.data.length) ||
    page.page.has_more !== Boolean(page.page.next_cursor) ||
    (page.page.has_more && page.data.length === 0) ||
    (cursor !== null && page.page.next_cursor === cursor)
  )
    return mismatch();
  return page;
}

export async function readPharmacyTemplateHistory(
  scope: PharmacyTemplateScope,
  template: string,
  cursor: string | null = null,
  signal?: AbortSignal,
) {
  return readTemplatePage(scope, root(scope, template), template, cursor, signal);
}
export async function readPharmacyTemplateList(
  scope: PharmacyTemplateScope,
  cursor: string | null = null,
  signal?: AbortSignal,
) {
  return readTemplatePage(
    scope,
    `${pharmacyRoot(scope)}/catalogue/templates`,
    null,
    cursor,
    signal,
  );
}

export async function readPharmacyTemplateSnapshot(
  scope: PharmacyTemplateScope,
  revision: PharmacyTemplateRevision,
  signal?: AbortSignal,
): Promise<PharmacyTemplateSnapshot> {
  const receipt = checked(scope, revision.template_id, revision.id, revision);
  const snapshot = pharmacyCatalogueTemplateSnapshotSchema.parse(
    await accountScopedRequest(
      scope,
      `${root(scope, receipt.template_id)}/${id(receipt.id)}/sources`,
      requestSignal(signal),
    ),
  );
  if (
    id(snapshot.revision_id) !== id(receipt.id) ||
    id(snapshot.template_id) !== id(receipt.template_id) ||
    id(snapshot.outlet_id) !== scope.outletId.toLowerCase()
  )
    return mismatch();
  const base = pharmacyCatalogueTemplateInputSchema
    .strip()
    .parse({ ...receipt, expected_version: receipt.version - 1 });
  const wanted = normalizedInput(base).lines;
  const observed = normalizedInput({
    ...base,
    lines: snapshot.items.map((item) => item.requirement),
  }).lines;
  if (JSON.stringify(wanted) !== JSON.stringify(observed)) return mismatch();
  return snapshot;
}

export {
  pharmacyCatalogueTemplateInputSchema,
  pharmacyCatalogueTemplateLineInputSchema,
  pharmacyCatalogueTemplateLineSnapshotSchema,
  pharmacyCatalogueTemplateSnapshotSchema,
  pharmacyCatalogueTemplateRevisionSchema,
} from "./pharmacy-contract";
