import {
  closeSync,
  constants,
  fstatSync,
  lstatSync,
  openSync,
  readSync,
  readdirSync,
  realpathSync,
} from "node:fs";
import path from "node:path";
import { summarizeEvidence } from "./retail-bootstrap-diagnostics.mjs";

function summary(file) {
  let descriptor;
  try {
    descriptor = openSync(file, constants.O_RDONLY | constants.O_NOFOLLOW);
    const info = fstatSync(descriptor);
    if (!info.isFile() || info.uid !== process.getuid() || (info.mode & 0o077) !== 0)
      return { available: false };
    const buffer = Buffer.alloc(Math.min(info.size, 2 * 1024 * 1024));
    const count = readSync(
      descriptor,
      buffer,
      0,
      buffer.length,
      Math.max(0, info.size - buffer.length),
    );
    return { available: true, ...summarizeEvidence(buffer.subarray(0, count).toString("utf8")) };
  } catch {
    return { available: false };
  } finally {
    if (descriptor !== undefined) closeSync(descriptor);
  }
}

export function readEvidenceDiagnostics(root) {
  const report = {
    reviewer: { available: false },
    native: { available: false },
    signup: { available: false },
    provider: { available: false },
    providerError: { available: false },
    application: { available: false },
    browser: { available: false },
    restore: { available: false },
    browserAttempts: [],
  };
  try {
    const project = realpathSync(root);
    report.reviewer = summary(path.join(project, ".local-qa/hosted-reviewer.log"));
    report.native = summary(path.join(project, ".local-qa/hosted-native.log"));
    report.signup = summary(path.join(project, ".local-qa/hosted-signup.log"));
    const workspace = path.join(project, ".local-qa/compose-workspace");
    if (!lstatSync(workspace).isDirectory() || lstatSync(workspace).isSymbolicLink()) return report;
    const state = path.join(workspace, ".local-qa");
    if (!lstatSync(state).isDirectory() || lstatSync(state).isSymbolicLink()) return report;
    const attempts = readdirSync(state, { withFileTypes: true })
      .filter((entry) => entry.isDirectory() && /^retail-evidence-[0-9]{13}$/.test(entry.name))
      .map((entry) => entry.name)
      .sort()
      .reverse();
    if (attempts.length === 0 || attempts.length > 64) return report;
    report.browserAttempts = attempts
      .slice()
      .reverse()
      .map((name, index) => ({
        sequence: index + 1,
        ...summary(path.join(state, name, "browser.log")),
      }));
    const latest = path.join(state, attempts[0]);
    for (const [key, file] of [
      ["provider", "provider.log"],
      ["providerError", "provider-errors.log"],
      ["application", "enable.log"],
      ["browser", "browser.log"],
      ["restore", "restore.log"],
    ])
      report[key] = summary(path.join(latest, file));
  } catch {
    /* Missing attempt evidence remains unavailable. */
  }
  return report;
}
