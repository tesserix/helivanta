import { sanitizeNativeStaffDiagnostic } from "../../e2e/local-qa/support/native-staff-setup-diagnostic.ts";
import { stripVTControlCharacters } from "node:util";
import {
  bootstrapErrorCodes as nodeErrorCodes,
  parseBootstrapFailure,
} from "../lib/zitadel-bootstrap-diagnostic.mjs";
const phases = [
  ["scripts/preflight.sh", "preflight"],
  ["up -d --wait postgres nats redis openfga", "infrastructure"],
  ["scripts/zitadel-bootstrap.mjs", "identity_bootstrap"],
  ["go run ./cmd/migrate", "product_migration"],
  ["node scripts/seed-dev.mjs", "product_seed"],
  ["./cmd/seed", "product_seed"],
  ["cmd/helivanta-identity-fixture setup", "identity_owner_setup"],
  ["scripts/ci/identity-owner-fixture.sh setup", "identity_owner_setup"],
  ["Dockerfile.local-onboarding-runtime", "identity_runtime_build"],
  ["Dockerfile.api", "api_build"],
  ["Dockerfile.shell", "shell_build"],
];
const runtimePhases = new Set([
  "product_seed",
  "native_identity_environment",
  "identity_owner_setup",
  "compose_environment",
  "onboarding_state",
  "application_build",
  "application_start",
  "asset_readiness",
  "api_readiness",
  "signup_readiness",
]);
const signalPatterns = [
  ["evidence_readiness_deadline", /Readiness deadline exceeded/],
  ["evidence_provider_exited", /Fixture exited; inspect private provider logs/],
  ["evidence_compose_failed", /Compose failed: (?:enable|restore)\.log/],
  ["browser_timeout", /\bTimeoutError:|\bTimeout \d+ms exceeded/],
  ["go_panic", /^panic: /m],
  ["nil_pointer", /panic: runtime error: invalid memory address or nil pointer dereference/],
  ["runtime_thread_limit", /runtime: failed to create new OS thread/],
  ["readonly_filesystem", /read-only file system/],
  ["temporary_path_readonly", /(?:open|mkdir|create) \/tmp\/[^:\n]{0,512}: read-only file system/],
  ["local_state_readonly", /(?:open|mkdir|create) \/local\/[^:\n]{0,512}: read-only file system/],
  ["native_credential_unavailable", /local native credential unavailable/],
  ["filesystem_permission", /EACCES|permission denied/i],
  ["connection_refused", /ECONNREFUSED|connection refused/i],
  ["unhealthy_container", /container .*unhealthy|service .*unhealthy/i],
  ["port_in_use", /address already in use|port is already allocated/i],
  ["timeout", /timed out|i\/o timeout|context deadline exceeded/i],
  ["module_resolution", /Cannot find module|ERR_MODULE_NOT_FOUND/],
  ["database_missing", /database .* does not exist/i],
  ["database_authentication", /password authentication failed/i],
  [
    "go_compilation",
    /\.go:\d+:\d+: (?:undefined:|cannot use |syntax error|not enough arguments|too many arguments)/,
  ],
  ["process_killed", /(?:compile|link|signal): (?:signal: )?killed/i],
  ["disk_full", /no space left on device/i],
  ["tls_trust", /tls: failed to verify certificate|x509: certificate/i],
];
const sqlStates = new Set([
  "28P01",
  "42501",
  "42P01",
  "3D000",
  "23505",
  "23514",
  "23503",
  "42703",
  "08006",
  "53300",
  "57P03",
]);
export function summarizeBootstrap(log = "") {
  const text = typeof log === "string" ? log.slice(-2 * 1024 * 1024) : "";
  const failure = parseBootstrapFailure(text);
  let stage = "unknown";
  let position = -1;
  for (const [marker, value] of phases) {
    const found = text.lastIndexOf(marker);
    if (found > position) {
      position = found;
      stage = value;
    }
  }
  for (const match of text.matchAll(/^HELIVANTA_RUNTIME_PHASE ([a-z_]+)\r?$/gm)) {
    if (runtimePhases.has(match[1]) && match.index > position) {
      stage = match[1];
      position = match.index;
    }
  }
  const httpStatuses = [
    ...new Set(
      [
        ...text.matchAll(
          /\b(?:HTTP(?:\/[12](?:\.\d)?)?|status(?:_code|Code| code)?)[ =:]+([45]\d{2})\b/gi,
        ),
      ].map((match) => Number(match[1])),
    ),
  ].sort();
  const states = [
    ...new Set(
      [...text.matchAll(/SQLSTATE[ =(]*([A-Z0-9]{5})\b/g)]
        .map((match) => match[1])
        .filter((state) => sqlStates.has(state)),
    ),
  ].sort();
  const signals = signalPatterns.filter(([, pattern]) => pattern.test(text)).map(([name]) => name);
  if (httpStatuses.length) signals.push("http_failure");
  if (/SQLSTATE/.test(text)) signals.push("sql_failure");
  const errorCodes = nodeErrorCodes.filter((code) => new RegExp(`\\b${code}\\b`).test(text));
  if (failure) {
    return {
      stage,
      signals,
      httpStatuses: [...new Set([...httpStatuses, ...failure.httpStatuses])].sort(),
      sqlStates: [
        ...new Set([...states, ...failure.errorCodes.filter((code) => sqlStates.has(code))]),
      ].sort(),
      errorCodes: [...new Set([...errorCodes, ...failure.errorCodes])].sort(),
      operation: failure.operation,
      errorNames: failure.errorNames,
    };
  }
  return { stage, signals, httpStatuses, sqlStates: states, errorCodes };
}
export const diagnosticServices = [
  "postgres",
  "nats",
  "redis",
  "openfga",
  "zitadel-db",
  "zitadel",
  "zitadel-login",
  "zitadel-proxy",
  "identity-origin",
  "app-network",
  "api",
  "global-api",
  "shell",
  "ingress",
  "mailpit",
  "local-kube-api",
  "identity-owner",
  "identity-provisioner",
];
export function publicContainerState(service, state) {
  if (!diagnosticServices.includes(service) || !state || typeof state !== "object") return null;
  const statuses = ["created", "running", "paused", "restarting", "removing", "exited", "dead"];
  const healthStatuses = ["starting", "healthy", "unhealthy"];
  const history = Array.isArray(state.Health?.Log) ? state.Health.Log.slice(-4) : [];
  return {
    service,
    status: statuses.includes(state.Status) ? state.Status : "unknown",
    exitCode:
      Number.isInteger(state.ExitCode) && state.ExitCode >= 0 && state.ExitCode <= 255
        ? state.ExitCode
        : null,
    health: healthStatuses.includes(state.Health?.Status) ? state.Health.Status : "none",
    healthExitCodes: history
      .map((entry) => entry.ExitCode)
      .filter((code) => Number.isInteger(code) && code >= -1 && code <= 255),
    healthSignals: summarizeBootstrap(
      history
        .map((entry) => (typeof entry.Output === "string" ? entry.Output.slice(-4000) : ""))
        .join("\n"),
    ).signals,
  };
}

const panicSymbols = [
  "main.runOperator",
  "main.main",
  "main.init",
  "main.init.0",
  "sigs.k8s.io/controller-runtime/pkg/manager.New",
  "k8s.io/client-go/util/cert.GenerateSelfSignedCertKey",
  "runtime.gopanic",
  "runtime.panicmem",
  "runtime.sigpanic",
  "github.com/tesserix/devai-sandbox-operator/operators/zitadel/internal/zitadelproject.(*Reconciler).Reconcile",
  "github.com/tesserix/devai-sandbox-operator/operators/zitadel/internal/zitadelorganization.(*Reconciler).Reconcile",
];
export function publicProcessDiagnostics(log = "") {
  const text = typeof log === "string" ? log.slice(-2 * 1024 * 1024) : "";
  const frames = [];
  if (/^panic: /m.test(text)) {
    for (const line of text.split("\n")) {
      for (const symbol of panicSymbols) {
        if (line.startsWith(`${symbol}(`) && !frames.includes(symbol)) frames.push(symbol);
      }
    }
  }
  return { ...summarizeBootstrap(text), panicFrames: frames };
}

const evidencePhases = new Set([
  "provider_start",
  "provider_readiness",
  "fixture_configuration",
  "application_enable",
  "application_readiness",
  "browser",
]);
const browserSources = new Set([
  "e2e/local-qa/support/retail-owner.ts",
  "e2e/local-qa/support/retail-reviewer.ts",
  "e2e/local-qa/support/retail-api-restart.ts",
  "e2e/local-qa/retail-reviewer.spec.ts",
  "e2e/local-qa/retail-licence-recovery.spec.ts",
  "e2e/local-qa/retail-signup-recovery.spec.ts",
  "e2e/tests/support/login.ts",
  "e2e/tests/support/sign-out.ts",
  "e2e/tests/support/pharmacy-counter.ts",
]);
export function summarizeEvidence(log = "") {
  const text = stripVTControlCharacters(typeof log === "string" ? log.slice(-2 * 1024 * 1024) : "");
  let phase = "unknown";
  for (const match of text.matchAll(/^HELIVANTA_EVIDENCE_PHASE ([a-z_]+)\r?$/gm)) {
    if (evidencePhases.has(match[1])) phase = match[1];
  }
  let browserExitCode = null;
  for (const match of text.matchAll(
    /^Native evidence browser exit: ([0-9]{1,3}); private logs: /gm,
  )) {
    if (Number(match[1]) <= 255) browserExitCode = Number(match[1]);
  }
  const browserLocations = [];
  const seen = new Set();
  for (const match of text.matchAll(
    /(?:^|[(/\s])(e2e\/(?:local-qa|tests)\/(?:support\/)?[a-z-]+(?:\.spec)?\.ts):([1-9][0-9]{0,4}):([1-9][0-9]{0,4})(?=[)\s]|$)/gm,
  )) {
    const [, source, line, column] = match;
    const key = `${source}:${line}:${column}`;
    if (browserSources.has(source) && !seen.has(key) && browserLocations.length < 16) {
      browserLocations.push({ source, line: Number(line), column: Number(column) });
      seen.add(key);
    }
  }
  let staffSetup;
  for (const match of text.matchAll(/HELIVANTA_STAFF_SETUP_DIAGNOSTIC (\{[^\n]{1,1024}\})/g)) {
    try {
      staffSetup = sanitizeNativeStaffDiagnostic(JSON.parse(match[1]));
    } catch {
      /* Unknown metadata stays absent. */
    }
  }
  return {
    ...summarizeBootstrap(text),
    phase,
    browserExitCode,
    browserLocations,
    ...(staffSetup ? { staffSetup } : {}),
  };
}
