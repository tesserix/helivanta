import { z } from "zod";
import { ApiError, apiFetch } from "./client";
import { membershipRequestOptions } from "./membership-commands";
import {
  SupplierReferenceConnectionConfigurationContract,
  SupplierReferenceConnectionInputContract,
  type SupplierReferenceConnectionInput,
} from "./supplier-exchange-contract";
import { supplierSourceWorkplaceRoot, type SupplierSourceOrderScope } from "./supplier-orders";

const identifier = SupplierReferenceConnectionConfigurationContract.shape.id.refine(
  (value) => value[14] === "7" && value === value.toLowerCase(),
);
const revisionContract = z.number().int().min(1).max(Number.MAX_SAFE_INTEGER);
const invalid = () =>
  new ApiError(
    "supplier_reference_invalid",
    "The supplier configuration response could not be verified.",
    503,
  );
function configurationSourceRoot(scope: SupplierSourceOrderScope) {
  if (scope.hospitalId !== undefined || scope.departmentId !== undefined)
    throw new ApiError(
      "supplier_reference_scope_unsupported",
      "Choose an independent supplier premise or pharmacy outlet.",
      404,
    );
  return supplierSourceWorkplaceRoot(scope);
}
function configurationRoot(scope: SupplierSourceOrderScope, id: string) {
  return `${configurationSourceRoot(scope)}/supplier-reference-connections/${identifier.parse(id)}`;
}
function validEndpoint(value: string) {
  const parts = value.match(
    /^http:\/\/(127\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}|\[::1\]):([1-9][0-9]{0,4})$/,
  );
  return Boolean(
    parts &&
    Number(parts[2]) <= 65535 &&
    (parts[1] === "[::1]" ||
      parts[1]!.split(".").every((part) => Number(part) <= 255 && String(Number(part)) === part)),
  );
}
function configuration(value: unknown, id: string, revision?: number) {
  const result = SupplierReferenceConnectionConfigurationContract.safeParse(value);
  if (
    !result.success ||
    result.data.id !== id ||
    !identifier.safeParse(result.data.id).success ||
    !validEndpoint(result.data.endpoint) ||
    (revision !== undefined && result.data.version !== revision) ||
    Date.parse(result.data.expires_at) <= Date.parse(result.data.valid_from)
  )
    throw invalid();
  return result.data;
}
async function privateConfigurationResponse(path: string, init: RequestInit) {
  try {
    return await apiFetch<unknown>(path, init);
  } catch (error) {
    if (error instanceof ApiError) throw error;
    if (error instanceof DOMException && error.name === "AbortError")
      throw new DOMException("The request was cancelled.", "AbortError");
    throw invalid();
  }
}
async function fetchConfiguration(path: string, init: RequestInit, id: string, revision?: number) {
  return configuration(await privateConfigurationResponse(path, init), id, revision);
}
export async function getSupplierReferenceConfiguration(
  scope: SupplierSourceOrderScope,
  id: string,
  revision?: number,
  signal?: AbortSignal,
) {
  const root = configurationRoot(scope, id);
  const path =
    revision === undefined ? root : `${root}/revisions/${revisionContract.parse(revision)}`;
  return fetchConfiguration(path, { ...membershipRequestOptions(scope), signal }, id, revision);
}
export async function configureSupplierReferenceConnection(
  scope: SupplierSourceOrderScope,
  id: string,
  input: SupplierReferenceConnectionInput,
  signal?: AbortSignal,
) {
  const root = configurationRoot(scope, id);
  const body = SupplierReferenceConnectionInputContract.parse(input);
  if (Date.parse(body.expires_at) <= Date.parse(body.valid_from))
    throw new ApiError("invalid_request", "Expiry must follow the effective start.", 400);
  return fetchConfiguration(
    root,
    {
      ...membershipRequestOptions(scope),
      method: "PUT",
      body: JSON.stringify(body),
      signal,
    },
    id,
    body.expected_version + 1,
  );
}

const privatePageContract = z
  .object({
    data: z.array(SupplierReferenceConnectionConfigurationContract).max(50),
    page: z
      .object({ has_more: z.boolean(), next_cursor: z.string().min(1).max(4096).nullable() })
      .strict(),
  })
  .strict();
const privateListRequest = z
  .object({
    limit: z.number().int().min(1).max(50).default(50),
    cursor: z.string().min(1).max(4096).optional(),
  })
  .strict();
export type SupplierReferenceConfigurationPage = z.infer<typeof privatePageContract>;
export async function listSupplierReferenceConfigurations(
  scope: SupplierSourceOrderScope,
  request: { limit?: number; cursor?: string } = {},
  signal?: AbortSignal,
): Promise<SupplierReferenceConfigurationPage> {
  const source = configurationSourceRoot(scope);
  const parsed = privateListRequest.parse(request);
  const query = new URLSearchParams({ limit: String(parsed.limit) });
  if (parsed.cursor) query.set("cursor", parsed.cursor);
  const response = privatePageContract.safeParse(
    await privateConfigurationResponse(`${source}/supplier-reference-configurations?${query}`, {
      ...membershipRequestOptions(scope),
      signal,
    }),
  );
  if (!response.success) throw invalid();
  const value = response.data;
  if (
    value.data.length > parsed.limit ||
    value.page.has_more !== Boolean(value.page.next_cursor) ||
    (value.page.has_more && value.data.length !== parsed.limit) ||
    new Set(value.data.map((row) => row.id)).size !== value.data.length
  )
    throw invalid();
  for (const row of value.data) configuration(row, row.id);
  return value;
}
