import { defineConfig } from "@playwright/test";
import base from "./playwright.local-qa.config";

export default defineConfig({
  ...base,
  testMatch: "retail-reviewer.spec.ts",
  timeout: 420_000,
  outputDir: "../.local-qa/retail01-reviewer-results",
  expect: { timeout: 15_000 },
  use: { ...base.use, actionTimeout: 30_000 },
});
