import assert from "node:assert/strict";
import test from "node:test";
import {
  bootstrapFailureFacts,
  parseBootstrapFailure,
  bootstrapFailurePrefix,
} from "./zitadel-bootstrap-diagnostic.mjs";

test("bootstrap failure retains its operation and bounded nested causes without private text", () => {
  const cause = new AggregateError(
    [
      { name: "Error", code: "ECONNREFUSED", message: "PRIVATE-PASSWORD" },
      { name: "PRIVATE-NAME", code: "PRIVATE-CODE" },
    ],
    "PRIVATE-URL",
  );
  const error = new TypeError("PRIVATE-TOKEN", { cause });
  error.status = 503;
  cause.cause = error;
  const facts = bootstrapFailureFacts("find_project", error);
  assert.equal(facts.operation, "find_project");
  assert.deepEqual(facts.errorCodes, ["ECONNREFUSED"]);
  assert.deepEqual(facts.httpStatuses, [503]);
  assert.ok(facts.errorNames.includes("AggregateError"));
  assert.ok(facts.errorNames.includes("TypeError"));
  assert.equal(JSON.stringify(facts).includes("PRIVATE-"), false);
  assert.deepEqual(parseBootstrapFailure(bootstrapFailurePrefix + JSON.stringify(facts)), facts);
});
test("bootstrap diagnostics refuse malformed or expanded public facts", () => {
  assert.equal(parseBootstrapFailure(null), null);
  const facts = bootstrapFailureFacts("read_machine_pat", { name: "Error", code: "ENOENT" });
  for (const altered of [
    { ...facts, token: "PRIVATE-TOKEN" },
    { ...facts, operation: "PRIVATE-PATH" },
    { ...facts, errorNames: ["PRIVATE-NAME"] },
    { ...facts, errorCodes: ["PRIVATE-CODE"] },
    { ...facts, httpStatuses: [200] },
    { ...facts, errorCodes: Array(9).fill("ENOENT") },
  ])
    assert.equal(parseBootstrapFailure(bootstrapFailurePrefix + JSON.stringify(altered)), null);
  assert.equal(parseBootstrapFailure(bootstrapFailurePrefix + "not-json"), null);
  assert.equal(parseBootstrapFailure(bootstrapFailurePrefix + "x".repeat(5000)), null);
  assert.equal(bootstrapFailureFacts("PRIVATE-PATH", null).operation, "unknown");
});

test("seed operations and known database codes remain bounded without private row contents", () => {
  const facts = bootstrapFailureFacts("seed_membership", {
    name: "Error",
    code: "23514",
    message: "PRIVATE-ROW",
    detail: "PRIVATE-CONTACT",
  });
  assert.equal(facts.operation, "seed_membership");
  assert.deepEqual(facts.errorCodes, ["23514"]);
  assert.deepEqual(parseBootstrapFailure(bootstrapFailurePrefix + JSON.stringify(facts)), facts);
  assert.equal(JSON.stringify(facts).includes("PRIVATE"), false);
});
