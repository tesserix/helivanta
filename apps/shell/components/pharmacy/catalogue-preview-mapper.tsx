"use client";

import "@/lib/csp-zod";
import { useEffect, useId, useState, useSyncExternalStore } from "react";
import { z } from "zod";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useWatch } from "react-hook-form";
import {
  capabilityForPanel,
  pharmacyCatalogueImportFieldSchema,
  pharmacyCatalogueImportFields,
  preparePharmacyCataloguePreviewInput,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCataloguePreviewScope,
  type PharmacyCataloguePreviewSource,
  type PharmacyCatalogueSourceColumns,
  type PharmacyCatalogueMappingInput,
  type PharmacyCatalogueMapping,
  type PharmacyCataloguePreviewInput,
} from "@helivanta/api";
import {
  FormSelectField,
  RefreshButton,
  RequestFailure,
  useConfirmLeave,
  useLeaveGuard,
  useZodForm,
} from "@helivanta/ui";
import { Button } from "@tesserix/web";
import { cataloguePreviewQuery } from "./catalogue-preview-query";
import { useCataloguePreviewCommand } from "./use-catalogue-preview-command";
import { CatalogueMappingLibrary } from "./catalogue-mapping-library";

type Props = {
  scope: PharmacyCataloguePreviewScope;
  source: PharmacyCataloguePreviewSource & {
    content_type: PharmacyCatalogueMappingInput["content_type"];
  };
  description: PharmacyCatalogueSourceColumns;
  writable: boolean;
};
const subscribe = () => () => {};
function profileReference(
  profile: PharmacyCatalogueMapping,
): NonNullable<PharmacyCataloguePreviewInput["mapping_profile"]> {
  return {
    outlet_id: profile.outlet_id,
    profile_id: profile.profile_id,
    revision_id: profile.id,
    version: profile.version,
  };
}
export function CataloguePreviewMapper(props: Props) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  const ready = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  if (
    !props.writable ||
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
        message="Preview staging availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.catalogue_preview_mapper"))
  )
    return null;
  if (!ready) return <p role="status">Checking original preview recovery…</p>;
  const { source, description, scope } = props;
  if (
    description.batch_id.toLowerCase() !== source.id.toLowerCase() ||
    description.outlet_id.toLowerCase() !== scope.outletId.toLowerCase() ||
    description.file_id.toLowerCase() !== source.file_id.toLowerCase() ||
    description.source_sha256 !== source.sha256 ||
    description.source_version !== source.source_version
  )
    return <p role="alert">Refresh source columns before mapping this source.</p>;
  return <Mapper key={JSON.stringify([scope, source, description])} {...props} />;
}
function Mapper({ scope, source, description }: Props) {
  const prefix = useId();
  const query = cataloguePreviewQuery(scope, source);
  const head = useQuery(query);
  const cache = useQueryClient();
  const command = useCataloguePreviewCommand(scope, source);
  const form = useZodForm(
    z.object({
      mapping: z
        .array(
          z
            .union([z.literal(""), z.literal("ignore"), pharmacyCatalogueImportFieldSchema])
            .refine((value) => value !== "", "Choose a field or explicitly ignore this column."),
        )
        .length(description.columns.length),
    }),
    { mapping: description.columns.map(() => "" as const) },
  );
  const mapping = useWatch({ control: form.control, name: "mapping" });
  const [selectedProfile, setSelectedProfile] = useState<PharmacyCatalogueMapping | null>(null);
  const currentBindings = description.columns.flatMap((column, index) =>
    !mapping[index] || mapping[index] === "ignore"
      ? []
      : [{ header: column.header, field: mapping[index] }],
  );
  const profileMatches =
    !selectedProfile || JSON.stringify(selectedProfile.columns) === JSON.stringify(currentBindings);
  const receipt = head.data?.preview;
  const unbound =
    !!receipt &&
    (receipt.file_id.toLowerCase() !== source.file_id.toLowerCase() ||
      receipt.source_sha256 !== source.sha256);
  const saving = command.busy || form.formState.isSubmitting;
  const confirmLeave = useConfirmLeave();
  useLeaveGuard(
    (form.formState.isDirty && !command.receipt) || !!command.reference,
    "the catalogue mapping",
    saving,
  );
  useEffect(() => {
    if (command.receipt)
      void cache.invalidateQueries({
        queryKey: cataloguePreviewQuery(scope, source).queryKey,
        exact: true,
      });
  }, [command.receipt, cache, scope, source]);
  const unavailable = head.isPending || head.isError || unbound || head.isFetching;
  return (
    <section aria-label="Map catalogue columns" className="space-y-4 border-t pt-4">
      <h5 className="font-semibold">Map catalogue columns</h5>
      <p className="text-sm text-muted-foreground">
        Choose a target or ignore for each original header. Map local code exactly once. Values stay
        in their original units; staging does not approve medicines or change stock.
      </p>
      {command.notice && <p role="alert">{command.notice}</p>}
      {selectedProfile && (
        <div className="space-y-2">
          <p role="status">
            Using saved mapping {selectedProfile.name}, version {selectedProfile.version}. Review
            every source column before staging.
          </p>
          {!profileMatches && (
            <p role="alert">
              These bindings differ from the saved revision. Restore them or use manual mapping.
            </p>
          )}
          <Button
            type="button"
            disabled={saving || !!command.reference}
            onClick={() => {
              setSelectedProfile(null);
              form.clearErrors("root.mapping");
            }}
          >
            Use manual mapping
          </Button>
        </div>
      )}
      {!selectedProfile && command.reference?.mapping_profile && (
        <p role="status">
          The original preview retains saved mapping version{" "}
          {command.reference.mapping_profile.version}. Restore its exact bindings before replay.
        </p>
      )}
      {command.busy && (
        <p role="status">Checking the original preview command. Keep this tab open.</p>
      )}
      {command.reference && (
        <>
          <p className="text-sm">
            An original preview command is retained. Check its status first. A replay needs the
            exact original worksheet and mappings.
          </p>
          <Button
            type="button"
            variant="outline"
            disabled={saving || command.blocked}
            onClick={() => void command.recover()}
          >
            Check original preview
          </Button>
        </>
      )}
      {command.refused && command.reference && (
        <>
          <p className="text-sm">
            This exact command was refused. Refresh import history if the source changed. Resetting
            clears only the refused mapping reference and does not stage another preview.
          </p>
          <RefreshButton
            error={command.error ?? head.error}
            busy={saving || command.blocked || head.isFetching}
            refresh={async () => {
              const refreshed = await head.refetch();
              const latest = refreshed.data?.preview;
              if (
                refreshed.isError ||
                (latest &&
                  (latest.file_id.toLowerCase() !== source.file_id.toLowerCase() ||
                    latest.source_sha256 !== source.sha256))
              )
                return;
              if (await command.resetRefused()) {
                setSelectedProfile(null);
                form.reset({ mapping: description.columns.map(() => "" as const) });
              }
            }}
          >
            Refresh and reset refused mapping
          </RefreshButton>
        </>
      )}
      {command.receipt ? (
        <>
          <p role="status">
            Preview confirmed: {command.receipt.row_count.toLocaleString()} rows,{" "}
            {command.receipt.blocking_row_count.toLocaleString()} with blocking concerns. Inspect
            retained preview rows before review.
          </p>
          <RefreshButton
            error={head.error}
            busy={saving || unavailable}
            refresh={async () => {
              const refreshed = await head.refetch();
              const latest = refreshed.data?.preview;
              if (
                !refreshed.isError &&
                latest &&
                latest.file_id.toLowerCase() === source.file_id.toLowerCase() &&
                latest.source_sha256 === source.sha256 &&
                latest.preview_version >= command.receipt!.preview_version
              ) {
                command.startAnother();
                setSelectedProfile(null);
                form.reset({ mapping: description.columns.map(() => "" as const) });
              }
            }}
          >
            Prepare another preview
          </RefreshButton>
        </>
      ) : (
        <form
          noValidate
          className="space-y-3"
          onSubmit={form.handleSubmit(async ({ mapping }) => {
            if (!profileMatches) {
              form.setError("root.mapping", {
                message: "Restore the saved bindings or choose manual mapping before staging.",
              });
              return;
            }
            const provenance =
              command.reference?.mapping_profile ??
              (selectedProfile ? profileReference(selectedProfile) : null);
            const body = {
              source_version: source.source_version,
              expected_preview_version:
                command.reference?.expected_preview_version ??
                head.data?.preview?.preview_version ??
                0,
              sheet_name: description.sheet_name,
              columns: description.columns.flatMap((column, index) =>
                mapping[index] === "ignore"
                  ? []
                  : [{ header: column.header, field: mapping[index]! }],
              ),
              ...(provenance ? { mapping_profile: provenance } : {}),
            };
            try {
              preparePharmacyCataloguePreviewInput(body);
            } catch {
              form.setError("root.mapping", {
                message: "Map local code once and use each target only once.",
              });
              return;
            }
            await command.stage(body);
          })}
        >
          <fieldset disabled={saving || command.blocked || command.refused} className="space-y-3">
            {description.columns.map((column, index) => (
              <FormSelectField
                key={column.position}
                control={form.control}
                name={`mapping.${index}`}
                id={`${prefix}-${column.position}`}
                label={`Map ${column.header}`}
                options={[
                  { value: "ignore", label: "Ignore column" },
                  ...pharmacyCatalogueImportFields,
                ]}
                disabled={saving || command.blocked || command.refused}
              />
            ))}
          </fieldset>
          {form.formState.errors.root?.mapping?.message && (
            <p role="alert">{form.formState.errors.root.mapping.message}</p>
          )}
          <Button
            type="submit"
            disabled={
              saving ||
              command.blocked ||
              command.refused ||
              !profileMatches ||
              (!command.reference && unavailable)
            }
          >
            {command.reference ? "Replay original preview" : "Stage preview"}
          </Button>
        </form>
      )}
      {head.isError || unbound ? (
        <RequestFailure
          message="Current preview version could not be verified. Refresh before staging another preview."
          error={head.error}
          retry={() => confirmLeave(() => void head.refetch())}
        />
      ) : head.isPending ? (
        <p role="status">Checking current preview version…</p>
      ) : (
        <RefreshButton
          refresh={() => confirmLeave(() => void head.refetch())}
          error={head.error}
          busy={head.isFetching}
        >
          Refresh current preview version
        </RefreshButton>
      )}
      <CatalogueMappingLibrary
        scope={scope}
        contentType={source.content_type}
        headers={description.columns.map((column) => column.header)}
        canApply={
          !saving && !command.blocked && !command.refused && !command.reference && !command.receipt
        }
        onApply={(profile) => {
          if (saving || command.blocked || command.refused || command.reference || command.receipt)
            return;
          if (
            profile.outlet_id.toLowerCase() !== scope.outletId.toLowerCase() ||
            profile.content_type !== source.content_type ||
            profile.state !== "active"
          ) {
            form.setError("root.mapping", {
              message: "This saved mapping does not match the current source and outlet.",
            });
            return;
          }
          const choices = description.columns.map((column) => {
            const binding = profile.columns.find((candidate) => candidate.header === column.header);
            return binding
              ? pharmacyCatalogueImportFieldSchema.parse(binding.field)
              : ("" as const);
          });
          confirmLeave(() => {
            form.setValue("mapping", choices, { shouldDirty: true });
            form.clearErrors();
            setSelectedProfile(profile);
          });
        }}
        columns={description.columns.flatMap((column, index) =>
          mapping[index] === "ignore"
            ? []
            : [{ header: column.header, field: mapping[index] ?? "" }],
        )}
        ready={
          !saving &&
          mapping.length === description.columns.length &&
          mapping.every((value) => value !== "")
        }
      />
    </section>
  );
}
