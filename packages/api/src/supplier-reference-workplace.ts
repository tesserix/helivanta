import { ApiError, apiFetch } from "./client";
import { membershipRequestOptions } from "./membership-commands";
import { SupplierReferenceWorkplaceContract } from "./supplier-exchange-contract";
import { supplierSourceWorkplaceRoot, type SupplierSourceOrderScope } from "./supplier-orders";

const invalid = () =>
  new ApiError(
    "supplier_reference_invalid",
    "The supplier workplace response could not be verified.",
    503,
  );
export async function getSupplierReferenceWorkplace(
  scope: SupplierSourceOrderScope,
  signal?: AbortSignal,
) {
  if (scope.hospitalId !== undefined || scope.departmentId !== undefined)
    throw new ApiError(
      "supplier_reference_scope_unsupported",
      "Choose an independent supplier premise or pharmacy outlet.",
      404,
    );
  const root = supplierSourceWorkplaceRoot(scope);
  const request = { ...membershipRequestOptions(scope), signal };
  try {
    const result = SupplierReferenceWorkplaceContract.safeParse(
      await apiFetch(`${root}/supplier-reference-workplace`, request),
    );
    if (
      !result.success ||
      result.data.source_product !== scope.product ||
      result.data.source_organization_id !== scope.organizationId ||
      result.data.source_location_id !== scope.locationId ||
      result.data.time_zone === "Local"
    )
      throw invalid();
    for (const label of [
      result.data.organization_name,
      result.data.location_name,
      result.data.location_code,
    ])
      if (!label.trim() || label !== label.trim()) throw invalid();
    new Intl.DateTimeFormat("en-IN", { timeZone: result.data.time_zone });
    return result.data;
  } catch (error) {
    if (error instanceof ApiError) throw error;
    if (error instanceof DOMException && error.name === "AbortError")
      throw new DOMException("The request was cancelled.", "AbortError");
    throw invalid();
  }
}
