import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { pharmacyRoot, type PharmacyScope } from "./pharmacy";
import { pharmacyCatalogueImportMappingRevisionSchema } from "./pharmacy-contract";
import {
  CatalogueImportSelectionContract,
  CatalogueImportSelectionHeadContract,
  CatalogueImportSelectionInputContract,
  type CatalogueImportSelection,
  type CatalogueImportSelectionInput,
} from "./catalogue-import-selection-contract";
import type { Page } from "./paged";
import { CatalogueSearchContract, CatalogueSearchResultContract } from "./stock-product-contract";
import { onTenantTransition, tenantTransitionPending } from "./tenant-transition";

export type PharmacyCatalogueSelectionScope = PharmacyScope &
  AccountRequestScope & {
    batchId: string;
    previewId: string;
    rowId: string;
  };
export type PharmacyCatalogueSelectionInput = CatalogueImportSelectionInput;
export type PharmacyCatalogueSelection = CatalogueImportSelection;
const identifier = pharmacyCatalogueImportMappingRevisionSchema.shape.id;
const tenantIdentifier = CatalogueImportSelectionContract.shape.tenant_id;
const subject = z
  .string()
  .min(1)
  .max(200)
  .refine((value) => value === value.trim() && !/\p{Cc}/u.test(value));
const cursorSchema = z.string().min(1).max(4096);
const pageSchema = z
  .object({
    data: z.array(CatalogueImportSelectionContract).max(20),
    page: z.object({ has_more: z.boolean(), next_cursor: cursorSchema.nullable() }).strict(),
  })
  .strict();
export const pharmacyCatalogueSelectionRecoverySchema = CatalogueImportSelectionInputContract.omit({
  reason: true,
})
  .extend({
    version: z.literal(1),
    command_id: identifier,
    scope_sha256: z.string().regex(/^[a-f0-9]{64}$/),
    request_sha256: z.string().regex(/^[a-f0-9]{64}$/),
  })
  .strict();
const recoverySchema = pharmacyCatalogueSelectionRecoverySchema;
export type PharmacyCatalogueSelectionRecovery = z.infer<typeof recoverySchema>;
const id = (value: string) => identifier.parse(value).toLowerCase();
function mismatch(): never {
  throw new Error(
    "The original row selection could not be verified. Recover it before choosing again.",
  );
}
function normalized(scope: PharmacyCatalogueSelectionScope): PharmacyCatalogueSelectionScope {
  return {
    tenantId: tenantIdentifier.parse(scope.tenantId).toLowerCase(),
    subject: subject.parse(scope.subject),
    pharmacyId: id(scope.pharmacyId),
    outletId: id(scope.outletId),
    batchId: id(scope.batchId),
    previewId: id(scope.previewId),
    rowId: id(scope.rowId),
  };
}
function root(scope: PharmacyCatalogueSelectionScope) {
  const current = normalized(scope);
  return `${pharmacyRoot(current)}/catalogue/imports/${current.batchId}/previews/${current.previewId}/rows/${current.rowId}/selections`;
}
function signalForRequest(signal?: AbortSignal) {
  return signal
    ? AbortSignal.any([signal, AbortSignal.timeout(30000)])
    : AbortSignal.timeout(30000);
}
export async function searchPharmacyCatalogueSelectionCandidates(
  scope: PharmacyCatalogueSelectionScope,
  query: string,
  signal?: AbortSignal,
) {
  const current = normalized(scope);
  const { q } = CatalogueSearchContract.parse({ q: query.trim() });
  const result = CatalogueSearchResultContract.parse(
    await accountScopedRequest(
      current,
      `${root(current).replace(/\/selections$/, "")}/candidates?${new URLSearchParams({ q })}`,
      signalForRequest(signal),
    ),
  );
  if (
    !["prefix", "gtin"].includes(result.matching) ||
    new Set(result.data.map((item) => item.version_id.toLowerCase())).size !== result.data.length
  )
    return mismatch();
  return result;
}
export function preparePharmacyCatalogueSelectionInput(input: PharmacyCatalogueSelectionInput) {
  const value = CatalogueImportSelectionInputContract.parse(input);
  return {
    ...value,
    version_id: value.version_id.toLowerCase(),
    formulation_version_id: value.formulation_version_id.toLowerCase(),
  };
}
function scopeMatches(
  scope: PharmacyCatalogueSelectionScope,
  value: {
    tenant_id: string;
    outlet_id: string;
    batch_id: string;
    preview_id: string;
    row_id: string;
  },
) {
  const current = normalized(scope);
  return (
    value.tenant_id.toLowerCase() === current.tenantId &&
    id(value.outlet_id) === current.outletId &&
    id(value.batch_id) === current.batchId &&
    id(value.preview_id) === current.previewId &&
    id(value.row_id) === current.rowId
  );
}
function checked(scope: PharmacyCatalogueSelectionScope, raw: unknown): PharmacyCatalogueSelection {
  const value = CatalogueImportSelectionContract.parse(raw);
  const input = preparePharmacyCatalogueSelectionInput(value.input);
  if (
    !scopeMatches(scope, value) ||
    value.actor_subject !== scope.subject ||
    value.version !== input.expected_version + 1 ||
    value.source.version_id.toLowerCase() !== input.version_id ||
    value.source.formulation_version_id.toLowerCase() !== input.formulation_version_id
  )
    return mismatch();
  id(value.id);
  return value;
}
export async function recordPharmacyCatalogueSelection(
  scope: PharmacyCatalogueSelectionScope,
  command: string,
  input: PharmacyCatalogueSelectionInput,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSelection> {
  const path = `${root(scope)}/${id(command)}`;
  const body = preparePharmacyCatalogueSelectionInput(input);
  const value = checked(
    scope,
    await accountScopedRequest(scope, path, signalForRequest(signal), { method: "PUT", body }),
  );
  if (
    id(value.id) !== id(command) ||
    JSON.stringify(preparePharmacyCatalogueSelectionInput(value.input)) !== JSON.stringify(body)
  )
    return mismatch();
  return value;
}
export async function readPharmacyCatalogueSelection(
  scope: PharmacyCatalogueSelectionScope,
  command: string,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueSelection> {
  const path = `${root(scope)}/${id(command)}`;
  const value = checked(scope, await accountScopedRequest(scope, path, signalForRequest(signal)));
  if (id(value.id) !== id(command)) return mismatch();
  return value;
}
export async function readPharmacyCatalogueSelectionHead(
  scope: PharmacyCatalogueSelectionScope,
  signal?: AbortSignal,
) {
  const value = CatalogueImportSelectionHeadContract.parse(
    await accountScopedRequest(scope, `${root(scope)}/latest`, signalForRequest(signal)),
  );
  if (!scopeMatches(scope, value)) return mismatch();
  if (value.selection !== null) checked(scope, value.selection);
  return value;
}
export async function readPharmacyCatalogueSelectionHistory(
  scope: PharmacyCatalogueSelectionScope,
  cursor: string | null = null,
  signal?: AbortSignal,
): Promise<Page<PharmacyCatalogueSelection>> {
  const params = new URLSearchParams({ limit: "20" });
  if (cursor !== null) params.set("cursor", cursorSchema.parse(cursor));
  const value = pageSchema.parse(
    await accountScopedRequest(scope, `${root(scope)}?${params}`, signalForRequest(signal)),
  );
  const ids = value.data.map((row) => id(checked(scope, row).id));
  if (
    new Set(ids).size !== ids.length ||
    new Set(value.data.map((row) => row.version)).size !== value.data.length ||
    value.page.has_more !== Boolean(value.page.next_cursor) ||
    (value.page.has_more && !value.data.length) ||
    (cursor !== null && value.page.next_cursor === cursor)
  )
    return mismatch();
  return value;
}
function selectionCoordinates(
  value: Pick<
    PharmacyCatalogueSelectionInput,
    "preview_version" | "expected_version" | "version_id" | "formulation_version_id"
  >,
) {
  return {
    preview_version: value.preview_version,
    expected_version: value.expected_version,
    version_id: value.version_id.toLowerCase(),
    formulation_version_id: value.formulation_version_id.toLowerCase(),
  };
}
async function fingerprint(value: unknown) {
  if (tenantTransitionPending()) return mismatch();
  let changed = false;
  const unsubscribe = onTenantTransition(() => {
    if (tenantTransitionPending()) changed = true;
  });
  try {
    const bytes = await crypto.subtle.digest(
      "SHA-256",
      new TextEncoder().encode(JSON.stringify(value)),
    );
    if (changed || tenantTransitionPending()) return mismatch();
    return Array.from(new Uint8Array(bytes), (byte) => byte.toString(16).padStart(2, "0")).join("");
  } finally {
    unsubscribe();
  }
}
export async function createPharmacyCatalogueSelectionRecovery(
  scope: PharmacyCatalogueSelectionScope,
  command: string,
  input: PharmacyCatalogueSelectionInput,
): Promise<PharmacyCatalogueSelectionRecovery> {
  const current = normalized(scope);
  const commandId = id(command);
  const body = preparePharmacyCatalogueSelectionInput(input);
  const [scopeHash, requestHash] = await Promise.all([
    fingerprint(current),
    fingerprint({ command_id: commandId, input: body }),
  ]);
  return {
    version: 1,
    command_id: commandId,
    scope_sha256: scopeHash,
    request_sha256: requestHash,
    ...selectionCoordinates(body),
  };
}
async function checkedRecovery(scope: PharmacyCatalogueSelectionScope, reference: unknown) {
  const value = recoverySchema.parse(reference);
  if ((await fingerprint(normalized(scope))) !== value.scope_sha256) return mismatch();
  return value;
}
export async function recoverPharmacyCatalogueSelection(
  scope: PharmacyCatalogueSelectionScope,
  reference: PharmacyCatalogueSelectionRecovery,
  signal?: AbortSignal,
) {
  const value = await checkedRecovery(scope, reference);
  signal?.throwIfAborted();
  const receipt = await readPharmacyCatalogueSelection(scope, value.command_id, signal);
  if (
    JSON.stringify(selectionCoordinates(receipt.input)) !==
      JSON.stringify(selectionCoordinates(value)) ||
    (await fingerprint({
      command_id: value.command_id,
      input: preparePharmacyCatalogueSelectionInput(receipt.input),
    })) !== value.request_sha256
  )
    return mismatch();
  return receipt;
}
export async function retryPharmacyCatalogueSelection(
  scope: PharmacyCatalogueSelectionScope,
  reference: PharmacyCatalogueSelectionRecovery,
  input: PharmacyCatalogueSelectionInput,
  signal?: AbortSignal,
) {
  const value = await checkedRecovery(scope, reference);
  const body = preparePharmacyCatalogueSelectionInput(input);
  signal?.throwIfAborted();
  if (
    JSON.stringify(selectionCoordinates(body)) !== JSON.stringify(selectionCoordinates(value)) ||
    (await fingerprint({ command_id: value.command_id, input: body })) !== value.request_sha256
  )
    return mismatch();
  return recordPharmacyCatalogueSelection(scope, value.command_id, body, signal);
}
