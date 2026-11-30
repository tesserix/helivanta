import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const base = resolve(root, "apps/shell/content/docs");
const source = readFileSync(resolve(base, "pharmacy.json"));
const corpus = JSON.parse(source);
const manifest = JSON.parse(readFileSync(resolve(base, "downloads/manifest.json"), "utf8"));
const hash = (bytes) => createHash("sha256").update(bytes).digest("hex");
assert.equal(corpus.version, manifest.version);
assert.equal(hash(source), manifest.sourceSha256, "Regenerate exports after editing content");
assert.equal(corpus.articles.length, 23);
assert.equal(corpus.cases.length, 79);
const slugs = new Set(corpus.articles.map((article) => article.slug));
assert.equal(slugs.size, corpus.articles.length);
const ids = new Set(corpus.cases.map((item) => item.id));
assert.equal(ids.size, corpus.cases.length);
const release = JSON.parse(
  readFileSync(resolve(root, "contracts/release-capabilities.json"), "utf8"),
);
for (const article of corpus.articles) {
  assert.match(article.slug, /^[a-z][a-z-]{1,60}$/);
  assert.ok(
    !["tests", "downloads"].includes(article.slug),
    "Article collides with a reserved reader route",
  );
  assert.match(article.reviewedOn, /^\d{4}-\d{2}-\d{2}$/);
  assert.equal(article.contentVersion, corpus.version);
  assert.ok(article.title && article.summary && article.owner && article.jurisdiction);
  assert.ok(article.sections.length > 0 && article.sections.length <= 20);
  const sections = new Set();
  for (const section of article.sections) {
    assert.match(section.id, /^[a-z][a-z-]{1,80}$/);
    assert.ok(!sections.has(section.id));
    sections.add(section.id);
    assert.ok(section.title && section.paragraphs.length);
    for (const text of section.paragraphs)
      assert.ok(typeof text === "string" && text.length <= 8000);
  }
  for (const slug of article.related) assert.ok(slugs.has(slug), `Unknown related article ${slug}`);
  if (article.appHref)
    assert.ok(
      release.pages.some((page) => page.path === article.appHref),
      `Unclassified app link ${article.appHref}`,
    );
}
for (const item of corpus.cases) {
  assert.match(item.id, /^PH-[A-Z]+-\d{2}$/);
  for (const key of [
    "title",
    "model",
    "area",
    "actor",
    "execution",
    "prerequisites",
    "expectedScreen",
    "expectedEffects",
    "adverseCheck",
    "gate",
  ])
    assert.ok(typeof item[key] === "string" && item[key].length > 0, `${item.id}.${key}`);
  assert.ok(
    item.steps.length >= 1 &&
      item.steps.every((step) => typeof step === "string" && step.length > 0),
  );
}
const text = source.toString();
assert.ok(
  !/gke_|kubeconfig|unidevidp@|tesseracthub-\d|BEGIN PRIVATE KEY|Bearer\s+[A-Za-z0-9._-]{20}|\/Users\//i.test(
    text,
  ),
  "Private operational details cannot be published",
);
for (const [file, entry] of Object.entries(manifest.files)) {
  const bytes = readFileSync(resolve(base, "downloads", file));
  assert.equal(hash(bytes), entry.sha256);
  assert.equal(bytes.length, entry.bytes);
}
const csv = readFileSync(resolve(base, "downloads/pharmacy-results.csv"), "utf8");
for (const id of ids) assert.ok(csv.includes(`,${id},`));
assert.equal((csv.match(/,NOT RUN,/g) ?? []).length, 79);
assert.ok(
  readFileSync(resolve(base, "downloads/pharmacy-guide.pdf"))
    .subarray(0, 5)
    .equals(Buffer.from("%PDF-")),
);
console.log(
  "Documentation verified: 23 articles, 79 cases, versioned PDF/CSV, links and privacy sentinels",
);

assert.ok(corpus.articles.length + corpus.cases.length <= 500);
assert.ok(source.length <= 1024 * 1024, "Publication exceeds the search budget");
