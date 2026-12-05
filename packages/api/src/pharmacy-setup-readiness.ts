import { useQuery } from "@tanstack/react-query";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { outletSetupReadinessSchema } from "./pharmacy-contract";
import { pharmacyRoot, pharmacyKey, type PharmacyScope } from "./pharmacy";

export type OutletSetupScope = PharmacyScope & AccountRequestScope;

export async function readOutletSetupReadiness(scope: OutletSetupScope, signal?: AbortSignal) {
  const result = outletSetupReadinessSchema.parse(
    await accountScopedRequest(scope, `${pharmacyRoot(scope)}/operating-readiness`, signal),
  );
  if (
    result.tenant_id !== scope.tenantId.toLowerCase() ||
    result.outlet_id !== scope.outletId.toLowerCase() ||
    new Set(result.checks.map((check) => check.code)).size !== 3 ||
    result.checks.find((check) => check.code === "professional_authority")?.status !== "unknown"
  )
    throw new Error("The current outlet setup evidence could not be verified.");
  return result;
}

export function useOutletSetupReadiness(scope: OutletSetupScope) {
  return useQuery({
    queryKey: pharmacyKey(scope, "operating-readiness", scope.subject),
    queryFn: ({ signal }) => readOutletSetupReadiness(scope, signal),
    staleTime: 0,
    gcTime: 0,
    retry: false,
  });
}
