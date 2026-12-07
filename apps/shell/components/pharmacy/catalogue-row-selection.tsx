"use client";

import "@/lib/csp-zod";
import { useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  CatalogueImportSelectionInputContract,
  CatalogueSearchContract,
  capabilityForPanel,
  pharmacyKey,
  readPharmacyCatalogueSelectionHead,
  readPharmacyCatalogueSelectionHistory,
  searchPharmacyCatalogueSelectionCandidates,
  usePagedQuery,
  usePermissions,
  useReleaseCapabilities,
  type CatalogueProduct,
  type PharmacyCataloguePreview,
  type PharmacyCatalogueSelectionScope,
} from "@helivanta/api";
import {
  Field,
  LoadMore,
  Panel,
  RefreshButton,
  RequestFailure,
  useConfirmLeave,
  useLeaveGuard,
  useZodForm,
} from "@helivanta/ui";
import { Button, Input } from "@tesserix/web";
import { useCatalogueSelectionCommand } from "./use-catalogue-selection-command";

type Props = {
  scope: PharmacyCatalogueSelectionScope;
  preview: Pick<
    PharmacyCataloguePreview,
    | "id"
    | "batch_id"
    | "file_id"
    | "actor_subject"
    | "preview_version"
    | "source_version"
    | "source_sha256"
  >;
  currentSourceVersion: number;
  sourceRow: number;
};
export function CatalogueRowSelection(props: Props) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  if (
    permission.isLoading ||
    permission.tenantId?.toLowerCase() !== props.scope.tenantId.toLowerCase() ||
    permission.subject !== props.scope.subject ||
    props.preview.id.toLowerCase() !== props.scope.previewId.toLowerCase() ||
    props.preview.batch_id.toLowerCase() !== props.scope.batchId.toLowerCase() ||
    !permission.can("pharmacy.catalogue.read") ||
    props.preview.actor_subject !== props.scope.subject ||
    release.isLoading ||
    release.isTransitioning
  )
    return null;
  if (release.error)
    return (
      <RequestFailure
        message="Proposal availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.catalogue_row_selection"))
  )
    return null;
  return (
    <RowSelection
      key={JSON.stringify([props.scope, props.preview])}
      {...props}
      writable={permission.can("pharmacy.catalogue.write")}
    />
  );
}
function RowSelection({
  scope,
  preview,
  currentSourceVersion,
  sourceRow,
  writable,
}: Props & { writable: boolean }) {
  const id = useId();
  const command = useCatalogueSelectionCommand(scope, preview);
  const confirmLeave = useConfirmLeave();
  const [historyOpen, setHistoryOpen] = useState(false);
  const [searched, setSearched] = useState<string | null>(null);
  const [selection, setSelection] = useState<string | null>(null);
  const searchForm = useZodForm(CatalogueSearchContract.pick({ q: true }), { q: "" });
  const reasonForm = useZodForm(CatalogueImportSelectionInputContract.pick({ reason: true }), {
    reason: "",
  });
  const head = useQuery({
    queryKey: pharmacyKey(
      scope,
      "catalogue",
      "selection-head",
      scope.subject,
      scope.batchId,
      scope.previewId,
      scope.rowId,
    ),
    queryFn: ({ signal }) => readPharmacyCatalogueSelectionHead(scope, signal),
    retry: false,
    gcTime: 0,
    staleTime: 0,
  });
  const search = useQuery({
    queryKey: pharmacyKey(
      scope,
      "catalogue",
      "selection-search",
      scope.subject,
      scope.batchId,
      scope.previewId,
      scope.rowId,
      searched,
    ),
    queryFn: ({ signal }) => searchPharmacyCatalogueSelectionCandidates(scope, searched!, signal),
    enabled: searched !== null && writable && !command.reference && !command.receipt,
    retry: false,
    gcTime: 0,
    staleTime: 0,
  });
  const currentPreview = currentSourceVersion === preview.source_version;
  const held = !!command.reference;
  const frozen = command.busy || command.blocked || held || !!command.receipt;
  const matches = searched !== null && searchForm.watch("q").trim() === searched;
  const candidates = matches && !search.isFetching && !search.isError ? search.data : undefined;
  const chosen = candidates?.data.find((item) => item.version_id === selection);
  useLeaveGuard(
    ((!!selection || reasonForm.formState.isDirty) && !command.receipt) || held,
    "the catalogue row proposal",
    command.busy,
  );
  const latest = command.receipt ?? head.data?.selection;
  return (
    <Panel className="space-y-4">
      <h5 className="font-semibold">Source proposal for row {sourceRow}</h5>
      <p>
        This records a proposal only. It does not approve a medicine or change stock. Original row
        concerns still need review.
      </p>
      {!currentPreview && (
        <p role="status">
          Source preparation changed. This preview is retained history; new proposals are
          unavailable.
        </p>
      )}
      {head.isPending ? (
        <p role="status">Reading current proposal…</p>
      ) : head.isError ? (
        <RequestFailure
          message="The row proposal could not be read."
          error={head.error}
          retry={() => confirmLeave(() => void head.refetch())}
        />
      ) : (
        <>
          {latest ? (
            <div className="space-y-2">
              <p>Latest proposal revision {latest.version} · proposed only</p>
              <PackDetails source={latest.source} />
            </div>
          ) : (
            <p>No proposal recorded for this row.</p>
          )}
          <RefreshButton
            refresh={() =>
              confirmLeave(() => {
                setSelection(null);
                setSearched(null);
                reasonForm.reset({ reason: "" });
                void head.refetch();
              })
            }
            error={head.error}
            busy={head.isFetching || command.busy}
          >
            Refresh proposal
          </RefreshButton>
        </>
      )}
      {command.notice && <p role="status">{command.notice}</p>}
      {held && (
        <div className="space-y-3">
          <p>
            The original proposal is held for recovery. Leaving does not cancel it. The original
            reason is not stored in this browser.
          </p>
          <Button
            type="button"
            disabled={command.busy || command.blocked}
            onClick={() => void command.recover()}
          >
            Check original proposal
          </Button>
          {command.refused && writable && (
            <RefreshButton
              busy={command.busy || command.blocked}
              error={null}
              refresh={() => {
                void command.resetRefused().then(() => {
                  setSelection(null);
                  setSearched(null);
                  void head.refetch();
                });
              }}
            >
              Refresh refused proposal
            </RefreshButton>
          )}
        </div>
      )}
      {writable &&
        currentPreview &&
        !head.isPending &&
        !head.isError &&
        !command.receipt &&
        !held && (
          <form
            noValidate
            className="space-y-3"
            onSubmit={searchForm.handleSubmit(({ q }) => {
              if (frozen) return;
              setSelection(null);
              if (searched === q) void search.refetch();
              else setSearched(q);
            })}
          >
            <Field
              id={`${id}-search`}
              label="Published medicine name or barcode"
              error={searchForm.formState.errors.q?.message}
            >
              <Input
                id={`${id}-search`}
                disabled={frozen}
                {...searchForm.register("q", { onChange: () => setSelection(null) })}
              />
            </Field>
            <Button type="submit" disabled={frozen || search.isFetching}>
              Search published packs
            </Button>
          </form>
        )}
      {!held && !command.receipt && writable && currentPreview && !head.isError && (
        <>
          {searched !== null && search.isFetching && (
            <p role="status">Searching published packs…</p>
          )}
          {matches && search.isError && (
            <RequestFailure
              message="Published packs could not be read. Search again before choosing."
              error={search.error}
              retry={() => {
                setSelection(null);
                void search.refetch();
              }}
            />
          )}
          {candidates && (
            <>
              {candidates.data.length === 0 && (
                <p>No published packs match. Refine the search; no medicine has been selected.</p>
              )}
              {candidates.truncated && (
                <p role="status">More packs match. Refine the name or use the exact barcode.</p>
              )}
              <ul className="space-y-3">
                {candidates.data.map((item) => (
                  <li key={item.version_id} className="space-y-2">
                    <Button
                      type="button"
                      variant="outline"
                      className="h-auto max-w-full whitespace-normal text-left"
                      disabled={frozen}
                      aria-pressed={selection === item.version_id}
                      onClick={() => setSelection(item.version_id)}
                    >
                      Choose {item.brand_name} · {item.formulation_label} · {item.pack_size}{" "}
                      {item.unit_of_issue} · {item.manufacturer}
                    </Button>
                    <PackDetails source={item} />
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
      {writable &&
        !command.receipt &&
        !command.refused &&
        !command.blocked &&
        (held || (chosen && currentPreview && !head.isError && !head.isFetching)) && (
          <form
            noValidate
            className="space-y-3"
            onSubmit={reasonForm.handleSubmit(({ reason }) => {
              const original = command.reference;
              if (command.busy || (!original && !chosen)) return;
              void command.stage({
                preview_version: original?.preview_version ?? preview.preview_version,
                expected_version: original?.expected_version ?? head.data?.selection?.version ?? 0,
                version_id: original?.version_id ?? chosen!.version_id,
                formulation_version_id:
                  original?.formulation_version_id ?? chosen!.formulation_version_id,
                reason,
              });
            })}
          >
            <Field
              id={`${id}-reason`}
              label={held ? "Original proposal reason" : "Proposal reason"}
              error={reasonForm.formState.errors.reason?.message}
            >
              <Input
                id={`${id}-reason`}
                disabled={command.busy}
                {...reasonForm.register("reason")}
              />
            </Field>
            <p className="text-sm text-muted-foreground">
              Use at least five characters and at most 300 UTF-8 bytes.{" "}
              {held && "Re-enter the exact original reason to retry its original command."}
            </p>
            <Button type="submit" disabled={command.busy}>
              {held ? "Retry original proposal" : "Record proposal"}
            </Button>
          </form>
        )}
      <Button
        type="button"
        variant="outline"
        aria-expanded={historyOpen}
        onClick={() => setHistoryOpen(!historyOpen)}
      >
        {historyOpen ? "Hide proposal history" : "Show proposal history"}
      </Button>
      {historyOpen && <ProposalHistory scope={scope} />}
    </Panel>
  );
}
function PackDetails({ source }: { source: CatalogueProduct }) {
  return (
    <div className="space-y-1 text-sm">
      <p>
        {source.brand_name} · {source.formulation_label} · {source.pack_size} {source.unit_of_issue}{" "}
        · {source.manufacturer}
      </p>
      <p>
        Form: {source.dose_form} · Route: {source.route}
      </p>
      <p>Barcode: {source.gtin || "Not supplied"}</p>
      <ul>
        {source.ingredients.map((item) => (
          <li key={item.molecule_id}>
            {item.inn_name}: {item.strength_value} {item.strength_unit}
            {item.per_value !== null && item.per_unit !== null
              ? ` per ${item.per_value} ${item.per_unit}`
              : ""}
          </li>
        ))}
      </ul>
      <p>
        {source.source_name} · {source.source_version} · effective {source.valid_from} ·{" "}
        {source.licence_ref}
      </p>
      <p>
        Source schedule: {source.regulatory_class} · NDPS: {source.ndps ? "Yes" : "No"} · HSN:{" "}
        {source.hsn_code}
      </p>
      <p>Retained source facts require current eligibility and qualified review before use.</p>
    </div>
  );
}
function ProposalHistory({ scope }: { scope: PharmacyCatalogueSelectionScope }) {
  const history = usePagedQuery(
    pharmacyKey(
      scope,
      "catalogue",
      "selection-history",
      scope.subject,
      scope.batchId,
      scope.previewId,
      scope.rowId,
    ),
    (cursor, signal) => readPharmacyCatalogueSelectionHistory(scope, cursor, signal),
    { retry: false, gcTime: 0 },
  );
  const repeated =
    new Set(history.items.map((item) => item.id)).size !== history.items.length ||
    new Set(history.items.map((item) => item.version)).size !== history.items.length;
  if (history.isPending) return <p role="status">Reading proposal history…</p>;
  if (history.isError || repeated)
    return (
      <RequestFailure
        message="Proposal history could not be verified."
        error={history.error}
        retry={history.retry}
      />
    );
  return (
    <div className="space-y-3">
      {history.items.length === 0 ? (
        <p>No retained proposals.</p>
      ) : (
        <ol className="space-y-3">
          {history.items.map((item) => (
            <li key={item.id}>
              <p>Proposal revision {item.version} · proposed only</p>
              <PackDetails source={item.source} />
              <p>{item.input.reason}</p>
              <p>
                <time dateTime={item.created_at}>{item.created_at}</time>
              </p>
            </li>
          ))}
        </ol>
      )}
      <LoadMore
        hasMore={history.hasMore}
        isLoading={history.isFetchingMore}
        onClick={history.loadMore}
        label="Load more proposals"
      />
      <RefreshButton refresh={history.retry} error={history.error} busy={history.isRefreshing}>
        Refresh proposal history
      </RefreshButton>
    </div>
  );
}
