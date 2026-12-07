import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./local-qa",
  testMatch: "retail-onboarding.spec.ts",
  forbidOnly: true,
  retries: 0,
  workers: 1,
  timeout: 90_000,
  outputDir: "../.local-qa/retail-results",
  reporter: "list",
  use: {
    baseURL: "http://helivanta.localhost:4301",
    browserName: "chromium",
    channel: process.env.PLAYWRIGHT_CHANNEL,
    headless: true,
    trace: "off",
    screenshot: "off",
    video: "off",
  },
});
