import type { Metadata } from "next";
import { GuardedLink as Link } from "@helivanta/ui";
import { documentation } from "@/lib/documentation-content";
import { requireDocumentationSession } from "@/lib/documentation-session";

export const metadata: Metadata = {
  title: "Documentation | Helivanta",
  robots: { index: false, follow: false },
};
export const dynamic = "force-dynamic";

export default async function DocumentationLayout({ children }: { children: React.ReactNode }) {
  await requireDocumentationSession();
  const topics = (
    <nav aria-label="Documentation topics" className="space-y-4 text-sm">
      <Link href="/docs" className="block font-semibold underline underline-offset-4">
        Documentation home
      </Link>
      <Link href="/docs/search" className="block underline underline-offset-4">
        Search documentation
      </Link>
      <p className="font-semibold">Pharmacy</p>
      <ul className="space-y-3">
        {documentation.articles.map((article) => (
          <li key={article.slug}>
            <Link
              href={`/docs/pharmacy/${article.slug}`}
              className="block text-muted-foreground hover:text-foreground hover:underline"
            >
              {article.title}
            </Link>
          </li>
        ))}
      </ul>
      <Link href="/docs/pharmacy/downloads" className="block underline underline-offset-4">
        Printable guide and results sheet
      </Link>
      <Link href="/docs/glossary" className="block underline underline-offset-4">
        Glossary
      </Link>
    </nav>
  );
  return (
    <div className="documentation-reader grid min-w-0 gap-8 lg:grid-cols-[14rem_minmax(0,1fr)]">
      <a href="#documentation-content" className="sr-only focus:not-sr-only">
        Skip to documentation content
      </a>
      <aside className="hidden lg:block">
        <div className="sticky top-0 max-h-[80vh] overflow-y-auto pr-3">{topics}</div>
      </aside>
      <div className="min-w-0">
        <details className="mb-6 lg:hidden">
          <summary className="cursor-pointer py-3 font-medium">Browse documentation topics</summary>
          <div className="py-4">{topics}</div>
        </details>
        <div id="documentation-content" tabIndex={-1}>
          {children}
        </div>
      </div>
    </div>
  );
}
