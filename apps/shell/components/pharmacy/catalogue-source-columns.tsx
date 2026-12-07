"use client";

import "@/lib/csp-zod";
import { CataloguePreviewMapper } from "./catalogue-preview-mapper";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  capabilityForPanel,
  pharmacyKey,
  readPharmacyCatalogueSourceColumns,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCatalogueSource,
  type PharmacyCatalogueSourceScope,
} from "@helivanta/api";
import {
  Field,
  RefreshButton,
  RequestFailure,
  SelectControl,
  useConfirmLeave,
} from "@helivanta/ui";

export function CatalogueSourceColumns({
  scope,
  source,
  writable = false,
}: {
  scope: PharmacyCatalogueSourceScope;
  source: PharmacyCatalogueSource;
  writable?: boolean;
}) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  if (
    permission.isLoading ||
    permission.tenantId?.toLowerCase() !== scope.tenantId.toLowerCase() ||
    permission.subject !== scope.subject ||
    !permission.can("pharmacy.catalogue.read") ||
    release.isLoading ||
    release.isTransitioning
  )
    return null;
  if (release.error)
    return (
      <RequestFailure
        message="Source inspection availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.catalogue_source_columns"))
  )
    return null;
  if (source.source_status !== "available" || source.sheet_names == null)
    return <p role="status">This source is not ready for inspection. Refresh import history.</p>;
  return (
    <SourceColumns
      key={JSON.stringify([scope, source.id, source.source_version, source.sha256])}
      scope={scope}
      source={source}
      writable={writable}
    />
  );
}
function SourceColumns({
  scope,
  source,
  writable,
}: {
  scope: PharmacyCatalogueSourceScope;
  source: PharmacyCatalogueSource;
  writable: boolean;
}) {
  const confirmLeave = useConfirmLeave();
  const csv = source.content_type === "text/csv";
  const [sheet, setSheet] = useState<string | null>(csv ? "" : null);
  const columns = useQuery({
    queryKey: pharmacyKey(
      scope,
      "catalogue",
      "source-columns",
      scope.subject,
      source.id,
      source.source_version,
      source.sha256,
      sheet,
    ),
    queryFn: ({ signal }) => readPharmacyCatalogueSourceColumns(scope, source, sheet!, signal),
    enabled: sheet !== null,
    retry: false,
    gcTime: 0,
  });
  return (
    <section aria-label="Source columns" className="space-y-3 border-t p-5">
      <h4 className="font-semibold">Source columns: {source.filename}</h4>
      <p className="text-sm text-muted-foreground">
        Inspect the original headers before mapping. This does not approve medicines or change
        stock.
      </p>
      {!csv && (
        <Field id="catalogue-source-sheet" label="Worksheet">
          <SelectControl
            id="catalogue-source-sheet"
            value={sheet ?? ""}
            placeholder="Choose a scanned worksheet"
            onValueChange={(value) => confirmLeave(() => setSheet(value))}
            options={(source.sheet_names ?? []).map((name) => ({ value: name, label: name }))}
          />
        </Field>
      )}
      {sheet === null ? (
        <p className="text-sm">Choose the worksheet to inspect its columns.</p>
      ) : columns.isError ? (
        <RequestFailure
          message="Source columns could not be loaded. Refresh import history if the source changed."
          error={columns.error}
          retry={columns.refetch}
        />
      ) : columns.isPending ? (
        <p role="status">Loading source columns…</p>
      ) : (
        <>
          <ol
            aria-label="Original source headers"
            className="list-inside list-decimal space-y-1 text-sm"
          >
            {columns.data.columns.map((column) => (
              <li key={column.position} className="wrap-anywhere">
                {column.header}
              </li>
            ))}
          </ol>
          <RefreshButton
            refresh={() => confirmLeave(() => void columns.refetch())}
            error={columns.error}
            busy={columns.isFetching}
          >
            Refresh source columns
          </RefreshButton>
          <CataloguePreviewMapper
            scope={scope}
            source={source}
            description={columns.data}
            writable={writable}
          />
        </>
      )}
    </section>
  );
}
