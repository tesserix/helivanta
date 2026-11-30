"use client";

import { useState } from "react";
import { Input } from "@tesserix/web";
import { GuardedLink as Link, Panel, SelectControl } from "@helivanta/ui";
import type { DocumentationCase } from "@/lib/documentation-model";

type CaseSummary = Pick<
  DocumentationCase,
  "id" | "title" | "model" | "area" | "actor" | "execution" | "gate"
>;
export function DocumentationCases({ cases }: { cases: CaseSummary[] }) {
  const [query, setQuery] = useState("");
  const [area, setArea] = useState("");
  const [model, setModel] = useState("");
  const [actor, setActor] = useState("");
  const options = [...new Set(cases.map((item) => item.area))]
    .sort()
    .map((value) => ({ value, label: value }));
  const filtered = cases.filter((item) => {
    const roles: Record<string, string> = {
      O: "owner",
      M: "manager",
      C: "counter",
      R: "reviewer",
      S: "receiver",
      P: "pharmacist",
      F: "finance",
      V: "operator",
    };
    const actorText =
      item.actor.toLowerCase() +
      Object.entries(roles)
        .filter(([code]) => new RegExp(`(^|[^a-zA-Z])${code}([^a-zA-Z]|$)`).test(item.actor))
        .map(([, label]) => ` ${label}`)
        .join("");
    const text = `${item.id} ${item.title} ${item.area} ${item.actor}`.toLowerCase();
    const modelText = item.model.toLowerCase();
    const matchesModel =
      !model ||
      (model === "cross-tenant"
        ? modelText.includes(model)
        : modelText.includes("both") ||
          modelText.includes("run separately") ||
          modelText.includes(model));
    return (
      text.includes(query.trim().toLowerCase()) &&
      (!area || item.area === area) &&
      matchesModel &&
      (!actor || actorText.includes(actor.toLowerCase()))
    );
  });
  return (
    <section aria-label="Manual test library" className="space-y-5">
      <p>
        These {cases.length} procedures have not been executed by opening this page. Each run starts
        NOT RUN. Confirm its prerequisites before performing any action.
      </p>
      <div className="grid gap-4 sm:grid-cols-2">
        <label htmlFor="documentation-case-query" className="space-y-2">
          <span className="text-sm font-medium">Find a test</span>
          <Input
            id="documentation-case-query"
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value.slice(0, 200))}
            autoComplete="off"
          />
        </label>
        <div className="space-y-2">
          <label htmlFor="docs-area" className="text-sm font-medium">
            Workflow
          </label>
          <SelectControl
            id="docs-area"
            value={area}
            onValueChange={setArea}
            options={[{ value: "", label: "All workflows" }, ...options]}
          />
        </div>
        <div className="space-y-2">
          <label htmlFor="docs-model" className="text-sm font-medium">
            Ownership model
          </label>
          <SelectControl
            id="docs-model"
            value={model}
            onValueChange={setModel}
            options={[
              { value: "", label: "All models" },
              { value: "hospital", label: "Hospital-owned" },
              { value: "independent", label: "Independent or chain" },
              { value: "cross-tenant", label: "Cross-tenant collaboration" },
            ]}
          />
        </div>
        <label htmlFor="documentation-case-actor" className="space-y-2">
          <span className="text-sm font-medium">Actor or responsibility</span>
          <Input
            id="documentation-case-actor"
            type="search"
            value={actor}
            onChange={(event) => setActor(event.target.value.slice(0, 100))}
            autoComplete="off"
            placeholder="For example reviewer or finance"
          />
        </label>
      </div>
      <p role="status" className="text-sm text-muted-foreground">
        {filtered.length} of {cases.length} cases match.
      </p>
      {filtered.length === 0 && <p>No matching test cases. Clear a filter or use a case ID.</p>}
      <ul className="space-y-3">
        {filtered.map((item) => (
          <li key={item.id}>
            <Panel>
              <p className="mb-1 text-sm text-muted-foreground">
                {item.id} · {item.area} · {item.model}
              </p>
              <Link
                href={`/docs/pharmacy/tests/${item.id}`}
                className="font-semibold underline underline-offset-4"
              >
                {item.title}
              </Link>
              <p className="mt-2 text-sm">
                {item.actor} · {item.execution}
              </p>
              <p className="mt-2 text-sm text-muted-foreground">{item.gate}</p>
            </Panel>
          </li>
        ))}
      </ul>
    </section>
  );
}
