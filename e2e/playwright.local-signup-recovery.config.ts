import { defineConfig } from "@playwright/test";
import base from "./playwright.local-qa.config";

export default defineConfig({
  ...base,
  testMatch: "retail-signup-recovery.spec.ts",
  timeout: 420_000,
  outputDir: "../.local-qa/retail01-signup-recovery-results",
  expect: { timeout: 15_000 },
  use: { ...base.use, actionTimeout: 30_000 },
});
