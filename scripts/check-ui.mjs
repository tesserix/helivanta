#!/usr/bin/env node
import { verifyUiAssets } from "./lib/ui-assets.mjs";

try {
  const result = await verifyUiAssets(process.argv[2] || "http://helivanta.localhost:4301");
  console.log(`UI assets ready: ${result.stylesheets} stylesheets, ${result.scripts} scripts`);
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
