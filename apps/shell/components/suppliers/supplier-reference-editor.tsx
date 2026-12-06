"use client";

import { useEffect, useId, useRef, useState } from "react";
import { Controller, type Control } from "react-hook-form";
import {
  ApiError,
  configureSupplierReferenceConnection,
  SupplierReferenceConnectionInputContract,
  useApiMutation,
  type SupplierReferenceConnectionConfiguration,
  type SupplierReferenceConnectionInput,
  type SupplierSourceOrderScope,
} from "@helivanta/api";
import { Field, FormSelectField, Panel, useLeaveGuard, useZodForm } from "@helivanta/ui";
import { Button, Input, Textarea } from "@tesserix/web";

const schema = SupplierReferenceConnectionInputContract.superRefine((value, ctx) => {
  if (Date.parse(value.expires_at) <= Date.parse(value.valid_from))
    ctx.addIssue({
      code: "custom",
      path: ["expires_at"],
      message: "Expiry must follow the effective start.",
    });
});
type Attempt = { id: string; input: SupplierReferenceConnectionInput };
type Props = {
  scope: SupplierSourceOrderScope;
  id: string;
  initial?: SupplierReferenceConnectionConfiguration;
  available: boolean;
  queryKey: unknown[];
  onSaved: (recovered: boolean) => void;
  onClose: () => void;
  onLocked: (locked: boolean) => void;
  onBusy: (busy: boolean) => void;
};
export function SupplierReferenceEditor({
  scope,
  id,
  initial,
  available,
  queryKey,
  onSaved,
  onClose,
  onLocked,
  onBusy,
}: Props) {
  const fieldId = useId();
  const [pending, setPending] = useState<Attempt | null>(null),
    [message, setMessage] = useState(""),
    [conflict, setConflict] = useState(false);
  const retained = useRef<Attempt | null>(null),
    working = useRef(false),
    uncertain = useRef(false),
    recovering = useRef(false);
  const recoveryButton = useRef<HTMLButtonElement>(null);
  const [defaults] = useState(() => ({
    synthetic: true,
    expected_version: initial?.version ?? 0,
    name: initial?.name ?? "TEST supplier connection",
    endpoint: initial?.endpoint ?? "",
    status: initial?.status ?? "disabled",
    reason: "",
    valid_from: initial?.valid_from ?? new Date().toISOString(),
    expires_at: initial?.expires_at ?? new Date(Date.now() + 86400000).toISOString(),
  }));
  const form = useZodForm(schema, defaults);
  const mutation = useApiMutation(
    (attempt: Attempt) => configureSupplierReferenceConnection(scope, attempt.id, attempt.input),
    {
      gcTime: 0,
      suppressErrorToast: true,
      invalidate: [queryKey],
      invalidateOnError: true,
      onSuccess: () => {
        retained.current = null;
        working.current = false;
        onLocked(false);
        onBusy(false);
        onSaved(recovering.current);
      },
      onError: (error) => {
        working.current = false;
        onBusy(false);
        const refused =
          error instanceof ApiError &&
          ((error.status === 400 && error.code === "invalid_request") ||
            (error.status === 409 && error.code === "supplier_reference_changed"));
        if (refused && !uncertain.current) {
          retained.current = null;
          setPending(null);
          onLocked(false);
          setConflict(error.status === 409);
          setMessage(
            error.status === 409
              ? "This configuration changed. Refresh connections and choose its latest revision before editing again."
              : "Configuration was refused. Check the test address and configuration fields.",
          );
        } else {
          uncertain.current = true;
          setMessage(
            "The save outcome is unconfirmed. Check the original save before another change.",
          );
        }
      },
    },
  );
  const busy = mutation.isPending;
  const leave = useLeaveGuard(
    form.formState.isDirty || pending !== null,
    "test supplier configuration",
    busy,
  );
  useEffect(() => {
    if (pending && !busy && available) recoveryButton.current?.focus();
  }, [pending, busy, available]);
  function begin(input: SupplierReferenceConnectionInput) {
    if (retained.current || working.current || !available || conflict) return;
    const attempt = { id, input: { ...input } };
    retained.current = attempt;
    working.current = true;
    uncertain.current = false;
    recovering.current = false;
    setMessage("");
    setPending(attempt);
    onLocked(true);
    onBusy(true);
    mutation.mutate(attempt);
  }
  if (!available)
    return (
      <p role="status">
        Configuration editing is unavailable. Restore the original workplace access before
        continuing.
      </p>
    );
  return (
    <Panel as="div" className="space-y-4 border-t" aria-label="Connection editor">
      <h3 className="font-semibold">
        {initial ? `Edit ${initial.name}` : "New test supplier connection"}
      </h3>
      {message && <p role="alert">{message}</p>}
      {pending && (
        <div className="space-y-3">
          <p role="status">
            {busy
              ? "Checking the configuration save…"
              : "The original save is retained for recovery."}
          </p>
          <Button
            ref={recoveryButton}
            type="button"
            disabled={busy}
            onClick={() => {
              if (working.current || !retained.current) return;
              working.current = true;
              recovering.current = true;
              onBusy(true);
              mutation.mutate(retained.current);
            }}
          >
            Check original save
          </Button>
          <p className="text-sm text-muted-foreground">
            Leaving this edit does not cancel a save that may already be recorded.
          </p>
        </div>
      )}
      <form
        noValidate
        onSubmit={(event) => {
          void form.handleSubmit(begin)(event);
        }}
        className="space-y-4"
      >
        <fieldset
          disabled={busy || pending !== null || conflict}
          className="grid min-w-0 gap-4 md:grid-cols-2"
        >
          <Field
            id={`${fieldId}-name`}
            label="Connection name"
            error={form.formState.errors.name?.message}
          >
            <Input id={`${fieldId}-name`} {...form.register("name")} />
          </Field>
          <Field
            id={`${fieldId}-url`}
            label="Test supplier URL"
            error={form.formState.errors.endpoint?.message}
          >
            <Input
              id={`${fieldId}-url`}
              placeholder="http://127.0.0.1:12345"
              {...form.register("endpoint")}
            />
          </Field>
          <FormSelectField
            control={form.control}
            name="status"
            id={`${fieldId}-status`}
            label="Configuration status"
            options={[
              { value: "disabled", label: "Disabled" },
              { value: "active", label: "Active" },
            ]}
          />
          <UtcField
            control={form.control}
            name="valid_from"
            id={`${fieldId}-from`}
            label="Effective from (UTC)"
          />
          <UtcField
            control={form.control}
            name="expires_at"
            id={`${fieldId}-expires`}
            label="Expires at (UTC)"
          />
          <Field
            id={`${fieldId}-reason`}
            label="Reason for this configuration"
            error={form.formState.errors.reason?.message}
          >
            <Textarea id={`${fieldId}-reason`} {...form.register("reason")} />
          </Field>
        </fieldset>
        <p className="text-sm text-muted-foreground">
          Use an HTTP loopback test address with an explicit port. Credentials are managed
          separately. Configuration dates are shown in UTC.
        </p>
        <div className="flex flex-wrap gap-3">
          <Button type="submit" disabled={busy || pending !== null || conflict}>
            Save configuration
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={busy}
            onClick={() =>
              leave.confirm(() => {
                onLocked(false);
                onClose();
              })
            }
          >
            Back to connections
          </Button>
        </div>
      </form>
    </Panel>
  );
}
function UtcField({
  control,
  name,
  id,
  label,
}: {
  control: Control<SupplierReferenceConnectionInput>;
  name: "valid_from" | "expires_at";
  id: string;
  label: string;
}) {
  return (
    <Controller
      control={control}
      name={name}
      render={({ field, fieldState }) => {
        const parsed = new Date(field.value);
        const value = Number.isNaN(parsed.getTime()) ? "" : parsed.toISOString().slice(0, -1);
        return (
          <Field id={id} label={label} error={fieldState.error?.message}>
            <Input
              id={id}
              type="datetime-local"
              step="0.001"
              name={field.name}
              ref={field.ref}
              onBlur={field.onBlur}
              value={value}
              onChange={(event) => {
                const instant = new Date(`${event.target.value}Z`);
                field.onChange(Number.isNaN(instant.getTime()) ? "" : instant.toISOString());
              }}
            />
          </Field>
        );
      }}
    />
  );
}
