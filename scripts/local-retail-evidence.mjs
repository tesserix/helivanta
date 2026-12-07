import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, openSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { parseEnv } from "node:util";
import { localRetailEvidenceTimeout } from "./lib/local-retail-evidence-budget.mjs";
import { localMasterKey } from "./lib/local-master-key.mjs";
import { nativeMFAIdentityEnvironment } from "./ci/native-mfa-identity-env.mjs";
import { detachLocalAppContainers } from "./lib/local-namespace.mjs";
const source = fileURLToPath(new URL("../", import.meta.url));
const root = realpathSync(path.join(source, ".local-qa/compose-workspace"));
const state = path.join(root, ".local-qa");
const logroot = path.join(state, `retail-evidence-${Date.now()}`);
mkdirSync(logroot, { recursive: true, mode: 0o700 });
const environment = {
  ...process.env,
  COMPOSE_PROJECT_NAME: "helivanta-local",
  HELIVANTA_ENV: "dev",
  HELIVANTA_E2E: "1",
  HELIVANTA_IDENTITY_FIXTURE: "true",
  ZITADEL_ISSUER_URL: "http://auth.tesserix.localhost:20080",
  HELIVANTA_WEB_HOST: "helivanta.localhost",
  HELIVANTA_PG_PORT: "25432",
  ADMIN_DATABASE_URL: "postgres://helivanta:helivanta@127.0.0.1:25432/helivanta?sslmode=disable",
  LOCAL_RUNTIME_ENV_FILE: path.join(state, "compose.env"),
  LOCAL_ONBOARDING_DIR: path.join(state, "local-onboarding"),
  LOCAL_RUNTIME_UID: process.env.LOCAL_RUNTIME_UID ?? String(process.getuid()),
  LOCAL_RUNTIME_GID: process.env.LOCAL_RUNTIME_GID ?? String(process.getgid()),
  HELIVANTA_DEV_ZITADEL_MASTERKEY: localMasterKey(root, process.env),
};
Object.assign(environment, nativeMFAIdentityEnvironment(root, environment));
await fetch("http://helivanta.localhost:4301/login", { signal: AbortSignal.timeout(5000) }).then(
  (response) => {
    if (!response.ok) throw Error("Start the normal localhost runtime before evidence validation.");
  },
);
console.log("HELIVANTA_EVIDENCE_PHASE provider_start");
const fixture = spawn(process.execPath, ["scripts/e2e-evidence-provider.mjs"], {
  cwd: source,
  env: environment,
  stdio: [
    "ignore",
    openSync(path.join(logroot, "provider.log"), "w", 0o600),
    openSync(path.join(logroot, "provider-errors.log"), "w", 0o600),
  ],
});
const base = ["compose", "-f", "docker-compose.dev.yml", "-f", "compose.local.yml"];
const applications = ["identity-owner", "identity-provisioner", "api", "global-api", "ingress"];
let configured = false;
function compose(args, log) {
  const fd = openSync(path.join(logroot, log), "w", 0o600);
  const result = spawnSync("docker", args, {
    cwd: root,
    env: environment,
    stdio: ["ignore", fd, fd],
  });
  if (result.status !== 0) throw Error(`Compose failed: ${log}`);
}
async function ready(url, seconds) {
  const end = Date.now() + seconds * 1000;
  while (Date.now() < end) {
    if (fixture.exitCode !== null) throw Error("Fixture exited; inspect private provider logs");
    try {
      if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return;
    } catch {
      // Wait within the readiness deadline while the fixture starts.
    }
    await new Promise((r) => setTimeout(r, 500));
  }
  throw Error("Readiness deadline exceeded");
}
try {
  console.log("HELIVANTA_EVIDENCE_PHASE provider_readiness");
  await ready("http://127.0.0.1:18910/healthz", 240);
  console.log("HELIVANTA_EVIDENCE_PHASE fixture_configuration");
  Object.assign(
    environment,
    parseEnv(readFileSync(path.join(source, ".e2e-web/evidence.env"), "utf8")),
  );
  const overlay = path.join(logroot, "compose.yml");
  writeFileSync(
    overlay,
    JSON.stringify({
      services: {
        "identity-owner": { environment: { HELIVANTA_E2E: "1" } },
        api: {
          env_file: [path.join(source, ".e2e-web/evidence.env")],
          environment: { HELIVANTA_E2E: "1" },
        },
      },
    }),
    { mode: 0o600 },
  );
  configured = true;
  console.log("HELIVANTA_EVIDENCE_PHASE application_enable");
  detachLocalAppContainers(root, environment);
  compose(
    [
      ...base,
      "-f",
      overlay,
      "up",
      "--no-deps",
      "--no-build",
      "-d",
      "--wait",
      "--wait-timeout",
      "180",
      ...applications,
    ],
    "enable.log",
  );
  console.log("HELIVANTA_EVIDENCE_PHASE application_readiness");
  await ready("http://helivanta.localhost:4301/login", 40);
  const fd = openSync(path.join(logroot, "browser.log"), "w", 0o600);
  console.log("HELIVANTA_EVIDENCE_PHASE browser");
  const test = spawnSync(
    "pnpm",
    [
      "exec",
      "playwright",
      "test",
      "--config",
      process.env.HELIVANTA_LOCAL_QA_EVIDENCE_CONFIG ?? "e2e/playwright.local-evidence.config.ts",
    ],
    {
      cwd: source,
      env: environment,
      stdio: ["ignore", fd, fd],
      timeout: localRetailEvidenceTimeout(process.env.HELIVANTA_LOCAL_QA_EVIDENCE_CONFIG),
      killSignal: "SIGTERM",
    },
  );
  process.exitCode = test.status ?? 1;
  console.log(`Native evidence browser exit: ${process.exitCode}; private logs: ${logroot}`);
} finally {
  try {
    if (configured) {
      detachLocalAppContainers(root, environment);
      compose(
        [
          ...base,
          "up",
          "--no-deps",
          "--no-build",
          "-d",
          "--wait",
          "--wait-timeout",
          "180",
          ...applications,
        ],
        "restore.log",
      );
    }
  } finally {
    fixture.kill("SIGTERM");
    await new Promise((resolve) => {
      if (fixture.exitCode !== null) return resolve();
      fixture.once("exit", resolve);
      setTimeout(() => {
        fixture.kill("SIGKILL");
        resolve();
      }, 30000).unref();
    });
  }
  console.log("Normal localhost runtime restored; local evidence fixture stopped.");
}
