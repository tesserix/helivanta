import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, openSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { parseEnv } from "node:util";
import { fileURLToPath } from "node:url";
import { nativeMFAIdentityEnvironment } from "./ci/native-mfa-identity-env.mjs";
import { detachLocalAppContainers } from "./lib/local-namespace.mjs";
import { localTestSelection } from "./lib/local-test-selection.mjs";
import { readLocalSourceRevision } from "./lib/local-source-snapshot.mjs";

const source = fileURLToPath(new URL("../", import.meta.url));
const root = path.join(source, ".local-qa/compose-workspace");
const state = path.join(root, ".local-qa");
mkdirSync(state, { recursive: true, mode: 0o700 });
const selection = localTestSelection(process.env);
const evidence = mkdtempSync(path.join(state, "acceptance-"));
console.log(
  `Selected local phases: ${selection.phases.join(", ")}${selection.files.length ? `; files: ${selection.files.join(", ")}` : ""}`,
);
const environment = {
  ...process.env,
  COMPOSE_PROJECT_NAME: "helivanta-local",
  HELIVANTA_LOCAL_SOURCE_REVISION: readLocalSourceRevision(root),
  HELIVANTA_ENV: "dev",
  HELIVANTA_E2E: "1",
  HELIVANTA_IDENTITY_FIXTURE: "true",
  HELIVANTA_PASSWORD_RECOVERY_FIXTURE: "true",
  HELIVANTA_STAFF_MFA_RECOVERY_FIXTURE: "true",
  ZITADEL_ISSUER_URL: "http://auth.tesserix.localhost:20080",
  HELIVANTA_WEB_HOST: "helivanta.localhost",
  HELIVANTA_PG_PORT: "25432",
  HELIVANTA_IDLE_WEB_PORT: "14399",
  HELIVANTA_RENEWAL_WEB_PORT: "14398",
  PLAYWRIGHT_CHANNEL: process.env.HELIVANTA_BROWSER_CHANNEL ?? process.env.PLAYWRIGHT_CHANNEL,
  ADMIN_DATABASE_URL: "postgres://helivanta:helivanta@127.0.0.1:25432/helivanta?sslmode=disable",
  LOCAL_RUNTIME_ENV_FILE: path.join(state, "compose.env"),
  LOCAL_RUNTIME_UID: String(process.getuid()),
  LOCAL_RUNTIME_GID: String(process.getgid()),
};
Object.assign(environment, nativeMFAIdentityEnvironment(root, environment));
const baseCompose = ["compose", "-f", "docker-compose.dev.yml", "-f", "compose.local.yml"];
const compose = [...baseCompose, "-f", "compose.local-e2e.yml"];
const fixtures = [];
function run(executable, args, log) {
  const output = log ? openSync(path.join(evidence, log), "w", 0o600) : "inherit";
  const result = spawnSync(executable, args, {
    cwd: root,
    env: environment,
    stdio: ["ignore", output, output],
  });
  if (result.error || result.status !== 0)
    throw new Error(`${executable} failed; inspect private local log ${log ?? "above"}`);
}
function fixture(script, log) {
  const output = openSync(path.join(evidence, log), "w", 0o600);
  const child = spawn(process.execPath, [script], {
    cwd: root,
    env: environment,
    stdio: ["ignore", output, output],
  });
  fixtures.push(child);
  child.on("error", () => console.error(`Local fixture failed to start; inspect ${log}`));
}
async function ready(url, seconds = 240) {
  const deadline = Date.now() + seconds * 1000;
  while (Date.now() < deadline) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(2000) });
      if (response.ok) return;
    } catch {
      /* readiness is bounded by the deadline */
    }
    if (fixtures.some((child) => child.exitCode !== null))
      throw new Error("A local integration fixture exited; inspect its private log");
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  throw new Error(`Local fixture readiness timed out: ${new URL(url).host}`);
}
const results = [];
function browsers(name, projects, configuration = "playwright.compose.config.ts", extra = []) {
  const file = path.join(evidence, `${name}.json`);
  const log = openSync(path.join(evidence, `${name}.log`), "w", 0o600);
  console.log(`Running localhost browser phase: ${name}`);
  const result = spawnSync(
    "pnpm",
    [
      "--dir",
      "e2e",
      "exec",
      "playwright",
      "test",
      "--config",
      configuration,
      "--workers",
      "2",
      "--reporter",
      "list,json",
      "--output",
      path.join(evidence, "browser-results", name),
      ...projects.flatMap((project) => ["--project", project]),
      ...extra,
    ],
    {
      cwd: root,
      env: { ...environment, PLAYWRIGHT_JSON_OUTPUT_FILE: file },
      stdio: ["ignore", log, log],
    },
  );
  let stats;
  try {
    stats = JSON.parse(readFileSync(file, "utf8")).stats;
  } catch {
    /* command failure is reported below */
  }
  const status = {
    phase: name,
    exitCode: result.status ?? 1,
    ...(stats
      ? {
          passed: stats.expected,
          failed: stats.unexpected,
          skipped: stats.skipped,
          flaky: stats.flaky,
        }
      : {}),
  };
  results.push(status);
  console.log(JSON.stringify(status));
}
let configured = false;
try {
  await ready("http://helivanta.localhost:4301/login", 30);
  run(
    "make",
    ["seed-e2e-clinical", `ADMIN_DATABASE_URL=${environment.ADMIN_DATABASE_URL}`],
    "clinical-seed.log",
  );
  fixture("scripts/e2e-payments-provider.mjs", "payments.log");
  await ready("http://127.0.0.1:18892/healthz");
  fixture("scripts/e2e-evidence-provider.mjs", "evidence.log");
  await ready("http://127.0.0.1:18910/healthz");
  Object.assign(
    environment,
    parseEnv(readFileSync(path.join(root, ".e2e-web/payments.env"), "utf8")),
    parseEnv(readFileSync(path.join(root, ".e2e-web/evidence.env"), "utf8")),
  );
  environment.LOCAL_OPENBAO_TOKEN_FILE = environment.OPENBAO_TOKEN_PATH;
  for (const [name, clientFile] of [
    ["idle", "zitadel-idle-timeout.env"],
    ["renewal", "zitadel-renewal.env"],
  ]) {
    const client = parseEnv(
      readFileSync(path.join(root, "dev/zitadel/secrets", clientFile), "utf8"),
    );
    writeFileSync(
      path.join(state, `${name}.env`),
      `ZITADEL_CLIENT_ID=${client.ZITADEL_CLIENT_ID}\n`,
      { mode: 0o600 },
    );
  }
  configured = true;
  detachLocalAppContainers(root, environment);
  run(
    "docker",
    [
      ...compose,
      "up",
      "--no-build",
      "-d",
      "--wait",
      "--wait-timeout",
      "180",
      "ingress",
      "e2e-ingress",
    ],
    "e2e-compose.log",
  );
  await ready("http://helivanta.localhost:14399/login", 30);
  await ready("http://helivanta.localhost:14398/login", 30);
  for (const phase of selection.phases) {
    if (phase === "native") browsers(phase, ["native-recovery"]);
    else if (phase === "main")
      browsers(phase, ["specs"], "playwright.compose.config.ts", ["--no-deps", ...selection.files]);
    else if (phase === "bulk")
      browsers(phase, ["bulk"], "playwright.compose.config.ts", ["--no-deps"]);
    else if (phase === "idle") browsers(phase, ["idle-timeout"]);
    else if (phase === "renewal") browsers(phase, ["renewal"]);
    else browsers(phase, [], "playwright.local-qa.config.ts");
  }
} finally {
  if (configured) {
    const runtimeLog = openSync(path.join(evidence, "app-runtime.log"), "w", 0o600);
    spawnSync(
      "docker",
      [
        ...compose,
        "logs",
        "--no-color",
        "--tail",
        "80",
        "api",
        "api-idle",
        "api-renewal",
        "identity-owner",
      ],
      {
        cwd: root,
        env: environment,
        stdio: ["ignore", runtimeLog, runtimeLog],
      },
    );
  }
  writeFileSync(
    path.join(evidence, "suite-summary.json"),
    JSON.stringify({ selection, results }, null, 2) + "\n",
    {
      mode: 0o600,
    },
  );
  try {
    if (configured) {
      run(
        "docker",
        [
          ...compose,
          "stop",
          "api-idle",
          "api-renewal",
          "global-idle",
          "global-renewal",
          "shell-idle",
          "shell-renewal",
          "e2e-ingress",
        ],
        "e2e-cleanup.log",
      );
      detachLocalAppContainers(root, environment);
      run(
        "docker",
        [...baseCompose, "up", "--no-build", "-d", "--wait", "--wait-timeout", "120", "ingress"],
        "restore-main.log",
      );
    }
  } finally {
    for (const child of fixtures) child.kill("SIGTERM");
    const stopped = Promise.all(
      fixtures.map((child) =>
        child.exitCode !== null ? undefined : new Promise((resolve) => child.once("exit", resolve)),
      ),
    );
    let timer;
    await Promise.race([
      stopped,
      new Promise((resolve) => {
        timer = setTimeout(resolve, 15000);
      }),
    ]);
    clearTimeout(timer);
    for (const child of fixtures)
      if (child.exitCode === null && child.signalCode === null) child.kill("SIGKILL");
  }
}
writeFileSync(
  path.join(state, "latest-acceptance.json"),
  JSON.stringify({ evidence, selection, results }, null, 2) + "\n",
  { mode: 0o600 },
);
console.log(`Private localhost evidence: ${evidence}`);
process.exitCode = results.some((result) => result.exitCode !== 0) ? 1 : 0;
