"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  capabilityForPanel,
  formatZonedDateTime,
  pharmacyKey,
  readPharmacyTemplateList,
  readPharmacyTemplateHistory,
  readPharmacyTemplateSnapshot,
  usePagedQuery,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyTemplateRevision,
  type PharmacyTemplateScope,
} from "@helivanta/api";
import { AccountName, Panel, RequestFailure, RefreshButton } from "@helivanta/ui";
import { Button } from "@tesserix/web";
import { TemplateEditor } from "./template-editor";

function refusesScope(error: unknown) {
  return (
    error instanceof ApiError &&
    ([401, 403, 404].includes(error.status) || error.code === "session_changed")
  );
}
export function TemplateCataloguePanel({
  scope,
  timeZone = "UTC",
  writable = false,
}: {
  scope: PharmacyTemplateScope;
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
        <RequestFailure
          message="Template availability could not be checked."
          error={release.error}
          retry={release.refresh}
        />
      </Panel>
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.templates"))
  )
    return null;
  return (
    <TemplateWorkspace
      key={`${scope.tenantId}:${scope.subject}:${scope.pharmacyId}:${scope.outletId}`}
      scope={scope}
      timeZone={timeZone}
      writable={
        writable &&
        permission.can("pharmacy.catalogue.write") &&
        release.available(capabilityForPanel("pharmacy.template_editor"))
      }
    />
  );
}
function TemplateWorkspace({
  scope,
  timeZone,
  writable,
}: {
  scope: PharmacyTemplateScope;
  timeZone: string;
  writable: boolean;
}) {
  const queryClient = useQueryClient();
  const [editor, setEditor] = useState<
    | "new"
    | {
        revision: PharmacyTemplateRevision;
        snapshot: import("@helivanta/api").PharmacyTemplateSnapshot;
      }
    | null
  >(null);
  const [selected, setSelected] = useState<PharmacyTemplateRevision | null>(null);
  const [checking, setChecking] = useState(false);
  const [checkError, setCheckError] = useState<unknown>(null);
  const sourceError = useCallback((error: unknown) => {
    if (refusesScope(error)) setCheckError(error);
  }, []);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const base = pharmacyKey(scope, "templates", scope.subject);
  const listKey = [...base, "list"];
  const list = usePagedQuery(
    listKey,
    (cursor, signal) => readPharmacyTemplateList(scope, cursor ?? null, signal),
    { gcTime: 0, retry: false },
  );
  const history = usePagedQuery(
    [...base, "history", selected?.template_id ?? null],
    (cursor, signal) => {
      if (!selected) throw new Error("Choose a template first.");
      return readPharmacyTemplateHistory(scope, selected.template_id, cursor ?? null, signal);
    },
    { enabled: !!selected, gcTime: 0, retry: false },
  );
  const original = useQuery({
    queryKey: [...base, "sources", selected?.template_id ?? null, selected?.id ?? null],
    queryFn: ({ signal }) => {
      if (!selected) throw new Error("Choose a recorded version first.");
      return readPharmacyTemplateSnapshot(scope, selected, signal);
    },
    enabled: !!selected,
    gcTime: 0,
    retry: false,
    placeholderData: undefined,
  });
  const refusal = [list.error, history.error, original.error, checkError].find(refusesScope);
  async function recheck() {
    if (checking) return;
    setChecking(true);
    setCheckError(null);
    try {
      const fresh = await readPharmacyTemplateList(scope);
      if (!alive.current) return;
      queryClient.removeQueries({ queryKey: base });
      queryClient.setQueryData(listKey, { pages: [fresh], pageParams: [null] });
      setSelected(null);
      setEditor(null);
    } catch (error) {
      if (alive.current) setCheckError(error);
    } finally {
      if (alive.current) setChecking(false);
    }
  }
  if (refusal || checkError)
    return (
      <Panel>
        <RequestFailure
          message="Template access could not be verified."
          refused="Template records are not available to your current account in this outlet."
          error={refusal ?? checkError}
          retry={recheck}
          recheck="Check current template access"
          busy={checking}
        />
      </Panel>
    );
  if (checking)
    return (
      <Panel>
        <p role="status">Checking current template access…</p>
      </Panel>
    );
  return (
    <Panel className="space-y-4">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h3 className="font-semibold">Template configurations</h3>
          <p className="text-sm text-muted-foreground">
            Recorded item requirements. Treatment and stock issue require their own authorization.
          </p>
        </div>
        <RefreshButton
          refresh={list.retry}
          error={list.error}
          busy={list.isPending || list.isRefreshing}
        >
          Refresh templates
        </RefreshButton>
      </div>
      {writable && !editor && (
        <Button type="button" onClick={() => setEditor("new")}>
          New or recover template
        </Button>
      )}
      {writable && editor && (
        <TemplateEditor
          scope={scope}
          canWrite={writable}
          onSourceError={sourceError}
          {...(editor === "new" ? {} : editor)}
          onClose={() => setEditor(null)}
          onVerified={(receipt) => {
            setEditor(null);
            setSelected(receipt);
            void queryClient.invalidateQueries({ queryKey: base });
          }}
        />
      )}
      {list.isPending || list.isRefreshing ? (
        <p role="status">Loading template configurations…</p>
      ) : list.isError ? (
        <RequestFailure
          message="Template configurations could not be loaded."
          error={list.error}
          retry={list.retry}
        />
      ) : (
        <>
          {list.items.length === 0 ? (
            <p>No template configurations have been recorded.</p>
          ) : (
            <ul aria-label="Template configurations" className="space-y-2">
              {list.items.map((row) => (
                <li key={row.template_id} className="rounded-md border p-3">
                  <Button type="button" variant="outline" onClick={() => setSelected(row)}>
                    Open {row.name}
                  </Button>
                  <p className="mt-1 text-sm">
                    Latest requested version {row.version} ·{" "}
                    {row.state === "active" ? "Requested active" : "Requested retired"} · Requested
                    from {row.effective_from}
                  </p>
                  {row.surgery_kit && <p className="text-sm">Surgery kit configuration</p>}
                </li>
              ))}
            </ul>
          )}
          {list.hasMore && (
            <Button
              type="button"
              variant="outline"
              onClick={list.loadMore}
              disabled={list.isFetchingMore}
            >
              {list.isFetchingMore ? "Loading more templates…" : "Load more templates"}
            </Button>
          )}
        </>
      )}
      {selected && !list.isPending && !list.isRefreshing && !list.isError && (
        <section aria-label="Recorded template" className="space-y-4 border-t pt-4">
          <div className="flex items-start justify-between gap-3">
            <div>
              <h4 className="font-semibold">
                {selected.name} · recorded version {selected.version}
              </h4>
              <p className="text-sm">
                Requested from {selected.effective_from} · Recorded{" "}
                {formatZonedDateTime(selected.created_at, timeZone)}
              </p>
              <p className="text-sm">
                Recorded by <AccountName subject={selected.actor_subject} />
              </p>
              <p className="text-sm">Reason: {selected.reason}</p>
            </div>
            {writable &&
              !editor &&
              original.data &&
              !original.isFetching &&
              !original.isError &&
              list.items.some(
                (row) =>
                  row.template_id === selected.template_id && row.version === selected.version,
              ) && (
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setEditor({ revision: selected, snapshot: original.data! })}
                >
                  Revise template
                </Button>
              )}
            <Button type="button" variant="outline" onClick={() => setSelected(null)}>
              Close template
            </Button>
          </div>
          <div>
            <h5 className="font-medium">Original requirements</h5>
            {original.isPending || original.isFetching ? (
              <p role="status">Loading original requirement descriptions…</p>
            ) : original.isError ? (
              <RequestFailure
                message="Original requirement descriptions could not be loaded."
                error={original.error}
                retry={() => original.refetch()}
              />
            ) : (
              original.data && (
                <ol className="space-y-2">
                  {original.data.items.map((item, index) => (
                    <li key={index} className="rounded-md border p-3">
                      <strong>{item.label}</strong>
                      <p>
                        {item.requirement.quantity_units.toLocaleString()}{" "}
                        {item.requirement.unit_of_issue}
                      </p>
                      <p className="text-sm">
                        {item.requirement.kind === "generic"
                          ? "Generic requirement"
                          : "Local item requirement"}
                        {item.local_code ? ` · Recorded code: ${item.local_code}` : ""}
                      </p>
                      {item.composition && (
                        <p className="text-sm">Recorded composition: {item.composition}</p>
                      )}
                      {(item.dose_form || item.route) && (
                        <p className="text-sm">
                          Recorded form: {item.dose_form || "Not recorded"} · Route:{" "}
                          {item.route || "Not recorded"}
                        </p>
                      )}
                    </li>
                  ))}
                </ol>
              )
            )}
          </div>
          <div>
            <h5 className="font-medium">Recorded versions</h5>
            {history.isPending || history.isRefreshing ? (
              <p role="status">Loading recorded versions…</p>
            ) : history.isError ? (
              <RequestFailure
                message="Recorded versions could not be loaded."
                error={history.error}
                retry={history.retry}
              />
            ) : (
              <>
                <ul className="space-y-2">
                  {history.items.map((row) => (
                    <li key={row.id}>
                      <Button
                        type="button"
                        variant="outline"
                        aria-pressed={selected.id === row.id}
                        onClick={() => setSelected(row)}
                      >
                        View version {row.version}
                      </Button>
                      <span className="ml-2 text-sm">
                        {formatZonedDateTime(row.created_at, timeZone)} · {row.reason}
                      </span>
                    </li>
                  ))}
                </ul>
                {history.hasMore && (
                  <Button
                    type="button"
                    variant="outline"
                    onClick={history.loadMore}
                    disabled={history.isFetchingMore}
                  >
                    {history.isFetchingMore
                      ? "Loading more versions…"
                      : "Load more recorded versions"}
                  </Button>
                )}
              </>
            )}
          </div>
        </section>
      )}
    </Panel>
  );
}
