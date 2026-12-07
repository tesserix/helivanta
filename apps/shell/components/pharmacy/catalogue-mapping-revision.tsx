"use client";

import "@/lib/csp-zod";
import { useEffect, useId, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useFieldArray } from "react-hook-form";
import {
  capabilityForPanel,
  pharmacyCatalogueImportMappingInputSchema,
  pharmacyCatalogueImportFields,
  pharmacyKey,
  preparePharmacyCatalogueMappingInput,
  readPharmacyCatalogueMappingHead,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCatalogueMapping,
  type PharmacyCatalogueMappingScope,
} from "@helivanta/api";
import { Field, FormSelectField, RequestFailure, useLeaveGuard, useZodForm } from "@helivanta/ui";
import { Button, Input } from "@tesserix/web";
import { useCatalogueMappingSave } from "./use-catalogue-mapping-save";

type Props = { scope: PharmacyCatalogueMappingScope; profileId: string; onClose: () => void };
export function CatalogueMappingRevision(props: Props) {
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
        message="Mapping revision availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.catalogue_mapping_revision"))
  )
    return null;
  return <Current key={JSON.stringify([props.scope, props.profileId])} {...props} />;
}
function Current(props: Props) {
  const head = useQuery({
    queryKey: pharmacyKey(
      props.scope,
      "catalogue-mapping-revision-head",
      props.scope.subject,
      props.profileId,
    ),
    queryFn: ({ signal }) => readPharmacyCatalogueMappingHead(props.scope, props.profileId, signal),
    retry: false,
    gcTime: 0,
    staleTime: 0,
  });
  if (head.isError)
    return (
      <div className="space-y-2">
        <RequestFailure
          message="The current mapping could not be read. Refresh before revising it."
          error={head.error}
          retry={() => void head.refetch()}
        />
        <Button type="button" onClick={props.onClose}>
          Close mapping revision
        </Button>
      </div>
    );
  if (!head.data)
    return (
      <div className="space-y-2">
        <p role="status">Reading the current mapping revision…</p>
        <Button type="button" onClick={props.onClose}>
          Close mapping revision
        </Button>
      </div>
    );
  return <Revision {...props} profile={head.data} />;
}
function defaults(profile: PharmacyCatalogueMapping) {
  return {
    expected_version: profile.version,
    name: profile.name,
    state: profile.state,
    content_type: profile.content_type,
    columns: profile.columns,
    reason: "",
  };
}
function Revision({ scope, profile, onClose }: Props & { profile: PharmacyCatalogueMapping }) {
  const prefix = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  const command = useCatalogueMappingSave(scope, profile.profile_id);
  const [refreshing, setRefreshing] = useState(false);
  const cache = useQueryClient();
  const form = useZodForm(pharmacyCatalogueImportMappingInputSchema, defaults(profile));
  const bindings = useFieldArray({ control: form.control, name: "columns" });
  const guard = useLeaveGuard(
    (form.formState.isDirty && !command.receipt) || !!command.reference,
    "the mapping revision",
    command.busy || refreshing,
  );
  useEffect(() => {
    heading.current?.focus();
  }, []);
  useEffect(() => {
    if (command.receipt) {
      void cache.invalidateQueries({
        queryKey: pharmacyKey(scope, "catalogue-mapping-heads", scope.subject),
      });
      void cache.invalidateQueries({
        queryKey: pharmacyKey(
          scope,
          "catalogue-mapping-history",
          scope.subject,
          profile.profile_id,
        ),
      });
    }
  }, [command.receipt, cache, scope, profile.profile_id]);
  const disabled = command.busy || command.blocked || command.refused || refreshing;
  return (
    <section aria-label="Mapping revision" className="space-y-3 rounded-md border p-4">
      <h5 ref={heading} tabIndex={-1} className="font-semibold">
        Revise reusable mapping
      </h5>
      <p>
        Each save adds an immutable revision. Retiring a mapping prevents new use and preserves
        accepted previews and history.
      </p>
      <p>
        Expected version: {command.reference?.expected_version ?? form.watch("expected_version")}
      </p>
      {command.notice && <p role="alert">{command.notice}</p>}
      {command.receipt ? (
        <p role="status">
          Original mapping revision confirmed: {command.receipt.name}, version{" "}
          {command.receipt.version}, {command.receipt.state}.
        </p>
      ) : (
        <>
          {command.reference && !command.refused && (
            <div className="space-y-2">
              <p role="status">
                An original mapping revision is unresolved. Check it first, or restore its exact
                input before replaying.
              </p>
              <Button type="button" disabled={disabled} onClick={() => void command.recover()}>
                Check original mapping revision
              </Button>
            </div>
          )}
          {command.refused && (
            <div className="space-y-2">
              <p role="status">
                This exact revision command was refused. Refresh the current mapping before
                resetting its refused reference.
              </p>
              <Button
                type="button"
                disabled={command.busy || command.blocked || refreshing}
                onClick={async () => {
                  if (refreshing) return;
                  setRefreshing(true);
                  try {
                    const current = await readPharmacyCatalogueMappingHead(
                      scope,
                      profile.profile_id,
                    );
                    if (await command.resetRefused()) form.reset(defaults(current));
                  } catch {
                    form.setError("root.mapping", {
                      message:
                        "The current mapping could not be refreshed. The original reference is retained.",
                    });
                  } finally {
                    setRefreshing(false);
                  }
                }}
              >
                Refresh and reset refused revision
              </Button>
            </div>
          )}
          <form
            noValidate
            className="space-y-3"
            onSubmit={form.handleSubmit(async (values) => {
              if (disabled) return;
              form.clearErrors("root.mapping");
              const input = {
                ...values,
                expected_version: command.reference?.expected_version ?? values.expected_version,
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
              await command.saveRevision(input);
            })}
          >
            <fieldset disabled={disabled} className="space-y-3">
              <Field
                id={`${prefix}-name`}
                label="Mapping name"
                error={form.formState.errors.name?.message}
              >
                <Input id={`${prefix}-name`} {...form.register("name")} />
              </Field>
              <FormSelectField
                id={`${prefix}-state`}
                label="Mapping state"
                control={form.control}
                name="state"
                options={[
                  { value: "active", label: "Active" },
                  { value: "retired", label: "Retired" },
                ]}
                disabled={disabled}
              />
              <FormSelectField
                id={`${prefix}-format`}
                label="Mapping source format"
                control={form.control}
                name="content_type"
                options={[
                  { value: "text/csv", label: "CSV" },
                  {
                    value: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
                    label: "XLSX",
                  },
                ]}
                disabled={disabled}
              />
              <ol className="space-y-3">
                {bindings.fields.map((binding, index) => (
                  <li key={binding.id} className="space-y-2 rounded-md border p-3">
                    <Field
                      id={`${prefix}-header-${binding.id}`}
                      label={`Header ${index + 1}`}
                      error={form.formState.errors.columns?.[index]?.header?.message}
                    >
                      <Input
                        id={`${prefix}-header-${binding.id}`}
                        {...form.register(`columns.${index}.header`)}
                      />
                    </Field>
                    <FormSelectField
                      id={`${prefix}-target-${binding.id}`}
                      label={`Target ${index + 1}`}
                      control={form.control}
                      name={`columns.${index}.field`}
                      options={pharmacyCatalogueImportFields}
                      disabled={disabled}
                    />
                    <Button
                      type="button"
                      disabled={disabled || index === 0}
                      onClick={() => bindings.move(index, index - 1)}
                    >
                      Move binding {index + 1} up
                    </Button>
                    <Button
                      type="button"
                      disabled={disabled || index === bindings.fields.length - 1}
                      onClick={() => bindings.move(index, index + 1)}
                    >
                      Move binding {index + 1} down
                    </Button>
                    <Button
                      type="button"
                      disabled={disabled || bindings.fields.length === 1}
                      onClick={() => bindings.remove(index)}
                    >
                      Remove binding {index + 1}
                    </Button>
                  </li>
                ))}
              </ol>
              <Button
                type="button"
                disabled={disabled || bindings.fields.length >= 64}
                onClick={() => bindings.append({ header: "", field: "" })}
              >
                Add mapping binding
              </Button>
              <Field
                id={`${prefix}-reason`}
                label="Reason for revision"
                error={form.formState.errors.reason?.message}
              >
                <Input id={`${prefix}-reason`} {...form.register("reason")} />
              </Field>
              {form.formState.errors.root?.mapping?.message && (
                <p role="alert">{form.formState.errors.root.mapping.message}</p>
              )}
              <Button type="submit" disabled={disabled}>
                {command.reference ? "Replay original mapping revision" : "Save mapping revision"}
              </Button>
            </fieldset>
          </form>
        </>
      )}
      <Button
        type="button"
        disabled={command.busy || refreshing}
        onClick={() => guard.confirm(onClose)}
      >
        Close mapping revision
      </Button>
    </section>
  );
}
