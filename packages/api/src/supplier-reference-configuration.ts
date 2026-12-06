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
function configurationRoot(scope: SupplierSourceOrderScope, id: string) {
  if (scope.hospitalId !== undefined || scope.departmentId !== undefined)
    throw new ApiError(
      "supplier_reference_scope_unsupported",
      "Choose an independent supplier premise or pharmacy outlet.",
      404,
    );
  return `${supplierSourceWorkplaceRoot(scope)}/supplier-reference-connections/${identifier.parse(id)}`;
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
    !validEndpoint(result.data.endpoint) ||
    (revision !== undefined && result.data.version !== revision) ||
    Date.parse(result.data.expires_at) <= Date.parse(result.data.valid_from)
  )
    throw invalid();
  return result.data;
}
async function fetchConfiguration(path: string, init: RequestInit, id: string, revision?: number) {
  try {
    return configuration(await apiFetch(path, init), id, revision);
  } catch (error) {
    if (error instanceof ApiError) throw error;
    if (error instanceof DOMException && error.name === "AbortError")
      throw new DOMException("The request was cancelled.", "AbortError");
    throw invalid();
  }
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
