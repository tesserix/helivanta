import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { pharmacyRoot, type PharmacyScope } from "./pharmacy";
import type { Page } from "./paged";
import { onTenantTransition, tenantTransitionPending } from "./tenant-transition";
import {
  pharmacyCatalogueImportSourceInputSchema,
  pharmacyCatalogueImportBatchSourceSchema,
  pharmacyCatalogueImportSourceColumnsSchema,
  pharmacyCatalogueImportSourceSelectionSchema,
} from "./pharmacy-contract";

export type PharmacyCatalogueSourceScope = PharmacyScope & AccountRequestScope;
export type PharmacyCatalogueSourceInput = z.infer<typeof pharmacyCatalogueImportSourceInputSchema>;
export type PharmacyCatalogueSource = z.infer<typeof pharmacyCatalogueImportBatchSourceSchema>;
export type PharmacyCatalogueSourceColumns = z.infer<
  typeof pharmacyCatalogueImportSourceColumnsSchema
>;
const identifier = pharmacyCatalogueImportBatchSourceSchema.shape.id;
const attemptSchema = z.number().int().min(2).max(Number.MAX_SAFE_INTEGER);
const sourceCursor = z.string().min(1).max(4096);
const sourcePage = z
  .object({
    data: z.array(pharmacyCatalogueImportBatchSourceSchema).max(50),
    page: z.object({ next_cursor: sourceCursor.nullable(), has_more: z.boolean() }).strict(),
  })
  .strict();
function id(value: string) {
  return identifier.parse(value).toLowerCase();
}
function collection(scope: PharmacyCatalogueSourceScope) {
  return `${pharmacyRoot({ ...scope, pharmacyId: scope.pharmacyId.toLowerCase(), outletId: scope.outletId.toLowerCase() })}/catalogue/imports`;
}
function root(scope: PharmacyCatalogueSourceScope, batch: string) {
  return `${collection(scope)}/${id(batch)}`;
}
function requestSignal(signal?: AbortSignal) {
  const deadline = AbortSignal.timeout(30000);
  return signal ? AbortSignal.any([signal, deadline]) : deadline;
}
function mismatch(): never {
  throw new Error(
    "The catalogue source receipt could not be verified. Recover the original source before starting another upload.",
  );
}
function checked(scope: PharmacyCatalogueSourceScope, batch: string, raw: unknown) {
  const receipt = pharmacyCatalogueImportBatchSourceSchema.parse(raw);
  if (
    id(receipt.id) !== id(batch) ||
    receipt.outlet_id.toLowerCase() !== scope.outletId.toLowerCase()
  )
    return mismatch();
  return receipt;
}
function normalizedInput(input: PharmacyCatalogueSourceInput) {
  return pharmacyCatalogueImportSourceInputSchema.parse({ ...input, file_id: id(input.file_id) });
}
function sameSource(receipt: PharmacyCatalogueSource, input: PharmacyCatalogueSourceInput) {
  return (
    id(receipt.file_id) === input.file_id &&
    receipt.filename === input.filename &&
    receipt.content_type === input.content_type &&
    receipt.size === input.size &&
    receipt.sha256 === input.sha256
  );
}
export async function recordPharmacyCatalogueSource(
  scope: PharmacyCatalogueSourceScope,
  batch: string,
  input: PharmacyCatalogueSourceInput,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSource> {
  const path = root(scope, batch);
  const body = normalizedInput(input);
  const receipt = checked(
    scope,
    batch,
    await accountScopedRequest(scope, path, requestSignal(signal), { method: "PUT", body }),
  );
  if (
    !sameSource(receipt, body) ||
    receipt.actor_subject !== scope.subject ||
    receipt.source_status !== "upload_pending" ||
    receipt.source_version !== 1 ||
    receipt.scan_attempt !== 1
  )
    return mismatch();
  return receipt;
}
export async function readPharmacyCatalogueSource(
  scope: PharmacyCatalogueSourceScope,
  batch: string,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSource> {
  return checked(
    scope,
    batch,
    await accountScopedRequest(scope, root(scope, batch), requestSignal(signal)),
  );
}
export async function readPharmacyCatalogueSources(
  scope: PharmacyCatalogueSourceScope,
  cursor: string | null = null,
  signal?: AbortSignal,
): Promise<Page<PharmacyCatalogueSource>> {
  signal?.throwIfAborted();
  const path = collection(scope);
  const outlet = id(scope.outletId);
  const params = new URLSearchParams({ limit: "50" });
  if (cursor !== null) params.set("cursor", sourceCursor.parse(cursor));
  const parsed = sourcePage.safeParse(
    await accountScopedRequest(scope, `${path}?${params}`, requestSignal(signal)),
  );
  const fail = () => {
    throw new Error("Catalogue import history could not be verified. Reload it before continuing.");
  };
  if (!parsed.success) return fail();
  const page = parsed.data;
  if (
    page.data.some((row) => id(row.outlet_id) !== outlet) ||
    new Set(page.data.map((row) => id(row.id))).size !== page.data.length ||
    new Set(page.data.map((row) => id(row.file_id))).size !== page.data.length ||
    page.page.has_more !== Boolean(page.page.next_cursor) ||
    (page.page.has_more && page.data.length === 0) ||
    (cursor !== null && page.page.next_cursor === cursor)
  )
    return fail();
  return page;
}

export async function uploadPharmacyCatalogueSource(
  scope: PharmacyCatalogueSourceScope,
  batch: string,
  input: PharmacyCatalogueSourceInput,
  binary: Blob,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSource> {
  const path = root(scope, batch);
  const body = normalizedInput(input);
  if (binary.size !== body.size)
    throw new Error("Choose the exact original catalogue file before uploading again.");
  const receipt = checked(
    scope,
    batch,
    await accountScopedRequest(scope, `${path}/source`, requestSignal(signal), {
      method: "PUT",
      binary,
      contentType: body.content_type,
    }),
  );
  if (
    !sameSource(receipt, body) ||
    receipt.actor_subject !== scope.subject ||
    receipt.source_status !== "scan_pending" ||
    receipt.scan_attempt !== 1 ||
    receipt.uploaded_at === null
  )
    return mismatch();
  return receipt;
}
export async function retryPharmacyCatalogueSourceScan(
  scope: PharmacyCatalogueSourceScope,
  batch: string,
  attempt: number,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSource> {
  const path = `${root(scope, batch)}/source/retry/${attemptSchema.parse(attempt)}`;
  const receipt = checked(
    scope,
    batch,
    await accountScopedRequest(scope, path, requestSignal(signal), {
      method: "POST",
      body: undefined,
    }),
  );
  if (receipt.scan_attempt !== attempt || receipt.source_status !== "scan_pending")
    return mismatch();
  return receipt;
}

export async function readPharmacyCatalogueSourceColumns(
  scope: PharmacyCatalogueSourceScope,
  source: PharmacyCatalogueSource,
  sheetName: string,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSourceColumns> {
  const current = checked(scope, source.id, source);
  const selection = pharmacyCatalogueImportSourceSelectionSchema.parse({
    source_version: current.source_version,
    sheet_name: sheetName,
  });
  if (
    current.source_status !== "available" ||
    current.sheet_names === null ||
    (current.content_type === "text/csv"
      ? sheetName !== "" || current.sheet_names.length !== 0
      : !current.sheet_names.includes(sheetName))
  )
    return mismatch();
  const params = new URLSearchParams({
    source_version: String(selection.source_version),
    sheet_name: selection.sheet_name,
  });
  const description = pharmacyCatalogueImportSourceColumnsSchema.parse(
    await accountScopedRequest(
      scope,
      `${root(scope, current.id)}/source/columns?${params}`,
      requestSignal(signal),
    ),
  );
  if (
    id(description.batch_id) !== id(current.id) ||
    description.outlet_id.toLowerCase() !== scope.outletId.toLowerCase() ||
    id(description.file_id) !== id(current.file_id) ||
    description.source_sha256 !== current.sha256 ||
    description.source_version !== selection.source_version ||
    description.sheet_name !== selection.sheet_name ||
    description.columns.some((column, index) => column.position !== index + 1) ||
    new Set(description.columns.map((column) => column.header)).size !== description.columns.length
  )
    return mismatch();
  return description;
}

export async function preparePharmacyCatalogueSourceInput(
  fileId: string,
  file: Pick<File, "name" | "size" | "arrayBuffer">,
  contentType: string,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSourceInput> {
  signal?.throwIfAborted();
  const fields = pharmacyCatalogueImportSourceInputSchema.shape;
  const metadata = {
    file_id: fields.file_id.parse(fileId).toLowerCase(),
    filename: fields.filename.parse(file.name),
    content_type: fields.content_type.parse(contentType),
    size: fields.size.parse(file.size),
  };
  const unreadable = () =>
    new Error("The selected catalogue file could not be read. Choose it again.");
  let bytes: ArrayBuffer;
  try {
    bytes = await file.arrayBuffer();
  } catch {
    signal?.throwIfAborted();
    throw unreadable();
  }
  signal?.throwIfAborted();
  if (bytes.byteLength !== metadata.size) throw unreadable();
  let digest: ArrayBuffer;
  try {
    digest = await globalThis.crypto.subtle.digest("SHA-256", bytes);
  } catch {
    signal?.throwIfAborted();
    throw new Error("This browser could not check the selected catalogue file. Try again.");
  }
  signal?.throwIfAborted();
  const sha256 = Array.from(new Uint8Array(digest), (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");
  return pharmacyCatalogueImportSourceInputSchema.parse({ ...metadata, sha256 });
}

export const pharmacyCatalogueSourceRecoverySchema = z
  .object({
    batch_id: identifier,
    file_id: identifier,
    intent_hash: z.string().regex(/^[a-f0-9]{64}$/),
  })
  .strict();
export type PharmacyCatalogueSourceRecovery = z.infer<typeof pharmacyCatalogueSourceRecoverySchema>;

async function sourceIntentHash(input: PharmacyCatalogueSourceInput, signal?: AbortSignal) {
  signal?.throwIfAborted();
  const bytes = new TextEncoder().encode(JSON.stringify(normalizedInput(input)));
  let digest: ArrayBuffer;
  try {
    digest = await globalThis.crypto.subtle.digest("SHA-256", bytes);
  } catch {
    signal?.throwIfAborted();
    throw new Error("The original catalogue source could not be checked. Try again.");
  }
  signal?.throwIfAborted();
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

export async function createPharmacyCatalogueSourceRecovery(
  batch: string,
  input: PharmacyCatalogueSourceInput,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSourceRecovery> {
  const original = normalizedInput(input);
  const batchId = id(batch);
  return {
    batch_id: batchId,
    file_id: original.file_id,
    intent_hash: await sourceIntentHash(original, signal),
  };
}

export async function verifyPharmacyCatalogueSourceRecoveryInput(
  reference: unknown,
  input: PharmacyCatalogueSourceInput,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSourceInput> {
  const retained = pharmacyCatalogueSourceRecoverySchema.parse(reference);
  const original = normalizedInput(input);
  if (
    id(retained.file_id) !== original.file_id ||
    (await sourceIntentHash(original, signal)) !== retained.intent_hash
  )
    return mismatch();
  return original;
}

export async function recoverPharmacyCatalogueSource(
  scope: PharmacyCatalogueSourceScope,
  reference: unknown,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSource> {
  const retained = pharmacyCatalogueSourceRecoverySchema.parse(reference);
  const transition = new AbortController();
  const combined = signal ? AbortSignal.any([signal, transition.signal]) : transition.signal;
  const unsubscribe = onTenantTransition(() => {
    if (tenantTransitionPending()) transition.abort();
  });
  try {
    const receipt = await readPharmacyCatalogueSource(scope, retained.batch_id, combined);
    if (receipt.actor_subject !== scope.subject) return mismatch();
    await verifyPharmacyCatalogueSourceRecoveryInput(
      retained,
      {
        file_id: receipt.file_id,
        filename: receipt.filename,
        content_type: receipt.content_type,
        size: receipt.size,
        sha256: receipt.sha256,
      },
      combined,
    );
    combined.throwIfAborted();
    return receipt;
  } finally {
    unsubscribe();
  }
}
