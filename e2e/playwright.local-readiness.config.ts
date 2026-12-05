import { defineConfig } from "@playwright/test";
import base from "./playwright.local-qa.config";

export default defineConfig({
  ...base,
  testMatch: "retail-readiness.spec.ts",
  timeout: 180_000,
  outputDir: "../.local-qa/retail01-readiness-results",
  expect: { timeout: 15_000 },
  use: { ...base.use, actionTimeout: 30_000 },
});
