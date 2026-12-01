"use client";

import { usePermissions, useTenantTransition } from "@helivanta/api";
import { BusinessProfilePanel } from "./business-profile";

// The permission each kind's details have needed since #1767; the owner API also
// requires hospital manager access and answers 404 otherwise.
const PERMISSION = {
  hospital: "workforce.hospital.manage",
  pharmacy: "pharmacy.access.manage",
} as const;

// The dashboard prompt's destination (#1938): only this resource's organisation
// details, opened, so nothing else on the page is mistaken for them. The id in
// the address is not authority; the owner API decides who may read it.
export function OrganisationDetailsPage({
  kind,
  resourceId,
}: {
  kind: "hospital" | "pharmacy";
  resourceId: string;
}) {
  const transition = useTenantTransition();
  const { can, tenantId, isLoading } = usePermissions();
  if (transition || isLoading) return <p role="status">Loading organisation details…</p>;
  // Fail closed: a viewer without the permission gets no read at all. The client
  // refuses an address id that is not a GUID before any request.
  if (!tenantId || !can(PERMISSION[kind]))
    return <p role="alert">Could not load organisation details.</p>;
  return (
    <BusinessProfilePanel
      key={`${tenantId}:${resourceId}`}
      tenantId={tenantId}
      kind={kind}
      resourceId={resourceId}
      defaultOpen
    />
  );
}
