"use client";

import { z } from "zod";
import {
  enrollmentRequestOptions,
  useApiQuery,
  usePermissions,
  useTenantTransition,
} from "@helivanta/api";
import { PageHeading, RequestFailure } from "@helivanta/ui";
import { BusinessProfilePanel } from "./business-profile";

// The permission each kind's details have needed since #1767.
const PERMISSION = {
  hospital: "workforce.hospital.manage",
  pharmacy: "pharmacy.access.manage",
} as const;

// The owner's one-row read (#1938): the list's row and scoping, bounded to one id.
type Resource = { id: string; name: string; access_level: "reader" | "manager" };

// The dashboard prompt's destination (#1938): only this resource's organisation
// details, named, so nothing else on the page is mistaken for them. The id in
// the address is not authority; the owner API decides who may read it.
export function OrganisationDetailsPage({
  kind,
  resourceId,
}: {
  kind: "hospital" | "pharmacy";
  resourceId: string;
}) {
  const transition = useTenantTransition();
  const { can, tenantId, subject, isLoading } = usePermissions();
  // Fail closed: a viewer without the permission, or an address id that is not
  // one, gets no read at all.
  const allowed =
    !transition &&
    !isLoading &&
    !!tenantId &&
    !!subject &&
    can(PERMISSION[kind]) &&
    z.string().guid().safeParse(resourceId).success;
  const resource = useApiQuery<Resource>(
    ["organisation-details", kind, tenantId, subject, resourceId],
    kind === "hospital"
      ? `/workforce/hospitals/${resourceId}`
      : `/pharmacy/pharmacies/${resourceId}`,
    {
      enabled: allowed,
      gcTime: 0,
      request:
        kind === "hospital" && tenantId && subject
          ? enrollmentRequestOptions({ tenantId, subject })
          : { cache: "no-store" },
    },
  );
  if (transition || isLoading) return <p role="status">Loading organisation details…</p>;
  if (!allowed) return <p role="alert">Could not load organisation details.</p>;
  if (resource.isPending) return <p role="status">Loading organisation details…</p>;
  if (resource.error || resource.data?.id !== resourceId)
    return (
      <RequestFailure
        message="Could not load organisation details."
        retry={resource.refetch}
        error={resource.error}
      />
    );
  const manager = resource.data.access_level === "manager";
  return (
    <>
      <PageHeading
        title={resource.data.name}
        description={manager ? "Manager access" : "Read-only access"}
      />
      {/* Only a manager may read the details; the owner would refuse anyone else. */}
      {manager && (
        <BusinessProfilePanel
          key={`${tenantId}:${resourceId}`}
          tenantId={tenantId!}
          kind={kind}
          resourceId={resourceId}
          defaultOpen
        />
      )}
    </>
  );
}
