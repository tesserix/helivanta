"use client";
import { z } from "zod";
import {
  capabilityForPage,
  useApiQuery,
  useReleaseCapabilities,
  supplierStockWorkflowKey,
} from "@helivanta/api";
import { GuardedLink, PageHeading, RequestFailure } from "@helivanta/ui";
import { SourceFulfilment } from "./source-fulfilment";
import { SupplierReferenceConnections } from "./supplier-reference-connections";
const target = z
  .object({
    product: z.enum(["pharmacy", "supply"]),
    organizationId: z.uuid(),
    locationId: z.uuid(),
  })
  .strict();
export function SourceSupplierOperations({
  view = "fulfilment",
  ...props
}: {
  product: string;
  organizationId: string;
  locationId: string;
  view?: "connections" | "fulfilment";
}) {
  const identity = useApiQuery<{ tenant_id: string; subject: string; data?: string[] }>(
    ["iam", "me", "permissions"],
    "/iam/me/permissions",
  );
  const parsed = target.safeParse(props);
  if (!parsed.success) return <p role="alert">This supplier workplace link is invalid.</p>;
  if (identity.isError)
    return (
      <RequestFailure
        message="Your current supplier account could not be verified."
        error={identity.error}
        retry={identity.refetch}
      />
    );
  if (!identity.data) return <p role="status">Verifying your supplier workplace…</p>;
  const scope = {
    ...parsed.data,
    tenantId: identity.data.tenant_id,
    subject: identity.data.subject,
  };
  return (
    <div className="space-y-5">
      <PageHeading
        title={view === "connections" ? "Supplier test connections" : "Supplier fulfilment"}
        description={
          view === "connections"
            ? "Manage synthetic supplier connections and inspect recorded revisions at your current workplace."
            : "Fulfil hospital orders, inspect dispatched shipments and respond to hospital receiving under your current workplace duty."
        }
      />
      {view === "connections" ? (
        <SupplierReferenceConnections scope={scope} />
      ) : (
        <>
          {identity.data.data?.includes("supply.supplier_connection.read") &&
            identity.data.data.includes("supply.supplier_connection.configure") && (
              <ConnectionsLink
                product={scope.product}
                organizationId={scope.organizationId}
                locationId={scope.locationId}
              />
            )}
          <SourceFulfilment key={supplierStockWorkflowKey(scope).join(":")} scope={scope} />
        </>
      )}
    </div>
  );
}
function ConnectionsLink({
  product,
  organizationId,
  locationId,
}: {
  product: string;
  organizationId: string;
  locationId: string;
}) {
  const release = useReleaseCapabilities();
  const href = `/suppliers/stock-owners/${product}/organizations/${organizationId}/locations/${locationId}/supplier-connections`;
  if (!release.available(capabilityForPage(href))) return null;
  return (
    <GuardedLink className="text-primary underline underline-offset-4" href={href}>
      Manage test supplier connections
    </GuardedLink>
  );
}
