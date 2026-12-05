import { defineConfig } from "@playwright/test";
import base from "./playwright.config";

export default defineConfig(base, {
  outputDir: "../.local-qa/browser-results",
  use: {
    channel: process.env.HELIVANTA_BROWSER_CHANNEL || undefined,
    trace: "off",
    screenshot: "off",
    video: "off",
  },
  projects: base.projects?.map((project) => ({
    ...project,
    use: {
      ...project.use,
      ...(project.name === "idle-timeout" ? { baseURL: "http://helivanta.localhost:14399" } : {}),
      ...(project.name === "renewal" ? { baseURL: "http://helivanta.localhost:14398" } : {}),
    },
  })),
});
