import { defineConfig } from "@playwright/test";
import base from "./playwright.local-qa.config";

export default defineConfig({
  ...base,
  testMatch: "retail-registry-recovery.spec.ts",
  timeout: 120_000,
  outputDir: "../.local-qa/retail01-registry-results",
  expect: { timeout: 15_000 },
  use: { ...base.use, actionTimeout: 30_000 },
});
