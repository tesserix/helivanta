"use client";

import { useEffect, useId, useRef, useState } from "react";
import { z } from "@/lib/csp-zod";
import { Button, Input } from "@tesserix/web";
import {
  ApiError,
  apiFetch,
  pharmacyRoot,
  pharmacyActorHeaders,
  pharmacyKey,
  newPharmacyId,
  useApiMutation,
  CatalogueSearchResultContract,
  CatalogueSearchContract,
  CatalogueImportContract,
  catalogueDoseForms,
  catalogueStrengthUnits,
  cataloguePerUnits,
  type CatalogueSearch,
  type CatalogueProduct,
  type PharmacyProduct,
  type PharmacyActorScope,
} from "@helivanta/api";
import { Field, FormSelectField, Panel, useZodForm } from "@helivanta/ui";
import { useReportState, type FormState } from "@/lib/use-list-detail";
import { CurrencyAmountField } from "./currency-amount-field";

function optionalDecimal(schema: z.ZodOptional<z.ZodString>) {
  return z
    .string()
    .trim()
    .refine(
      (value) => value === "" || schema.safeParse(value).success,
      "Use up to eight integer digits and six decimal places.",
    )
    .transform((value) => value || undefined);
}

const searchSchema = CatalogueSearchContract.extend({
  q: z.string().trim().pipe(CatalogueSearchContract.shape.q),
  matching: CatalogueSearchContract.shape.matching.transform((value) =>
    value === "prefix" ? undefined : value,
  ),
  form: CatalogueSearchContract.shape.form
    .or(z.literal(""))
    .transform((value) => value || undefined),
  strength_value: optionalDecimal(CatalogueSearchContract.shape.strength_value),
  strength_unit: CatalogueSearchContract.shape.strength_unit
    .or(z.literal(""))
    .transform((value) => value || undefined),
  per_value: optionalDecimal(CatalogueSearchContract.shape.per_value),
  per_unit: CatalogueSearchContract.shape.per_unit
    .or(z.literal(""))
    .transform((value) => value || undefined),
}).superRefine((value, ctx) => {
  if (!!value.strength_value !== !!value.strength_unit)
    ctx.addIssue({
      code: "custom",
      path: [value.strength_value ? "strength_unit" : "strength_value"],
      message: "Enter both a strength value and its unit.",
    });
  if (!!value.per_value !== !!value.per_unit)
    ctx.addIssue({
      code: "custom",
      path: [value.per_value ? "per_unit" : "per_value"],
      message: "Enter both the per quantity and its unit.",
    });
  if ((value.per_value || value.per_unit) && !value.strength_value)
    ctx.addIssue({
      code: "custom",
      path: ["strength_value"],
      message: "Enter the ingredient strength before its per quantity.",
    });
  if (value.strength_value && !/[1-9]/.test(value.strength_value))
    ctx.addIssue({
      code: "custom",
      path: ["strength_value"],
      message: "Enter a positive strength.",
    });
  if (value.per_value && !/[1-9]/.test(value.per_value))
    ctx.addIssue({
      code: "custom",
      path: ["per_value"],
      message: "Enter a positive per quantity.",
    });
});

const formOptions = [
  { value: "", label: "All dose forms" },
  ...catalogueDoseForms.map((value) => ({ value, label: value })),
];
const strengthOptions = [
  { value: "", label: "Not specified" },
  ...catalogueStrengthUnits.map((value) => ({ value, label: value })),
];
const perOptions = [
  { value: "", label: "Not specified" },
  ...cataloguePerUnits.map((value) => ({ value, label: value })),
];

const localCodeSchema = z.object({
  sku: z
    .string()
    .trim()
    .toUpperCase()
    .transform((value) => value || undefined)
    .refine((value) => CatalogueImportContract.shape.sku.safeParse(value).success, {
      message:
        "Use up to 40 letters, numbers, dots, underscores or hyphens; start with a letter or number.",
    }),
});

type DrugCataloguePickerProps = {
  scope: PharmacyActorScope;
  onSaved: (product: PharmacyProduct) => void;
  onStateChange?: FormState;
};

type AdoptionAttempt = {
  readonly path: string;
  readonly body: string;
  readonly headers: Readonly<ReturnType<typeof pharmacyActorHeaders>>;
  uncertain: boolean;
  inFlight: boolean;
};

export function DrugCataloguePicker(props: DrugCataloguePickerProps) {
  const { tenantId, subject, pharmacyId, outletId } = props.scope;
  return (
    <ScopedDrugCataloguePicker
      key={JSON.stringify([tenantId, subject, pharmacyId, outletId])}
      {...props}
    />
  );
}

function ScopedDrugCataloguePicker({ scope, onSaved, onStateChange }: DrugCataloguePickerProps) {
  const form = useZodForm(searchSchema, {
    q: "",
    matching: "prefix",
    form: "",
    strength_value: "",
    strength_unit: "",
    per_value: "",
    per_unit: "",
  });
  const draft = form.watch();
  const codeForm = useZodForm(localCodeSchema, { sku: "" });
  const query = draft.q;
  const identityId = useId();
  // The backend refuses a query over 200 characters (drugmaster/catalogue.go SearchCatalogue).
  const tooLong = query.trim().length > 200;
  const { setFocus } = form;
  useEffect(() => {
    setFocus("q");
  }, [setFocus]);
  const [selection, setSelection] = useState<CatalogueProduct | null>(null);
  const [price, setPrice] = useState(0);
  const attempt = useRef<AdoptionAttempt | null>(null);
  const active = useRef(true);
  const [unconfirmed, setUnconfirmed] = useState(false);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
    };
  }, []);
  const search = useApiMutation(
    async (input: CatalogueSearch) => {
      const params = new URLSearchParams();
      for (const [key, value] of Object.entries(input)) {
        if (value !== undefined) params.set(key, value);
      }
      const response = CatalogueSearchResultContract.parse(
        await apiFetch<unknown>(`${pharmacyRoot(scope)}/catalogue/drugmaster?${params}`),
      );
      if (response.matching !== "gtin" && response.matching !== (input.matching ?? "prefix"))
        throw new Error("The medicine search mode could not be verified.");
      return response;
    },
    { suppressErrorToast: true },
  );
  const add = useApiMutation(
    async () => {
      const command = attempt.current;
      if (!command) throw new Error("Choose a medicine first.");
      try {
        return await apiFetch<PharmacyProduct>(command.path, {
          method: "PUT",
          body: command.body,
          headers: command.headers,
        });
      } catch (error) {
        const refused =
          error instanceof ApiError &&
          [400, 401, 403, 404, 409, 413, 415, 422].includes(error.status);
        if (!command.uncertain && refused) {
          attempt.current = null;
        } else {
          command.uncertain = true;
          if (active.current) setUnconfirmed(true);
        }
        throw error;
      } finally {
        command.inFlight = false;
      }
    },
    {
      suppressErrorToast: true,
      networkMode: "always",
      gcTime: 0,
      invalidate: [pharmacyKey(scope, "catalogue")],
      onSuccess: (product) => {
        attempt.current = null;
        if (!active.current) return;
        setUnconfirmed(false);
        onSaved(product);
      },
    },
  );
  const frozen = add.isPending || unconfirmed;
  const run = () => {
    const command = attempt.current;
    if (!command || command.inFlight) return;
    command.inFlight = true;
    add.mutate();
  };
  const start = () =>
    codeForm.handleSubmit((input) => {
      if (frozen || attempt.current || !selection) return;
      attempt.current = {
        path: `${pharmacyRoot(scope)}/catalogue/products/${newPharmacyId()}/from-drugmaster`,
        body: JSON.stringify(
          CatalogueImportContract.parse({
            version_id: selection.version_id,
            formulation_version_id: selection.formulation_version_id,
            currency: "INR",
            mrp_minor: price,
            ...(input.sku ? { sku: input.sku } : {}),
          }),
        ),
        headers: Object.freeze(pharmacyActorHeaders(scope)),
        uncertain: false,
        inFlight: false,
      };
      run();
    })();
  const current = searchSchema.safeParse(draft);
  const matchesSearch =
    current.success && JSON.stringify(current.data) === JSON.stringify(search.variables);
  useReportState(onStateChange, !!selection && matchesSearch, search.isPending || add.isPending);
  return (
    <Panel className="mb-6 space-y-4">
      <h3 className="font-semibold">Add from the medicine master</h3>
      <form
        noValidate
        onSubmit={form.handleSubmit((input) => {
          if (tooLong || frozen) return;
          setSelection(null);
          search.reset();
          add.reset();
          search.mutate(input);
        })}
        className="space-y-4"
      >
        <div className="grid gap-3 sm:grid-cols-2">
          <Field
            id="master-query"
            label="Medicine name, composition or barcode"
            error={tooLong ? "At most 200 characters" : form.formState.errors.q?.message}
          >
            <Input id="master-query" disabled={frozen} {...form.register("q")} />
          </Field>
          <FormSelectField
            control={form.control}
            name="form"
            id="master-form"
            label="Dose form"
            options={formOptions}
            disabled={frozen}
          />
        </div>
        <FormSelectField
          control={form.control}
          name="matching"
          id="master-matching"
          label="Name matching"
          options={[
            { value: "prefix", label: "Starts with the name" },
            { value: "similar", label: "Include similar spellings" },
          ]}
          disabled={frozen}
        />
        {draft.matching === "similar" && (
          <p className="text-sm text-muted-foreground">
            Similar spellings are not equivalent medicines. Use at least three letters, then compare
            every ingredient, strength, form and pack before choosing. Barcodes stay exact.
          </p>
        )}
        <fieldset disabled={frozen} className="space-y-3">
          <legend className="text-sm font-medium">Exact ingredient strength (optional)</legend>
          <p className="text-sm text-muted-foreground">
            Use the declared strength and, for a concentration, its per quantity and unit. Values
            match exactly; units are not converted.
          </p>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <Field
              id="master-strength"
              label="Strength value"
              error={form.formState.errors.strength_value?.message}
            >
              <Input
                id="master-strength"
                inputMode="decimal"
                {...form.register("strength_value")}
              />
            </Field>
            <FormSelectField
              control={form.control}
              name="strength_unit"
              id="master-strength-unit"
              label="Strength unit"
              options={strengthOptions}
              disabled={frozen}
            />
            <Field
              id="master-per"
              label="Per quantity"
              error={form.formState.errors.per_value?.message}
            >
              <Input id="master-per" inputMode="decimal" {...form.register("per_value")} />
            </Field>
            <FormSelectField
              control={form.control}
              name="per_unit"
              id="master-per-unit"
              label="Per unit"
              options={perOptions}
              disabled={frozen}
            />
          </div>
        </fieldset>
        <Button type="submit" disabled={query.trim().length < 2 || search.isPending || frozen}>
          Search medicines
        </Button>
      </form>
      {search.isError && (
        <p role="alert">Could not search the published medicine master. Try again.</p>
      )}
      {matchesSearch && search.isSuccess && search.data.data.length === 0 && (
        <p role="status">No published medicines match. You can add a product by hand below.</p>
      )}
      {matchesSearch && search.data?.truncated && (
        <p role="status">
          More than 20 packs match. Narrow the name, dose form or exact strength to find the right
          pack.
        </p>
      )}
      {matchesSearch && search.data && (
        <ul className="space-y-3">
          {search.data.data.map((row) => (
            <li key={row.version_id}>
              <Button
                type="button"
                variant="outline"
                disabled={frozen || search.isPending}
                className="h-auto max-w-full whitespace-normal text-left"
                aria-describedby={`${identityId}-${row.version_id}`}
                onClick={() => {
                  if (frozen) return;
                  setSelection(row);
                  add.reset();
                }}
                aria-pressed={selection?.version_id === row.version_id}
              >
                {row.brand_name} · {row.formulation_label} · {row.pack_size} {row.unit_of_issue} ·{" "}
                {row.manufacturer}
              </Button>
              <div id={`${identityId}-${row.version_id}`} className="mt-2 text-sm">
                <p>
                  Form: {row.dose_form} · Route: {row.route}
                </p>
                <ul className="mt-1 space-y-1">
                  {row.ingredients.map((ingredient) => (
                    <li key={ingredient.molecule_id}>
                      {`${ingredient.inn_name}: ${ingredient.strength_value} ${ingredient.strength_unit}${
                        ingredient.per_value !== null && ingredient.per_unit !== null
                          ? ` per ${ingredient.per_value} ${ingredient.per_unit}`
                          : ""
                      }`}
                    </li>
                  ))}
                </ul>
              </div>
            </li>
          ))}
        </ul>
      )}
      {matchesSearch && selection && (
        <div className="space-y-4">
          <p>
            {selection.source_name} · {selection.source_version} · effective {selection.valid_from}
          </p>
          <p>
            Source schedule: {selection.regulatory_class}; NDPS: {selection.ndps ? "Yes" : "No"};
            HSN: {selection.hsn_code}
          </p>
          <p className="text-sm text-muted-foreground">
            Confirm the composition and pack. Outlet schedule, tax and price-control reviews are
            required before stock can be released or sold.
          </p>
          <CurrencyAmountField
            id="master-mrp"
            label="Pack MRP"
            currency="INR"
            initialMinor={0}
            disabled={frozen}
            onChange={setPrice}
          />
          <Field
            id="master-local-code"
            label="Local item code (optional)"
            error={codeForm.formState.errors.sku?.message}
          >
            <Input
              id="master-local-code"
              disabled={frozen}
              aria-describedby="master-local-code-help"
              {...codeForm.register("sku")}
            />
          </Field>
          <p id="master-local-code-help" className="text-sm text-muted-foreground">
            Leave blank for an automatic code. Codes are saved in uppercase and identify this
            outlet's item, not the medicine master.
          </p>
          {add.isError && (
            <p role="alert">
              {unconfirmed &&
                "The addition's outcome is unconfirmed. Retry the original addition to recover its result. Leaving this form does not cancel it. "}
              {add.error.message}
            </p>
          )}
          <Button
            type="button"
            disabled={
              add.isPending ||
              search.isPending ||
              (!unconfirmed &&
                (!Number.isSafeInteger(price) || price < 0 || price > 1_000_000_000_000))
            }
            onClick={unconfirmed ? run : start}
          >
            {add.isPending
              ? unconfirmed
                ? "Retrying…"
                : "Adding…"
              : unconfirmed
                ? "Retry original addition"
                : "Add selected medicine"}
          </Button>
        </div>
      )}
    </Panel>
  );
}
