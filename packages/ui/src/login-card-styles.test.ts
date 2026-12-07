// @vitest-environment node
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";

// #1937 D1: LoginSurface draws the auth card; styles.css gives it its look
// and neutralises AuthCardCentered's own frame inside it.
const css = readFileSync(fileURLToPath(new URL("../styles.css", import.meta.url)), "utf8").replace(
  /\/\*[\s\S]*?\*\//g,
  "",
);

/** Declaration blocks of every rule whose selector list is exactly `selector`. */
function rulesFor(selector: string): string[] {
  return [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
    .filter(([, selectors]) => selectors!.split(",").some((s) => s.trim() === selector))
    .map(([, , body]) => body!);
}

it("draws the card from tokens only", () => {
  const [card] = rulesFor(".login-card");
  expect(card).toMatch(/background:\s*var\(--card\)/);
  expect(card).toMatch(/border:\s*1px solid var\(--border\)/);
  expect(card).toMatch(/border-radius:\s*var\(--radius-xl\)/);
  expect(card).toMatch(/var\(--hms-shadow\)/);
  expect(card).not.toMatch(/#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(/);
});

it("neutralises only the card's children, never the card itself", () => {
  const [neutraliser] = rulesFor(".login-card > div");
  expect(neutraliser).toMatch(/border:\s*0/);
  expect(neutraliser).toMatch(/box-shadow:\s*none/);
  // The #1090 selector matched the card itself once LoginSurface drew one.
  expect(rulesFor(".login-content > div")).toEqual([]);
});
