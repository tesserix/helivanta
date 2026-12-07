"use client";

import { useState } from "react";
import { Input } from "@tesserix/web";
import { GuardedLink as Link, Panel } from "@helivanta/ui";
import type { DocumentationSearchEntry } from "@/lib/documentation-model";
import { searchDocumentation } from "@/lib/documentation-search";

export function DocumentationSearch({ entries }: { entries: DocumentationSearchEntry[] }) {
  const [query, setQuery] = useState("");
  const results = searchDocumentation(entries, query);
  return (
    <section aria-label="Documentation search" className="space-y-5">
      <label htmlFor="documentation-query" className="block space-y-2 font-medium">
        <span>Search documentation</span>
        <Input
          id="documentation-query"
          type="search"
          value={query}
          onChange={(event) => setQuery(event.target.value.slice(0, 200))}
          autoComplete="off"
          aria-describedby="documentation-search-help"
        />
      </label>
      <p id="documentation-search-help" className="text-sm text-muted-foreground">
        Try stocktake, lot, GST or a case ID. Search stays in this page and is not saved or sent to
        a search service.
      </p>
      <p role="status" className="text-sm text-muted-foreground">
        {!query.trim()
          ? "Enter a topic or case ID to search."
          : results.length
            ? `${results.length} matching results. Up to 20 are shown; refine your search for more.`
            : "No matching articles or cases. Try a shorter term or browse Pharmacy."}
      </p>
      <ul className="space-y-3">
        {results.map((item) => (
          <li key={item.href}>
            <Panel>
              <p className="mb-1 text-sm text-muted-foreground">
                {item.kind} · {item.id}
              </p>
              <Link href={item.href} className="font-semibold underline underline-offset-4">
                {item.title}
              </Link>
              <p className="mt-2 text-sm text-muted-foreground">{item.summary}</p>
            </Panel>
          </li>
        ))}
      </ul>
      <Link href="/docs/pharmacy" className="text-sm underline underline-offset-4">
        Browse pharmacy topics
      </Link>
    </section>
  );
}
