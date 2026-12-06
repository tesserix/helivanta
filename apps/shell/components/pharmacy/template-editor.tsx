"use client";

import "@/lib/csp-zod";
import { useId, useState, useSyncExternalStore } from "react";
import { useFieldArray } from "react-hook-form";
import { Button, Input } from "@tesserix/web";
import {
  newPharmacyId,
  pharmacyCatalogueTemplateInputSchema,
  type PharmacyTemplateInput,
  type PharmacyTemplateRevision,
  type PharmacyTemplateScope,
  type PharmacyTemplateSnapshot,
} from "@helivanta/api";
import { Field, FormSelectField, useConfirmLeave, useLeaveGuard, useZodForm } from "@helivanta/ui";
import {
  TemplateRequirementPicker,
  type RequirementDescription,
} from "./template-requirement-picker";
import { useTemplateCommand } from "./use-template-command";

type Props = {
  scope: PharmacyTemplateScope;
  canWrite: boolean;
  revision?: PharmacyTemplateRevision;
  snapshot?: PharmacyTemplateSnapshot;
  onVerified: (receipt: PharmacyTemplateRevision) => void;
  onClose: () => void;
  onSourceError?: (error: unknown) => void;
};
const subscribe = () => () => {};
function requirementKey(line: PharmacyTemplateInput["lines"][number]) {
  return line.kind === "product"
    ? `product:${line.product_id.toLowerCase()}:${line.product_version}`
    : `generic:${line.formulation_id.toLowerCase()}:${line.formulation_version_id.toLowerCase()}`;
}
export function TemplateEditor(props: Props) {
  const ready = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  if (!props.canWrite)
    return <p>Current outlet editor access is required to record a template version.</p>;
  if (!ready) return <p role="status">Checking template command recovery…</p>;
  return (
    <EditorWorkspace
      key={JSON.stringify([
        props.scope.tenantId,
        props.scope.subject,
        props.scope.pharmacyId,
        props.scope.outletId,
        props.revision?.id ?? "new",
      ])}
      {...props}
    />
  );
}
function EditorWorkspace({
  scope,
  canWrite,
  revision,
  snapshot,
  onVerified,
  onClose,
  onSourceError,
}: Props) {
  const prefix = useId();
  const recovery = useTemplateCommand({ scope, canWrite, onVerified });
  const [template] = useState(
    () => recovery.reference?.template_id ?? revision?.template_id ?? newPharmacyId(),
  );
  const [descriptions, setDescriptions] = useState<Record<string, RequirementDescription>>(() =>
    Object.fromEntries(
      (snapshot?.items ?? []).map(({ requirement, ...description }) => [
        requirementKey(requirement),
        description,
      ]),
    ),
  );
  const [choiceNotice, setChoiceNotice] = useState("");
  const form = useZodForm(pharmacyCatalogueTemplateInputSchema, {
    expected_version: recovery.reference?.expected_version ?? revision?.version ?? 0,
    name: revision?.name ?? "",
    state: revision?.state ?? "active",
    surgery_kit: revision?.surgery_kit ?? false,
    effective_from: "",
    reason: "",
    lines: revision?.lines ?? [],
  });
  const lines = useFieldArray({ control: form.control, name: "lines" });
  const wrongTarget =
    !!revision &&
    !!recovery.reference &&
    recovery.reference.template_id.toLowerCase() !== revision.template_id.toLowerCase();
  const frozen =
    wrongTarget ||
    recovery.busy ||
    !!recovery.storageError ||
    (!!recovery.reference && (!recovery.missing || recovery.hasIntent));
  const confirmLeave = useConfirmLeave();
  useLeaveGuard(
    form.formState.isDirty || !!recovery.reference,
    "the template configuration",
    recovery.busy,
  );
  const errors = form.formState.errors;
  return (
    <section aria-label="Template editor" className="space-y-4 rounded-md border p-4">
      <h4 className="font-semibold">
        {revision ? `Revise ${revision.name}` : "Record a template configuration"}
      </h4>
      <p className="text-sm">
        Requested configuration only. This does not approve treatment, dispense stock or establish
        current professional authority.
      </p>
      {wrongTarget && (
        <p role="alert">
          The retained original command belongs to another template. Check that original result
          before editing this configuration.
        </p>
      )}
      {recovery.storageError && <p role="alert">{recovery.storageError}</p>}
      {recovery.notice && <p role="status">{recovery.notice}</p>}
      {recovery.reference && (
        <div className="space-y-2">
          <p>
            The original command is retained for this account and outlet. Private draft contents are
            not saved after reload.
          </p>
          <Button
            type="button"
            variant="outline"
            disabled={recovery.busy}
            onClick={() => void recovery.check()}
          >
            Check original template command
          </Button>
          {recovery.refused && (
            <Button type="button" variant="outline" onClick={() => recovery.dismissRefused()}>
              Clear refused command reference
            </Button>
          )}
          {recovery.missing && recovery.hasIntent && (
            <Button
              type="button"
              variant="outline"
              disabled={recovery.busy}
              onClick={() => void recovery.retryExact()}
            >
              Retry exact template command
            </Button>
          )}
          {recovery.missing && !recovery.hasIntent && (
            <p>
              Re-enter the exact original name, state, date, reason and ordered requirements. The
              saved intent hash must match before the same command can be retried.
            </p>
          )}
        </div>
      )}
      <form
        noValidate
        onSubmit={form.handleSubmit((input) => recovery.submit(template, input))}
        className="space-y-4"
      >
        <fieldset disabled={frozen} className="space-y-4">
          <Field id={`${prefix}-name`} label="Template name" error={errors.name?.message}>
            <Input id={`${prefix}-name`} {...form.register("name")} />
          </Field>
          <FormSelectField
            control={form.control}
            name="state"
            id={`${prefix}-state`}
            label="Requested state"
            disabled={frozen}
            options={[
              { value: "active", label: "Requested active" },
              { value: "retired", label: "Requested retired" },
            ]}
          />
          <label className="flex items-center gap-2">
            <input type="checkbox" {...form.register("surgery_kit")} />
            Surgery kit configuration
          </label>
          <Field
            id={`${prefix}-date`}
            label="Requested start date"
            error={errors.effective_from?.message}
          >
            <Input type="date" id={`${prefix}-date`} {...form.register("effective_from")} />
          </Field>
          <Field
            id={`${prefix}-reason`}
            label="Reason for this version"
            error={errors.reason?.message}
          >
            <Input id={`${prefix}-reason`} {...form.register("reason")} />
          </Field>
          <h5 className="font-medium">Required inventory quantities</h5>
          {typeof errors.lines?.message === "string" && <p role="alert">{errors.lines.message}</p>}
          <ol className="space-y-3">
            {lines.fields.map((line, index) => {
              const description = descriptions[requirementKey(line)];
              const label = description?.label ?? "Original requirement description unavailable";
              return (
                <li key={line.id} className="space-y-2 rounded-md border p-3">
                  <strong>{label}</strong>
                  {description?.local_code && (
                    <p className="text-sm">Local code: {description.local_code}</p>
                  )}
                  {description?.composition && <p className="text-sm">{description.composition}</p>}
                  {(description?.dose_form || description?.route) && (
                    <p className="text-sm">
                      Form: {description.dose_form || "Not recorded"} · Route:{" "}
                      {description.route || "Not recorded"}
                    </p>
                  )}
                  <p className="text-sm">
                    {line.kind === "product"
                      ? `Local item · pinned version ${line.product_version} · ${line.unit_of_issue}`
                      : "Unresolved generic formulation requirement"}
                  </p>
                  <Field
                    id={`${prefix}-quantity-${line.id}`}
                    label={`Quantity for ${label}`}
                    error={errors.lines?.[index]?.quantity_units?.message}
                  >
                    <Input
                      type="number"
                      inputMode="numeric"
                      id={`${prefix}-quantity-${line.id}`}
                      {...form.register(`lines.${index}.quantity_units`, { valueAsNumber: true })}
                    />
                  </Field>
                  {line.kind === "generic" && (
                    <Field
                      id={`${prefix}-unit-${line.id}`}
                      label={`Issue unit for ${label}`}
                      error={errors.lines?.[index]?.unit_of_issue?.message}
                    >
                      <Input
                        id={`${prefix}-unit-${line.id}`}
                        {...form.register(`lines.${index}.unit_of_issue`)}
                      />
                    </Field>
                  )}
                  <Button type="button" variant="outline" onClick={() => lines.remove(index)}>
                    Remove {label}
                  </Button>
                </li>
              );
            })}
          </ol>
          {lines.fields.length < 100 && !frozen && (
            <TemplateRequirementPicker
              scope={scope}
              onSourceError={onSourceError}
              onChoose={(line, description) => {
                const key = requirementKey(line);
                if (form.getValues("lines").some((item) => requirementKey(item) === key)) {
                  setChoiceNotice(
                    "That exact requirement is already included. Edit its inventory quantity above.",
                  );
                  return;
                }
                setChoiceNotice("");
                setDescriptions((previous) => ({ ...previous, [key]: description }));
                lines.append(line);
              }}
            />
          )}
          {choiceNotice && <p role="status">{choiceNotice}</p>}
          <Button type="submit" disabled={frozen}>
            {recovery.busy ? "Checking template command…" : "Record template version"}
          </Button>
        </fieldset>
      </form>
      <Button
        type="button"
        variant="outline"
        disabled={recovery.busy}
        onClick={() => confirmLeave(onClose)}
      >
        Close editor
      </Button>
    </section>
  );
}
