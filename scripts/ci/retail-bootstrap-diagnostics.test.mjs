import assert from "node:assert/strict";
import test from "node:test";
import { publicContainerState, summarizeBootstrap } from "./retail-bootstrap-diagnostics.mjs";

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
