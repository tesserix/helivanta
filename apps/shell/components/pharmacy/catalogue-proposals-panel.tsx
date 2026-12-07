"use client";

import {
  capabilityForPage,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyActorScope,
} from "@helivanta/api";
import { RequestFailure } from "@helivanta/ui";
import { CatalogueSourceUploadPanel } from "./catalogue-source-upload";
import { CatalogueSourceHistoryPanel } from "./catalogue-source-history";

export function CatalogueProposalsPanel({
  scope,
  writable,
  timeZone,
}: {
  scope: PharmacyActorScope;
  writable: boolean;
  timeZone: string;
}) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  if (permission.isLoading || release.isLoading || release.isTransitioning)
    return <p role="status">Checking catalogue proposals…</p>;
  if (
    permission.tenantId?.toLowerCase() !== scope.tenantId.toLowerCase() ||
    permission.subject !== scope.subject ||
    !permission.can("pharmacy.catalogue.read")
  )
    return <p>You do not have access to catalogue proposals.</p>;
  if (release.error)
    return (
      <RequestFailure
        message="Catalogue proposal availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (!release.available(capabilityForPage("/pharmacy/catalogue-proposals")))
    return <p>Catalogue proposals are unavailable.</p>;
  return (
    <div className="space-y-6">
      <p>
        Prepare a private source, inspect its retained rows and record deliberate published-pack
        proposals. Review, approval and stock changes are separate actions.
      </p>
      <CatalogueSourceUploadPanel scope={scope} writable={writable} />
      <CatalogueSourceHistoryPanel scope={scope} timeZone={timeZone} writable={writable} />
    </div>
  );
}
