"use client";

import { useEffect, useId, useRef } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import {
  capabilityForPanel,
  pharmacyKey,
  readPharmacyCatalogueMappingHistory,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCatalogueMapping,
  type PharmacyCatalogueMappingScope,
} from "@helivanta/api";
import { RefreshButton, RequestFailure } from "@helivanta/ui";
import { Button } from "@tesserix/web";
import { CatalogueMappingDetails } from "./catalogue-mapping-details";

type Props = {
  scope: PharmacyCatalogueMappingScope;
  profile: Pick<PharmacyCatalogueMapping, "profile_id" | "name">;
  onClose: () => void;
};
export function CatalogueMappingHistory(props: Props) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  if (
    permission.isLoading ||
    permission.subject !== props.scope.subject ||
    permission.tenantId?.toLowerCase() !== props.scope.tenantId.toLowerCase() ||
    !permission.can("pharmacy.catalogue.read") ||
    release.isLoading ||
    release.isTransitioning
  )
    return null;
  if (release.error)
    return (
      <RequestFailure
        message="Mapping history availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.catalogue_mapping_history"))
  )
    return null;
  return <History key={JSON.stringify([props.scope, props.profile.profile_id])} {...props} />;
}
function History({ scope, profile, onClose }: Props) {
  const id = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  const history = useInfiniteQuery({
    queryKey: pharmacyKey(scope, "catalogue-mapping-history", scope.subject, profile.profile_id),
    queryFn: ({ pageParam, signal }) =>
      readPharmacyCatalogueMappingHistory(scope, profile.profile_id, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (page) => page.page.next_cursor ?? undefined,
    retry: false,
    gcTime: 0,
    staleTime: 0,
  });
  const revisions = history.data?.pages.flatMap((page) => page.data) ?? [];
  return (
    <section aria-labelledby={id} className="space-y-3 rounded-md border p-3">
      <h6 id={id} ref={heading} tabIndex={-1} className="font-semibold">
        History of {profile.name}
      </h6>
      <p className="text-sm text-muted-foreground">
        Original revisions remain available after a rename or retirement. Viewing history does not
        apply bindings to the current source.
      </p>
      {history.isError ? (
        <RequestFailure
          message="Mapping revisions could not be read. Refresh to check the original history."
          error={history.error}
          retry={() => void history.refetch()}
        />
      ) : history.isPending ? (
        <p role="status">Reading mapping history…</p>
      ) : revisions.length === 0 ? (
        <p>No revisions were returned for this page.</p>
      ) : (
        <ol className="space-y-3">
          {revisions.map((mapping) => (
            <li key={mapping.id}>
              <CatalogueMappingDetails mapping={mapping} />
            </li>
          ))}
        </ol>
      )}
      {history.hasNextPage && (
        <Button
          type="button"
          disabled={history.isFetching}
          onClick={() => void history.fetchNextPage()}
        >
          Load more mapping revisions
        </Button>
      )}
      {!history.isPending && !history.isError && (
        <RefreshButton
          refresh={() => void history.refetch()}
          error={history.error}
          busy={history.isFetching}
        >
          Refresh mapping history
        </RefreshButton>
      )}
      <Button type="button" onClick={onClose}>
        Close mapping history
      </Button>
    </section>
  );
}
