import { defineConfig } from "@playwright/test";
import base from "./playwright.local-qa.config";

export default defineConfig({
  ...base,
  testMatch: "retail-evidence.spec.ts",
  use: { ...base.use, actionTimeout: 20_000 },
});
