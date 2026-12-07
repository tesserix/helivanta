import { execFileSync } from "node:child_process";
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  readFileSync,
  realpathSync,
  statSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const sha = (value) => typeof value === "string" && /^[a-f0-9]{40}$/.test(value);
const instant = (value) =>
  typeof value === "string" &&
  /^\d{4}-\d{2}-\d{2}T[\d:.]+Z$/.test(value) &&
  Number.isFinite(Date.parse(value));
const image = (value) => typeof value === "string" && /^(sha256:)?[a-f0-9]{64}$/.test(value);
const services = new Set(["shell", "identity-owner", "api", "global-api"]);
function runtimeService(value) {
  if (
    !value ||
    !services.has(value.service) ||
    !/^[a-f0-9]{12,64}$/.test(value.id) ||
    !image(value.image) ||
    !instant(value.startedAt)
  )
    return null;
  return {
    service: value.service,
    id: value.id,
    image: value.image,
    startedAt: value.startedAt,
    revision: sha(value.revision) ? value.revision : null,
  };
}
export function publicRetailEvidence({
  candidate,
  exitCode,
  reviewerExitCode,
  signupExitCode,
  screenshotCount = 0,
  run,
} = {}) {
  const latest = Array.isArray(run?.runtimeAttempts) ? run.runtimeAttempts.at(-1) : undefined;
  const runtime = {
    candidateRevision: sha(latest?.candidateRevision) ? latest.candidateRevision : null,
    services: (Array.isArray(latest?.services) ? latest.services : [])
      .map(runtimeService)
      .filter(Boolean),
  };
  const restart = (Array.isArray(run?.restart) ? run.restart : []).flatMap((entry) => {
    const service = runtimeService(entry);
    const initial = runtime.services.find((item) => item.service === service?.service);
    return service &&
      ["api", "global-api"].includes(service.service) &&
      instant(entry.after) &&
      entry.after !== service.startedAt &&
      initial?.id === service.id &&
      initial?.image === service.image
      ? [{ ...service, after: entry.after }]
      : [];
  });
  const reviewStatuses = (Array.isArray(run?.responses) ? run.responses : [])
    .map((entry) => entry.status)
    .filter((status) => Number.isInteger(status) && status >= 100 && status <= 599)
    .sort();
  const receipt = run?.receipt;
  const decision =
    receipt &&
    ["approved", "rejected"].includes(receipt.decision) &&
    instant(receipt.reviewed_at) &&
    /^[a-f0-9-]{36}$/.test(receipt.reviewed_evidence_file_id)
      ? {
          decision: receipt.decision,
          reviewedAt: receipt.reviewed_at,
          evidenceFileId: receipt.reviewed_evidence_file_id,
        }
      : null;
  const complete =
    run?.finished === true &&
    sha(candidate) &&
    runtime.candidateRevision === candidate &&
    new Set(runtime.services.map((service) => service.service)).size === 4 &&
    runtime.services.every((service) => service.revision === candidate) &&
    new Set(restart.map((service) => service.service)).size === 2 &&
    reviewStatuses.length === 2 &&
    reviewStatuses[0] === 200 &&
    reviewStatuses[1] === 409 &&
    screenshotCount === 3 &&
    decision !== null;
  const result =
    exitCode === undefined
      ? "not_run"
      : exitCode !== 0 ||
          reviewerExitCode !== 0 ||
          (signupExitCode !== undefined && signupExitCode !== 0)
        ? "failed"
        : complete
          ? "passed"
          : "incomplete";
  return {
    result,
    candidateRevision: sha(candidate) ? candidate : null,
    reviewerRegression:
      reviewerExitCode === undefined ? "not_run" : reviewerExitCode === 0 ? "passed" : "failed",
    signupRecovery:
      signupExitCode === undefined ? "not_run" : signupExitCode === 0 ? "passed" : "failed",
    reviewStatuses,
    decision,
    cleanup: result === "passed" ? "verified" : "incomplete",
    screenshotCount,
    runtime,
    restart,
    attempts: Array.isArray(run?.runtimeAttempts) ? run.runtimeAttempts.length : 0,
  };
}
function readJSON(file) {
  if (!existsSync(file)) return undefined;
  if (statSync(file).size > 1024 * 1024) throw new Error("Private QA record exceeds report bound");
  return JSON.parse(readFileSync(file, "utf8"));
}
function exitCode(file) {
  if (!existsSync(file)) return undefined;
  const value = readFileSync(file, "utf8").trim();
  if (!/^\d{1,3}$/.test(value) || Number(value) > 255)
    throw new Error("Invalid native process exit record");
  return Number(value);
}
if (process.argv[1] && pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url) {
  const output = path.resolve(".local-qa/hosted-native-evidence");
  mkdirSync(output, { recursive: true, mode: 0o700 });
  const screenshots = path.resolve(".local-qa/retail01-licence-race-first-screenshots");
  let screenshotCount = 0;
  for (const name of [
    "maker-clean-evidence-and-independent-review-required.png",
    "reviewer-1-original-decision-after-restart.png",
    "reviewer-2-original-decision-after-restart.png",
  ]) {
    const file = path.join(screenshots, name);
    if (!existsSync(file)) continue;
    if (
      !realpathSync(file).startsWith(`${realpathSync(screenshots)}${path.sep}`) ||
      statSync(file).size > 10 * 1024 * 1024 ||
      !readFileSync(file)
        .subarray(0, 8)
        .equals(Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]))
    )
      throw new Error("Invalid allowlisted QA screenshot");
    copyFileSync(file, path.join(output, name));
    screenshotCount++;
  }
  const report = publicRetailEvidence({
    candidate: execFileSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" }).trim(),
    exitCode: exitCode(".local-qa/hosted-native-exit-code"),
    reviewerExitCode: exitCode(".local-qa/hosted-reviewer-exit-code"),
    signupExitCode: exitCode(".local-qa/hosted-signup-exit-code"),
    screenshotCount,
    run: readJSON(".local-qa/retail01-licence-recovery-private.json"),
  });
  writeFileSync(path.join(output, "result.json"), `${JSON.stringify(report, null, 2)}\n`, {
    mode: 0o600,
  });
  console.log(
    JSON.stringify({
      result: report.result,
      screenshots: screenshotCount,
      cleanup: report.cleanup,
    }),
  );
  if (report.result === "incomplete") process.exitCode = 1;
}
