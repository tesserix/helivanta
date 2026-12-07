import { notFound } from "next/navigation";
import { DocumentationArticleView } from "@/components/documentation/article";
import { documentation } from "@/lib/documentation-content";
import { requireDocumentationSession } from "@/lib/documentation-session";

export default async function DocumentationArticlePage({
  params,
}: {
  params: Promise<{ module: string; article: string }>;
}) {
  await requireDocumentationSession();
  const selected = await params;
  const article =
    selected.module === "pharmacy" &&
    documentation.articles.find((item) => item.slug === selected.article);
  if (!article) notFound();
  return (
    <DocumentationArticleView
      article={article}
      related={documentation.articles.filter((item) => article.related.includes(item.slug))}
    />
  );
}
