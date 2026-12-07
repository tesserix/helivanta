"use client";

import { z } from "zod";
import { useQueryClient } from "@tanstack/react-query";
import { Badge, Button, Input } from "@tesserix/web";
import { CalendarPlus } from "lucide-react";
import { Can, apiFetch, useApiMutation, useApiPagedQuery } from "@helivanta/api";
import { Field, formatTime, LoadMore, Panel, QueryState, useZodForm } from "@helivanta/ui";

type Visit = {
  id: string;
  patient_name: string;
  department: string;
  status: string;
  created_at: string;
};

const visitSchema = z.object({
  patient_name: z.string().min(1, "Patient name is required").max(200),
});

export function VisitPanel({ department }: { department: "OPD" | "IPD" }) {
  const queryClient = useQueryClient();
  const visits = useApiPagedQuery<Visit>(["visits"], "/medicore/visits");
  const form = useZodForm(visitSchema, { patient_name: "" });

  const createVisit = useApiMutation(
    async (values: z.infer<typeof visitSchema>) => {
      const receipt = await apiFetch<{ id: string }>("/medicore/visits", {
        method: "POST",
        body: JSON.stringify({ ...values, department }),
      });
      // A pre-creation snapshot must not win over the subsequent invalidation.
      await queryClient.cancelQueries({ queryKey: ["visits"] });
      return receipt;
    },
    {
      successToast: "Visit created",
      invalidate: [["visits"]],
      onSuccess: () => form.reset(),
    },
  );

  return (
    <Panel flush className="max-w-2xl">
      <div className="border-b px-5 py-4">
        <h2 className="text-sm font-semibold text-foreground">Visits</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">
          New visits open a pending order in Lab.
        </p>
      </div>
      <Can permission="medicore.visit.create">
        <form
          noValidate
          onSubmit={form.handleSubmit((values) => createVisit.mutate(values))}
          className="flex flex-wrap items-end gap-3 border-b px-5 py-4"
        >
          <div className="min-w-56 flex-1">
            <Field
              id="patient_name"
              label="Patient name"
              error={form.formState.errors.patient_name?.message}
            >
              <Input
                id="patient_name"
                placeholder="e.g. Asha Rao"
                {...form.register("patient_name")}
              />
            </Field>
          </div>
          <Button type="submit" disabled={createVisit.isPending}>
            {createVisit.isPending ? "Creating…" : "Create visit"}
          </Button>
        </form>
      </Can>
      <QueryState
        query={visits}
        label="visits"
        empty={{ icon: CalendarPlus, title: "No visits yet", hint: "Create the first one above." }}
      >
        {(items) => (
          <ul className="divide-y text-sm">
            {items.map((v) => (
              <li key={v.id} className="flex items-center justify-between gap-4 px-5 py-3">
                <div className="flex min-w-0 items-center gap-3">
                  <span className="truncate font-medium text-foreground">{v.patient_name}</span>
                  <Badge variant="secondary">{v.department}</Badge>
                </div>
                <time className="shrink-0 tabular-nums text-muted-foreground">
                  {formatTime(v.created_at)}
                </time>
              </li>
            ))}
          </ul>
        )}
      </QueryState>
      <LoadMore
        hasMore={visits.hasMore}
        isLoading={visits.isFetchingMore}
        onClick={visits.loadMore}
      />
    </Panel>
  );
}
