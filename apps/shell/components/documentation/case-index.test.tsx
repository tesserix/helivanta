import { expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderWithProviders } from "@helivanta/api/testing";
import corpus from "@/content/docs/pharmacy.json";
import { DocumentationCases } from "./case-index";
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));
it("filters all 79 cases by exact ID and responsibility without claiming a passed run", async () => {
  const user = userEvent.setup();
  renderWithProviders(<DocumentationCases cases={corpus.cases} />);
  expect(screen.getByRole("status")).toHaveTextContent("79 of 79");
  expect(screen.getByText(/Each run starts NOT RUN/)).toBeInTheDocument();
  await user.type(screen.getByRole("searchbox", { name: "Find a test" }), "PH-COUNT-08");
  expect(screen.getByRole("status")).toHaveTextContent("1 of 79");
  expect(screen.getByRole("link")).toHaveAttribute("href", "/docs/pharmacy/tests/PH-COUNT-08");
  await user.type(
    screen.getByRole("searchbox", { name: "Actor or responsibility" }),
    "unrecognised actor",
  );
  expect(screen.getByRole("status")).toHaveTextContent("0 of 79");
  expect(screen.getByText(/No matching test cases/)).toBeInTheDocument();
});
