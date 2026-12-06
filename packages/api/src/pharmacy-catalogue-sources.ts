import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { pharmacyRoot, type PharmacyScope } from "./pharmacy";
import {
  pharmacyCatalogueImportSourceInputSchema,
  pharmacyCatalogueImportBatchSourceSchema,
} from "./pharmacy-contract";

export type PharmacyCatalogueSourceScope = PharmacyScope & AccountRequestScope;
export type PharmacyCatalogueSourceInput = z.infer<typeof pharmacyCatalogueImportSourceInputSchema>;
export type PharmacyCatalogueSource = z.infer<typeof pharmacyCatalogueImportBatchSourceSchema>;
const identifier = pharmacyCatalogueImportBatchSourceSchema.shape.id;
const attemptSchema = z.number().int().min(2).max(Number.MAX_SAFE_INTEGER);
function id(value: string) {
  return identifier.parse(value).toLowerCase();
}
function root(scope: PharmacyCatalogueSourceScope, batch: string) {
  return `${pharmacyRoot({ ...scope, pharmacyId: scope.pharmacyId.toLowerCase(), outletId: scope.outletId.toLowerCase() })}/catalogue/imports/${id(batch)}`;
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
