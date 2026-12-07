"use client";

import "@/lib/csp-zod";
import { useEffect, useId, useRef, useState } from "react";
import {
  pharmacyKey,
  readPharmacyCatalogueValidationRows,
  usePagedQuery,
  capabilityForPanel,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCataloguePreview,
  type PharmacyCatalogueValidationScope,
  type PharmacyCatalogueValidationPreviewScope,
} from "@helivanta/api";
import { LoadMore, RequestFailure, useConfirmLeave, useLeaveGuard } from "@helivanta/ui";
import { Button } from "@tesserix/web";
import { useCatalogueValidationCommand } from "./use-catalogue-validation-command";

type Props = {
  scope: PharmacyCatalogueValidationPreviewScope;
  preview: Pick<
    PharmacyCataloguePreview,
    "id" | "batch_id" | "outlet_id" | "actor_subject" | "preview_version" | "source_version"
  >;
  currentSourceVersion: number;
};
export function CatalogueValidationPanel(props: Props) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  if (
    permission.isLoading ||
    permission.tenantId?.toLowerCase() !== props.scope.tenantId.toLowerCase() ||
    permission.subject !== props.scope.subject ||
    !permission.can("pharmacy.catalogue.read") ||
    props.preview.actor_subject !== props.scope.subject ||
    props.preview.id.toLowerCase() !== props.scope.previewId.toLowerCase() ||
    props.preview.batch_id.toLowerCase() !== props.scope.batchId.toLowerCase() ||
    props.preview.outlet_id.toLowerCase() !== props.scope.outletId.toLowerCase() ||
    release.isLoading ||
    release.isTransitioning
  )
    return null;
  if (release.error)
    return (
      <RequestFailure
        message="Identity check availability could not be verified."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (!release.available(capabilityForPanel("pharmacy.catalogue_identity_validation"))) return null;
  return (
    <IdentityCheck
      key={JSON.stringify([
        props.scope.tenantId.toLowerCase(),
        props.scope.subject,
        props.scope.pharmacyId.toLowerCase(),
        props.scope.outletId.toLowerCase(),
        props.scope.batchId.toLowerCase(),
        props.scope.previewId.toLowerCase(),
        props.preview.preview_version,
        props.preview.source_version,
      ])}
      {...props}
      writable={permission.can("pharmacy.catalogue.write")}
    />
  );
}
function IdentityCheck({
  scope,
  preview,
  currentSourceVersion,
  writable,
}: Props & { writable: boolean }) {
  const command = useCatalogueValidationCommand(scope, preview.preview_version);
  const progressId = useId();
  const pause = useRef(command.pause);
  const [resultsOpen, setResultsOpen] = useState(false);
  const confirmLeave = useConfirmLeave();
  const currentPreview = currentSourceVersion === preview.source_version;
  const mayWrite = writable && currentPreview;
  const previouslyWritable = useRef(mayWrite);
  useEffect(() => {
    if (previouslyWritable.current && !mayWrite) pause.current();
    previouslyWritable.current = mayWrite;
  }, [mayWrite]);
  function refresh() {
    setResultsOpen(false);
    void command.load();
  }
  const reference = command.reference;
  const pending = !!reference && (!reference.prepared || !!reference.chunk);
  useLeaveGuard(pending || command.busy, "the medicine identity check", command.busy);
  const frozen = command.busy || command.blocked;
  const status = command.progress;
  const terminal =
    status &&
    ["empty", "review_required", "source_changed", "input_changed"].includes(status.state);
  const preparable = !reference || (!pending && !reference.refused && terminal);
  const runnable =
    reference?.prepared &&
    !pending &&
    !reference.refused &&
    status &&
    (status.state === "prepared" || status.state === "processing");
  return (
    <section
      aria-label="Medicine identity check"
      className="space-y-3 border-t pt-4"
      aria-busy={command.busy}
    >
      <h5 className="font-semibold">Medicine identity check</h5>
      <p className="text-sm text-muted-foreground">
        Check source identity, then review the results. Import approval is not available here.
      </p>
      {!currentPreview && (
        <p role="status">
          Source preparation changed. This is retained history; prepare a current preview to
          continue.
        </p>
      )}
      {command.blocked && (
        <p role="alert">
          This check cannot be retained in the current browser context. Keep this tab open and check
          browser storage access.
        </p>
      )}
      {command.notice && <p role="status">{command.notice}</p>}
      {!!command.error && (
        <RequestFailure
          message="Identity status could not be verified. The original check is retained."
          error={command.error}
          retry={() => void command.load()}
          busy={command.busy}
        />
      )}
      {pending && <p role="status">The original result needs confirmation before continuing.</p>}
      {reference?.refused && (
        <p role="status">
          The check was refused. Reconcile the original result before starting another check.
        </p>
      )}
      {command.loaded && !command.receipt && <p>No saved identity check for this preview.</p>}
      {status && (
        <div className="space-y-2">
          {status.state === "review_required" ? (
            <p role="status">Identity check finished. Review required.</p>
          ) : status.state === "source_changed" || status.state === "input_changed" ? (
            <p role="status">
              The source or its inputs changed. Review them and start a new check before relying on
              these retained results.
            </p>
          ) : status.state === "empty" ? (
            <p>This preview has no retained rows to check.</p>
          ) : (
            <p role="status">
              Identity check is {status.state === "prepared" ? "prepared" : "in progress"}.
            </p>
          )}
          {status.row_count > 0 && (
            <>
              <label htmlFor={progressId}>
                Last confirmed progress: {status.processed_row_count.toLocaleString()} of{" "}
                {status.row_count.toLocaleString()} rows
              </label>
              <progress
                id={progressId}
                max={status.row_count}
                value={status.processed_row_count}
                className="block w-full"
              />
            </>
          )}
          <dl className="grid gap-3 text-sm sm:grid-cols-3">
            <div>
              <dt>Identity matches</dt>
              <dd>{status.matched_row_count.toLocaleString()}</dd>
            </div>
            <div>
              <dt>Unresolved rows</dt>
              <dd>{status.review_row_count.toLocaleString()}</dd>
            </div>
            <div>
              <dt>Rows needing correction</dt>
              <dd>{status.rejected_row_count.toLocaleString()}</dd>
            </div>
          </dl>
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" disabled={frozen} onClick={refresh}>
          Check saved identity status
        </Button>
        {writable && currentPreview && preparable && (
          <Button type="button" disabled={frozen} onClick={() => void command.prepare()}>
            {reference ? "Prepare a new identity check" : "Prepare identity check"}
          </Button>
        )}
        {writable && currentPreview && runnable && (
          <Button type="button" disabled={frozen} onClick={() => void command.process()}>
            Run identity check
          </Button>
        )}
        {writable && currentPreview && pending && !reference?.refused && (
          <Button
            type="button"
            variant="outline"
            disabled={frozen}
            onClick={() => void command.retryOriginal()}
          >
            Retry original check
          </Button>
        )}
        {reference?.refused && (
          <Button
            type="button"
            variant="outline"
            disabled={frozen}
            onClick={() => void command.resetRefused()}
          >
            Reconcile refused check
          </Button>
        )}
        {command.loaded && status && status.processed_row_count > 0 && (
          <Button
            type="button"
            variant="outline"
            disabled={frozen}
            aria-expanded={resultsOpen}
            onClick={() => confirmLeave(() => setResultsOpen(!resultsOpen))}
          >
            {resultsOpen ? "Hide identity results" : "Show identity results"}
          </Button>
        )}
        {command.busy && (
          <Button type="button" variant="outline" onClick={command.pause}>
            Stop waiting
          </Button>
        )}
      </div>
      {resultsOpen && command.loaded && !command.busy && command.receipt && status && (
        <IdentityRows
          key={JSON.stringify([command.receipt.id, status.processed_row_count, status.state])}
          scope={{ ...scope, validationId: command.receipt.id }}
          expectedCount={status.processed_row_count}
          refresh={refresh}
        />
      )}
    </section>
  );
}

function IdentityRows({
  scope,
  expectedCount,
  refresh,
}: {
  scope: PharmacyCatalogueValidationScope;
  expectedCount: number;
  refresh: () => void;
}) {
  const rows = usePagedQuery(
    pharmacyKey(
      scope,
      "catalogue",
      "validation-rows",
      scope.subject,
      scope.batchId,
      scope.previewId,
      scope.validationId,
      expectedCount,
    ),
    (cursor, signal) => readPharmacyCatalogueValidationRows(scope, cursor, signal),
    { retry: false, gcTime: 0 },
  );
  const invalid =
    new Set(rows.items.map((row) => row.row_id.toLowerCase())).size !== rows.items.length ||
    rows.items.some(
      (row, index) => index > 0 && row.source_row <= rows.items[index - 1]!.source_row,
    ) ||
    rows.items.length > expectedCount ||
    (!rows.isPending && !rows.hasMore && rows.items.length !== expectedCount) ||
    (rows.hasMore && rows.items.length >= expectedCount);
  if (rows.isPending) return <p role="status">Loading retained identity results…</p>;
  if (rows.isError || invalid)
    return (
      <RequestFailure
        message="Identity results changed or could not be verified. Check saved status and reopen the results."
        error={rows.error}
        retry={refresh}
      />
    );
  return (
    <div className="space-y-3">
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <caption className="text-left text-muted-foreground">
            Retained identity results. Review is required before import.
          </caption>
          <thead>
            <tr>
              <th scope="col" className="p-3">
                Source row
              </th>
              <th scope="col" className="p-3">
                Identity result
              </th>
              <th scope="col" className="p-3">
                Source candidate
              </th>
              <th scope="col" className="p-3">
                Attention
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.items.map((row) => (
              <tr key={row.row_id} className="border-b align-top">
                <th scope="row" className="p-3 font-normal">
                  {row.source_row}
                </th>
                <td className="p-3">
                  {row.status === "matched"
                    ? "Identity matched; review required"
                    : row.status === "invalid"
                      ? "Needs correction"
                      : "Needs review"}
                </td>
                <td className="p-3">
                  {row.source ? (
                    <>
                      <p>{row.source.brand_name}</p>
                      <p>{row.source.formulation_label}</p>
                    </>
                  ) : (
                    "No source identity recorded"
                  )}
                </td>
                <td className="p-3">
                  {row.truncated && <p>Candidate search is incomplete.</p>}
                  {row.source_issues.length || row.concerns.length ? (
                    <ul>
                      {row.source_issues.map((issue, index) => (
                        <li key={`source-${index}`}>{issue.code.replaceAll("_", " ")}</li>
                      ))}
                      {row.concerns.map((concern, index) => (
                        <li key={`concern-${index}`}>{concern.code.replaceAll("_", " ")}</li>
                      ))}
                    </ul>
                  ) : (
                    "No recorded identity issue"
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <LoadMore
        hasMore={rows.hasMore}
        isLoading={rows.isFetchingMore || rows.isRefreshing}
        onClick={rows.loadMore}
        label="Load more identity results"
      />
    </div>
  );
}
