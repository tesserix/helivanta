"use client";

import { useQuery } from "@tanstack/react-query";
import {
  capabilityForPage,
  listReceivingWorkerLocations,
  receivingWorkerLocationsKey,
  useApiQuery,
  useReleaseCapabilities,
  useTenantTransition,
  type PermissionsResponse,
  type ReceivingWorkerScope,
} from "@helivanta/api";
import { PanelLink } from "@helivanta/ui";

const destination = "/pharmacy/working-receiving";

export function ReceivingWorkShortcut() {
  const transition = useTenantTransition();
  const release = useReleaseCapabilities();
  const identity = useApiQuery<PermissionsResponse>(
    ["iam", "me", "permissions"],
    "/iam/me/permissions",
    { enabled: !transition },
  );
  const current = identity.data;
  if (
    transition ||
    identity.error ||
    identity.isFetching ||
    !current?.tenant_id ||
    !current.subject ||
    release.error ||
    !release.available(capabilityForPage(destination))
  )
    return null;
  const scope = { tenantId: current.tenant_id, subject: current.subject };
  return (
    <CurrentReceivingWork key={JSON.stringify(receivingWorkerLocationsKey(scope))} scope={scope} />
  );
}

function CurrentReceivingWork({ scope }: { scope: ReceivingWorkerScope }) {
  const work = useQuery({
    queryKey: [...receivingWorkerLocationsKey(scope), "shortcut"],
    queryFn: ({ signal }) => listReceivingWorkerLocations(scope, null, signal),
    retry: false,
    staleTime: 0,
    gcTime: 0,
  });
  if (
    work.error ||
    work.isFetching ||
    !work.data ||
    (!work.data.data.length && !work.data.page.has_more)
  )
    return null;
  return (
    <nav aria-label="My receiving work" className="mb-6">
      <PanelLink href={destination}>
        <div className="font-medium">My receiving outlets</div>
        <p className="mt-1 text-sm text-muted-foreground">
          Choose a current reviewed duty to receive stock into quarantine.
        </p>
      </PanelLink>
    </nav>
  );
}
