import { ApiError, apiFetch, apiFetchResponse } from "./client";
import { membershipRequestOptions } from "./membership-commands";
import {
  SupplierReferencePreparationInputContract,
  SupplierReferencePreparationReceiptContract,
  type SupplierReferencePreparationInput,
} from "./supplier-exchange-contract";
import { supplierSourceOrdersRoot, type SupplierSourceOrderScope } from "./supplier-orders";

const evidenceIdentifier = SupplierReferencePreparationReceiptContract.shape.id.refine((value) =>
  /^[0-9a-f]{8}-[0-9a-f]{4}-[47][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(value),
);
const record = evidenceIdentifier.refine((value) => value[14] === "7");
const invalid = () =>
  new ApiError(
    "supplier_reference_invalid",
    "The supplier preparation receipt could not be verified. Recover the original preparation.",
    503,
  );
function preparationOrderRoot(scope: SupplierSourceOrderScope, order: string) {
  if (scope.hospitalId !== undefined || scope.departmentId !== undefined)
    throw new ApiError(
      "supplier_reference_scope_unsupported",
      "Choose an independent supplier premise or pharmacy outlet.",
      404,
    );
  return `${supplierSourceOrdersRoot(scope)}/${record.parse(order)}`;
}
function preparationRoot(scope: SupplierSourceOrderScope, order: string, id: string) {
  return `${preparationOrderRoot(scope, order)}/transmissions/${record.parse(id)}`;
}

export async function checkSupplierReferencePreparationAccess(
  scope: SupplierSourceOrderScope,
  order: string,
  signal?: AbortSignal,
) {
  const path = `${preparationOrderRoot(scope, order)}/transmission-preparation-access`;
  try {
    const response = await apiFetchResponse(path, { ...membershipRequestOptions(scope), signal });
    if (response.status !== 204) throw invalid();
  } catch (error) {
    if (error instanceof ApiError) throw error;
    if (error instanceof DOMException && error.name === "AbortError")
      throw new DOMException("The request was cancelled.", "AbortError");
    throw invalid();
  }
}
async function preparationResponse(path: string, init: RequestInit, order: string, id: string) {
  let value: unknown;
  try {
    value = await apiFetch<unknown>(path, init);
  } catch (error) {
    if (error instanceof ApiError) throw error;
    if (error instanceof DOMException && error.name === "AbortError")
      throw new DOMException("The request was cancelled.", "AbortError");
    throw invalid();
  }
  const result = SupplierReferencePreparationReceiptContract.safeParse(value);
  if (
    !result.success ||
    result.data.id !== id ||
    result.data.document.order_id !== order ||
    !evidenceIdentifier.safeParse(result.data.document.connection_id).success ||
    result.data.document.lines.some((line) => !evidenceIdentifier.safeParse(line.id).success) ||
    new Set(result.data.document.lines.map((line) => line.id)).size !==
      result.data.document.lines.length
  )
    throw invalid();
  return result.data;
}

export async function getSupplierReferencePreparation(
  scope: SupplierSourceOrderScope,
  order: string,
  id: string,
  signal?: AbortSignal,
) {
  return preparationResponse(
    preparationRoot(scope, order, id),
    { ...membershipRequestOptions(scope), signal },
    order,
    id,
  );
}

export async function prepareSupplierReferenceTransmission(
  scope: SupplierSourceOrderScope,
  order: string,
  id: string,
  input: SupplierReferencePreparationInput,
  signal?: AbortSignal,
) {
  const path = preparationRoot(scope, order, id);
  const body = SupplierReferencePreparationInputContract.parse(input);
  evidenceIdentifier.parse(body.intent.connection_id);
  const result = await preparationResponse(
    path,
    { ...membershipRequestOptions(scope), method: "PUT", body: JSON.stringify(body), signal },
    order,
    id,
  );
  if (
    result.source_order_version !== body.intent.expected_order_version ||
    result.connection_version !== body.intent.expected_connection_version ||
    result.document.connection_id !== body.intent.connection_id
  )
    throw invalid();
  return result;
}
