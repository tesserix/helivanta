"use client";

import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Button, Input } from "@tesserix/web";
import {
  formatZonedDateTime,
  pharmacyConsumptionWindowSchema,
  pharmacyKey,
  readConsumptionEvidence,
  type PharmacyConsumptionWindow,
  type PharmacyScope,
} from "@helivanta/api";
import { Field, Panel, RefreshButton, RequestFailure, useZodForm } from "@helivanta/ui";

export function ConsumptionEvidence({
  scope,
  product,
  subject,
  initialDate,
  onClose,
}: {
  scope: PharmacyScope;
  product: string;
  subject: string;
  initialDate: string;
  onClose: () => void;
}) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  const defaults = { from: initialDate, through: initialDate };
  const form = useZodForm(pharmacyConsumptionWindowSchema, defaults);
  const [window, setWindow] = useState<PharmacyConsumptionWindow | null>(defaults);
  const evidence = useQuery({
    queryKey: pharmacyKey(
      scope,
      "consumption",
      subject,
      product,
      window?.from ?? "",
      window?.through ?? "",
    ),
    queryFn: ({ signal }) => {
      if (!window) throw new Error("Choose an evidence period.");
      return readConsumptionEvidence(scope, product, window, signal);
    },
    enabled: !!window,
    retry: false,
    gcTime: 0,
  });
  const row = evidence.data;
  return (
    <Panel aria-label="Recorded sales and returns">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 ref={heading} tabIndex={-1} className="font-semibold">
          Recorded sales and returns
        </h3>
        <Button type="button" variant="outline" onClick={onClose}>
          Close evidence
        </Button>
      </div>
      <p className="mt-2 text-sm text-muted-foreground">
        These are recorded stock postings, not clinical consumption or a purchase recommendation.
        Customer returns remain separate because they enter quarantine. Unrecorded activity is not
        included.
      </p>
      <form
        noValidate
        onSubmit={form.handleSubmit(setWindow)}
        className="mt-4 flex flex-wrap items-end gap-3"
      >
        <Field id="consumption-from" label="From date" error={form.formState.errors.from?.message}>
          <Input
            id="consumption-from"
            type="date"
            {...form.register("from", { onChange: () => setWindow(null) })}
          />
        </Field>
        <Field
          id="consumption-through"
          label="Through date"
          error={form.formState.errors.through?.message}
        >
          <Input
            id="consumption-through"
            type="date"
            {...form.register("through", { onChange: () => setWindow(null) })}
          />
        </Field>
        <Button type="submit">View recorded evidence</Button>
      </form>
      <p className="mt-2 text-xs text-muted-foreground">
        Choose 1 to 90 outlet calendar days. The current day is incomplete.
      </p>
      {!window ? (
        <p className="mt-4" role="status">
          Select View recorded evidence to load the chosen period.
        </p>
      ) : evidence.error ? (
        <RequestFailure
          message="Recorded sales and returns could not be loaded."
          error={evidence.error}
          retry={evidence.refetch}
        />
      ) : evidence.isPending ? (
        <p className="mt-4" role="status">
          Loading recorded sales and returns…
        </p>
      ) : row ? (
        <div className="mt-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="font-medium">
              {row.product.brand_name} · {row.product.sku}
            </p>
            <RefreshButton
              refresh={evidence.refetch}
              error={evidence.error}
              busy={evidence.isFetching}
            >
              Refresh recorded evidence
            </RefreshButton>
          </div>
          <p className="text-sm">
            {row.from_date} through {row.through_date} · {row.time_zone}
          </p>
          <dl className="grid gap-3 sm:grid-cols-3">
            {[
              ["Recorded sales", row.sale_units],
              ["Customer returns to quarantine", row.customer_return_units],
              ["Supplier dispatch", row.supplier_dispatch_units],
            ].map(([label, units]) => (
              <div key={label}>
                <dt className="text-sm text-muted-foreground">{label}</dt>
                <dd className="tabular-nums">
                  {units} {row.product.unit_of_issue}
                </dd>
              </div>
            ))}
          </dl>
          {row.movement_count === 0 && (
            <p>
              No sale, customer-return or supplier-dispatch stock movements were recorded in this
              period.
            </p>
          )}
          <p className="text-xs text-muted-foreground">
            {row.movement_count} recorded movements. Product version {row.product.version}. Observed{" "}
            {formatZonedDateTime(row.observed_at, row.time_zone)}.
          </p>
          <p className="text-xs text-muted-foreground">
            Window: {formatZonedDateTime(row.window_start_at, row.time_zone)} up to{" "}
            {formatZonedDateTime(row.window_end_at, row.time_zone)} (end excluded).
          </p>
        </div>
      ) : null}
    </Panel>
  );
}
