import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { pharmacyRoot, type PharmacyScope } from "./pharmacy";
import {
  pharmacyCatalogueImportMappingInputSchema,
  pharmacyCatalogueImportMappingRevisionSchema,
  pharmacyOutletInputSchema,
} from "./pharmacy-contract";
import { validateCatalogueImportBindings } from "./pharmacy-catalogue-bindings";
import type { Page } from "./paged";
import { onTenantTransition, tenantTransitionPending } from "./tenant-transition";

export type PharmacyCatalogueMappingScope = PharmacyScope & AccountRequestScope;
export type PharmacyCatalogueMappingInput = z.infer<
  typeof pharmacyCatalogueImportMappingInputSchema
>;
export type PharmacyCatalogueMapping = z.infer<typeof pharmacyCatalogueImportMappingRevisionSchema>;
const identifier = pharmacyCatalogueImportMappingRevisionSchema.shape.id;
const cursorSchema = z.string().min(1).max(4096);
const mappingPage = z
  .object({
    data: z.array(pharmacyCatalogueImportMappingRevisionSchema).max(50),
    page: z.object({ has_more: z.boolean(), next_cursor: cursorSchema.nullable() }).strict(),
  })
  .strict();
const originPage = z
  .object({
    data: z
      .array(
        pharmacyOutletInputSchema
          .pick({ code: true, name: true })
          .extend({
            id: identifier,
            pharmacy_id: identifier,
          })
          .strip(),
      )
      .max(50),
    page: z.object({ has_more: z.boolean(), next_cursor: cursorSchema.nullable() }).strict(),
  })
  .strict();
export async function readPharmacyCatalogueMappingOrigins(
  scope: PharmacyCatalogueMappingScope,
  cursor: string | null = null,
  signal?: AbortSignal,
) {
  const params = new URLSearchParams({ limit: "50" });
  if (cursor !== null) params.set("cursor", cursorSchema.parse(cursor));
  const page = originPage.parse(
    await accountScopedRequest(
      scope,
      `/pharmacy/pharmacies/${id(scope.pharmacyId)}/outlets?${params}`,
      requestSignal(signal),
    ),
  );
  if (
    page.data.some((origin) => id(origin.pharmacy_id) !== id(scope.pharmacyId)) ||
    new Set(page.data.map((origin) => id(origin.id))).size !== page.data.length ||
    page.page.has_more !== Boolean(page.page.next_cursor) ||
    (page.page.has_more && page.data.length === 0) ||
    (cursor !== null && cursor === page.page.next_cursor)
  )
    return mismatch();
  return page;
}
function id(value: string) {
  return identifier.parse(value).toLowerCase();
}
function root(scope: PharmacyCatalogueMappingScope) {
  return `${pharmacyRoot({ ...scope, pharmacyId: id(scope.pharmacyId), outletId: id(scope.outletId) })}/catalogue/import-mappings`;
}
function requestSignal(signal?: AbortSignal) {
  const timeout = AbortSignal.timeout(30000);
  return signal ? AbortSignal.any([signal, timeout]) : timeout;
}
function mismatch(): never {
  throw new Error(
    "The original catalogue mapping could not be verified. Recover it before saving again.",
  );
}
export function preparePharmacyCatalogueMappingInput(input: PharmacyCatalogueMappingInput) {
  const body = pharmacyCatalogueImportMappingInputSchema.parse(input);
  body.name = body.name.trim();
  body.reason = body.reason.trim();
  if (
    !body.name ||
    body.reason.length < 5 ||
    /\p{Cc}/u.test(body.name) ||
    /\p{Cc}/u.test(body.reason) ||
    new TextEncoder().encode(body.name).length > 100 ||
    new TextEncoder().encode(body.reason).length > 300
  )
    throw new Error(
      "Use a named mapping with local code and each header and supported target only once.",
    );
  validateCatalogueImportBindings(body.columns);
  return body;
}
function checked(scope: PharmacyCatalogueMappingScope, profile: string, raw: unknown) {
  const receipt = pharmacyCatalogueImportMappingRevisionSchema.parse(raw);
  z.iso.datetime().parse(receipt.created_at);
  if (id(receipt.outlet_id) !== id(scope.outletId) || id(receipt.profile_id) !== id(profile))
    return mismatch();
  preparePharmacyCatalogueMappingInput({
    expected_version: receipt.version - 1,
    name: receipt.name,
    state: receipt.state,
    content_type: receipt.content_type,
    columns: receipt.columns,
    reason: receipt.reason,
  });
  return receipt;
}
export async function recordPharmacyCatalogueMapping(
  scope: PharmacyCatalogueMappingScope,
  profile: string,
  command: string,
  input: PharmacyCatalogueMappingInput,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueMapping> {
  const path = `${root(scope)}/${id(profile)}/revisions/${id(command)}`;
  const body = preparePharmacyCatalogueMappingInput(input);
  const receipt = checked(
    scope,
    profile,
    await accountScopedRequest(scope, path, requestSignal(signal), { method: "PUT", body }),
  );
  if (
    id(receipt.id) !== id(command) ||
    receipt.actor_subject !== scope.subject ||
    receipt.version !== body.expected_version + 1 ||
    receipt.name !== body.name ||
    receipt.state !== body.state ||
    receipt.content_type !== body.content_type ||
    receipt.reason !== body.reason ||
    JSON.stringify(receipt.columns) !== JSON.stringify(body.columns)
  )
    return mismatch();
  return receipt;
}
export async function readPharmacyCatalogueMapping(
  scope: PharmacyCatalogueMappingScope,
  profile: string,
  command: string,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueMapping> {
  const path = `${root(scope)}/${id(profile)}/revisions/${id(command)}`;
  const receipt = checked(
    scope,
    profile,
    await accountScopedRequest(scope, path, requestSignal(signal)),
  );
  if (id(receipt.id) !== id(command)) return mismatch();
  return receipt;
}
export async function readPharmacyCatalogueMappingHead(
  scope: PharmacyCatalogueMappingScope,
  profile: string,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueMapping> {
  return checked(
    scope,
    profile,
    await accountScopedRequest(
      scope,
      `${root(scope)}/${id(profile)}/latest`,
      requestSignal(signal),
    ),
  );
}
async function readMappingPage(
  scope: PharmacyCatalogueMappingScope,
  profile: string | null,
  cursor: string | null,
  signal?: AbortSignal,
): Promise<Page<PharmacyCatalogueMapping>> {
  const path = profile === null ? root(scope) : `${root(scope)}/${id(profile)}/revisions`;
  const params = new URLSearchParams({ limit: "50" });
  if (cursor !== null) params.set("cursor", cursorSchema.parse(cursor));
  const page = mappingPage.parse(
    await accountScopedRequest(scope, `${path}?${params}`, requestSignal(signal)),
  );
  const keys = page.data.map((receipt) => {
    checked(scope, profile ?? receipt.profile_id, receipt);
    return id(profile === null ? receipt.profile_id : receipt.id);
  });
  if (
    new Set(keys).size !== keys.length ||
    page.page.has_more !== Boolean(page.page.next_cursor) ||
    (page.page.has_more && page.data.length === 0) ||
    (cursor !== null && page.page.next_cursor === cursor)
  )
    return mismatch();
  return page;
}
export function readPharmacyCatalogueMappingHeads(
  scope: PharmacyCatalogueMappingScope,
  cursor: string | null = null,
  signal?: AbortSignal,
) {
  return readMappingPage(scope, null, cursor, signal);
}
export function readPharmacyCatalogueMappingHistory(
  scope: PharmacyCatalogueMappingScope,
  profile: string,
  cursor: string | null = null,
  signal?: AbortSignal,
) {
  return readMappingPage(scope, profile, cursor, signal);
}

export const pharmacyCatalogueMappingRecoverySchema = z
  .object({
    version: z.literal(1),
    profile_id: identifier,
    revision_id: identifier,
    expected_version: pharmacyCatalogueImportMappingInputSchema.shape.expected_version,
    intent_hash: z.string().regex(/^[a-f0-9]{64}$/),
  })
  .strict();
export type PharmacyCatalogueMappingRecovery = z.infer<
  typeof pharmacyCatalogueMappingRecoverySchema
>;
async function mappingIntentHash(
  profile: string,
  input: PharmacyCatalogueMappingInput,
  signal?: AbortSignal,
) {
  signal?.throwIfAborted();
  const body = preparePharmacyCatalogueMappingInput(input);
  const bytes = new TextEncoder().encode(
    JSON.stringify({
      version: 1,
      profile_id: id(profile),
      input: {
        expected_version: body.expected_version,
        name: body.name,
        state: body.state,
        content_type: body.content_type,
        columns: body.columns.map(({ header, field }) => ({ header, field })),
        reason: body.reason,
      },
    }),
  );
  let digest: ArrayBuffer;
  try {
    digest = await globalThis.crypto.subtle.digest("SHA-256", bytes);
  } catch {
    signal?.throwIfAborted();
    throw new Error("The original catalogue mapping could not be checked. Try again.");
  }
  signal?.throwIfAborted();
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}
export async function createPharmacyCatalogueMappingRecovery(
  profile: string,
  command: string,
  input: PharmacyCatalogueMappingInput,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueMappingRecovery> {
  const body = preparePharmacyCatalogueMappingInput(input);
  const revision = id(command);
  return {
    version: 1,
    profile_id: id(profile),
    revision_id: revision,
    expected_version: body.expected_version,
    intent_hash: await mappingIntentHash(profile, body, signal),
  };
}
export async function verifyPharmacyCatalogueMappingRecoveryInput(
  reference: unknown,
  input: PharmacyCatalogueMappingInput,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueMappingInput> {
  const retained = pharmacyCatalogueMappingRecoverySchema.parse(reference);
  const body = preparePharmacyCatalogueMappingInput(input);
  if (
    body.expected_version !== retained.expected_version ||
    (await mappingIntentHash(retained.profile_id, body, signal)) !== retained.intent_hash
  )
    return mismatch();
  return body;
}
export async function recoverPharmacyCatalogueMapping(
  scope: PharmacyCatalogueMappingScope,
  reference: unknown,
  signal?: AbortSignal,
): Promise<PharmacyCatalogueMapping> {
  const retained = pharmacyCatalogueMappingRecoverySchema.parse(reference);
  const transition = new AbortController();
  const combined = AbortSignal.any([transition.signal, requestSignal(signal)]);
  const unsubscribe = onTenantTransition(() => {
    if (tenantTransitionPending()) transition.abort();
  });
  try {
    const receipt = await readPharmacyCatalogueMapping(
      scope,
      retained.profile_id,
      retained.revision_id,
      combined,
    );
    if (
      receipt.actor_subject !== scope.subject ||
      receipt.version !== retained.expected_version + 1
    )
      return mismatch();
    await verifyPharmacyCatalogueMappingRecoveryInput(
      retained,
      {
        expected_version: receipt.version - 1,
        name: receipt.name,
        state: receipt.state,
        content_type: receipt.content_type,
        columns: receipt.columns,
        reason: receipt.reason,
      },
      combined,
    );
    combined.throwIfAborted();
    return receipt;
  } finally {
    unsubscribe();
  }
}
