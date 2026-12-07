"use client";
import { useEffect, useRef, useState } from "react";

import {
  capabilityForPanel,
  getSupplierReferenceConfiguration,
  getSupplierReferenceWorkplace,
  listSupplierReferenceConfigurations,
  useApiQuery,
  usePagedQuery,
  useReleaseCapabilities,
  newSupplierWorkflowId,
  type SupplierReferenceConnectionConfiguration,
  type SupplierSourceOrderScope,
} from "@helivanta/api";
import {
  firstError,
  LoadMore,
  Panel,
  RefreshButton,
  RequestFailure,
  useConfirmLeave,
} from "@helivanta/ui";
import { Button } from "@tesserix/web";

import { SupplierReferenceEditor } from "./supplier-reference-editor";

type Props = { scope: SupplierSourceOrderScope };
function scopeKey(scope: SupplierSourceOrderScope) {
  return [
    "supplier-reference",
    scope.tenantId,
    scope.subject,
    scope.product,
    scope.organizationId,
    scope.locationId,
    scope.hospitalId ?? "",
    scope.departmentId ?? "",
  ];
}
export function SupplierReferenceConnections({ scope }: Props) {
  const release = useReleaseCapabilities();
  if (!release.available(capabilityForPanel("supplier.reference_configuration")))
    return <p role="status">Test supplier configuration is unavailable for this account.</p>;
  return <Connections key={scopeKey(scope).join(":")} scope={scope} />;
}
function Connections({ scope }: Props) {
  const key = scopeKey(scope);
  const confirm = useConfirmLeave();
  const [editing, setEditing] = useState<{
    id: string;
    initial?: SupplierReferenceConnectionConfiguration;
  } | null>(null);
  const [history, setHistory] = useState<{ id: string; revision: number; ceiling: number } | null>(
    null,
  );
  const [locked, setLocked] = useState(false),
    [busy, setBusy] = useState(false),
    [message, setMessage] = useState("");
  const messageRef = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (message) messageRef.current?.focus();
  }, [message]);

  const workplace = useApiQuery([...key, "workplace"], "/supply", {
    fetcher: (signal) => getSupplierReferenceWorkplace(scope, signal),
    retry: false,
    staleTime: 0,
    gcTime: 0,
  });
  const configurations = usePagedQuery(
    [...key, "configurations", workplace.data?.observed_at ?? "pending"],
    (cursor, signal) =>
      listSupplierReferenceConfigurations(
        scope,
        { limit: 20, ...(cursor ? { cursor } : {}) },
        signal,
      ),
    { enabled: workplace.isSuccess && !workplace.isError, gcTime: 0, retry: false },
  );
  const revision = useApiQuery(
    [...key, "history", history?.id, history?.revision, workplace.data?.observed_at],
    "/supply",
    {
      fetcher: (signal) =>
        getSupplierReferenceConfiguration(scope, history!.id, history!.revision, signal),
      enabled:
        history !== null && workplace.isSuccess && !workplace.isError && !configurations.isError,
      retry: false,
      staleTime: 0,
      gcTime: 0,
    },
  );
  const error = firstError(workplace.error, configurations.error, history ? revision.error : null);
  const available = Boolean(
    workplace.data && !error && !workplace.isPending && !configurations.isPending,
  );
  const refresh = () => {
    void workplace.refetch();
    configurations.retry();
    if (history) void revision.refetch();
  };
  return (
    <Panel aria-label="Test supplier connections" className="space-y-5">
      <h2 className="text-lg font-semibold">Test supplier connections</h2>
      <p className="text-sm text-muted-foreground">
        Synthetic supplier mode. Configuration status is separate from supplier acknowledgement and
        order approval.
      </p>
      {message && (
        <p role="status" ref={messageRef} tabIndex={-1}>
          {message}
        </p>
      )}
      {error ? (
        <RequestFailure
          message="Current workplace or supplier configurations could not be verified."
          error={error}
          retry={refresh}
          recheck="Check access again"
          busy={busy}
        />
      ) : !available ? (
        <p role="status">Loading the current supplier workplace…</p>
      ) : (
        <>
          <div className="space-y-1">
            <h3 className="font-semibold">{workplace.data!.organization_name}</h3>
            <p>{workplace.data!.location_name}</p>
            <p className="text-sm text-muted-foreground">
              Workplace timezone: {workplace.data!.time_zone}
            </p>
          </div>
          <RefreshButton
            error={error}
            refresh={refresh}
            busy={busy || workplace.isFetching || configurations.isRefreshing}
          >
            Refresh connections
          </RefreshButton>
          <Button
            type="button"
            disabled={locked || configurations.isRefreshing}
            onClick={() =>
              confirm(() => {
                setMessage("");
                setHistory(null);
                setEditing({ id: newSupplierWorkflowId() });
              })
            }
          >
            New test connection
          </Button>
          {!configurations.items.length ? (
            <p>No test supplier connections configured at this workplace.</p>
          ) : (
            <ul className="space-y-3">
              {configurations.items.map((row) => (
                <li key={row.id} className="space-y-1 rounded-md border p-3">
                  <h3 className="font-medium">{row.name}</h3>
                  <p>
                    {row.status === "active" ? "Active configuration" : "Disabled configuration"}
                  </p>
                  <p className="break-all text-sm">{row.endpoint}</p>
                  <Button
                    type="button"
                    variant="outline"
                    disabled={locked || configurations.isRefreshing || workplace.isFetching}
                    onClick={() =>
                      confirm(() => {
                        setMessage("");
                        setHistory(null);
                        setEditing({ id: row.id, initial: row });
                      })
                    }
                  >
                    Edit {row.name}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    disabled={locked || configurations.isRefreshing || workplace.isFetching}
                    onClick={() =>
                      confirm(() => {
                        setEditing(null);
                        setMessage("");
                        setHistory({ id: row.id, revision: row.version, ceiling: row.version });
                      })
                    }
                  >
                    View history for {row.name}
                  </Button>
                </li>
              ))}
            </ul>
          )}
          <LoadMore
            hasMore={configurations.hasMore}
            isLoading={locked || configurations.isFetchingMore}
            onClick={configurations.loadMore}
            label="Load more connections"
          />
          {history && (
            <Panel as="div" aria-label="Configuration history" className="space-y-3">
              <h3 className="font-semibold">Configuration history</h3>
              <p>
                Recorded revisions are read-only. Review the latest list before making a change.
              </p>
              {revision.isPending || revision.isFetching ? (
                <p role="status">Loading recorded revision…</p>
              ) : (
                revision.data && (
                  <div className="space-y-1">
                    <h4>Recorded revision {revision.data.version}</h4>
                    <p>{revision.data.name}</p>
                    <p>
                      {revision.data.status === "active"
                        ? "Recorded as active"
                        : "Recorded as disabled"}
                    </p>
                    <p className="break-all">{revision.data.endpoint}</p>
                    <p>
                      Effective from (UTC):{" "}
                      <time dateTime={revision.data.valid_from}>{revision.data.valid_from}</time>
                    </p>
                    <p>
                      Expires at (UTC):{" "}
                      <time dateTime={revision.data.expires_at}>{revision.data.expires_at}</time>
                    </p>
                    <p>
                      Recorded at (UTC):{" "}
                      <time dateTime={revision.data.recorded_at}>{revision.data.recorded_at}</time>
                    </p>
                  </div>
                )
              )}
              <div className="flex flex-wrap gap-3">
                <Button
                  type="button"
                  variant="outline"
                  disabled={revision.isFetching || history.revision <= 1}
                  onClick={() => setHistory({ ...history, revision: history.revision - 1 })}
                >
                  Earlier revision
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  disabled={revision.isFetching || history.revision >= history.ceiling}
                  onClick={() => setHistory({ ...history, revision: history.revision + 1 })}
                >
                  Later revision
                </Button>
                <Button type="button" variant="outline" onClick={() => setHistory(null)}>
                  Close history
                </Button>
              </div>
            </Panel>
          )}
        </>
      )}
      {editing && (
        <SupplierReferenceEditor
          key={`${editing.id}:${editing.initial?.version ?? 0}`}
          scope={scope}
          id={editing.id}
          initial={editing.initial}
          available={available}
          queryKey={key}
          onSaved={(recovered) => {
            setEditing(null);
            setMessage(
              recovered
                ? "Original configuration response recovered. Review the latest listed revision before editing."
                : "Configuration saved.",
            );
          }}
          onClose={() => setEditing(null)}
          onLocked={setLocked}
          onBusy={setBusy}
        />
      )}
    </Panel>
  );
}
