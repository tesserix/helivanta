import { prepareLocalOnboardingState } from "./lib/local-onboarding-state.mjs";
import { waitLocalSignup } from "./lib/local-signup-ready.mjs";
import { waitLocalAPI } from "./lib/local-api-ready.mjs";
import { execFileSync, spawnSync } from "node:child_process";
import {
  chmodSync,
  existsSync,
  mkdirSync,
  readFileSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { nativeMFAIdentityEnvironment } from "./ci/native-mfa-identity-env.mjs";
import { verifyUiAssets } from "./lib/ui-assets.mjs";
import { snapshotLocalSource, readLocalSourceRevision } from "./lib/local-source-snapshot.mjs";
import { detachLocalAppContainers } from "./lib/local-namespace.mjs";
import { localMasterKey } from "./lib/local-master-key.mjs";

const source = fileURLToPath(new URL("../", import.meta.url)).replace(/\/$/, "");
const command = process.argv[2] ?? "up";
if (!["up", "rebuild", "down", "status", "logs"].includes(command))
  throw new Error("Use local-compose.mjs up|rebuild|down|status|logs");
const launches = command === "up" || command === "rebuild";
const root = path.join(source, ".local-qa/compose-workspace");
if (launches) {
  const files = execFileSync(
    "git",
    ["ls-files", "--cached", "--others", "--exclude-standard", "-z"],
    { cwd: source, encoding: "utf8" },
  )
    .split("\0")
    .filter(Boolean);
  const revision = execFileSync("git", ["rev-parse", "HEAD"], {
    cwd: source,
    encoding: "utf8",
    timeout: 5000,
  }).trim();
  const dirty =
    execFileSync("git", ["status", "--porcelain", "--untracked-files=normal"], {
      cwd: source,
      encoding: "utf8",
      timeout: 5000,
    }).length > 0;
  snapshotLocalSource(source, root, files, `${revision}${dirty ? "-dirty" : ""}`);
  for (const directory of ["node_modules", "e2e/node_modules"]) {
    const destination = path.join(root, directory);
    if (!existsSync(destination) && existsSync(path.join(source, directory)))
      symlinkSync(path.join(source, directory), destination);
  }
}
process.chdir(root);
const directory = path.join(root, ".local-qa");
mkdirSync(directory, { recursive: true, mode: 0o700 });
const file = path.join(directory, "compose.env");
if (!existsSync(file)) writeFileSync(file, "", { mode: 0o600 });
const environment = {
  ...process.env,
  HELIVANTA_DEV_ZITADEL_MASTERKEY: localMasterKey(root, process.env),
  COMPOSE_PROJECT_NAME: "helivanta-local",
  HELIVANTA_LOCAL_SOURCE_REVISION: launches ? readLocalSourceRevision(root) : "unknown",
  HELIVANTA_IDLE_WEB_PORT: "14399",
  HELIVANTA_RENEWAL_WEB_PORT: "14398",
  HELIVANTA_PG_PORT: "25432",
  HELIVANTA_NATS_PORT: "4222",
  HELIVANTA_NATS_MONITOR_PORT: "8222",
  HELIVANTA_REDIS_PORT: "6379",
  HELIVANTA_OPENFGA_PORT: "8090",
  HELIVANTA_ZITADEL_PG_PORT: "5433",
  HELIVANTA_ZITADEL_HOST: "auth.tesserix.localhost",
  HELIVANTA_ZITADEL_PORT: "20080",
  HELIVANTA_WEB_HOST: "helivanta.localhost",
  HELIVANTA_ENV: "dev",
  HELIVANTA_IDENTITY_FIXTURE: "true",
  HELIVANTA_PASSWORD_RECOVERY_FIXTURE: "true",
  HELIVANTA_STAFF_MFA_RECOVERY_FIXTURE: "true",
  ZITADEL_ISSUER_URL: "http://auth.tesserix.localhost:20080",
  ADMIN_DATABASE_URL: "postgres://helivanta:helivanta@127.0.0.1:25432/helivanta?sslmode=disable",
  APP_DATABASE_URL: "postgres://hms_app:hms_app@127.0.0.1:25432/helivanta?sslmode=disable",
  LOCAL_RUNTIME_ENV_FILE: file,
  LOCAL_ONBOARDING_DIR: path.join(directory, "local-onboarding"),
  LOCAL_RUNTIME_UID: String(process.getuid()),
  LOCAL_RUNTIME_GID: String(process.getgid()),
};
if (environment.LOCAL_RUNTIME_UID === "0")
  throw new Error("Run the local application as a non-root user");
const compose = ["compose", "-f", "docker-compose.dev.yml", "-f", "compose.local.yml"];
const pins = [
  "DEV_COMPOSE_FILES=-f docker-compose.dev.yml -f compose.local.yml",
  "HELIVANTA_PG_PORT=25432",
  "HELIVANTA_WEB_HOST=helivanta.localhost",
  "HELIVANTA_ZITADEL_HOST=auth.tesserix.localhost",
  "HELIVANTA_ZITADEL_PORT=20080",
  `ADMIN_DATABASE_URL=${environment.ADMIN_DATABASE_URL}`,
  `APP_DATABASE_URL=${environment.APP_DATABASE_URL}`,
];
function run(executable, args) {
  const result = spawnSync(executable, args, { cwd: root, env: environment, stdio: "inherit" });
  if (result.error || result.status !== 0) process.exit(result.status ?? 1);
}
if (launches) {
  if (command === "up") run("make", ["dev-infra", ...pins]);
  environment.ZITADEL_CLIENT_ID = readFileSync(
    path.join(root, "dev/zitadel/secrets/zitadel.env"),
    "utf8",
  ).match(/^ZITADEL_CLIENT_ID=(.+)$/m)?.[1];
  if (command === "up") {
    console.log("HELIVANTA_RUNTIME_PHASE product_seed");
    run("make", ["seed", ...pins]);
  }
  console.log("HELIVANTA_RUNTIME_PHASE native_identity_environment");
  Object.assign(environment, nativeMFAIdentityEnvironment(root, environment));
  if (command === "up") {
    console.log("HELIVANTA_RUNTIME_PHASE identity_owner_setup");
    run("make", ["dev-identity-owner-setup", ...pins]);
  }
  console.log("HELIVANTA_RUNTIME_PHASE compose_environment");
  mkdirSync(path.join(root, "dev/zitadel/secrets/password-recovery-mailbox"), {
    recursive: true,
    mode: 0o700,
  });
  const values = {
    ZITADEL_CLIENT_ID: environment.ZITADEL_CLIENT_ID,
    ZITADEL_LOGIN_CLIENT_TOKEN: readFileSync(
      path.join(root, "dev/zitadel/secrets/login-client.pat"),
      "utf8",
    ).trim(),
    ORGANIZATION_IDENTITY_CLIENT_ID: environment.ORGANIZATION_IDENTITY_CLIENT_ID,
    ORGANIZATION_IDENTITY_TOKEN_PROJECT_ID: environment.ORGANIZATION_IDENTITY_TOKEN_PROJECT_ID,
  };
  for (const [key, value] of Object.entries(values))
    if (!value || /[\r\n'"$\\#]/.test(value))
      throw new Error(`Invalid local runtime setting: ${key}`);
  writeFileSync(
    file,
    Object.entries(values)
      .map(([key, value]) => `${key}='${value}'\n`)
      .join(""),
    { mode: 0o600 },
  );
  chmodSync(file, 0o600);
  console.log("HELIVANTA_RUNTIME_PHASE onboarding_state");
  await prepareLocalOnboardingState(root);
  for (const child of [
    "archive",
    "mailpit",
    "helivanta-api/customer-onboarding",
    "onboarding-api",
    "identity-operator",
  ])
    mkdirSync(path.join(environment.LOCAL_ONBOARDING_DIR, child), { recursive: true, mode: 0o700 });
  console.log("HELIVANTA_RUNTIME_PHASE application_build");
  run("docker", [
    ...compose,
    "up",
    "--build",
    "-d",
    "--wait",
    "--wait-timeout",
    "240",
    "local-kube-api",
    "mailpit",
  ]);

  run("docker", [...compose, "build", "--with-dependencies", "ingress"]);
  console.log("HELIVANTA_RUNTIME_PHASE application_start");
  detachLocalAppContainers(root, environment);
  run("docker", [
    ...compose,
    "up",
    "--no-build",
    "-d",
    "--wait",
    "--wait-timeout",
    "240",
    "ingress",
  ]);
  console.log("HELIVANTA_RUNTIME_PHASE asset_readiness");
  const result = await verifyUiAssets("http://helivanta.localhost:4301");
  console.log("HELIVANTA_RUNTIME_PHASE api_readiness");
  await waitLocalAPI();
  console.log("HELIVANTA_RUNTIME_PHASE signup_readiness");
  await waitLocalSignup();
  console.log(
    `Local app ready at http://helivanta.localhost:4301 (${result.stylesheets} stylesheets, ${result.scripts} scripts).`,
  );
  console.log(
    "Local verification inbox: http://mail.helivanta.localhost:4304 — use TEST workspace names and @helivanta.invalid dummy owners.",
  );
} else if (command === "down") {
  detachLocalAppContainers(root, environment);
  run("docker", [...compose, "down"]);
} else if (command === "status") run("docker", [...compose, "ps"]);
else
  run("docker", [
    ...compose,
    "logs",
    "--tail",
    "100",
    "api",
    "global-api",
    "shell",
    "identity-owner",
  ]);
