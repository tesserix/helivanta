import { z } from "zod";
import { ApiError, apiFetch } from "./client";
import { membershipRequestOptions } from "./membership-commands";
import { SupplierReferenceConnectionChoiceContract } from "./supplier-exchange-contract";
import { supplierSourceWorkplaceRoot, type SupplierSourceOrderScope } from "./supplier-orders";

const choicePage = z
  .object({
    data: z.array(SupplierReferenceConnectionChoiceContract).max(50),
    page: z
      .object({ has_more: z.boolean(), next_cursor: z.string().min(1).max(4096).nullable() })
      .strict(),
  })
  .strict();
export type SupplierReferenceConnectionPage = z.infer<typeof choicePage>;

const requestContract = z
  .object({
    limit: z.number().int().min(1).max(50).default(50),
    cursor: z.string().min(1).max(4096).optional(),
  })
  .strict();
const invalid = () =>
  new ApiError(
    "supplier_reference_invalid",
    "The supplier connection response could not be verified.",
    503,
  );

export async function listSupplierReferenceConnections(
  scope: SupplierSourceOrderScope,
  request: { limit?: number; cursor?: string } = {},
  signal?: AbortSignal,
): Promise<SupplierReferenceConnectionPage> {
  if (scope.hospitalId !== undefined || scope.departmentId !== undefined)
    throw new ApiError(
      "supplier_reference_scope_unsupported",
      "Choose an independent supplier premise or pharmacy outlet.",
      404,
    );
  const root = supplierSourceWorkplaceRoot(scope);
  const parsed = requestContract.parse(request);
  const query = new URLSearchParams({ limit: String(parsed.limit) });
  if (parsed.cursor) query.set("cursor", parsed.cursor);
  const response = choicePage.safeParse(
    await apiFetch(`${root}/supplier-reference-connections?${query}`, {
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
  for (const row of value.data) {
    const at = Date.parse(row.observed_at);
    if (
      Date.parse(row.recorded_at) > at ||
      Date.parse(row.valid_from) > at ||
      Date.parse(row.expires_at) <= at
    )
      throw invalid();
  }
  return value;
}
