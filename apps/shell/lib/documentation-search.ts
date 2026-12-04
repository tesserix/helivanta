import type { DocumentationSearchEntry } from "./documentation-model";

const normalize = (text: string) =>
  text
    .normalize("NFKD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase();
const synonyms: Record<string, string[]> = {
  count: ["stocktake"],
  stocktake: ["count"],
  lot: ["batch"],
  batch: ["lot"],
  gst: ["tax"],
  tax: ["gst"],
  receive: ["receiving", "quarantine"],
};

export function searchDocumentation(entries: DocumentationSearchEntry[], input: string) {
  const query = normalize(input.trim().slice(0, 200));
  if (!query) return [];
  const words = query.split(/\s+/).slice(0, 32);
  return entries
    .map((entry, index) => {
      const id = normalize(entry.id),
        title = normalize(entry.title);
      const haystack = `${id} ${title} ${normalize(entry.summary)}`;
      const matches = words.every((word) =>
        [word, ...(synonyms[word] ?? [])].some((term) => haystack.includes(term)),
      );
      const score = !matches
        ? 0
        : id === query
          ? 1000
          : title === query
            ? 800
            : title.includes(query)
              ? 400
              : 100;
      return { entry, index, score };
    })
    .filter((item) => item.score > 0)
    .sort((a, b) => b.score - a.score || a.index - b.index)
    .slice(0, 20)
    .map(({ entry }) => entry);
}
