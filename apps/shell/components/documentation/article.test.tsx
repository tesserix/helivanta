import { expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import { renderWithProviders } from "@helivanta/api/testing";
import corpus from "@/content/docs/pharmacy.json";
import { DocumentationArticleView } from "./article";
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));
it("exposes versioned guidance, heading anchors and related procedures", () => {
  const article = corpus.articles[0];
  renderWithProviders(
    <DocumentationArticleView
      article={article}
      related={[{ slug: "roles", title: "Roles guide" }]}
    />,
  );
  expect(screen.getByRole("heading", { name: article.title })).toBeInTheDocument();
  expect(screen.getByText(/Reviewed 2026-11-30/)).toHaveTextContent(corpus.version);
  expect(screen.getByRole("link", { name: "Roles guide" })).toHaveAttribute(
    "href",
    "/docs/pharmacy/roles",
  );
  expect(screen.getByRole("link", { name: "Find a manual test procedure" })).toHaveAttribute(
    "href",
    "/docs/pharmacy/tests",
  );
  expect(screen.getAllByRole("link", { name: article.sections[0].title })[0]).toHaveAttribute(
    "href",
    `#${article.sections[0].id}`,
  );
});
