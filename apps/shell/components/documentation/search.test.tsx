import { expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderWithProviders } from "@helivanta/api/testing";
import { DocumentationSearch } from "./search";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));

it("opens the exact protected case from an in-memory query and explains no matches", async () => {
  const user = userEvent.setup();
  renderWithProviders(
    <DocumentationSearch
      entries={[
        {
          id: "PH-COUNT-08",
          title: "Independent review",
          summary: "Count stock",
          href: "/docs/pharmacy/tests/PH-COUNT-08",
          kind: "Test case",
        },
      ]}
    />,
  );
  await user.type(screen.getByRole("searchbox", { name: "Search documentation" }), "PH-COUNT-08");
  expect(screen.getByRole("link", { name: "Independent review" })).toHaveAttribute(
    "href",
    "/docs/pharmacy/tests/PH-COUNT-08",
  );
  await user.clear(screen.getByRole("searchbox"));
  await user.type(screen.getByRole("searchbox"), "<script>unknown</script>");
  expect(screen.getByRole("status")).toHaveTextContent("No matching articles or cases");
  expect(window.location.search).toBe("");
});
