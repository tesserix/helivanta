"use client";

import "@/lib/csp-zod";
import { cataloguePreviewQuery } from "./catalogue-preview-query";
import { useCallback, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  capabilityForPanel,
  pharmacyKey,
  formatZonedDateTime,
  readPharmacyCataloguePreviewRows,
  usePagedQuery,
  type PharmacyCataloguePreview,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCatalogueSource,
  type PharmacyCataloguePreviewScope,
} from "@helivanta/api";
import { LoadMore, RefreshButton, RequestFailure, useConfirmLeave } from "@helivanta/ui";
import { CatalogueRowSelection } from "./catalogue-row-selection";
import { CatalogueValidationPanel } from "./catalogue-validation-panel";

import { Button } from "@tesserix/web";

type Source = Pick<PharmacyCatalogueSource, "id" | "file_id" | "sha256" | "source_version">;
type Props = { scope: PharmacyCataloguePreviewScope; source: Source; timeZone?: string };
export function CataloguePreviewReader({ scope, source, timeZone = "UTC" }: Props) {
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
        message="Preview availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (!release.available(capabilityForPanel("pharmacy.catalogue_retained_preview"))) return null;
  return (
    <LatestPreview
      key={JSON.stringify([
        scope.tenantId.toLowerCase(),
        scope.subject,
        scope.pharmacyId.toLowerCase(),
        scope.outletId.toLowerCase(),
        source.id,
        source.file_id,
        source.sha256,
        source.source_version,
      ])}
      scope={scope}
      source={source}
      timeZone={timeZone}
    />
  );
}
function LatestPreview({ scope, source, timeZone = "UTC" }: Props) {
  const confirmLeave = useConfirmLeave();
  const head = useQuery(cataloguePreviewQuery(scope, source));
  const receipt = head.data?.preview;
  const unbound =
    receipt &&
    (receipt.file_id.toLowerCase() !== source.file_id.toLowerCase() ||
      receipt.source_sha256 !== source.sha256);
  return (
    <section aria-label="Retained catalogue preview" className="space-y-3 border-t p-5">
      <h4 className="font-semibold">Retained catalogue preview</h4>
      <p className="text-sm text-muted-foreground">
        Staged source data only. This does not approve medicines or change stock.
      </p>
      {head.isPending ? (
        <p role="status">Loading retained preview…</p>
      ) : head.isError || unbound ? (
        <RequestFailure
          message="Retained preview could not be verified. Refresh the source before continuing."
          error={head.error}
          retry={() => confirmLeave(() => void head.refetch())}
        />
      ) : (
        <>
          {receipt ? (
            <SavedPreview
              key={receipt.id}
              scope={scope}
              source={source}
              preview={receipt}
              timeZone={timeZone}
            />
          ) : (
            <p>No retained preview for this source.</p>
          )}
          <RefreshButton
            refresh={() => confirmLeave(() => void head.refetch())}
            error={head.error}
            busy={head.isFetching}
          >
            Refresh retained preview
          </RefreshButton>
        </>
      )}
    </section>
  );
}

function SavedPreview({
  scope,
  source,
  preview,
  timeZone,
}: Props & { preview: PharmacyCataloguePreview }) {
  const [open, setOpen] = useState(false);
  const confirmLeave = useConfirmLeave();
  return (
    <div className="space-y-3">
      <h5 className="font-medium">Retained preview revision {preview.preview_version}</h5>
      {preview.source_version !== source.source_version && (
        <p role="status">
          Source preparation changed since this preview. Treat it as retained history.
        </p>
      )}
      <dl className="grid gap-3 text-sm sm:grid-cols-2">
        <div>
          <dt className="text-muted-foreground">Worksheet</dt>
          <dd>{preview.sheet_name || "CSV source"}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Created ({timeZone})</dt>
          <dd>
            <time dateTime={preview.created_at}>
              {formatZonedDateTime(preview.created_at, timeZone ?? "UTC")}
            </time>
          </dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Source rows staged</dt>
          <dd>{preview.row_count.toLocaleString()}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Rows needing attention</dt>
          <dd>{preview.blocking_row_count.toLocaleString()}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Blank rows ignored</dt>
          <dd>{preview.ignored_blank_rows.toLocaleString()}</dd>
        </div>
      </dl>
      <Button
        type="button"
        variant="outline"
        aria-expanded={open}
        onClick={() => confirmLeave(() => setOpen(!open))}
      >
        {open ? "Hide retained rows" : "Show retained rows"}
      </Button>
      {open && <PreviewRows scope={scope} source={source} preview={preview} />}
      <CatalogueValidationPanel
        scope={{ ...scope, batchId: source.id, previewId: preview.id }}
        preview={preview}
        currentSourceVersion={source.source_version}
      />
    </div>
  );
}
function PreviewRows({ scope, source, preview }: Props & { preview: PharmacyCataloguePreview }) {
  const [selectedRow, setSelectedRow] = useState<string | null>(null);
  const proposalTrigger = useRef<HTMLButtonElement | null>(null);
  const focusProposal = useCallback((node: HTMLElement | null) => node?.focus(), []);
  const confirmLeave = useConfirmLeave();
  const release = useReleaseCapabilities();
  const proposals =
    preview.actor_subject === scope.subject &&
    release.available(capabilityForPanel("pharmacy.catalogue_row_selection"));
  const rows = usePagedQuery(
    pharmacyKey(scope, "catalogue", "preview-rows", scope.subject, source.id, preview.id),
    (cursor, signal) =>
      readPharmacyCataloguePreviewRows(scope, source.id, preview.id, cursor, signal),
    { retry: false, gcTime: 0 },
  );
  const headers = new Map(preview.columns.map((binding) => [binding.field, binding.header]));
  const repeated =
    new Set(rows.items.map((row) => row.id.toLowerCase())).size !== rows.items.length ||
    new Set(rows.items.map((row) => row.source_row)).size !== rows.items.length;
  const invalid =
    repeated ||
    headers.size !== preview.columns.length ||
    new Set(preview.columns.map((binding) => binding.header)).size !== preview.columns.length ||
    rows.items.length > preview.row_count ||
    (!rows.isPending && !rows.hasMore && rows.items.length !== preview.row_count) ||
    (rows.hasMore && rows.items.length >= preview.row_count) ||
    rows.items.some(
      (row) =>
        new Set(row.fields.map((cell) => cell.field)).size !== row.fields.length ||
        row.fields.some((cell) => !headers.has(cell.field)),
    );
  const busy = rows.isPending || rows.isRefreshing || rows.isFetchingMore;
  if (rows.isPending) return <p role="status">Loading retained rows…</p>;
  if (rows.isError || invalid)
    return (
      <RequestFailure
        message="Retained rows could not be verified. Check your access or refresh the preview."
        error={rows.error}
        retry={rows.retry}
        busy={busy}
      />
    );
  if (rows.items.length === 0) return <p>This preview contains no staged source rows.</p>;
  const proposalRow = proposals ? rows.items.find((row) => row.id === selectedRow) : undefined;
  return (
    <div className="space-y-3">
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <caption className="sr-only">Original staged source rows</caption>
          <thead>
            <tr className="border-b">
              <th scope="col" className="p-3">
                Source row
              </th>
              <th scope="col" className="p-3">
                Local code candidate
              </th>
              <th scope="col" className="p-3">
                Original mapped values
              </th>
              <th scope="col" className="p-3">
                Issues needing attention
              </th>
              {proposals && (
                <th scope="col" className="p-3">
                  Source proposal
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {rows.items.map((row) => (
              <tr key={row.id} className="border-b align-top">
                <th scope="row" className="p-3 font-normal">
                  {row.source_row}
                </th>
                <td className="wrap-anywhere p-3">{row.local_code || "No local code candidate"}</td>
                <td className="min-w-48 p-3">
                  <dl className="space-y-2">
                    {row.fields.map((cell) => (
                      <div key={cell.field}>
                        <dt className="font-medium">
                          {headers.get(cell.field)}{" "}
                          <span className="font-normal text-muted-foreground">
                            ({cell.kind.replaceAll("_", " ")})
                          </span>
                        </dt>
                        <dd className="whitespace-pre-wrap wrap-anywhere">
                          {cell.text === "" ? "(empty value)" : cell.text}
                        </dd>
                      </div>
                    ))}
                  </dl>
                </td>
                <td className="min-w-48 p-3">
                  {row.source_issues.length === 0 && row.concerns.length === 0 ? (
                    "No recorded parser or mapping issues"
                  ) : (
                    <ul className="space-y-1">
                      {row.source_issues.map((issue, index) => (
                        <li key={`source-${index}`}>
                          Source: {issue.code.replaceAll("_", " ")} (column {issue.column})
                        </li>
                      ))}
                      {row.concerns.map((concern, index) => (
                        <li key={`mapping-${index}`}>
                          Mapping: {concern.code.replaceAll("_", " ")}
                          {concern.field
                            ? ` (${headers.get(concern.field) ?? concern.field.replaceAll("_", " ")})`
                            : ""}
                        </li>
                      ))}
                    </ul>
                  )}
                </td>
                {proposals && (
                  <td className="p-3">
                    <Button
                      type="button"
                      variant="outline"
                      aria-expanded={selectedRow === row.id}
                      onClick={(event) => {
                        const trigger = event.currentTarget;
                        confirmLeave(() => {
                          proposalTrigger.current = trigger;
                          setSelectedRow(selectedRow === row.id ? null : row.id);
                        });
                      }}
                    >
                      {selectedRow === row.id
                        ? `Close source proposal for row ${row.source_row}`
                        : `Review source proposal for row ${row.source_row}`}
                    </Button>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {proposalRow && (
        <section
          key={proposalRow.id}
          ref={focusProposal}
          tabIndex={-1}
          aria-label={`Source proposal for row ${proposalRow.source_row}`}
          className="min-w-0 space-y-3 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <CatalogueRowSelection
            scope={{
              ...scope,
              batchId: source.id,
              previewId: preview.id,
              rowId: proposalRow.id,
            }}
            preview={preview}
            currentSourceVersion={source.source_version}
            sourceRow={proposalRow.source_row}
          />
          <Button
            type="button"
            variant="outline"
            onClick={() =>
              confirmLeave(() => {
                setSelectedRow(null);
                proposalTrigger.current?.focus();
              })
            }
          >
            Close source proposal
          </Button>
        </section>
      )}
      <LoadMore
        hasMore={rows.hasMore}
        isLoading={busy}
        onClick={rows.loadMore}
        label="Load more retained rows"
      />
    </div>
  );
}
