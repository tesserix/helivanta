export type DocumentationSection = { id: string; title: string; paragraphs: string[] };
export type DocumentationArticle = {
  slug: string;
  title: string;
  summary: string;
  reviewedOn: string;
  contentVersion: string;
  owner: string;
  jurisdiction: string;
  models: string[];
  appHref: string | null;
  related: string[];
  sections: DocumentationSection[];
};
export type DocumentationCase = {
  id: string;
  title: string;
  model: string;
  area: string;
  actor: string;
  execution: string;
  prerequisites: string;
  steps: string[];
  expectedScreen: string;
  expectedEffects: string;
  adverseCheck: string;
  gate: string;
};
export type DocumentationCorpus = {
  version: string;
  articles: DocumentationArticle[];
  cases: DocumentationCase[];
};
export type DocumentationSearchEntry = {
  id: string;
  title: string;
  summary: string;
  href: string;
  kind: string;
};
