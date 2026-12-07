import assert from "node:assert/strict";
import test from "node:test";
import { nativeSignupResponseCode } from "../../e2e/local-qa/support/native-signup-response.ts";

test("publish only fixed native or gateway error codes, never a response message", () => {
  for (const code of [
    "zitadel_unavailable",
    "upstream_unavailable",
    "upstream_timeout",
    "auth_request_invalid",
    "internal_error",
  ])
    assert.equal(
      nativeSignupResponseCode(
        JSON.stringify({ error: code, message: "PRIVATE token and contact" }),
      ),
      code,
    );
});
test("unrecognized, malformed or oversized response bodies remain unclassified", () => {
  for (const raw of [
    undefined,
    {},
    "PRIVATE",
    '{"error":"PRIVATE cause"}',
    '{"error":{"token":"PRIVATE"}}',
    "[]",
    JSON.stringify({ error: "zitadel_unavailable", message: "x".repeat(8192) }),
    JSON.stringify({ error: "zitadel_unavailable", message: "😀".repeat(2200) }),
  ])
    assert.equal(nativeSignupResponseCode(raw), "unclassified");
});
