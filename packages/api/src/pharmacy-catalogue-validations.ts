import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { pharmacyRoot, type PharmacyScope } from "./pharmacy";
import {
  pharmacyCatalogueImportValidationHeadSchema,
  pharmacyCatalogueImportValidationInputSchema,
  pharmacyCatalogueImportValidationSchema,
} from "./pharmacy-contract";
import { onTenantTransition, tenantTransitionPending } from "./tenant-transition";
import {
  CatalogueValidationChunkContract,
  CatalogueValidationProgressContract,
  CatalogueValidationRowResultContract,
  CatalogueValidationChunkInputContract,
  type CatalogueValidationChunkInput,
  type CatalogueValidationRowResult,
} from "./catalogue-import-validation-contract";

export type PharmacyCatalogueValidationScope = PharmacyScope &
  AccountRequestScope & {
    batchId: string;
    previewId: string;
    validationId: string;
  };
const identifier = z.string().uuidv7();
const scopeSchema = z
  .object({
    tenantId: z
      .string()
      .guid()
      .refine((value) => value !== "00000000-0000-0000-0000-000000000000"),
    subject: z
      .string()
      .min(1)
      .max(200)
      .refine((value) => value === value.trim() && !/\p{Cc}/u.test(value)),
    pharmacyId: identifier,
    outletId: identifier,
    batchId: identifier,
    previewId: identifier,
    validationId: identifier,
  })
  .strict();
const id = (value: string) => identifier.parse(value).toLowerCase();
function normalized(scope: PharmacyCatalogueValidationScope): PharmacyCatalogueValidationScope {
  const value = scopeSchema.parse(scope);
  return {
    tenantId: value.tenantId.toLowerCase(),
    subject: value.subject,
    pharmacyId: id(value.pharmacyId),
    outletId: id(value.outletId),
    batchId: id(value.batchId),
    previewId: id(value.previewId),
    validationId: id(value.validationId),
  };
}
function root(scope: PharmacyCatalogueValidationScope) {
  return `${pharmacyRoot(scope)}/catalogue/imports/${scope.batchId}/previews/${scope.previewId}/validations/${scope.validationId}`;
}
function mismatch(): never {
  throw new Error(
    "The original validation result could not be verified. Recover it before continuing.",
  );
}
function bounded(signal?: AbortSignal) {
  return signal
    ? AbortSignal.any([signal, AbortSignal.timeout(30000)])
    : AbortSignal.timeout(30000);
}
function checkedRow(value: CatalogueValidationRowResult) {
  if (value.status === "matched") {
    if (
      !value.source ||
      value.match_method === "none" ||
      value.concerns.length ||
      value.source_issues.length
    )
      return mismatch();
    if (value.match_method === "proposal") {
      if (value.proposal_version < 1) return mismatch();
    } else if (
      value.truncated ||
      value.lookup_status !== "queried" ||
      !value.candidate_version_ids.some(
        (candidate) => id(candidate) === id(value.source!.version_id),
      )
    )
      return mismatch();
  }
}
function checkedChunk(scope: PharmacyCatalogueValidationScope, command: string, raw: unknown) {
  const value = CatalogueValidationChunkContract.parse(raw);
  value.rows.forEach(checkedRow);
  if (
    value.tenant_id.toLowerCase() !== scope.tenantId ||
    value.actor_subject !== scope.subject ||
    id(value.outlet_id) !== scope.outletId ||
    id(value.batch_id) !== scope.batchId ||
    id(value.preview_id) !== scope.previewId ||
    id(value.validation_id) !== scope.validationId ||
    id(value.id) !== id(command)
  )
    return mismatch();
  if (
    value.start_offset !== value.input.expected_offset ||
    value.next_offset !== value.start_offset + value.row_count ||
    value.row_count !== value.rows.length ||
    value.matched_row_count !== value.rows.filter((row) => row.status === "matched").length ||
    value.review_row_count !==
      value.rows.filter((row) => row.status === "review_required").length ||
    value.rejected_row_count !== value.rows.filter((row) => row.status === "invalid").length ||
    new Set(value.rows.map((row) => id(row.row_id))).size !== value.rows.length ||
    value.rows.some(
      (row, index) => index > 0 && row.source_row <= value.rows[index - 1]!.source_row,
    )
  )
    return mismatch();
  return value;
}
export async function recordPharmacyCatalogueValidationChunk(
  scope: PharmacyCatalogueValidationScope,
  command: string,
  input: CatalogueValidationChunkInput,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const commandId = id(command);
  const body = CatalogueValidationChunkInputContract.parse(input);
  const value = checkedChunk(
    current,
    commandId,
    await accountScopedRequest(current, `${root(current)}/chunks/${commandId}`, bounded(signal), {
      method: "PUT",
      body,
    }),
  );
  if (value.input.expected_offset !== body.expected_offset) return mismatch();
  return value;
}

export const pharmacyCatalogueValidationChunkRecoverySchema =
  CatalogueValidationChunkInputContract.extend({
    version: z.literal(1),
    command_id: identifier,
    scope_sha256: z.string().regex(/^[a-f0-9]{64}$/),
  }).strict();
export type PharmacyCatalogueValidationChunkRecovery = z.infer<
  typeof pharmacyCatalogueValidationChunkRecoverySchema
>;

async function scopeFingerprint(scope: PharmacyCatalogueValidationScope) {
  if (tenantTransitionPending()) return mismatch();
  let changed = false;
  const unsubscribe = onTenantTransition(() => {
    if (tenantTransitionPending()) changed = true;
  });
  try {
    const bytes = await crypto.subtle.digest(
      "SHA-256",
      new TextEncoder().encode(JSON.stringify(normalized(scope))),
    );
    if (changed || tenantTransitionPending()) return mismatch();
    return Array.from(new Uint8Array(bytes), (byte) => byte.toString(16).padStart(2, "0")).join("");
  } finally {
    unsubscribe();
  }
}
export async function createPharmacyCatalogueValidationChunkRecovery(
  scope: PharmacyCatalogueValidationScope,
  command: string,
  input: CatalogueValidationChunkInput,
): Promise<PharmacyCatalogueValidationChunkRecovery> {
  const body = CatalogueValidationChunkInputContract.parse(input);
  const commandId = id(command);
  return {
    version: 1,
    command_id: commandId,
    ...body,
    scope_sha256: await scopeFingerprint(scope),
  };
}
export async function recoverPharmacyCatalogueValidationChunk(
  scope: PharmacyCatalogueValidationScope,
  reference: PharmacyCatalogueValidationChunkRecovery,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const value = pharmacyCatalogueValidationChunkRecoverySchema.parse(reference);
  signal?.throwIfAborted();
  if (value.scope_sha256 !== (await scopeFingerprint(current))) return mismatch();
  const receipt = checkedChunk(
    current,
    value.command_id,
    await accountScopedRequest(
      current,
      `${root(current)}/chunks/${id(value.command_id)}`,
      bounded(signal),
    ),
  );
  if (receipt.input.expected_offset !== value.expected_offset) return mismatch();
  return receipt;
}

function checkedParent(
  scope: PharmacyCatalogueValidationScope,
  value: { outlet_id: string; batch_id: string; preview_id: string; validation_id: string },
) {
  if (
    id(value.outlet_id) !== scope.outletId ||
    id(value.batch_id) !== scope.batchId ||
    id(value.preview_id) !== scope.previewId ||
    id(value.validation_id) !== scope.validationId
  )
    return mismatch();
}
export async function readPharmacyCatalogueValidationProgress(
  scope: PharmacyCatalogueValidationScope,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const value = CatalogueValidationProgressContract.parse(
    await accountScopedRequest(current, `${root(current)}/progress`, bounded(signal)),
  );
  checkedParent(current, value);
  const processed = value.processed_row_count;
  const complete = value.row_count > 0 && processed === value.row_count;
  const state =
    value.row_count === 0
      ? "empty"
      : processed === 0
        ? "prepared"
        : complete
          ? "review_required"
          : "processing";
  if (
    processed > value.row_count ||
    processed !== value.matched_row_count + value.review_row_count + value.rejected_row_count ||
    value.processing_complete !== complete ||
    (value.state !== "source_changed" &&
      value.state !== "input_changed" &&
      value.state !== state) ||
    processed > 0 !== (value.source_snapshot !== undefined) ||
    ((value.state === "source_changed" || value.state === "input_changed") && processed === 0)
  )
    return mismatch();
  return value;
}
const cursorSchema = z.string().min(1).max(4096);
const rowPageSchema = z
  .object({
    data: z.array(CatalogueValidationRowResultContract).max(100),
    page: z.object({ has_more: z.boolean(), next_cursor: cursorSchema.nullable() }).strict(),
  })
  .strict();
export async function readPharmacyCatalogueValidationRows(
  scope: PharmacyCatalogueValidationScope,
  cursor: string | null = null,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const params = new URLSearchParams({ limit: "100" });
  if (cursor !== null) params.set("cursor", cursorSchema.parse(cursor));
  const value = rowPageSchema.parse(
    await accountScopedRequest(current, `${root(current)}/rows?${params}`, bounded(signal)),
  );
  value.data.forEach(checkedRow);
  if (
    new Set(value.data.map((row) => id(row.row_id))).size !== value.data.length ||
    value.data.some(
      (row, index) => index > 0 && row.source_row <= value.data[index - 1]!.source_row,
    ) ||
    value.page.has_more !== Boolean(value.page.next_cursor) ||
    (value.page.has_more && !value.data.length) ||
    (cursor !== null && value.page.next_cursor === cursor)
  )
    return mismatch();
  return value;
}

export type PharmacyCatalogueValidationInput = z.infer<
  typeof pharmacyCatalogueImportValidationInputSchema
>;
export const pharmacyCatalogueValidationRecoverySchema =
  pharmacyCatalogueImportValidationInputSchema
    .extend({ version: z.literal(1), scope_sha256: z.string().regex(/^[a-f0-9]{64}$/) })
    .strict();
export type PharmacyCatalogueValidationRecovery = z.infer<
  typeof pharmacyCatalogueValidationRecoverySchema
>;
function checkedManifest(scope: PharmacyCatalogueValidationScope, raw: unknown) {
  const value = pharmacyCatalogueImportValidationSchema.parse(raw);
  checkedParent(scope, { ...value, validation_id: value.id });
  if (
    value.tenant_id.toLowerCase() !== scope.tenantId ||
    value.actor_subject !== scope.subject ||
    value.version !== value.input.expected_version + 1
  )
    return mismatch();
  return value;
}
export async function recordPharmacyCatalogueValidation(
  scope: PharmacyCatalogueValidationScope,
  input: PharmacyCatalogueValidationInput,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const body = pharmacyCatalogueImportValidationInputSchema.parse(input);
  const value = checkedManifest(
    current,
    await accountScopedRequest(current, root(current), bounded(signal), { method: "PUT", body }),
  );
  if (
    value.input.preview_version !== body.preview_version ||
    value.input.expected_version !== body.expected_version
  )
    return mismatch();
  return value;
}
export async function createPharmacyCatalogueValidationRecovery(
  scope: PharmacyCatalogueValidationScope,
  input: PharmacyCatalogueValidationInput,
): Promise<PharmacyCatalogueValidationRecovery> {
  const body = pharmacyCatalogueImportValidationInputSchema.parse(input);
  return { ...body, version: 1, scope_sha256: await scopeFingerprint(scope) };
}
export async function recoverPharmacyCatalogueValidation(
  scope: PharmacyCatalogueValidationScope,
  reference: PharmacyCatalogueValidationRecovery,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const value = pharmacyCatalogueValidationRecoverySchema.parse(reference);
  signal?.throwIfAborted();
  if (value.scope_sha256 !== (await scopeFingerprint(current))) return mismatch();
  const receipt = checkedManifest(
    current,
    await accountScopedRequest(current, root(current), bounded(signal)),
  );
  if (
    receipt.input.preview_version !== value.preview_version ||
    receipt.input.expected_version !== value.expected_version
  )
    return mismatch();
  return receipt;
}
export async function retryPharmacyCatalogueValidationChunk(
  scope: PharmacyCatalogueValidationScope,
  reference: PharmacyCatalogueValidationChunkRecovery,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const value = pharmacyCatalogueValidationChunkRecoverySchema.parse(reference);
  signal?.throwIfAborted();
  if (value.scope_sha256 !== (await scopeFingerprint(current))) return mismatch();
  return recordPharmacyCatalogueValidationChunk(
    current,
    value.command_id,
    { expected_offset: value.expected_offset },
    signal,
  );
}

export async function retryPharmacyCatalogueValidation(
  scope: PharmacyCatalogueValidationScope,
  reference: PharmacyCatalogueValidationRecovery,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const value = pharmacyCatalogueValidationRecoverySchema.parse(reference);
  signal?.throwIfAborted();
  if (value.scope_sha256 !== (await scopeFingerprint(current))) return mismatch();
  return recordPharmacyCatalogueValidation(
    current,
    { preview_version: value.preview_version, expected_version: value.expected_version },
    signal,
  );
}

export type PharmacyCatalogueValidationPreviewScope = Omit<
  PharmacyCatalogueValidationScope,
  "validationId"
>;
export async function readPharmacyCatalogueValidationHead(
  scope: PharmacyCatalogueValidationPreviewScope,
  signal?: AbortSignal,
) {
  const parsed = scopeSchema.omit({ validationId: true }).parse(scope);
  const current = {
    ...parsed,
    tenantId: parsed.tenantId.toLowerCase(),
    pharmacyId: id(parsed.pharmacyId),
    outletId: id(parsed.outletId),
    batchId: id(parsed.batchId),
    previewId: id(parsed.previewId),
  };
  const value = pharmacyCatalogueImportValidationHeadSchema.parse(
    await accountScopedRequest(
      current,
      `${pharmacyRoot(current)}/catalogue/imports/${current.batchId}/previews/${current.previewId}/validations/latest`,
      bounded(signal),
    ),
  );
  if (
    value.tenant_id.toLowerCase() !== current.tenantId ||
    id(value.outlet_id) !== current.outletId ||
    id(value.batch_id) !== current.batchId ||
    id(value.preview_id) !== current.previewId ||
    value.actor_subject !== current.subject ||
    (value.version === 0) !== (value.validation === null)
  )
    return mismatch();
  if (value.validation) {
    const receipt = checkedManifest(
      { ...current, validationId: id(value.validation.id) },
      value.validation,
    );
    if (receipt.version !== value.version) return mismatch();
  }
  return value;
}
