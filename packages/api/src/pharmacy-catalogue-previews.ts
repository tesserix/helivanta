import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { pharmacyRoot, type PharmacyScope } from "./pharmacy";
import {
  pharmacyCatalogueImportLatestPreviewSchema,
  pharmacyCatalogueImportBatchSourceSchema,
  pharmacyCatalogueImportPreviewInputSchema,
  pharmacyCatalogueImportPreviewSchema,
  pharmacyCatalogueImportPreviewRowSchema,
  pharmacyCatalogueImportMappingReferenceSchema,
} from "./pharmacy-contract";
import type { Page } from "./paged";
import { onTenantTransition, tenantTransitionPending } from "./tenant-transition";
import { validateCatalogueImportBindings } from "./pharmacy-catalogue-bindings";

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
function mappingProfile(reference: NonNullable<PharmacyCataloguePreviewInput["mapping_profile"]>) {
  return {
    outlet_id: id(reference.outlet_id),
    profile_id: id(reference.profile_id),
    revision_id: id(reference.revision_id),
    version: reference.version,
  };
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
  if (receipt.mapping_profile && id(receipt.mapping_profile.outlet_id) !== id(scope.outletId))
    return mismatch();
  return receipt;
}
function normalizedPreviewInput(input: PharmacyCataloguePreviewInput) {
  const body = pharmacyCatalogueImportPreviewInputSchema.parse(input);
  if (body.mapping_profile) body.mapping_profile = mappingProfile(body.mapping_profile);
  else delete body.mapping_profile;
  return body;
}
export function preparePharmacyCataloguePreviewInput(input: PharmacyCataloguePreviewInput) {
  const body = normalizedPreviewInput(input);
  validateCatalogueImportBindings(body.columns);
  return body;
}
export async function recordPharmacyCataloguePreview(
  scope: PharmacyCataloguePreviewScope,
  batch: string,
  preview: string,
  input: PharmacyCataloguePreviewInput,
  signal?: AbortSignal,
): Promise<PharmacyCataloguePreview> {
  const path = root(scope, batch, preview);
  const body = preparePharmacyCataloguePreviewInput(input);
  if (body.mapping_profile && body.mapping_profile.outlet_id !== id(scope.outletId))
    return mismatch();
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
    JSON.stringify(receipt.columns) !== JSON.stringify(body.columns) ||
    JSON.stringify(receipt.mapping_profile ? mappingProfile(receipt.mapping_profile) : null) !==
      JSON.stringify(body.mapping_profile ?? null)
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

const previewSourceSchema = pharmacyCatalogueImportBatchSourceSchema.pick({
  id: true,
  file_id: true,
  sha256: true,
  source_version: true,
});
export type PharmacyCataloguePreviewSource = z.infer<typeof previewSourceSchema>;
export const pharmacyCataloguePreviewRecoverySchema = z
  .object({
    version: z.literal(1),
    batch_id: identifier,
    preview_id: identifier,
    source_version: pharmacyCatalogueImportPreviewInputSchema.shape.source_version,
    expected_preview_version:
      pharmacyCatalogueImportPreviewInputSchema.shape.expected_preview_version,
    intent_hash: z.string().regex(/^[a-f0-9]{64}$/),
    mapping_profile: pharmacyCatalogueImportMappingReferenceSchema.optional(),
  })
  .strict();
export type PharmacyCataloguePreviewRecovery = z.infer<
  typeof pharmacyCataloguePreviewRecoverySchema
>;
function normalizedPreviewSource(source: PharmacyCataloguePreviewSource) {
  return previewSourceSchema.parse({
    id: id(source.id),
    file_id: id(source.file_id),
    sha256: source.sha256,
    source_version: source.source_version,
  });
}
async function previewIntentHash(
  source: PharmacyCataloguePreviewSource,
  input: PharmacyCataloguePreviewInput,
  signal?: AbortSignal,
) {
  signal?.throwIfAborted();
  const original = normalizedPreviewSource(source);
  const parsed = normalizedPreviewInput(input);
  const bytes = new TextEncoder().encode(
    JSON.stringify({
      version: 1,
      batch_id: original.id,
      file_id: original.file_id,
      source_sha256: original.sha256,
      input: {
        source_version: parsed.source_version,
        expected_preview_version: parsed.expected_preview_version,
        sheet_name: parsed.sheet_name,
        columns: parsed.columns.map((binding) => ({
          header: binding.header,
          field: binding.field,
        })),
        ...(parsed.mapping_profile ? { mapping_profile: parsed.mapping_profile } : {}),
      },
    }),
  );
  let digest: ArrayBuffer;
  try {
    digest = await globalThis.crypto.subtle.digest("SHA-256", bytes);
  } catch {
    signal?.throwIfAborted();
    throw new Error("The original catalogue preview could not be checked. Try again.");
  }
  signal?.throwIfAborted();
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}
export async function createPharmacyCataloguePreviewRecovery(
  source: PharmacyCataloguePreviewSource,
  preview: string,
  input: PharmacyCataloguePreviewInput,
  signal?: AbortSignal,
): Promise<PharmacyCataloguePreviewRecovery> {
  const original = normalizedPreviewSource(source);
  const body = preparePharmacyCataloguePreviewInput(input);
  const previewId = id(preview);
  if (body.source_version !== original.source_version) return mismatch();
  return {
    version: 1,
    batch_id: original.id,
    preview_id: previewId,
    source_version: body.source_version,
    expected_preview_version: body.expected_preview_version,
    intent_hash: await previewIntentHash(original, body, signal),
    ...(body.mapping_profile ? { mapping_profile: body.mapping_profile } : {}),
  };
}
export async function verifyPharmacyCataloguePreviewRecoveryInput(
  reference: unknown,
  source: PharmacyCataloguePreviewSource,
  input: PharmacyCataloguePreviewInput,
  signal?: AbortSignal,
): Promise<PharmacyCataloguePreviewInput> {
  const retained = pharmacyCataloguePreviewRecoverySchema.parse(reference);
  const original = normalizedPreviewSource(source);
  const body = normalizedPreviewInput(input);
  if (
    original.id !== id(retained.batch_id) ||
    original.source_version !== retained.source_version ||
    body.source_version !== retained.source_version ||
    body.expected_preview_version !== retained.expected_preview_version ||
    JSON.stringify(body.mapping_profile ?? null) !==
      JSON.stringify(retained.mapping_profile ? mappingProfile(retained.mapping_profile) : null) ||
    (await previewIntentHash(original, body, signal)) !== retained.intent_hash
  )
    return mismatch();
  return body;
}
export async function recoverPharmacyCataloguePreview(
  scope: PharmacyCataloguePreviewScope,
  reference: unknown,
  signal?: AbortSignal,
): Promise<PharmacyCataloguePreview> {
  const retained = pharmacyCataloguePreviewRecoverySchema.parse(reference);
  const transition = new AbortController();
  const combined = AbortSignal.any([
    transition.signal,
    AbortSignal.timeout(30000),
    ...(signal ? [signal] : []),
  ]);
  const unsubscribe = onTenantTransition(() => {
    if (tenantTransitionPending()) transition.abort();
  });
  try {
    const receipt = await readPharmacyCataloguePreview(
      scope,
      retained.batch_id,
      retained.preview_id,
      combined,
    );
    if (
      receipt.actor_subject !== scope.subject ||
      receipt.preview_version !== retained.expected_preview_version + 1
    )
      return mismatch();
    await verifyPharmacyCataloguePreviewRecoveryInput(
      retained,
      {
        id: receipt.batch_id,
        file_id: receipt.file_id,
        sha256: receipt.source_sha256,
        source_version: receipt.source_version,
      },
      {
        source_version: receipt.source_version,
        expected_preview_version: receipt.preview_version - 1,
        sheet_name: receipt.sheet_name,
        columns: receipt.columns,
        mapping_profile: receipt.mapping_profile,
      },
      combined,
    );
    combined.throwIfAborted();
    return receipt;
  } finally {
    unsubscribe();
  }
}
