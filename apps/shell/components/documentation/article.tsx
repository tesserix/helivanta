import { GuardedLink as Link, PageHeading } from "@helivanta/ui";
import type { DocumentationArticle } from "@/lib/documentation-model";
import { DocumentationDestination } from "./destination";

export function DocumentationArticleView({
  article,
  related,
}: {
  article: DocumentationArticle;
  related: { slug: string; title: string }[];
}) {
  return (
    <div className="grid min-w-0 gap-8 xl:grid-cols-[minmax(0,1fr)_12rem]">
      <article className="min-w-0 max-w-3xl space-y-6">
        <nav aria-label="Breadcrumb" className="text-sm text-muted-foreground">
          <Link href="/docs">Documentation</Link> / <Link href="/docs/pharmacy">Pharmacy</Link>
        </nav>
        <PageHeading title={article.title} description={article.summary} />
        <p className="text-sm text-muted-foreground">
          Reviewed {article.reviewedOn} · Content {article.contentVersion}
          <br />
          {article.jurisdiction} · {article.models.join(" and ")}
        </p>
        <p className="text-sm text-muted-foreground">
          Content owner: {article.owner}. This guide is not a live release check or clinical
          approval.
        </p>
        <details className="xl:hidden">
          <summary className="cursor-pointer font-medium">On this page</summary>
          <SectionLinks article={article} />
        </details>
        {article.sections.map((section) => (
          <section key={section.id} id={section.id} className="scroll-mt-6 space-y-3">
            <h3 className="text-lg font-semibold">
              <Link href={`#${section.id}`} className="underline-offset-4 hover:underline">
                {section.title}
              </Link>
            </h3>
            {section.paragraphs.map((paragraph) => (
              <p key={paragraph} className="leading-7 text-foreground">
                {paragraph}
              </p>
            ))}
          </section>
        ))}
        {article.appHref && <DocumentationDestination href={article.appHref} />}
        <section className="space-y-3">
          <h3 className="text-lg font-semibold">Related guidance</h3>
          <ul className="space-y-2">
            {related.map((item) => (
              <li key={item.slug}>
                <Link href={`/docs/pharmacy/${item.slug}`} className="underline underline-offset-4">
                  {item.title}
                </Link>
              </li>
            ))}
          </ul>
        </section>
        <Link href="/docs/pharmacy/tests" className="inline-block underline underline-offset-4">
          Find a manual test procedure
        </Link>
      </article>
      <aside aria-label="Article contents" className="hidden xl:block">
        <div className="sticky top-0 space-y-3">
          <p className="text-sm font-semibold">On this page</p>
          <SectionLinks article={article} />
        </div>
      </aside>
    </div>
  );
}
function SectionLinks({ article }: { article: DocumentationArticle }) {
  return (
    <ul className="mt-3 space-y-3 text-sm">
      {article.sections.map((section) => (
        <li key={section.id}>
          <Link
            href={`#${section.id}`}
            className="text-muted-foreground underline underline-offset-4"
          >
            {section.title}
          </Link>
        </li>
      ))}
    </ul>
  );
}
