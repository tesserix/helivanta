import assert from "node:assert/strict";
import test from "node:test";
import { execFileSync } from "node:child_process";
import { mkdtempSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { recoveryDiagnostics } from "./recovery-owner-diagnostics.mjs";

test("identity projection failures keep their phase and timing without identity data", () => {
  const record = {
    msg: "identity projection unavailable",
    phase: "native_identity",
    elapsed_ms: 312,
    parent_deadline: false,
    parent_cancelled: true,
    subject: "private-user",
    tenant_id: "private-tenant",
    error: "private-provider-payload",
  };
  assert.deepEqual(recoveryDiagnostics(JSON.stringify(record)), [
    {
      component: "identity_projection",
      phase: "native_identity",
      elapsed_ms: 312,
      parent_deadline: false,
      parent_cancelled: true,
    },
  ]);
  for (const changes of [
    { phase: "private-phase" },
    { elapsed_ms: -1 },
    { parent_cancelled: "true" },
  ]) {
    assert.deepEqual(recoveryDiagnostics(JSON.stringify({ ...record, ...changes })), []);
  }
});

test("a flood from one component does not hide another component's lines", () => {
  const lookup = JSON.stringify({
    msg: "account lookup unavailable",
    phase: "scope_current_identity",
    elapsed_ms: 5,
    parent_deadline: false,
    parent_cancelled: true,
  });
  const projection = JSON.stringify({
    msg: "identity projection unavailable",
    phase: "native_credentials",
    elapsed_ms: 9,
    parent_deadline: false,
    parent_cancelled: false,
  });
  const results = recoveryDiagnostics([...Array(150).fill(lookup), projection].join("\n"));
  assert.equal(results.filter(({ component }) => component === "account_lookup").length, 100);
  assert.deepEqual(
    results
      .filter(({ component }) => component === "identity_projection")
      .map(({ phase }) => phase),
    ["native_credentials"],
  );
});

test("account scope failures retain bounded timing and cancellation without identity data", () => {
  const record = {
    msg: "account lookup unavailable",
    phase: "scope_current_identity",
    elapsed_ms: 751,
    parent_deadline: false,
    parent_cancelled: false,
    subject: "private-user",
    email: "private-email",
    error: "private-provider-payload",
  };
  assert.deepEqual(recoveryDiagnostics(JSON.stringify(record)), [
    {
      component: "account_lookup",
      phase: "scope_current_identity",
      elapsed_ms: 751,
      parent_deadline: false,
      parent_cancelled: false,
    },
  ]);
  for (const changes of [
    { phase: "private-phase" },
    { elapsed_ms: -1 },
    { elapsed_ms: 60_001 },
    { elapsed_ms: "751" },
    { elapsed_ms: 0.5 },
    { parent_deadline: "false" },
    { parent_cancelled: null },
  ]) {
    assert.deepEqual(recoveryDiagnostics(JSON.stringify({ ...record, ...changes })), []);
  }
  for (const elapsed_ms of [0, 60_000]) {
    const result = recoveryDiagnostics(JSON.stringify({ ...record, elapsed_ms }));
    assert.equal(result.length, 1);
    assert.equal(result[0].elapsed_ms, elapsed_ms);
  }
});

test("recovery diagnostics retain bounded stages and status without private fields", () => {
  const privateFields = {
    actor: "private-account",
    reason: "private-reason",
    token: "private-token",
    body: "private-provider-payload",
  };
  const log = [
    { msg: "Staff MFA target proof unavailable", stage: "member_proof", ...privateFields },
    { msg: "Staff MFA recovery preparation unavailable", stage: "target", ...privateFields },
    {
      msg: "request",
      method: "PUT",
      path: "/v1/orgs/:id/staff-mfa-recoveries/:commandId",
      status: 503,
      ...privateFields,
    },
  ]
    .map((record) => JSON.stringify(record))
    .join("\n");
  const result = recoveryDiagnostics(log);
  assert.deepEqual(result, [
    { component: "native_target", stage: "member_proof" },
    { component: "owner_prepare", stage: "target" },
    { component: "owner_http", method: "PUT", status: 503 },
  ]);
  for (const value of Object.values(privateFields))
    assert.equal(JSON.stringify(result).includes(value), false);
});

test("unknown, malformed and private-path records never reach diagnostics", () => {
  const records = [
    null,
    [],
    "private-payload",
    { msg: "Staff MFA target proof unavailable", stage: "private-stage" },
    { msg: "Staff MFA recovery preparation unavailable", stage: "private-stage" },
    { msg: "unknown", stage: "target" },
    {
      msg: "request",
      method: "PUT",
      path: "/v1/orgs/private-org/staff-mfa-recoveries/private-command",
      status: 503,
    },
    ...[99, 600, "503", 503.5].map((status) => ({
      msg: "request",
      method: "PUT",
      path: "/v1/orgs/:id/staff-mfa-recoveries/:commandId",
      status,
    })),
    {
      msg: "request",
      method: "GET",
      path: "/v1/orgs/:id/staff-mfa-recoveries/:commandId",
      status: 503,
    },
  ];
  assert.deepEqual(recoveryDiagnostics(`not json\n${records.map(JSON.stringify).join("\n")}`), []);
});

test("diagnostics bound input bytes, record bytes and output count", () => {
  const valid = JSON.stringify({ msg: "Staff MFA target proof unavailable", stage: "token" });
  assert.deepEqual(recoveryDiagnostics("x".repeat((8 << 20) + 1)), []);
  assert.deepEqual(
    recoveryDiagnostics(
      JSON.stringify({
        msg: "Staff MFA target proof unavailable",
        stage: "token",
        body: "x".repeat(16 << 10),
      }),
    ),
    [],
  );
  assert.equal(recoveryDiagnostics(Array(101).fill(valid).join("\n")).length, 100);
  assert.deepEqual(recoveryDiagnostics(null), []);
});

test("CLI emits only allowlisted diagnostics and fixed unreadable-input output", (t) => {
  const directory = mkdtempSync(join(tmpdir(), "recovery-diagnostics-"));
  t.after(() => rmSync(directory, { recursive: true, force: true }));
  const path = join(directory, "owner.log");
  const script = fileURLToPath(new URL("./recovery-owner-diagnostics.mjs", import.meta.url));
  const run = (input) => execFileSync(process.execPath, [script, input], { encoding: "utf8" });
  writeFileSync(
    path,
    JSON.stringify({
      msg: "Staff MFA target proof unavailable",
      stage: "token",
      secret: "private-value",
    }),
  );
  assert.equal(run(path), '{"component":"native_target","stage":"token"}\n');
  assert.equal(run(join(directory, "private-missing")), "Recovery owner diagnostics unavailable\n");
  assert.equal(run(directory), "Recovery owner diagnostics unavailable\n");
  writeFileSync(path, "private".repeat(1_200_000));
  assert.equal(run(path), "Recovery owner diagnostics unavailable\n");
});

test("recovery admission diagnostics expose only known native proof stages", () => {
  const records = [
    {
      msg: "Staff MFA recovery admission unavailable",
      stage: "session",
      subject: "private-user",
      nativeSessionId: "private-session",
    },
    {
      msg: "Staff MFA enrollment proof unavailable",
      stage: "decode",
      body: "private-provider-body",
    },
    { msg: "Staff MFA session proof unavailable", stage: "read", token: "private-token" },
    { msg: "Staff MFA factor removal unconfirmed", stage: "presence", subject: "private-user" },
    { msg: "Staff MFA recovery admission unavailable", stage: "private-stage" },
    { msg: "Staff MFA enrollment proof unavailable", stage: "private-stage" },
    { msg: "Staff MFA session proof unavailable", stage: "private-stage" },
    { msg: "Staff MFA factor removal unconfirmed", stage: "private-stage" },
  ];
  assert.deepEqual(recoveryDiagnostics(records.map(JSON.stringify).join("\n")), [
    { component: "owner_admission", stage: "session" },
    { component: "native_enrollment", stage: "decode" },
    { component: "native_session", stage: "read" },
    { component: "native_removal", stage: "presence" },
  ]);
});

test("fixture database failures retain only stage, safe cause, SQLSTATE and event time", () => {
  const record = {
    msg: "fixture database operation unavailable",
    time: "2026-12-06T00:00:00.123456789Z",
    stage: "acquire",
    cause: "postgres",
    sqlstate: "53300",
    sql: "PRIVATE-FIXTURE-PAYLOAD",
    arguments: ["PRIVATE-FIXTURE-PAYLOAD"],
    connection: "PRIVATE-FIXTURE-PAYLOAD",
    error: "PRIVATE-FIXTURE-PAYLOAD",
  };
  assert.deepEqual(recoveryDiagnostics(JSON.stringify(record)), [
    {
      component: "fixture_database",
      time: record.time,
      stage: "acquire",
      cause: "postgres",
      sqlstate: "53300",
    },
  ]);
  for (const changes of [
    { stage: "private-stage" },
    { cause: "private-cause" },
    { sqlstate: "PRIVATE-FIXTURE-PAYLOAD" },
    { time: "PRIVATE-FIXTURE-PAYLOAD" },
    { cause: "network", sqlstate: "53300" },
  ])
    assert.deepEqual(recoveryDiagnostics(JSON.stringify({ ...record, ...changes })), []);
  assert.deepEqual(
    recoveryDiagnostics(
      JSON.stringify({ ...record, stage: "query", cause: "retry_safe", sqlstate: "" }),
    ),
    [
      {
        component: "fixture_database",
        time: record.time,
        stage: "query",
        cause: "retry_safe",
        sqlstate: "",
      },
    ],
  );
});
