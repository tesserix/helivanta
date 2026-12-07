import assert from "node:assert/strict";
import test from "node:test";
import {
  publicContainerState,
  summarizeBootstrap,
  publicProcessDiagnostics,
} from "./retail-bootstrap-diagnostics.mjs";

test("classify bootstrap stage/status without publishing credentials or response bodies", () => {
  const result = summarizeBootstrap(
    'node scripts/zitadel-bootstrap.mjs\nHTTP 403 {"token":"PRIVATE-TOKEN"}\npassword=PRIVATE-PASSWORD\n',
  );
  assert.equal(result.stage, "identity_bootstrap");
  assert.deepEqual(result.httpStatuses, [403]);
  assert.equal(JSON.stringify(result).includes("PRIVATE-"), false);
});
test("unknown errors remain unknown; known SQL/permission signals are bounded", () => {
  assert.equal(summarizeBootstrap("PRIVATE-ERROR-CONTENT").stage, "unknown");
  const result = summarizeBootstrap(
    "Dockerfile.api\nSQLSTATE 28P01 PRIVATE-CONNECTION\nEACCES PRIVATE-PATH\n",
  );
  assert.equal(result.stage, "api_build");
  assert.deepEqual(result.sqlStates, ["28P01"]);
  assert.ok(result.signals.includes("filesystem_permission"));
  assert.equal(JSON.stringify(result).includes("PRIVATE-"), false);
});
test("publish selected health facts only, including sanitized stderr/health output signals", () => {
  const result = publicContainerState("zitadel", {
    Status: "exited",
    ExitCode: 1,
    Error: "PRIVATE-ERROR",
    Health: {
      Status: "unhealthy",
      Log: [{ ExitCode: 1, Output: "connection refused PRIVATE-PAT" }],
    },
    Env: ["PRIVATE-ENV"],
  });
  assert.equal(result.service, "zitadel");
  assert.equal(result.status, "exited");
  assert.equal(result.health, "unhealthy");
  assert.ok(result.healthSignals.includes("connection_refused"));
  assert.equal(JSON.stringify(result).includes("PRIVATE-"), false);
  assert.equal(publicContainerState("PRIVATE-LABEL", { Status: "running" }), null);
});

test("retain only known Node bootstrap failure codes without publishing URLs or values", () => {
  for (const code of ["ENOENT", "ENOTFOUND", "ECONNREFUSED", "UND_ERR_HEADERS_TIMEOUT"]) {
    const result = summarizeBootstrap(
      `node scripts/zitadel-bootstrap.mjs\nTypeError: fetch failed PRIVATE-URL\n{ cause: { code: '${code}', token: 'PRIVATE-PAT' } }\n`,
    );
    assert.deepEqual(result.errorCodes, [code]);
    assert.equal(JSON.stringify(result).includes("PRIVATE-"), false);
  }
  const unknown = summarizeBootstrap("{ code: 'PRIVATE-UNKNOWN-ERROR' }");
  assert.deepEqual(unknown.errorCodes, []);
  assert.equal(JSON.stringify(unknown).includes("PRIVATE-"), false);
});

test("structured bootstrap operation survives the public diagnostic projection", () => {
  const result = summarizeBootstrap(
    "node scripts/zitadel-bootstrap.mjs\nHELIVANTA_BOOTSTRAP_FAILURE " +
      JSON.stringify({
        operation: "read_machine_pat",
        errorNames: ["Error"],
        errorCodes: ["ENOENT"],
        httpStatuses: [],
      }),
  );
  assert.equal(result.operation, "read_machine_pat");
  assert.deepEqual(result.errorNames, ["Error"]);
  assert.deepEqual(result.errorCodes, ["ENOENT"]);
  const poisoned = summarizeBootstrap(
    "HELIVANTA_BOOTSTRAP_FAILURE " +
      JSON.stringify({
        operation: "find_project",
        errorNames: ["Error"],
        errorCodes: [],
        httpStatuses: [],
        token: "PRIVATE",
      }),
  );
  assert.equal(poisoned.operation, undefined);
  assert.equal(JSON.stringify(poisoned).includes("PRIVATE"), false);
});

test("actual Makefile migration and seed invocations supersede the completed identity bootstrap", () => {
  const prefix = "node scripts/zitadel-bootstrap.mjs\nZitadel provisioned\n";
  assert.equal(
    summarizeBootstrap(prefix + "cd backend && go run ./cmd/migrate\n").stage,
    "product_migration",
  );
  assert.equal(
    summarizeBootstrap(prefix + "cd backend && go run ./cmd/migrate\nnode scripts/seed-dev.mjs\n")
      .stage,
    "product_seed",
  );
});
test("classify bounded build and runtime failure categories without exporting diagnostic text", () => {
  for (const [line, signal] of [
    ["internal/PRIVATE.go:12:4: undefined: PRIVATE_SYMBOL", "go_compilation"],
    ["compile: signal: killed PRIVATE-PATH", "process_killed"],
    ["write PRIVATE-PATH: no space left on device", "disk_full"],
    ["tls: failed to verify certificate: x509: PRIVATE-HOST", "tls_trust"],
  ]) {
    const result = summarizeBootstrap("cd backend && go run ./cmd/migrate\n" + line);
    assert.ok(result.signals.includes(signal));
    assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
  }
});

test("seed database failures retain only allowlisted operation and SQL state", () => {
  const result = summarizeBootstrap(
    "node scripts/seed-dev.mjs\nHELIVANTA_BOOTSTRAP_FAILURE " +
      JSON.stringify({
        operation: "seed_membership",
        errorNames: ["Error"],
        errorCodes: ["23514"],
        httpStatuses: [],
      }),
  );
  assert.equal(result.stage, "product_seed");
  assert.equal(result.operation, "seed_membership");
  assert.deepEqual(result.sqlStates, ["23514"]);
});

test("explicit orchestration markers identify the gap after seeding without private error text", () => {
  for (const phase of [
    "native_identity_environment",
    "identity_owner_setup",
    "compose_environment",
    "onboarding_state",
    "application_build",
    "api_readiness",
    "signup_readiness",
  ]) {
    const report = summarizeBootstrap(
      `node scripts/seed-dev.mjs\nHELIVANTA_RUNTIME_PHASE ${phase}\nError: PRIVATE-DETAIL`,
    );
    assert.equal(report.stage, phase);
    assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
  }
  assert.equal(
    summarizeBootstrap("node scripts/seed-dev.mjs\nHELIVANTA_RUNTIME_PHASE PRIVATE-NAME\n").stage,
    "product_seed",
  );
});
test("the actual owner-fixture shell setup command is an identity-owner stage", () => {
  assert.equal(
    summarizeBootstrap(
      "node scripts/seed-dev.mjs\nbash scripts/ci/identity-owner-fixture.sh setup\n",
    ).stage,
    "identity_owner_setup",
  );
});

test("retain allowlisted Go panic frames without arguments, messages or private paths", () => {
  const result = publicProcessDiagnostics(`panic: PRIVATE-PANIC-CONTENT
 goroutine 1 [running]:
main.runOperator({0x1, 0x2})
 /PRIVATE-PATH/operator.go:79 +0x123
runtime.gopanic({0x5, 0x6})
github.com/tesserix/devai-sandbox-operator/operators/zitadel/internal/zitadelproject.(*Reconciler).Reconcile(0x1, PRIVATE-ARGUMENT)
 /PRIVATE-PATH/controller.go:112 +0x456
main.PRIVATE(PRIVATE)
PRIVATE-FAKE-PACKAGE.withSecret(PRIVATE)
`);
  assert.ok(result.signals.includes("go_panic"));
  assert.deepEqual(result.panicFrames, [
    "main.runOperator",
    "runtime.gopanic",
    "github.com/tesserix/devai-sandbox-operator/operators/zitadel/internal/zitadelproject.(*Reconciler).Reconcile",
  ]);
  assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
  assert.deepEqual(publicProcessDiagnostics("unrecognized PRIVATE-ERROR").panicFrames, []);
});

test("categorize read-only scratch failures without paths or panic text", () => {
  const result = publicProcessDiagnostics(
    "panic: mkdir /tmp/PRIVATE-CERTIFICATE: read-only file system\nmain.init()\n /PRIVATE/PATH/init.go:12\n",
  );
  assert.ok(result.signals.includes("temporary_path_readonly"));
  assert.deepEqual(result.panicFrames, ["main.init"]);
  assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
});

test("evidence stages distinguish provider, application and browser failures without private output", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const provider = summarizeEvidence(
    "HELIVANTA_EVIDENCE_PHASE provider_start\nHELIVANTA_EVIDENCE_PHASE provider_readiness\nHELIVANTA_EVIDENCE_PHASE PRIVATE-PHASE\nError: Readiness deadline exceeded PRIVATE-TOKEN\n",
  );
  assert.equal(provider.phase, "provider_readiness");
  assert.equal(provider.browserExitCode, null);
  assert.ok(provider.signals.includes("evidence_readiness_deadline"));
  assert.equal(JSON.stringify(provider).includes("PRIVATE"), false);
  const browser = summarizeEvidence(
    "HELIVANTA_EVIDENCE_PHASE browser\nNative evidence browser exit: 1; private logs: /PRIVATE-PATH\nTimeoutError: PRIVATE-SELECTOR\n",
  );
  assert.equal(browser.phase, "browser");
  assert.equal(browser.browserExitCode, 1);
  assert.ok(browser.signals.includes("browser_timeout"));
  assert.equal(JSON.stringify(browser).includes("PRIVATE"), false);
  assert.equal(
    summarizeEvidence("Native evidence browser exit: 999; private logs: PRIVATE\n").browserExitCode,
    null,
  );
});

test("browser failure coordinates retain only known source names and bounded numbers", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = summarizeEvidence(`TimeoutError: PRIVATE-SELECTOR
    at completeNativeRetailOutlet (/PRIVATE-WORKSPACE/e2e/local-qa/support/retail-owner.ts:107:15)
    at /PRIVATE-WORKSPACE/e2e/local-qa/retail-reviewer.spec.ts:654:3
    at /PRIVATE-WORKSPACE/e2e/local-qa/support/retail-owner.ts:107:15
    at /PRIVATE-WORKSPACE/e2e/local-qa/support/private-token.ts:99:1
    at /PRIVATE-WORKSPACE/e2e/local-qa/support/retail-owner.ts:99999999999:1
PRIVATE-RESPONSE`);
  assert.deepEqual(report.browserLocations, [
    { source: "e2e/local-qa/support/retail-owner.ts", line: 107, column: 15 },
    { source: "e2e/local-qa/retail-reviewer.spec.ts", line: 654, column: 3 },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
  assert.deepEqual(summarizeEvidence("PRIVATE").browserLocations, []);
});

test("browser source coordinates survive terminal colour without exporting terminal content", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = summarizeEvidence(
    "at /PRIVATE/e2e/local-qa/support/retail-reviewer.ts:\u001b[33m73\u001b[39m:\u001b[33m7\u001b[39m) PRIVATE-COOKIE",
  );
  assert.deepEqual(report.browserLocations, [
    { source: "e2e/local-qa/support/retail-reviewer.ts", line: 73, column: 7 },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("staff setup metadata publishes no supplied private fields", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = summarizeEvidence(
    'HELIVANTA_STAFF_SETUP_DIAGNOSTIC {"link":{"phase":"email","fields":true,"invitation":true,"ticket":true,"code":false,"secret":"PRIVATE"},"response":{"status":503,"state":"unavailable","secret":"PRIVATE"},"ticket":"PRIVATE"}',
  );
  assert.deepEqual(report.staffSetup, {
    link: { phase: "email", fields: true, invitation: true, ticket: true, code: false },
    response: { status: 503, state: "unavailable" },
  });
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("signup recovery checkpoints retain only bounded phases, view classes and response categories", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const events = [
    { case: "signup_loss", kind: "source", sourceMatch: true },
    { case: "signup_loss", kind: "phase", phase: "started" },
    { case: "signup_loss", kind: "phase", phase: "outlet_opened" },
    { case: "signup_loss", kind: "response", stage: "outlet_write", method: "PUT", status: 503 },
    { case: "signup_loss", kind: "phase", phase: "failed", views: ["outlet_form", "dashboard"] },
    { case: "email_proof_loss", kind: "source", sourceMatch: true },
    {
      case: "email_proof_loss",
      kind: "response",
      stage: "login_request",
      method: "GET",
      status: 200,
    },
    {
      case: "email_proof_loss",
      kind: "response",
      stage: "login_password",
      method: "POST",
      status: 401,
    },
    {
      case: "email_proof_loss",
      kind: "response",
      stage: "login_password",
      method: "GET",
      status: 200,
    },
    {
      case: "email_proof_loss",
      kind: "response",
      stage: "login_password",
      method: "POST",
      status: 503,
      message: "PRIVATE",
    },
    { case: "email_proof_loss", kind: "phase", phase: "ordinary_credentials_submitted" },
    { case: "email_proof_loss", kind: "phase", phase: "failed", views: ["credentials"] },
    { case: "signup_loss", kind: "phase", phase: "PRIVATE" },
    { case: "signup_loss", kind: "phase", phase: "completed", secret: "PRIVATE" },
    { case: "PRIVATE", kind: "phase", phase: "started" },
  ];
  const report = summarizeEvidence(
    events.map((e) => `HELIVANTA_SIGNUP_RECOVERY ${JSON.stringify(e)}`).join("\n"),
  );
  assert.deepEqual(report.signupRecovery, [
    {
      case: "signup_loss",
      sourceMatch: true,
      phases: ["started", "outlet_opened", "failed"],
      responses: [{ stage: "outlet_write", method: "PUT", status: 503 }],
      views: ["outlet_form", "dashboard"],
    },
    {
      case: "email_proof_loss",
      sourceMatch: true,
      phases: ["ordinary_credentials_submitted", "failed"],
      responses: [
        { stage: "login_request", method: "GET", status: 200 },
        { stage: "login_password", method: "POST", status: 401 },
      ],
      views: ["credentials"],
    },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("signup diagnostics do not hide a source mismatch or grow with repeated polling", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const events = [
    { case: "signup_loss", kind: "source", sourceMatch: false },
    { case: "signup_loss", kind: "source", sourceMatch: true },
    ...Array(100).fill({
      case: "signup_loss",
      kind: "response",
      stage: "session_permissions",
      method: "GET",
      status: 200,
    }),
    {
      case: "signup_loss",
      kind: "response",
      stage: "session_permissions",
      method: "GET",
      status: 401,
    },
    { case: "signup_loss", kind: "response", stage: "PRIVATE", method: "GET", status: 200 },
    { case: "signup_loss", kind: "response", stage: "signup", method: "POST", status: 999 },
    { case: "signup_loss", kind: "phase", phase: "failed", views: ["PRIVATE"] },
  ];
  const report = summarizeEvidence(
    events.map((e) => `HELIVANTA_SIGNUP_RECOVERY ${JSON.stringify(e)}`).join("\n"),
  );
  assert.deepEqual(report.signupRecovery, [
    {
      case: "signup_loss",
      sourceMatch: false,
      phases: [],
      responses: [{ stage: "session_permissions", method: "GET", status: 401 }],
      views: [],
    },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("actual native signup story titles select their own diagnostic case", async () => {
  const { nativeSignupCase } = await import("../../e2e/local-qa/support/native-signup-case.ts");
  assert.equal(
    nativeSignupCase(
      "RET01-02A: a lost committed signup response recovers the original retail workspace",
    ),
    "signup_loss",
  );
  assert.equal(
    nativeSignupCase(
      "RET01-02B: a lost committed email proof recovers through ordinary native sign-in",
    ),
    "email_proof_loss",
  );
  assert.equal(
    nativeSignupCase("RET01-02F: private signup receipts cannot cross native pharmacy owners"),
    "receipt_isolation",
  );
  assert.equal(
    nativeSignupCase("RET01-02D: a used email link recovers only its original owner"),
    "used_email_link",
  );
  assert.equal(
    nativeSignupCase("RET01-02C: a lost committed password proof recovers its original workspace"),
    "password_proof_loss",
  );
  assert.equal(
    nativeSignupCase("RET01-02D-password: a used password link recovers only its original owner"),
    "used_password_link",
  );
  assert.equal(
    nativeSignupCase("RET01-02E: paused provisioning retains its original signup"),
    "provisioner_pause",
  );
  assert.equal(nativeSignupCase("PRIVATE unrelated journey"), null);
});

test("receipt isolation diagnostics accept only the existing bounded event shapes", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = summarizeEvidence(
    [
      'HELIVANTA_SIGNUP_RECOVERY {"case":"receipt_isolation","kind":"phase","phase":"started"}',
      'HELIVANTA_SIGNUP_RECOVERY {"case":"receipt_isolation","kind":"phase","phase":"completed","owner":"PRIVATE"}',
    ].join("\n"),
  );
  assert.deepEqual(report.signupRecovery, [
    {
      case: "receipt_isolation",
      sourceMatch: null,
      phases: ["started"],
      responses: [],
      views: [],
    },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("used-link diagnostics withhold private proof fields", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = summarizeEvidence(
    [
      'HELIVANTA_SIGNUP_RECOVERY {"case":"used_email_link","kind":"phase","phase":"started"}',
      'HELIVANTA_SIGNUP_RECOVERY {"case":"used_email_link","kind":"phase","phase":"completed","code":"PRIVATE"}',
    ].join("\n"),
  );
  assert.deepEqual(report.signupRecovery, [
    {
      case: "used_email_link",
      sourceMatch: null,
      phases: ["started"],
      responses: [],
      views: [],
    },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("password loss retains bounded phase metadata without its proof", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = summarizeEvidence(
    [
      'HELIVANTA_SIGNUP_RECOVERY {"case":"password_proof_loss","kind":"phase","phase":"password_proof_lost"}',
      'HELIVANTA_SIGNUP_RECOVERY {"case":"password_proof_loss","kind":"phase","phase":"completed","code":"PRIVATE"}',
    ].join("\n"),
  );
  assert.deepEqual(report.signupRecovery, [
    {
      case: "password_proof_loss",
      sourceMatch: null,
      phases: ["password_proof_lost"],
      responses: [],
      views: [],
    },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("used password-link projection rejects proof-bearing event shapes", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = summarizeEvidence(
    [
      'HELIVANTA_SIGNUP_RECOVERY {"case":"used_password_link","kind":"phase","phase":"started"}',
      'HELIVANTA_SIGNUP_RECOVERY {"case":"used_password_link","kind":"phase","phase":"completed","code":"PRIVATE"}',
    ].join("\n"),
  );
  assert.deepEqual(report.signupRecovery, [
    {
      case: "used_password_link",
      sourceMatch: null,
      phases: ["started"],
      responses: [],
      views: [],
    },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("provisioner interruption publishes phases without container or private receipt fields", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = summarizeEvidence(
    [
      'HELIVANTA_SIGNUP_RECOVERY {"case":"provisioner_pause","kind":"phase","phase":"provisioner_paused"}',
      'HELIVANTA_SIGNUP_RECOVERY {"case":"provisioner_pause","kind":"phase","phase":"provisioner_restored"}',
      'HELIVANTA_SIGNUP_RECOVERY {"case":"provisioner_pause","kind":"phase","phase":"completed","receipt":"PRIVATE"}',
    ].join("\n"),
  );
  assert.deepEqual(report.signupRecovery, [
    {
      case: "provisioner_pause",
      sourceMatch: null,
      phases: ["provisioner_paused", "provisioner_restored"],
      responses: [],
      views: [],
    },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("private identity lookup logs project only operation and bounded failure categories", async () => {
  const { publicProcessDiagnostics } = await import("./retail-bootstrap-diagnostics.mjs");
  const report = publicProcessDiagnostics(`PRIVATE email body token
identity owner /internal/v1/customer-signups/login-targets: status 401: unavailable
identity owner /internal/v1/customer-signups/identity-projection: status 500: unavailable
identity owner /internal/v1/customer-signups/login-targets: response off contract: unavailable
identity owner /internal/v1/customer-signups/login-target: workload credential unreadable: unavailable
identity owner /internal/v1/customer-signups/login-targets: transport: PRIVATE network address
identity owner /internal/v1/customer-signups/PRIVATE: status 403: unavailable
identity owner /internal/v1/customer-signups/login-targets: status 999: PRIVATE
`);
  assert.deepEqual(report.identityLookups, [
    { operation: "identity_projection", failures: ["http_500"] },
    { operation: "login_target", failures: ["credential"] },
    { operation: "login_targets", failures: ["contract", "http_401", "transport"] },
  ]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
  assert.equal(
    Object.hasOwn(publicProcessDiagnostics("PRIVATE unknown failure"), "identityLookups"),
    false,
  );
});

test("native password failures publish fixed operation and cause categories without private error values", () => {
  const log = [
    {
      msg: "login: zitadel unavailable",
      stage: "password",
      err: "POST /v2/sessions: status 503 id=PRIVATE-ID: PRIVATE response",
    },
    {
      msg: "login: zitadel unavailable",
      stage: "password",
      err: "identity owner /internal/v1/customer-signups/login-targets: status 403: PRIVATE email",
    },
    {
      msg: "login: zitadel unavailable",
      stage: "password",
      err: "GET /v2/sessions/PRIVATE-ID: loginclient unavailable: context deadline exceeded",
    },
    { msg: "login: zitadel unavailable", stage: "password", err: "PRIVATE unknown cause" },
    {
      msg: "login: zitadel unavailable",
      stage: "PRIVATE",
      err: "POST /v2/sessions: status 503: PRIVATE",
    },
  ]
    .map(JSON.stringify)
    .join("\n");
  const result = publicProcessDiagnostics(log);
  assert.deepEqual(result.nativeLoginFailures, [
    { stage: "password", operation: "native_password_session", failures: ["http_503"] },
    { stage: "password", operation: "identity_targets", failures: ["http_403"] },
    { stage: "password", operation: "native_session_read", failures: ["deadline"] },
    { stage: "password", operation: "unclassified", failures: ["unclassified"] },
  ]);
  assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
});

test("password-endpoint diagnostics include bounded continuation stages", () => {
  const log = [
    "complete",
    "challenge_security_key",
    "register_totp",
    "register_security_key",
    "security_key_continuation",
  ]
    .map((stage) =>
      JSON.stringify({
        msg: "login: zitadel unavailable",
        stage,
        err: "GET /v2/sessions/PRIVATE-ID: status 503 PRIVATE token",
      }),
    )
    .join("\n");
  const result = publicProcessDiagnostics(log);
  assert.deepEqual(
    result.nativeLoginFailures,
    [
      "complete",
      "challenge_security_key",
      "register_totp",
      "register_security_key",
      "security_key_continuation",
    ].map((stage) => ({ stage, operation: "native_session_read", failures: ["http_503"] })),
  );
  assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
});
test("identity projection diagnostics retain only the broker's fixed failure boundary", () => {
  const log = [
    {
      msg: "identity owner read unavailable",
      purpose: "status",
      stage: "projection",
      subject: "PRIVATE subject",
      body: "PRIVATE response",
    },
    {
      msg: "identity owner read unavailable",
      purpose: "status",
      stage: "status",
      status: 403,
      token: "PRIVATE token",
    },
    {
      msg: "identity owner read unavailable",
      purpose: "profile",
      stage: "transport",
      deadline: true,
      cancelled: false,
    },
    { msg: "identity owner read unavailable", purpose: "PRIVATE", stage: "projection" },
    { msg: "identity owner read unavailable", purpose: "status", stage: "PRIVATE" },
  ]
    .map(JSON.stringify)
    .join("\n");
  const result = publicProcessDiagnostics(log);
  assert.deepEqual(result.identityProjectionFailures, [
    { purpose: "status", stage: "projection", failures: ["contract"] },
    { purpose: "status", stage: "status", failures: ["http_403"] },
    { purpose: "profile", stage: "transport", failures: ["deadline"] },
  ]);
  assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
});
test("native alert diagnostics retain only fixed areas and codes with explicit capture availability", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const log = [
    {
      case: "used_email_link",
      kind: "alerts",
      available: true,
      truncated: false,
      alerts: [{ area: "form", code: "spent_setup_link" }],
    },
    { case: "used_password_link", kind: "alerts", available: false, truncated: false, alerts: [] },
    {
      case: "used_email_link",
      kind: "alerts",
      available: true,
      truncated: false,
      alerts: [{ area: "PRIVATE", code: "unclassified" }],
    },
    {
      case: "used_email_link",
      kind: "alerts",
      available: true,
      truncated: false,
      alerts: [{ area: "other", code: "PRIVATE" }],
    },
    {
      case: "used_email_link",
      kind: "alerts",
      available: true,
      truncated: false,
      alerts: [{ area: "other", code: "unclassified", text: "PRIVATE proof" }],
    },
  ]
    .map((event) => `HELIVANTA_SIGNUP_RECOVERY ${JSON.stringify(event)}`)
    .join("\n");
  const result = summarizeEvidence(log);
  assert.deepEqual(
    result.signupRecovery.map(({ case: name, alerts }) => ({ case: name, alerts })),
    [
      {
        case: "used_email_link",
        alerts: {
          available: true,
          truncated: false,
          items: [{ area: "form", code: "spent_setup_link" }],
        },
      },
      { case: "used_password_link", alerts: { available: false, truncated: false, items: [] } },
    ],
  );
  assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
});

test("case diagnostic files accept only the seven known native recovery cases", async () => {
  const { nativeDiagnosticReportName } = await import("./retail-bootstrap-diagnostics.mjs");
  assert.equal(nativeDiagnosticReportName(), "bootstrap-state.json");
  assert.equal(
    nativeDiagnosticReportName("email_proof_loss"),
    "bootstrap-state.email_proof_loss.json",
  );
  for (const value of ["PRIVATE", "../result", "signup_loss/other", ""]) {
    assert.throws(() => nativeDiagnosticReportName(value), /Unknown native recovery case/);
  }
});
test("case log windows accept only a current bounded UTC timestamp for a known case", async () => {
  const { nativeDiagnosticSince } = await import("./retail-bootstrap-diagnostics.mjs");
  const now = Date.parse("2026-12-07T05:00:00.000Z");
  assert.equal(
    nativeDiagnosticSince("email_proof_loss", "2026-12-07T04:55:00.000Z", now),
    "2026-12-07T04:55:00.000Z",
  );
  assert.equal(nativeDiagnosticSince(undefined, undefined, now), undefined);
  for (const [name, value] of [
    ["PRIVATE", "2026-12-07T04:55:00.000Z"],
    [undefined, "2026-12-07T04:55:00.000Z"],
    ["email_proof_loss", "PRIVATE"],
    ["email_proof_loss", "2026-12-07T05:00:00.001Z"],
    ["email_proof_loss", "2026-12-07T03:59:59.999Z"],
    ["email_proof_loss", "2026-12-07T04:55:00+00:00"],
  ]) {
    assert.throws(
      () => nativeDiagnosticSince(name, value, now),
      /Invalid native diagnostic window/,
    );
  }
});

test("preserve fixed failure codes and direct continuation checks without publishing private bodies", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const events = [
    {
      case: "email_proof_loss",
      kind: "response",
      stage: "login_password",
      method: "POST",
      status: 503,
      errorCode: "zitadel_unavailable",
    },
    {
      case: "used_email_link",
      kind: "response",
      stage: "continuation_request",
      method: "GET",
      status: 503,
      errorCode: "upstream_timeout",
    },
    {
      case: "used_email_link",
      kind: "response",
      stage: "continuation_request",
      method: "GET",
      status: 503,
      errorCode: "PRIVATE",
    },
    {
      case: "used_email_link",
      kind: "response",
      stage: "continuation_request",
      method: "GET",
      status: 503,
      errorCode: "internal_error",
      message: "PRIVATE",
    },
  ];
  const report = summarizeEvidence(
    events.map((event) => `HELIVANTA_SIGNUP_RECOVERY ${JSON.stringify(event)}`).join("\n"),
  );
  assert.deepEqual(
    report.signupRecovery?.map(({ case: name, responses }) => ({ case: name, responses })),
    [
      {
        case: "email_proof_loss",
        responses: [
          {
            stage: "login_password",
            method: "POST",
            status: 503,
            errorCode: "zitadel_unavailable",
          },
        ],
      },
      {
        case: "used_email_link",
        responses: [
          {
            stage: "continuation_request",
            method: "GET",
            status: 503,
            errorCode: "upstream_timeout",
          },
        ],
      },
    ],
  );
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("Global API diagnostics distinguish a platform owner response from connection failure using bounded fields only", () => {
  const entries = [
    {
      msg: "global API upstream response failed",
      product: "platform",
      status: 503,
      request_id: "PRIVATE",
    },
    { msg: "global API upstream response failed", product: "platform", status: 503 },
    {
      msg: "global API upstream failed",
      product: "platform",
      code: "upstream_timeout",
      err: "PRIVATE",
    },
    { msg: "global API upstream failed", product: "platform", code: "upstream_unavailable" },
    { msg: "global API upstream response failed", product: "PRIVATE", status: 503 },
    { msg: "global API upstream response failed", product: "platform", status: "PRIVATE" },
    { msg: "global API upstream failed", product: "platform", code: "PRIVATE" },
  ];
  const result = publicProcessDiagnostics(entries.map((entry) => JSON.stringify(entry)).join("\n"));
  assert.deepEqual(result.upstreamFailures, [
    { operation: "owner_response", failures: ["http_503"] },
    { operation: "owner_connection", failures: ["deadline", "transport"] },
  ]);
  assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
});

test("identity scope denials publish only the rejected fixed enrollment phase", () => {
  const log = [
    {
      msg: "account lookup denied",
      phase: "scope_organization_record",
      tenant: "PRIVATE",
      subject: "PRIVATE",
    },
    { msg: "account lookup denied", phase: "scope_organization_record", err: "PRIVATE duplicate" },
    { msg: "account lookup denied", phase: "scope_enrolments", err: "PRIVATE" },
    { msg: "account lookup denied", phase: "PRIVATE" },
    { msg: "account lookup unavailable", phase: "scope_product_record" },
    { msg: "PRIVATE", phase: "scope_current_identity" },
  ]
    .map(JSON.stringify)
    .join("\n");
  const report = publicProcessDiagnostics(log);
  assert.deepEqual(report.identityScopeDenials, ["scope_enrolments", "scope_organization_record"]);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
  assert.equal(
    Object.hasOwn(publicProcessDiagnostics("PRIVATE unavailable"), "identityScopeDenials"),
    false,
  );
});

test("used-link checkpoints distinguish owner continuation from unproved-browser refusal", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const phases = [
    "owner_continuation_verified",
    "spent_proof_response_refused",
    "spent_proof_alert_verified",
  ];
  const events = phases.map((phase) => ({ case: "used_email_link", kind: "phase", phase }));
  events.push({ case: "used_email_link", kind: "phase", phase: "PRIVATE proof" });
  const report = summarizeEvidence(
    events.map((event) => `HELIVANTA_SIGNUP_RECOVERY ${JSON.stringify(event)}`).join("\n"),
  );
  assert.deepEqual(report.signupRecovery?.[0]?.phases, phases);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("lost-proof scope checks retain fixed account and workspace checkpoints without identity values", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const phases = [
    "scope_check_started",
    "session_permissions_received",
    "session_tenant_verified",
    "session_subject_verified",
    "workspace_context_received",
    "workspace_kind_verified",
    "workspace_tenant_verified",
    "workspace_subject_verified",
  ];
  for (const name of ["email_proof_loss", "password_proof_loss"]) {
    const events = phases.map((phase) => ({ case: name, kind: "phase", phase }));
    events.push(
      { case: name, kind: "response", stage: "session_permissions", method: "GET", status: 200 },
      { case: name, kind: "response", stage: "workspace_context", method: "GET", status: 200 },
      { case: name, kind: "phase", phase: "PRIVATE tenant" },
      { case: name, kind: "phase", phase: "session_tenant_verified", tenant: "PRIVATE" },
      {
        case: name,
        kind: "response",
        stage: "workspace_context",
        method: "GET",
        status: 200,
        body: "PRIVATE",
      },
    );
    const report = summarizeEvidence(
      events.map((event) => `HELIVANTA_SIGNUP_RECOVERY ${JSON.stringify(event)}`).join("\n"),
    );
    assert.deepEqual(report.signupRecovery?.[0]?.phases, phases);
    assert.deepEqual(report.signupRecovery?.[0]?.responses, [
      { stage: "session_permissions", method: "GET", status: 200 },
      { stage: "workspace_context", method: "GET", status: 200 },
    ]);
    assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
  }
});

test("direct scope GET diagnostics preserve bounded refusal categories and reject poisoned context", async () => {
  const { summarizeEvidence } = await import("./retail-bootstrap-diagnostics.mjs");
  const responses = [
    { stage: "session_permissions", method: "GET", status: 401, errorCode: "unclassified" },
    { stage: "workspace_context", method: "GET", status: 503, errorCode: "upstream_timeout" },
  ];
  const events = [
    ...responses,
    { stage: "workspace_context", method: "POST", status: 503, errorCode: "upstream_timeout" },
    { stage: "workspace_context", method: "GET", status: 503, errorCode: "PRIVATE" },
    {
      stage: "session_permissions",
      method: "GET",
      status: 401,
      errorCode: "unclassified",
      subject: "PRIVATE",
    },
    { stage: "PRIVATE", method: "GET", status: 200 },
  ].map((row) => ({ case: "email_proof_loss", kind: "response", ...row }));
  const report = summarizeEvidence(
    events.map((event) => `HELIVANTA_SIGNUP_RECOVERY ${JSON.stringify(event)}`).join("\n"),
  );
  assert.deepEqual(report.signupRecovery?.[0]?.responses, responses);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});
