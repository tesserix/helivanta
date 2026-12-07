import assert from "node:assert/strict";
import test from "node:test";
import { localRetailEvidenceTimeout } from "./local-retail-evidence-budget.mjs";

test("signup recovery has enough time for all seven published case deadlines and bounded failure captures", () => {
  const timeout = localRetailEvidenceTimeout("e2e/playwright.local-signup-recovery.config.ts");
  assert.ok(timeout >= 7 * (420_000 + 30_000) + 120_000);
  assert.ok(timeout + 240_000 + 180_000 + 180_000 + 30_000 < 70 * 60_000);
});
test("other existing native evidence suites retain their bounded browser deadline", () => {
  for (const config of [
    undefined,
    "e2e/playwright.local-evidence.config.ts",
    "e2e/playwright.local-reviewer.config.ts",
    "e2e/playwright.local-licence-recovery.config.ts",
  ])
    assert.equal(localRetailEvidenceTimeout(config), 960_000);
});
