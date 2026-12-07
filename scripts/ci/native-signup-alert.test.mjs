import assert from "node:assert/strict";
import test from "node:test";
import { nativeSignupAlertCode } from "../../e2e/local-qa/support/native-signup-alert.ts";

test("classify only fixed auth alert messages without retaining their original text", () => {
  assert.equal(
    nativeSignupAlertCode("This link has expired or was already used."),
    "spent_setup_link",
  );
  assert.equal(
    nativeSignupAlertCode("sign-in is temporarily unavailable; please try again"),
    "sign_in_unavailable",
  );
  assert.equal(
    nativeSignupAlertCode("this sign-in attempt has expired; start again"),
    "sign_in_expired",
  );
  assert.equal(nativeSignupAlertCode("   "), "empty");
  for (const value of [
    undefined,
    {},
    "PRIVATE contact and proof",
    "x".repeat(8193),
    "😀".repeat(2200),
  ]) {
    assert.equal(nativeSignupAlertCode(value), "unclassified");
  }
});
