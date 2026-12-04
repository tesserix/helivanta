import assert from "node:assert/strict";
import { test } from "node:test";
import { qaArguments } from "./remote-qa-cli.mjs";

test("remote command defaults to read-only even when the environment enables writes", () => {
  assert.deepEqual(qaArguments([]), { QA_ACCESS: "readonly" });
  assert.deepEqual(qaArguments(["--readonly"]), { QA_ACCESS: "readonly" });
});

test("remote writes require an explicit flag and a QA tenant", () => {
  const tenant = "11111111-1111-4111-8111-111111111111";
  assert.deepEqual(qaArguments(["--write", "--tenant", tenant]), {
    QA_ACCESS: "write",
    QA_TENANT_ID: tenant,
  });
  assert.throws(() => qaArguments(["--write"]), /--tenant/);
  assert.throws(() => qaArguments(["--write", "--tenant", "not-a-uuid"]), /UUID/);
  assert.throws(() => qaArguments(["--tenant", tenant]), /--write/);
});

test("rejects conflicting, repeated and unknown flags before starting processes", () => {
  for (const args of [
    ["--readonly", "--write"],
    ["--write", "--readonly"],
    ["--readonly", "--readonly"],
    ["--tenant"],
    ["--readonyl"],
    ["--check", "--check"],
  ])
    assert.throws(() => qaArguments(args));
  assert.deepEqual(qaArguments(["--check"]), { QA_ACCESS: "readonly" });
});
