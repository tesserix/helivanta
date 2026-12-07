import { defineConfig } from "@playwright/test";
import base from "./playwright.local-qa.config";

export default defineConfig({
  ...base,
  testMatch: "retail-licence-recovery.spec.ts",
  timeout: 840_000,
  outputDir: "../.local-qa/retail01-licence-recovery-results",
  expect: { timeout: 15_000 },
  use: { ...base.use, actionTimeout: 30_000 },
});
