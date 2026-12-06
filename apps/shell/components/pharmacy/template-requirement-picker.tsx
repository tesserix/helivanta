"use client";

import { useEffect, useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Button, Input } from "@tesserix/web";
import {
  CatalogueSearchContract,
  pharmacyKey,
  readPharmacyTemplateProducts,
  searchPharmacyTemplateFormulations,
  usePagedQuery,
  type CatalogueProduct,
  type PharmacyTemplateSnapshot,
  type PharmacyTemplateInput,
  type PharmacyTemplateScope,
} from "@helivanta/api";
import { Field, RequestFailure, RefreshButton, SelectControl } from "@helivanta/ui";

type Requirement = PharmacyTemplateInput["lines"][number];
export type RequirementDescription = Omit<PharmacyTemplateSnapshot["items"][number], "requirement">;
function composition(row: CatalogueProduct) {
  return row.ingredients
    .map(
      (item) =>
        `${item.inn_name} ${item.strength_value} ${item.strength_unit}${item.per_value ? ` / ${item.per_value} ${item.per_unit}` : ""}`,
    )
    .join(" + ");
}
export function TemplateRequirementPicker({
  scope,
  onChoose,
  onSourceError,
}: {
  scope: PharmacyTemplateScope;
  onSourceError?: (error: unknown) => void;
  onChoose: (line: Requirement, description: RequirementDescription) => void;
}) {
  const prefix = useId();
  const [mode, setMode] = useState<"product" | "generic">("product");
  const [query, setQuery] = useState("");
  const [searched, setSearched] = useState<{ mode: typeof mode; q: string } | null>(null);
  const [error, setError] = useState("");
  const matches = searched?.mode === mode && searched.q === query.trim();
  const base = pharmacyKey(scope, "template-choices", scope.subject);
  const local = usePagedQuery(
    [...base, "local", searched?.q],
    (cursor, signal) =>
      readPharmacyTemplateProducts(scope, searched?.q ?? "", cursor ?? null, signal),
    { enabled: !!matches && mode === "product", retry: false, gcTime: 0 },
  );
  const generic = useQuery({
    queryKey: [...base, "generic", searched?.q],
    queryFn: ({ signal }) => searchPharmacyTemplateFormulations(scope, searched!.q, signal),
    enabled: !!matches && mode === "generic",
    retry: false,
    gcTime: 0,
  });
  useEffect(() => {
    const failure = local.error ?? generic.error;
    if (failure) onSourceError?.(failure);
  }, [local.error, generic.error, onSourceError]);
  const formulations = [
    ...new Map(
      (generic.data?.data ?? []).map((row) => [
        `${row.formulation_id.toLowerCase()}:${row.formulation_version_id.toLowerCase()}`,
        row,
      ]),
    ).values(),
  ];
  return (
    <section aria-label="Choose a requirement" className="space-y-3 rounded-md border p-3">
      <Field id={`${prefix}-kind`} label="Requirement type">
        <SelectControl
          id={`${prefix}-kind`}
          value={mode}
          onValueChange={(value) => setMode(value as typeof mode)}
          options={[
            { value: "product", label: "Local item" },
            { value: "generic", label: "Generic formulation" },
          ]}
        />
      </Field>
      <Field id={`${prefix}-query`} label="Find a requirement" error={error}>
        <Input
          id={`${prefix}-query`}
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
      </Field>
      <Button
        type="button"
        variant="outline"
        disabled={!!matches}
        onClick={() => {
          const input = CatalogueSearchContract.safeParse({ q: query.trim() });
          if (!input.success) {
            setError("Enter 2 to 200 characters to find a requirement.");
            return;
          }
          setError("");
          setSearched({ mode, q: input.data.q });
        }}
      >
        Search requirements
      </Button>
      {matches && (
        <RefreshButton
          refresh={mode === "product" ? local.retry : () => generic.refetch()}
          error={mode === "product" ? local.error : generic.error}
          busy={mode === "product" ? local.isPending || local.isRefreshing : generic.isFetching}
        >
          Refresh requirement choices
        </RefreshButton>
      )}
      {mode === "generic" && (
        <p className="text-sm">
          Choose the formulation only. A brand or pack will require a separate authorized selection.
          Enter the required inventory issue unit explicitly.
        </p>
      )}
      {matches &&
        (mode === "product" ? (
          <>
            {local.isPending || local.isRefreshing ? (
              <p role="status">Finding local items…</p>
            ) : local.isError ? (
              <RequestFailure
                message="Local items could not be loaded."
                error={local.error}
                retry={local.retry}
              />
            ) : (
              <>
                {!local.items.length && <p>No matching active local items.</p>}
                <ul className="space-y-2">
                  {local.items.map((row) => (
                    <li key={row.id}>
                      <Button
                        type="button"
                        variant="outline"
                        onClick={() =>
                          onChoose(
                            {
                              kind: "product",
                              product_id: row.id,
                              product_version: row.version,
                              quantity_units: Number.NaN,
                              unit_of_issue: row.unit_of_issue,
                            },
                            {
                              label: row.brand_name,
                              local_code: row.sku,
                              composition: row.generic_name,
                              dose_form: row.dosage_form,
                              route: row.route,
                            },
                          )
                        }
                      >
                        Choose {row.brand_name} · {row.sku}
                      </Button>
                      <p className="text-sm">
                        {row.generic_name} · {row.dosage_form} · {row.route} · {row.unit_of_issue} ·
                        local version {row.version}
                      </p>
                    </li>
                  ))}
                </ul>
                {local.hasMore && (
                  <Button
                    type="button"
                    variant="outline"
                    disabled={local.isFetchingMore}
                    onClick={local.loadMore}
                  >
                    Load more local items
                  </Button>
                )}
              </>
            )}
          </>
        ) : (
          <>
            {generic.isPending || generic.isFetching ? (
              <p role="status">Finding formulations…</p>
            ) : generic.isError ? (
              <RequestFailure
                message="Published formulations could not be loaded."
                error={generic.error}
                retry={() => generic.refetch()}
              />
            ) : (
              <>
                {!formulations.length && <p>No matching published formulations.</p>}
                {generic.data?.truncated && (
                  <p role="status">
                    Only the first source matches are shown. Refine your search to see other
                    formulations.
                  </p>
                )}
                <ul className="space-y-2">
                  {formulations.map((row) => (
                    <li
                      key={`${row.formulation_id.toLowerCase()}:${row.formulation_version_id.toLowerCase()}`}
                    >
                      <Button
                        type="button"
                        variant="outline"
                        onClick={() =>
                          onChoose(
                            {
                              kind: "generic",
                              formulation_id: row.formulation_id,
                              formulation_version_id: row.formulation_version_id,
                              quantity_units: Number.NaN,
                              unit_of_issue: "",
                            },
                            {
                              label: row.formulation_label,
                              local_code: null,
                              composition: composition(row),
                              dose_form: row.dose_form,
                              route: row.route,
                            },
                          )
                        }
                      >
                        Choose {row.formulation_label}
                      </Button>
                      <p className="text-sm">
                        {row.dose_form} · {row.route}
                      </p>
                      <p className="text-sm">{composition(row)}</p>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </>
        ))}
    </section>
  );
}
