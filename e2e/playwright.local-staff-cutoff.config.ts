import { defineConfig } from "@playwright/test";
import base from "./playwright.local-qa.config";

export default defineConfig({
  ...base,
  testMatch: "retail-staff-cutoff.spec.ts",
  timeout: 240_000,
  outputDir: "../.local-qa/retail01-staff-cutoff-results",
});
