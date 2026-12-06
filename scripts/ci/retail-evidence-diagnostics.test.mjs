import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { readEvidenceDiagnostics } from "./retail-evidence-diagnostics.mjs";

function fixture(t) {
  const root = mkdtempSync(path.join(os.tmpdir(), "retail-evidence-summary-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const state = path.join(root, ".local-qa/compose-workspace/.local-qa");
  mkdirSync(state, { recursive: true, mode: 0o700 });
  return { root, state };
}

test("collect only bounded summaries from the latest owned evidence attempt", (t) => {
  const { root, state } = fixture(t);
  writeFileSync(
    path.join(root, ".local-qa/hosted-reviewer.log"),
    "HELIVANTA_EVIDENCE_PHASE provider_readiness\nReadiness deadline exceeded PRIVATE-TOKEN\n",
    { mode: 0o600 },
  );
  writeFileSync(
    path.join(root, ".local-qa/hosted-signup.log"),
    "HELIVANTA_EVIDENCE_PHASE browser\nPRIVATE-COOKIE\n",
    { mode: 0o600 },
  );
  const latest = path.join(state, "retail-evidence-1796570000000");
  const prior = path.join(state, "retail-evidence-1796560000000");
  mkdirSync(latest, { mode: 0o700 });
  mkdirSync(prior, { mode: 0o700 });
  writeFileSync(path.join(prior, "provider-errors.log"), "EACCES PRIVATE-OLD-PATH", {
    mode: 0o600,
  });
  writeFileSync(path.join(latest, "provider-errors.log"), "HTTP 503 PRIVATE-RESPONSE\n", {
    mode: 0o600,
  });
  writeFileSync(path.join(latest, "browser.log"), "TimeoutError: PRIVATE-SELECTOR\n", {
    mode: 0o600,
  });
  const report = readEvidenceDiagnostics(root);
  assert.equal(report.reviewer.available, true);
  assert.equal(report.reviewer.phase, "provider_readiness");
  assert.equal(report.native.available, false);
  assert.equal(report.signup.phase, "browser");
  assert.deepEqual(report.providerError.httpStatuses, [503]);
  assert.equal(report.providerError.signals.includes("filesystem_permission"), false);
  assert.ok(report.browser.signals.includes("browser_timeout"));
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
  assert.equal(JSON.stringify(report).includes(root), false);
});

test("refuse symlinked or public logs and expose no raw content", (t) => {
  const { root, state } = fixture(t);
  const privateFile = path.join(root, "private");
  writeFileSync(privateFile, "HTTP 403 PRIVATE", { mode: 0o600 });
  symlinkSync(privateFile, path.join(root, ".local-qa/hosted-reviewer.log"));
  const attempt = path.join(state, "retail-evidence-1796570000000");
  mkdirSync(attempt, { mode: 0o700 });
  writeFileSync(path.join(attempt, "provider-errors.log"), "HTTP 500 PRIVATE", { mode: 0o644 });
  const report = readEvidenceDiagnostics(root);
  assert.equal(report.reviewer.available, false);
  assert.equal(report.providerError.available, false);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("retain an earlier failed browser when a later independent suite passes", (t) => {
  const { root, state } = fixture(t);
  const failed = path.join(state, "retail-evidence-1796560000000");
  const passed = path.join(state, "retail-evidence-1796570000000");
  mkdirSync(failed, { mode: 0o700 });
  mkdirSync(passed, { mode: 0o700 });
  writeFileSync(
    path.join(failed, "browser.log"),
    "TimeoutError: PRIVATE-SELECTOR\n at /PRIVATE/e2e/local-qa/support/retail-reviewer.ts:73:7\n",
    { mode: 0o600 },
  );
  writeFileSync(path.join(passed, "browser.log"), "1 passed PRIVATE-COOKIE\n", { mode: 0o600 });
  const report = readEvidenceDiagnostics(root);
  assert.deepEqual(report.browser.browserLocations, []);
  assert.equal(report.browserAttempts.length, 2);
  assert.equal(report.browserAttempts[0].sequence, 1);
  assert.deepEqual(report.browserAttempts[0].browserLocations, [
    { source: "e2e/local-qa/support/retail-reviewer.ts", line: 73, column: 7 },
  ]);
  assert.ok(report.browserAttempts[0].signals.includes("browser_timeout"));
  assert.deepEqual(report.browserAttempts[1].browserLocations, []);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
  assert.equal(JSON.stringify(report).includes(root), false);
});
