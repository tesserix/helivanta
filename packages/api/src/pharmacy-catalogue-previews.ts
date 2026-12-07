import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { pharmacyRoot, type PharmacyScope } from "./pharmacy";
import {
  pharmacyCatalogueImportLatestPreviewSchema,
  pharmacyCatalogueImportPreviewInputSchema,
  pharmacyCatalogueImportPreviewSchema,
  pharmacyCatalogueImportPreviewRowSchema,
} from "./pharmacy-contract";
import type { Page } from "./paged";
import { pharmacyCatalogueImportFieldSchema } from "./pharmacy-catalogue-import-fields-contract";

export type PharmacyCataloguePreviewScope = PharmacyScope & AccountRequestScope;
export type PharmacyCataloguePreviewInput = z.infer<
  typeof pharmacyCatalogueImportPreviewInputSchema
>;
export type PharmacyCataloguePreview = z.infer<typeof pharmacyCatalogueImportPreviewSchema>;
export type PharmacyCataloguePreviewRow = z.infer<typeof pharmacyCatalogueImportPreviewRowSchema>;
const identifier = pharmacyCatalogueImportPreviewSchema.shape.id;
const cursorSchema = z.string().min(1).max(4096);
const rowPage = z
  .object({
    data: z.array(pharmacyCatalogueImportPreviewRowSchema).max(50),
    page: z.object({ next_cursor: cursorSchema.nullable(), has_more: z.boolean() }).strict(),
  })
  .strict();
function id(value: string) {
  return identifier.parse(value).toLowerCase();
}
function root(scope: PharmacyCataloguePreviewScope, batch: string, preview: string) {
  return `${pharmacyRoot({ ...scope, pharmacyId: id(scope.pharmacyId), outletId: id(scope.outletId) })}/catalogue/imports/${id(batch)}/previews/${id(preview)}`;
}
function requestSignal(signal?: AbortSignal) {
  const deadline = AbortSignal.timeout(30000);
  return signal ? AbortSignal.any([signal, deadline]) : deadline;
}
function mismatch(): never {
  throw new Error(
    "The catalogue preview could not be verified. Recover the original command before staging again.",
  );
}
function checked(
  scope: PharmacyCataloguePreviewScope,
  batch: string,
  preview: string,
  raw: unknown,
) {
  const receipt = pharmacyCatalogueImportPreviewSchema.parse(raw);
  if (
    id(receipt.outlet_id) !== id(scope.outletId) ||
    id(receipt.batch_id) !== id(batch) ||
    id(receipt.id) !== id(preview)
  )
    return mismatch();
  return receipt;
}
export async function recordPharmacyCataloguePreview(
  scope: PharmacyCataloguePreviewScope,
  batch: string,
  preview: string,
  input: PharmacyCataloguePreviewInput,
  signal?: AbortSignal,
): Promise<PharmacyCataloguePreview> {
  const path = root(scope, batch, preview);
  const body = pharmacyCatalogueImportPreviewInputSchema.parse(input);
  if (
    body.columns.some(
      (binding) => !pharmacyCatalogueImportFieldSchema.safeParse(binding.field).success,
    )
  ) {
    throw new Error("Choose a supported catalogue import field before staging.");
  }
  const receipt = checked(
    scope,
    batch,
    preview,
    await accountScopedRequest(scope, path, requestSignal(signal), { method: "PUT", body }),
  );
  if (
    receipt.actor_subject !== scope.subject ||
    receipt.source_version !== body.source_version ||
    receipt.preview_version !== body.expected_preview_version + 1 ||
    receipt.sheet_name !== body.sheet_name ||
    JSON.stringify(receipt.columns) !== JSON.stringify(body.columns)
  )
    return mismatch();
  return receipt;
}
export async function readPharmacyCataloguePreview(
  scope: PharmacyCataloguePreviewScope,
  batch: string,
  preview: string,
  signal?: AbortSignal,
): Promise<PharmacyCataloguePreview> {
  return checked(
    scope,
    batch,
    preview,
    await accountScopedRequest(scope, root(scope, batch, preview), requestSignal(signal)),
  );
}
export async function readPharmacyCataloguePreviewRows(
  scope: PharmacyCataloguePreviewScope,
  batch: string,
  preview: string,
  cursor: string | null = null,
  signal?: AbortSignal,
): Promise<Page<PharmacyCataloguePreviewRow>> {
  const path = root(scope, batch, preview);
  const params = new URLSearchParams({ limit: "50" });
  if (cursor !== null) params.set("cursor", cursorSchema.parse(cursor));
  const page = rowPage.parse(
    await accountScopedRequest(scope, `${path}/rows?${params}`, requestSignal(signal)),
  );
  if (
    page.data.some((row) => id(row.preview_id) !== id(preview)) ||
    new Set(page.data.map((row) => id(row.id))).size !== page.data.length ||
    page.page.has_more !== Boolean(page.page.next_cursor) ||
    (page.page.has_more && page.data.length === 0) ||
    (cursor !== null && page.page.next_cursor === cursor)
  )
    return mismatch();
  return page;
}

export async function readPharmacyCatalogueLatestPreview(
  scope: PharmacyCataloguePreviewScope,
  batch: string,
  signal?: AbortSignal,
): Promise<z.infer<typeof pharmacyCatalogueImportLatestPreviewSchema>> {
  const batchId = id(batch);
  const path = `${pharmacyRoot({ ...scope, pharmacyId: id(scope.pharmacyId), outletId: id(scope.outletId) })}/catalogue/imports/${batchId}/previews/latest`;
  const parsed = pharmacyCatalogueImportLatestPreviewSchema.safeParse(
    await accountScopedRequest(scope, path, requestSignal(signal)),
  );
  if (!parsed.success) return mismatch();
  const head = parsed.data;
  if (id(head.batch_id) !== batchId || id(head.outlet_id) !== id(scope.outletId)) return mismatch();
  if (head.preview) checked(scope, batchId, head.preview.id, head.preview);
  return head;
}
