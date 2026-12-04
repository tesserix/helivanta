#!/usr/bin/env node
import { qaArguments } from "./lib/remote-qa-cli.mjs";

try {
  Object.assign(process.env, qaArguments(process.argv.slice(2)));
  await import("./remote-qa.mjs");
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
