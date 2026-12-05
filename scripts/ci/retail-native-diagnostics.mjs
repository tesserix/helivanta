import { execFileSync } from "node:child_process";
import { closeSync, mkdirSync, openSync, realpathSync } from "node:fs";
import path from "node:path";
import { isHostedRetailCheckout } from "../lib/local-hosted-runtime.mjs";

if (!isHostedRetailCheckout())
  throw new Error("Native diagnostics require the isolated hosted checkout");
const root = realpathSync(".local-qa/compose-workspace");
mkdirSync(".local-qa/hosted-private-diagnostics", { mode: 0o700, recursive: true });
for (const service of ["api", "identity-owner", "identity-provisioner"]) {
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
      { encoding: "utf8", timeout: 10_000 },
    )
      .trim()
      .split(/\s+/)
      .filter(Boolean);
    if (ids.length !== 1 || !/^[a-f0-9]{12,64}$/.test(ids[0])) continue;
    const file = path.resolve(`.local-qa/hosted-private-diagnostics/${service}.log`);
    const descriptor = openSync(file, "w", 0o600);
    try {
      execFileSync("docker", ["logs", "--tail", "200", ids[0]], {
        timeout: 10_000,
        stdio: ["ignore", descriptor, descriptor],
      });
    } finally {
      closeSync(descriptor);
    }
    console.log(JSON.stringify({ nativeDiagnosticService: service }));
    execFileSync(process.execPath, ["scripts/ci/recovery-owner-diagnostics.mjs", file], {
      timeout: 10_000,
      stdio: "inherit",
    });
  } catch {
    console.log(JSON.stringify({ nativeDiagnosticService: service, diagnostics: "unavailable" }));
  }
}
