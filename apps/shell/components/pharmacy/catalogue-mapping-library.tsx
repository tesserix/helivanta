"use client";

import "@/lib/csp-zod";
import { useEffect, useId, useRef, useState } from "react";
import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import {
  capabilityForPanel,
  pharmacyCatalogueImportMappingInputSchema,
  pharmacyKey,
  preparePharmacyCatalogueMappingInput,
  readPharmacyCatalogueMappingHeads,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCatalogueMappingInput,
  type PharmacyCatalogueMappingScope,
  type PharmacyCatalogueMapping,
} from "@helivanta/api";
import { Field, RefreshButton, RequestFailure, useLeaveGuard, useZodForm } from "@helivanta/ui";
import { Button, Input } from "@tesserix/web";
import { useCatalogueMappingSave } from "./use-catalogue-mapping-save";
import { CatalogueMappingDetails } from "./catalogue-mapping-details";
import { CatalogueMappingHistory } from "./catalogue-mapping-history";
import { useCatalogueMappingSelection } from "./use-catalogue-mapping-selection";

type Props = {
  scope: PharmacyCatalogueMappingScope;
  contentType: PharmacyCatalogueMappingInput["content_type"];
  columns: PharmacyCatalogueMappingInput["columns"];
  ready: boolean;
  headers: readonly string[];
  canApply: boolean;
  onApply: (mapping: PharmacyCatalogueMapping) => void;
};
export function CatalogueMappingLibrary(props: Props) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  if (
    permission.isLoading ||
    permission.subject !== props.scope.subject ||
    permission.tenantId?.toLowerCase() !== props.scope.tenantId.toLowerCase() ||
    !permission.can("pharmacy.catalogue.read") ||
    !permission.can("pharmacy.catalogue.write") ||
    release.isLoading ||
    release.isTransitioning
  )
    return null;
  if (release.error)
    return (
      <RequestFailure
        message="Reusable mapping availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.catalogue_mapping_library"))
  )
    return null;
  return <Library key={JSON.stringify(props.scope)} {...props} />;
}
function Library(props: Props) {
  const selection = useCatalogueMappingSelection(props);
  const [attempt, setAttempt] = useState(0);
  const [selected, setSelected] = useState<PharmacyCatalogueMapping | null>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const release = useReleaseCapabilities();
  const historyAvailable = release.available(
    capabilityForPanel("pharmacy.catalogue_mapping_history"),
  );
  const list = useInfiniteQuery({
    queryKey: pharmacyKey(props.scope, "catalogue-mapping-heads", props.scope.subject),
    queryFn: ({ pageParam, signal }) =>
      readPharmacyCatalogueMappingHeads(props.scope, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (page) => page.page.next_cursor ?? undefined,
    retry: false,
    gcTime: 0,
    staleTime: 0,
  });
  const mappings = list.data?.pages.flatMap((page) => page.data) ?? [];
  return (
    <section aria-label="Reusable catalogue mappings" className="space-y-4 border-t pt-4">
      <h5 className="font-semibold">Reusable catalogue mappings</h5>
      <p className="text-sm text-muted-foreground">
        Save the current column bindings with a name and reason. Saved mappings contain headers and
        targets; saving does not stage a preview or approve medicines.
      </p>
      <NewMapping key={attempt} {...props} onAnother={() => setAttempt((value) => value + 1)} />
      {selection.notice && <p role="alert">{selection.notice}</p>}
      {selection.busy && <p role="status">Checking the selected mapping revision…</p>}
      {!props.canApply && (
        <p role="status">
          Recover or finish the current preview before choosing another saved mapping.
        </p>
      )}
      {list.isError ? (
        <RequestFailure
          message="Saved mappings could not be read. Refresh to check the current library."
          error={list.error}
          retry={() => void list.refetch()}
        />
      ) : list.isPending ? (
        <p role="status">Reading saved mappings…</p>
      ) : mappings.length === 0 ? (
        <p>No reusable mappings have been saved for this outlet.</p>
      ) : (
        <ul className="space-y-3">
          {mappings.map((mapping) => (
            <li key={mapping.profile_id} className="rounded-md border p-3">
              <CatalogueMappingDetails mapping={mapping} />
              <Button
                type="button"
                className="mt-2"
                disabled={
                  !props.canApply ||
                  selection.busy ||
                  mapping.state !== "active" ||
                  mapping.content_type !== props.contentType
                }
                onClick={() => void selection.select(mapping)}
              >
                Use mapping {mapping.name}
              </Button>
              {mapping.content_type !== props.contentType && (
                <p className="text-sm text-muted-foreground">
                  This mapping uses a different source format.
                </p>
              )}
              {historyAvailable && (
                <Button
                  type="button"
                  className="mt-2"
                  onClick={(event) => {
                    opener.current = event.currentTarget;
                    setSelected(mapping);
                  }}
                >
                  View history of {mapping.name}
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {list.hasNextPage && (
        <Button type="button" disabled={list.isFetching} onClick={() => void list.fetchNextPage()}>
          Load more saved mappings
        </Button>
      )}
      {!list.isPending && !list.isError && (
        <RefreshButton
          refresh={() => void list.refetch()}
          error={list.error}
          busy={list.isFetching}
        >
          Refresh saved mappings
        </RefreshButton>
      )}
      {selected && historyAvailable && (
        <CatalogueMappingHistory
          scope={props.scope}
          profile={selected}
          onClose={() => {
            setSelected(null);
            opener.current?.focus();
          }}
        />
      )}
      <p className="text-sm text-muted-foreground">
        Using a saved mapping fills matching header choices. Review every column before staging a
        preview.
      </p>
    </section>
  );
}
function NewMapping({
  scope,
  contentType,
  columns,
  ready,
  onAnother,
}: Props & { onAnother: () => void }) {
  const prefix = useId();
  const command = useCatalogueMappingSave(scope);
  const cache = useQueryClient();
  const form = useZodForm(
    pharmacyCatalogueImportMappingInputSchema.pick({ name: true, reason: true }),
    { name: "", reason: "" },
  );
  useLeaveGuard(
    (form.formState.isDirty && !command.receipt) || !!command.reference,
    "the reusable mapping save",
    command.busy,
  );
  useEffect(() => {
    if (command.receipt)
      void cache.invalidateQueries({
        queryKey: pharmacyKey(scope, "catalogue-mapping-heads", scope.subject),
      });
  }, [command.receipt, cache, scope]);
  if (command.receipt)
    return (
      <div className="space-y-2">
        <p role="status">
          Original mapping saved: {command.receipt.name}, version {command.receipt.version}.
        </p>
        <Button type="button" onClick={onAnother}>
          Save another mapping
        </Button>
      </div>
    );
  return (
    <div className="space-y-3">
      {command.notice && <p role="alert">{command.notice}</p>}
      {command.reference && (
        <div className="space-y-2">
          <p role="status">
            An original mapping save is unresolved. Check it first, or restore the exact original
            name, reason and bindings to replay it.
          </p>
          <Button
            type="button"
            disabled={command.busy || command.blocked}
            onClick={() => void command.recover()}
          >
            Check original mapping save
          </Button>
        </div>
      )}
      {!ready && (
        <p role="status">
          Choose a field or ignore for every source column before saving bindings.
        </p>
      )}
      <form
        noValidate
        className="space-y-3"
        onSubmit={form.handleSubmit(async (values) => {
          if (!ready || command.busy || command.blocked) return;
          const input = {
            ...values,
            expected_version: 0,
            state: "active" as const,
            content_type: contentType,
            columns,
          };
          try {
            preparePharmacyCatalogueMappingInput(input);
          } catch {
            form.setError("root.mapping", {
              message:
                "Check the mapping name, reason and bindings. Local code is required and targets must be unique.",
            });
            return;
          }
          await command.saveNew(input);
        })}
      >
        <Field
          id={`${prefix}-name`}
          label="Mapping name"
          error={form.formState.errors.name?.message}
        >
          <Input
            id={`${prefix}-name`}
            {...form.register("name")}
            disabled={command.busy || command.blocked}
          />
        </Field>
        <Field
          id={`${prefix}-reason`}
          label="Reason for saving"
          error={form.formState.errors.reason?.message}
        >
          <Input
            id={`${prefix}-reason`}
            {...form.register("reason")}
            disabled={command.busy || command.blocked}
          />
        </Field>
        {form.formState.errors.root?.mapping?.message && (
          <p role="alert">{form.formState.errors.root.mapping.message}</p>
        )}
        <Button type="submit" disabled={!ready || command.busy || command.blocked}>
          {command.reference ? "Replay original mapping save" : "Save new mapping"}
        </Button>
      </form>
    </div>
  );
}
