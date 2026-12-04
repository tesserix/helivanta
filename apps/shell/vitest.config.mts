import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";
import { resolve } from "path";
import { hmsVitest } from "@helivanta/config/vitest";

const config = hmsVitest();

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": resolve(__dirname, "./"),
      "next/navigation": resolve(__dirname, "node_modules/next/navigation.js"),
    },
  },
  ...config,
  test: {
    ...config.test,
    maxWorkers: 2,
    // Valid-shaped, never reachable: lib/login-client.ts reads the issuer to
    // check a security-key URL's origin.
    env: {
      NEXT_PUBLIC_ZITADEL_ISSUER_URL: "http://localhost:20080",
      NEXT_PUBLIC_ZITADEL_CLIENT_ID: "test-client-id",
    },
  },
});
