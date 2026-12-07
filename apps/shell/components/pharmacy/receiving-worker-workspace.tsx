"use client";

import {
  capabilityForPage,
  capabilityForPanel,
  useReleaseCapabilities,
  listReceivingWorkerLocations,
  receivingWorkerLocationsKey,
  useApiQuery,
  usePagedQuery,
  useTenantTransition,
  type ReceivingWorkerScope,
} from "@helivanta/api";
import {
  LoadMore,
  PageHeading,
  Panel,
  PanelLink,
  RefreshButton,
  RequestFailure,
} from "@helivanta/ui";

export function ReceivingWorkerWorkspace() {
  const transition = useTenantTransition();
  const release = useReleaseCapabilities();
  const identity = useApiQuery<{ tenant_id: string; subject: string }>(
    ["iam", "me", "permissions"],
    "/iam/me/permissions",
    { enabled: !transition },
  );
  if (transition) return <p role="status">Changing workspace…</p>;
  if (identity.error)
    return (
      <RequestFailure
        message="Could not verify your active account."
        error={identity.error}
        retry={() => void identity.refetch()}
      />
    );
  if (!identity.data || identity.isFetching)
    return <p role="status">Checking receiving account…</p>;
  if (release.error)
    return (
      <RequestFailure
        message="Receiving availability could not be verified."
        error={release.error}
        retry={() => void release.refresh()}
      />
    );
  if (release.isLoading) return <p role="status">Checking receiving availability…</p>;
  if (
    !release.available(capabilityForPage("/pharmacy/working-receiving")) ||
    !release.available(capabilityForPanel("pharmacy.receiving_locations"))
  )
    return <p role="status">Receiving outlet discovery is not available in this workspace.</p>;
  const scope = { tenantId: identity.data.tenant_id, subject: identity.data.subject };
  return (
    <ReceivingLocations key={JSON.stringify(receivingWorkerLocationsKey(scope))} scope={scope} />
  );
}

function ReceivingLocations({ scope }: { scope: ReceivingWorkerScope }) {
  const locations = usePagedQuery(
    [...receivingWorkerLocationsKey(scope)],
    (cursor, signal) => listReceivingWorkerLocations(scope, cursor, signal),
    { retry: false, gcTime: 0 },
  );
  return (
    <div className="space-y-5">
      <PageHeading
        title="My receiving outlets"
        description="Choose an outlet with a current reviewed receiving duty. Receiving records stay in quarantine until an authorized release."
      />
      {locations.error ? (
        <RequestFailure
          message="Your current receiving outlets could not be verified."
          error={locations.error}
          retry={locations.retry}
        />
      ) : locations.isPending || locations.isRefreshing ? (
        <p role="status">Checking current receiving outlets…</p>
      ) : (
        <>
          <RefreshButton refresh={locations.retry} error={locations.error}>
            Refresh receiving outlets
          </RefreshButton>
          {locations.items.length === 0 && !locations.hasMore && (
            <Panel>
              <p>
                No current reviewed receiving duty is available to this account. Ask your employer
                to confirm your outlet assignment.
              </p>
            </Panel>
          )}
          <ul className="space-y-3" aria-label="Current receiving outlets">
            {locations.items.map((row) => (
              <li key={row.duty_id}>
                <PanelLink
                  href={`/pharmacy/pharmacies/${row.employer_id}/operating-locations/${row.location_id}/receiving`}
                >
                  <p className="font-medium">
                    Receive at {row.location_name} · {row.location_code}
                  </p>
                  <p>{row.employer_name}</p>
                  <p className="text-sm text-muted-foreground">{row.template_label}</p>
                </PanelLink>
              </li>
            ))}
          </ul>
          <LoadMore
            hasMore={locations.hasMore}
            isLoading={locations.isFetchingMore}
            onClick={locations.loadMore}
            label="Load more receiving outlets"
          />
        </>
      )}
    </div>
  );
}
