import "server-only";
import raw from "../content/docs/pharmacy.json";
import type { DocumentationCorpus, DocumentationSearchEntry } from "./documentation-model";

export const documentation = raw satisfies DocumentationCorpus;
export const articleHref = (slug: string) => `/docs/pharmacy/${slug}`;
export function documentationSearchEntries(): DocumentationSearchEntry[] {
  return [
    ...documentation.articles.map((article) => ({
      id: article.slug,
      title: article.title,
      summary: `${article.summary} ${article.sections.map((section) => section.title).join(" ")}`,
      href: articleHref(article.slug),
      kind: "Article",
    })),
    ...documentation.cases.map((item) => ({
      id: item.id,
      title: item.title,
      summary: `${item.area}. ${item.model}. ${item.actor}. ${item.expectedScreen}`,
      href: `/docs/pharmacy/tests/${item.id}`,
      kind: "Test case",
    })),
  ];
}
