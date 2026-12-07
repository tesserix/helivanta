import { nativeSignupResponseCodes } from "../../e2e/local-qa/support/native-signup-response.ts";
import { nativeSignupAlertCodes } from "../../e2e/local-qa/support/native-signup-alert.ts";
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
function identityLookupFailures(text) {
  const statuses = new Set([401, 403, 404, 409, 429, 500, 502, 503, 504]);
  const results = [];
  for (const operation of ["identity-projection", "login-target", "login-targets"]) {
    const failures = new Set();
    const pattern = new RegExp(
      `identity owner (?:/internal/v1/customer-signups/)?${operation}: ([^\\r\\n]{0,500})`,
      "g",
    );
    for (const match of text.matchAll(pattern)) {
      const reason = match[1];
      const status = /^status ([0-9]{3})\b/.exec(reason);
      if (status && statuses.has(Number(status[1]))) failures.add(`http_${status[1]}`);
      if (/^(?:response|answer|binding) off contract\b/.test(reason)) failures.add("contract");
      if (/^workload credential unreadable\b/.test(reason)) failures.add("credential");
      if (/^transport:/.test(reason)) failures.add("transport");
      if (/^response unreadable\b/.test(reason)) failures.add("response");
    }
    if (failures.size)
      results.push({ operation: operation.replaceAll("-", "_"), failures: [...failures].sort() });
  }
  return results;
}

const nativeCases = new Set([
  "signup_loss",
  "email_proof_loss",
  "receipt_isolation",
  "used_email_link",
  "password_proof_loss",
  "used_password_link",
  "provisioner_pause",
]);
export function nativeDiagnosticReportName(caseName) {
  if (caseName === undefined) return "bootstrap-state.json";
  if (!nativeCases.has(caseName)) throw new Error("Unknown native recovery case");
  return `bootstrap-state.${caseName}.json`;
}
export function nativeDiagnosticSince(caseName, value, now = Date.now()) {
  if (value === undefined) return undefined;
  const timestamp =
    typeof value === "string" && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/.test(value)
      ? Date.parse(value)
      : NaN;
  if (
    !nativeCases.has(caseName) ||
    !Number.isFinite(timestamp) ||
    timestamp > now ||
    now - timestamp > 3600000 ||
    new Date(timestamp).toISOString() !== value
  )
    throw new Error("Invalid native diagnostic window");
  return value;
}
function identityProjectionFailures(text) {
  const purposes = new Set(["status", "membership", "profile", "assignment_candidate"]);
  const stages = new Set(["credential", "transport", "status", "body", "projection"]);
  const statuses = new Set([401, 403, 404, 409, 429, 500, 502, 503, 504]);
  const grouped = new Map();
  for (const line of text.split("\n")) {
    if (line.length > 16384) continue;
    let record;
    try {
      record = JSON.parse(line);
    } catch {
      continue;
    }
    if (
      record?.msg !== "identity owner read unavailable" ||
      !purposes.has(record.purpose) ||
      !stages.has(record.stage)
    )
      continue;
    let failure = "unclassified";
    switch (record.stage) {
      case "credential":
        failure = "credential";
        break;
      case "body":
        failure = "bounded_response";
        break;
      case "projection":
        failure = "contract";
        break;
      case "status":
        if (statuses.has(record.status)) failure = `http_${record.status}`;
        break;
      case "transport":
        failure =
          record.deadline === true
            ? "deadline"
            : record.cancelled === true
              ? "cancelled"
              : "transport";
        break;
    }
    const key = `${record.purpose}:${record.stage}`;
    const failures = grouped.get(key)?.failures ?? new Set();
    failures.add(failure);
    grouped.set(key, { purpose: record.purpose, stage: record.stage, failures });
  }
  return [...grouped.values()].map(({ purpose, stage, failures }) => ({
    purpose,
    stage,
    failures: [...failures].sort(),
  }));
}

function nativeLoginFailures(text) {
  const stages = new Set([
    "password",
    "complete",
    "challenge_security_key",
    "register_totp",
    "register_security_key",
    "security_key_continuation",
  ]);
  const operations = [
    [/identity owner (?:\/internal\/v1\/customer-signups\/)?login-targets:/, "identity_targets"],
    [/^POST \/v2\/sessions:/, "native_password_session"],
    [/^GET \/v2\/sessions\//, "native_session_read"],
    [/^GET \/v2\/oidc\/auth_requests\//, "native_auth_request"],
    [/\/policies\/login/, "native_login_policy"],
  ];
  const statuses = new Set([401, 403, 404, 409, 429, 500, 502, 503, 504]);
  const grouped = new Map();
  for (const line of text.split("\n")) {
    if (line.length > 16384) continue;
    let record;
    try {
      record = JSON.parse(line);
    } catch {
      continue;
    }
    if (record?.msg !== "login: zitadel unavailable" || !stages.has(record.stage)) continue;
    const reason = typeof record.err === "string" && record.err.length <= 8192 ? record.err : "";
    const operation = operations.find(([pattern]) => pattern.test(reason))?.[1] ?? "unclassified";
    const key = `${record.stage}:${operation}`;
    const failures = grouped.get(key)?.failures ?? new Set();
    const status = /\bstatus ([0-9]{3})\b/.exec(reason);
    let classified = false;
    if (status && statuses.has(Number(status[1]))) {
      failures.add(`http_${status[1]}`);
      classified = true;
    }
    for (const [pattern, category] of [
      [/context deadline exceeded|deadline/, "deadline"],
      [/workload credential unreadable/, "credential"],
      [/off contract|no .*in response|decode response|bounded response/, "contract"],
      [/transport:|connection refused|no such host/, "transport"],
    ])
      if (pattern.test(reason)) {
        failures.add(category);
        classified = true;
      }
    if (!classified) failures.add("unclassified");
    grouped.set(key, { stage: record.stage, operation, failures });
  }
  return [...grouped.values()].map(({ stage, operation, failures }) => ({
    stage,
    operation,
    failures: [...failures].sort(),
  }));
}

function upstreamFailures(text) {
  const grouped = new Map();
  for (const line of text.split("\n")) {
    if (line.length > 16384) continue;
    let record;
    try {
      record = JSON.parse(line);
    } catch {
      continue;
    }
    if (record?.product !== "platform") continue;
    let operation, failure;
    if (
      record.msg === "global API upstream response failed" &&
      Number.isInteger(record.status) &&
      record.status >= 500 &&
      record.status <= 599
    ) {
      operation = "owner_response";
      failure = `http_${record.status}`;
    }
    if (
      record.msg === "global API upstream failed" &&
      ["upstream_unavailable", "upstream_timeout"].includes(record.code)
    ) {
      operation = "owner_connection";
      failure = record.code === "upstream_timeout" ? "deadline" : "transport";
    }
    if (!operation) continue;
    const failures = grouped.get(operation) ?? new Set();
    failures.add(failure);
    grouped.set(operation, failures);
  }
  return [...grouped].map(([operation, failures]) => ({
    operation,
    failures: [...failures].sort(),
  }));
}
function identityScopeDenials(text) {
  const phases = new Set([
    "scope_organization_record",
    "scope_product_record",
    "scope_enrolments",
    "scope_current_identity",
  ]);
  const denied = new Set();
  for (const line of text.split("\n")) {
    if (line.length > 16384) continue;
    let record;
    try {
      record = JSON.parse(line);
    } catch {
      continue;
    }
    if (record?.msg === "account lookup denied" && phases.has(record.phase))
      denied.add(record.phase);
  }
  return [...denied].sort();
}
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
  const identityLookups = identityLookupFailures(text);
  const identityProjections = identityProjectionFailures(text);
  const scopeDenials = identityScopeDenials(text);
  const nativeLogins = nativeLoginFailures(text);
  const upstream = upstreamFailures(text);
  return {
    ...summarizeBootstrap(text),
    panicFrames: frames,
    ...(identityLookups.length ? { identityLookups } : {}),
    ...(identityProjections.length ? { identityProjectionFailures: identityProjections } : {}),
    ...(scopeDenials.length ? { identityScopeDenials: scopeDenials } : {}),
    ...(nativeLogins.length ? { nativeLoginFailures: nativeLogins } : {}),
    ...(upstream.length ? { upstreamFailures: upstream } : {}),
  };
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
  "e2e/local-qa/support/retail-provisioner.ts",
  "e2e/local-qa/retail-reviewer.spec.ts",
  "e2e/local-qa/retail-licence-recovery.spec.ts",
  "e2e/local-qa/retail-signup-recovery.spec.ts",
  "e2e/tests/support/login.ts",
  "e2e/tests/support/sign-out.ts",
  "e2e/tests/support/pharmacy-counter.ts",
]);
const signupPhases = new Set([
  "started",
  "signup_commit_lost",
  "signup_recovered",
  "email_proved",
  "mfa_setup",
  "mfa_added",
  "dashboard",
  "scope_check_started",
  "session_permissions_received",
  "session_tenant_verified",
  "session_subject_verified",
  "workspace_context_received",
  "workspace_kind_verified",
  "workspace_tenant_verified",
  "workspace_subject_verified",
  "scope_verified",
  "profile_saved",
  "outlet_opened",
  "outlet_submitted",
  "outlet_saved",
  "completed",
  "email_proof_lost",
  "password_proof_lost",
  "provisioner_paused",
  "provisioning_observed",
  "provisioner_restored",
  "ordinary_signin_started",
  "ordinary_credentials_submitted",
  "owner_continuation_verified",
  "spent_proof_response_refused",
  "spent_proof_alert_verified",
  "failed",
]);
const signupViews = new Set([
  "mfa_setup",
  "mfa_code",
  "credentials",
  "check_email",
  "set_password",
  "outlet_form",
  "dashboard",
  "signed_out",
  "other",
  "closed",
]);
const signupMethods = {
  signup: "POST",
  signup_status: "GET",
  email_proof: "POST",
  password_proof: "POST",
  session_permissions: "GET",
  workspace_current: "GET",
  workspace_context: "GET",
  business_profile: "PUT",
  outlet_write: "PUT",
  outlet_readiness: "GET",
  native_form: "POST",
  login_request: "GET",
  login_password: "POST",
  continuation_request: "GET",
};
function signupRecoveryDiagnostics(text) {
  const cases = new Map();
  for (const match of text.matchAll(/HELIVANTA_SIGNUP_RECOVERY (\{[^\n]{1,1024}\})/g)) {
    let event;
    try {
      event = JSON.parse(match[1]);
    } catch {
      continue;
    }
    if (!event || Array.isArray(event) || !nativeCases.has(event.case)) continue;
    const keys = Object.keys(event);
    const exact = (allowed) =>
      keys.length === allowed.length && keys.every((key) => allowed.includes(key));
    let valid = false;
    if (event.kind === "source")
      valid = exact(["case", "kind", "sourceMatch"]) && typeof event.sourceMatch === "boolean";
    if (event.kind === "response")
      valid =
        (exact(["case", "kind", "stage", "method", "status"]) ||
          (exact(["case", "kind", "stage", "method", "status", "errorCode"]) &&
            [
              "login_password",
              "continuation_request",
              "session_permissions",
              "workspace_context",
            ].includes(event.stage) &&
            event.status >= 400 &&
            nativeSignupResponseCodes.includes(event.errorCode))) &&
        Object.hasOwn(signupMethods, event.stage) &&
        signupMethods[event.stage] === event.method &&
        Number.isInteger(event.status) &&
        event.status >= 100 &&
        event.status <= 599;
    if (event.kind === "phase")
      valid =
        signupPhases.has(event.phase) &&
        (exact(["case", "kind", "phase"]) ||
          (event.phase === "failed" &&
            exact(["case", "kind", "phase", "views"]) &&
            Array.isArray(event.views) &&
            event.views.length <= 10 &&
            event.views.every((view) => signupViews.has(view))));
    if (event.kind === "alerts")
      valid =
        exact(["case", "kind", "available", "truncated", "alerts"]) &&
        typeof event.available === "boolean" &&
        typeof event.truncated === "boolean" &&
        Array.isArray(event.alerts) &&
        event.alerts.length <= 8 &&
        (event.available || (event.alerts.length === 0 && !event.truncated)) &&
        event.alerts.every(
          (alert) =>
            alert &&
            !Array.isArray(alert) &&
            Object.keys(alert).length === 2 &&
            Object.hasOwn(alert, "area") &&
            Object.hasOwn(alert, "code") &&
            ["form", "toast", "dev_overlay", "other"].includes(alert.area) &&
            nativeSignupAlertCodes.includes(alert.code),
        );
    if (!valid) continue;
    if (!cases.has(event.case))
      cases.set(event.case, {
        case: event.case,
        sourceMatch: null,
        phases: [],
        responses: new Map(),
        views: [],
      });
    const current = cases.get(event.case);
    if (event.kind === "source")
      current.sourceMatch = current.sourceMatch === false ? false : event.sourceMatch;
    if (event.kind === "response")
      current.responses.set(event.stage, {
        stage: event.stage,
        method: event.method,
        status: event.status,
        ...(event.errorCode ? { errorCode: event.errorCode } : {}),
      });
    if (event.kind === "phase") {
      if (!current.phases.includes(event.phase)) current.phases.push(event.phase);
      if (event.views) current.views = [...new Set(event.views)];
    }
    if (event.kind === "alerts")
      current.alerts = {
        available: event.available,
        truncated: event.truncated,
        items: event.alerts.map(({ area, code }) => ({ area, code })),
      };
  }
  return [...cases.values()].map((value) => ({
    ...value,
    responses: [...value.responses.values()],
  }));
}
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
  const signupRecovery = signupRecoveryDiagnostics(text);
  return {
    ...summarizeBootstrap(text),
    ...(signupRecovery.length ? { signupRecovery } : {}),
    phase,
    browserExitCode,
    browserLocations,
    ...(staffSetup ? { staffSetup } : {}),
  };
}
