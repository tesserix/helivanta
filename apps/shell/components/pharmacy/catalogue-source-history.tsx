"use client";

import "@/lib/csp-zod";
import { useState } from "react";
import { CataloguePreviewReader } from "./catalogue-preview-reader";
import { CatalogueSourceColumns } from "./catalogue-source-columns";
import {
  capabilityForPanel,
  formatZonedDateTime,
  pharmacyKey,
  readPharmacyCatalogueSources,
  usePagedQuery,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCatalogueSource,
  type PharmacyCatalogueSourceScope,
} from "@helivanta/api";
import { LoadMore, Panel, RefreshButton, RequestFailure, useConfirmLeave } from "@helivanta/ui";
import { Button } from "@tesserix/web";

const statusLabels: Record<PharmacyCatalogueSource["source_status"], string> = {
  upload_pending: "Upload pending",
  scan_pending: "Scan pending",
  available: "Ready for preview",
  rejected: "Source rejected",
  scan_error: "Scan unavailable",
};
export function CatalogueSourceHistoryPanel({
  scope,
  timeZone = "UTC",
  writable = false,
}: {
  scope: PharmacyCatalogueSourceScope;
  timeZone?: string;
  writable?: boolean;
}) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  const matches =
    permission.tenantId?.toLowerCase() === scope.tenantId.toLowerCase() &&
    permission.subject === scope.subject;
  if (
    !matches ||
    permission.isLoading ||
    release.isLoading ||
    release.isTransitioning ||
    !permission.can("pharmacy.catalogue.read")
  )
    return null;
  if (release.error)
    return (
      <Panel>
        <h3 className="font-semibold">Catalogue import history</h3>
        <RequestFailure
          message="Import availability could not be checked."
          error={release.error}
          retry={release.refresh}
        />
      </Panel>
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.catalogue_import_history"))
  )
    return null;
  return (
    <SourceHistory
      key={JSON.stringify([
        scope.tenantId.toLowerCase(),
        scope.subject,
        scope.pharmacyId.toLowerCase(),
        scope.outletId.toLowerCase(),
      ])}
      scope={scope}
      timeZone={timeZone}
      writable={writable}
    />
  );
}
function SourceHistory({
  scope,
  timeZone,
  writable,
}: {
  scope: PharmacyCatalogueSourceScope;
  timeZone: string;
  writable: boolean;
}) {
  const release = useReleaseCapabilities();
  const confirmLeave = useConfirmLeave();
  const [selected, setSelected] = useState<string | null>(null);
  const inspect = release.available(capabilityForPanel("pharmacy.catalogue_source_columns"));
  const history = usePagedQuery(
    pharmacyKey(scope, "catalogue", "source-history", scope.subject),
    (cursor, signal) => readPharmacyCatalogueSources(scope, cursor, signal),
    { retry: false, gcTime: 0 },
  );
  const repeated =
    new Set(history.items.map((row) => row.id.toLowerCase())).size !== history.items.length ||
    new Set(history.items.map((row) => row.file_id.toLowerCase())).size !== history.items.length;
  const failed = history.isError || repeated;
  const selectedSource =
    inspect && !failed && !history.isPending
      ? history.items.find((row) => row.id === selected && row.source_status === "available")
      : undefined;
  const busy = history.isPending || history.isRefreshing || history.isFetchingMore;
  return (
    <Panel flush aria-labelledby="catalogue-source-history-heading">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b p-5">
        <div>
          <h3 id="catalogue-source-history-heading" className="font-semibold">
            Catalogue import history
          </h3>
          <p className="mt-1 text-sm text-muted-foreground">
            Source preparation and scan status for this outlet. Refresh to check for updates.
          </p>
        </div>
        {!failed && (
          <RefreshButton
            refresh={() => confirmLeave(() => void history.retry())}
            error={history.error}
            busy={busy}
          >
            Refresh import history
          </RefreshButton>
        )}
      </div>
      {history.isPending ? (
        <p role="status" className="p-5 text-sm">
          Loading import history…
        </p>
      ) : failed ? (
        <div className="p-5">
          <RequestFailure
            message={
              repeated
                ? "Import history could not be verified."
                : "Import history could not be loaded."
            }
            error={history.error}
            retry={history.retry}
            busy={busy}
          />
        </div>
      ) : history.items.length === 0 ? (
        <p className="p-5 text-sm text-muted-foreground">
          No retained catalogue sources for this outlet.
        </p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <caption className="sr-only">Retained catalogue import sources</caption>
            <thead>
              <tr className="border-b">
                <th scope="col" className="p-3">
                  Source file
                </th>
                <th scope="col" className="p-3">
                  Preparation status
                </th>
                <th scope="col" className="p-3">
                  Created ({timeZone})
                </th>
                {inspect && (
                  <th scope="col" className="p-3">
                    Inspect
                  </th>
                )}
              </tr>
            </thead>
            <tbody>
              {history.items.map((row) => (
                <tr key={row.id} className="border-b last:border-0">
                  <th scope="row" className="p-3 font-normal">
                    <span className="wrap-anywhere font-medium">{row.filename}</span>
                    <span className="mt-1 block text-xs text-muted-foreground">
                      {row.size.toLocaleString()} bytes
                    </span>
                  </th>
                  <td className="p-3">{statusLabels[row.source_status]}</td>
                  <td className="whitespace-nowrap p-3">
                    <time dateTime={row.created_at}>
                      {formatZonedDateTime(row.created_at, timeZone)}
                    </time>
                  </td>
                  {inspect && (
                    <td className="p-3">
                      {row.source_status === "available" && (
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          aria-label={`Inspect ${row.filename}`}
                          aria-pressed={selected === row.id}
                          onClick={() =>
                            confirmLeave(() => setSelected(selected === row.id ? null : row.id))
                          }
                        >
                          {selected === row.id ? "Close source" : "Inspect source"}
                        </Button>
                      )}
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {selectedSource && (
        <>
          <CatalogueSourceColumns scope={scope} source={selectedSource} writable={writable} />
          <CataloguePreviewReader scope={scope} source={selectedSource} timeZone={timeZone} />
        </>
      )}
      {!history.isPending && !failed && (
        <LoadMore
          hasMore={history.hasMore}
          isLoading={busy}
          onClick={history.loadMore}
          label="Load more import sources"
        />
      )}
    </Panel>
  );
}
