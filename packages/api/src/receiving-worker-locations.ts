import {
  listOperatingWorkerLocations,
  type OperatingWorkerLocation,
  type OperatingWorkerScope,
} from "./operating-worker-locations";
export type ReceivingWorkerScope = OperatingWorkerScope;
export type ReceivingWorkerLocation = OperatingWorkerLocation;
export const receivingWorkerLocationsKey = (scope: ReceivingWorkerScope) =>
  ["iam", "receiving-worker-locations", scope.tenantId, scope.subject] as const;
export function listReceivingWorkerLocations(
  scope: ReceivingWorkerScope,
  cursor: string | null = null,
  signal?: AbortSignal,
) {
  return listOperatingWorkerLocations(
    "pharmacy-receiving-locations",
    ["pharmacy.inventory_receiver.v1"],
    scope,
    cursor,
    signal,
  );
}
