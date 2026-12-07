import { notFound } from "next/navigation";
import { DocumentationArticleView } from "@/components/documentation/article";
import { documentation } from "@/lib/documentation-content";
import { requireDocumentationSession } from "@/lib/documentation-session";

export default async function DocumentationModule({
  params,
}: {
  params: Promise<{ module: string }>;
}) {
  await requireDocumentationSession();
  if ((await params).module !== "pharmacy") notFound();
  const article = documentation.articles.find((item) => item.slug === "overview")!;
  return (
    <DocumentationArticleView
      article={article}
      related={documentation.articles.filter((item) => article.related.includes(item.slug))}
    />
  );
}
