import {
  listOperatingWorkerLocations,
  type OperatingWorkerLocation,
  type OperatingWorkerScope,
} from "./operating-worker-locations";
export type StocktakeWorkerScope = OperatingWorkerScope;
export type StocktakeWorkerLocation = OperatingWorkerLocation;
export const stocktakeWorkerLocationsKey = (scope: StocktakeWorkerScope) =>
  ["iam", "stocktake-worker-locations", scope.tenantId, scope.subject] as const;
export function listStocktakeWorkerLocations(
  scope: StocktakeWorkerScope,
  cursor: string | null = null,
  signal?: AbortSignal,
) {
  return listOperatingWorkerLocations(
    "pharmacy-stocktake-locations",
    [
      "pharmacy.stocktake_reader.v1",
      "pharmacy.stocktake_counter.v1",
      "pharmacy.stocktake_reviewer.v1",
    ],
    scope,
    cursor,
    signal,
  );
}
