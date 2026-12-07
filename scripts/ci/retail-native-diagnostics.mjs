import { execFileSync } from "node:child_process";
import {
  closeSync,
  existsSync,
  fstatSync,
  mkdirSync,
  openSync,
  readSync,
  realpathSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";
import { readEvidenceDiagnostics } from "./retail-evidence-diagnostics.mjs";
import { isHostedRetailCheckout } from "../lib/local-hosted-runtime.mjs";
import {
  diagnosticServices,
  nativeDiagnosticReportName,
  nativeDiagnosticSince,
  publicContainerState,
  publicProcessDiagnostics,
  summarizeBootstrap,
} from "./retail-bootstrap-diagnostics.mjs";

const outputName = nativeDiagnosticReportName(process.argv[2]);
const since = nativeDiagnosticSince(process.argv[2], process.argv[3]);
if (!isHostedRetailCheckout())
  throw new Error("Native diagnostics require the isolated hosted checkout");
const dockerEnv = { ...process.env, DOCKER_CONTEXT: "" };
const report = {
  bootstrap: summarizeBootstrap(),
  evidence: readEvidenceDiagnostics(process.cwd()),
  containers: [],
};
if (existsSync(".local-qa/hosted-bootstrap.log")) {
  const descriptor = openSync(".local-qa/hosted-bootstrap.log", "r");
  try {
    const size = fstatSync(descriptor).size;
    const buffer = Buffer.alloc(Math.min(size, 2 * 1024 * 1024));
    const count = readSync(descriptor, buffer, 0, buffer.length, Math.max(0, size - buffer.length));
    report.bootstrap = summarizeBootstrap(buffer.subarray(0, count).toString("utf8"));
  } finally {
    closeSync(descriptor);
  }
}
if (existsSync(".local-qa/compose-workspace")) {
  const root = realpathSync(".local-qa/compose-workspace");
  mkdirSync(".local-qa/hosted-private-diagnostics", { mode: 0o700, recursive: true });
  for (const service of diagnosticServices) {
    try {
      const ids = execFileSync(
        "docker",
        [
          "ps",
          "-aq",
          "--filter",
          "label=com.docker.compose.project=helivanta-local",
          "--filter",
          `label=com.docker.compose.project.working_dir=${root}`,
          "--filter",
          `label=com.docker.compose.service=${service}`,
        ],
        { encoding: "utf8", env: dockerEnv, timeout: 10_000 },
      )
        .trim()
        .split(/\s+/)
        .filter(Boolean);
      if (ids.length !== 1 || !/^[a-f0-9]{12,64}$/.test(ids[0])) {
        report.containers.push({ service, status: ids.length ? "ambiguous" : "not_created" });
        continue;
      }
      const state = JSON.parse(
        execFileSync("docker", ["inspect", "--format", "{{json .State}}", ids[0]], {
          encoding: "utf8",
          env: dockerEnv,
          timeout: 10_000,
        }),
      );
      const publicState = publicContainerState(service, state);
      report.containers.push(publicState);
      if (!["api", "global-api", "identity-owner", "identity-provisioner"].includes(service))
        continue;
      const file = path.resolve(`.local-qa/hosted-private-diagnostics/${service}.log`);
      const descriptor = openSync(file, "w", 0o600);
      try {
        execFileSync(
          "docker",
          ["logs", ...(since ? ["--since", since] : []), "--tail", "4096", ids[0]],
          {
            env: dockerEnv,
            timeout: 10_000,
            stdio: ["ignore", descriptor, descriptor],
          },
        );
      } finally {
        closeSync(descriptor);
      }
      const input = openSync(file, "r");
      try {
        const size = fstatSync(input).size;
        const processLog = Buffer.alloc(Math.min(size, 2 * 1024 * 1024));
        const count = readSync(
          input,
          processLog,
          0,
          processLog.length,
          Math.max(0, size - processLog.length),
        );
        publicState.process = publicProcessDiagnostics(
          processLog.subarray(0, count).toString("utf8"),
        );
      } finally {
        closeSync(input);
      }
      console.log(JSON.stringify({ nativeDiagnosticService: service }));
      execFileSync(process.execPath, ["scripts/ci/recovery-owner-diagnostics.mjs", file], {
        env: dockerEnv,
        timeout: 10_000,
        stdio: "inherit",
      });
    } catch {
      report.containers.push({ service, status: "diagnostics_unavailable" });
    }
  }
}
mkdirSync(".local-qa/hosted-native-evidence", { mode: 0o700, recursive: true });
writeFileSync(
  path.join(".local-qa/hosted-native-evidence", outputName),
  `${JSON.stringify(report, null, 2)}\n`,
  { mode: 0o600 },
);
console.log(JSON.stringify(report));
