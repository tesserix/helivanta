import { defineConfig } from "@playwright/test";
import base from "./playwright.local-reviewer.config";

export default defineConfig({
  ...base,
  testMatch: "retail-revocation.spec.ts",
  outputDir: "../.local-qa/retail01-revocation-results",
});
