import { screen, within } from "@testing-library/react";
import { expect, it } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";

import { SignupProgress, type SignupStage } from "./signup-progress";

const LABELS = ["Organisation", "You", "Verify email", "Password", "Secure account"];
const STAGES: SignupStage[] = ["organisation", "you", "verify", "password", "secure"];

// #1937 D2: completed steps say so to assistive tech, the current one is
// aria-current="step", and later ones are plain (muted) items.
it.each(STAGES.map((stage, index) => [stage, index] as const))(
  "marks the steps around %s",
  (stage, index) => {
    renderWithProviders(<SignupProgress current={stage} />);
    const list = screen.getByRole("list", { name: "Signup progress" });
    const items = within(list).getAllByRole("listitem");
    expect(items.map((item) => item.textContent?.replace(" completed", ""))).toEqual(LABELS);
    items.forEach((item, at) => {
      if (at < index) {
        expect(item).toHaveTextContent(`${LABELS[at]} completed`);
        expect(item).not.toHaveAttribute("aria-current");
      } else if (at === index) {
        expect(item).toHaveAttribute("aria-current", "step");
        expect(item).not.toHaveTextContent("completed");
      } else {
        expect(item).not.toHaveAttribute("aria-current");
        expect(item).not.toHaveTextContent("completed");
        expect(item).toHaveClass("text-muted-foreground");
      }
    });
  },
);
