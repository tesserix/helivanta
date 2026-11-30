import { expect, it } from "vitest";
import { searchDocumentation } from "./documentation-search";

it("ranks exact case IDs ahead of text matches and returns bounded results", () => {
  const entries = [
    {
      id: "stock",
      title: "Count history",
      summary: "See PH-COUNT-08",
      href: "/docs/pharmacy/stock",
      kind: "Article",
    },
    {
      id: "PH-COUNT-08",
      title: "Independent review",
      summary: "Count stock",
      href: "/docs/pharmacy/tests/PH-COUNT-08",
      kind: "Test case",
    },
  ];
  expect(searchDocumentation(entries, "PH-COUNT-08").map((x) => x.id)).toEqual([
    "PH-COUNT-08",
    "stock",
  ]);
  expect(searchDocumentation(entries, "")).toEqual([]);
  expect(
    searchDocumentation(
      Array.from({ length: 40 }, (_, i) => ({ ...entries[0], id: String(i) })),
      "count",
    ),
  ).toHaveLength(20);
});
