import assert from "node:assert/strict";
import { test } from "node:test";
import { passwordOnlyQAPolicy } from "./remote-qa.mjs";

test("password-only policy is restricted to the dedicated QA organization", () => {
  const current = {
    allowUsernamePassword: true,
    forceMfa: true,
    forceMfaLocalOnly: true,
    passwordCheckLifetime: "3600s",
    ignoreUnknownUsernames: true,
    details: { resourceOwner: "synthetic" },
    isDefault: true,
    secondFactors: ["SECOND_FACTOR_TYPE_OTP"],
  };
  const policy = passwordOnlyQAPolicy(
    { name: "Helivanta Local QA", id: "qa-org" },
    "qa-org",
    current,
    "https://localhost:14301",
  );
  assert.equal(policy.forceMfa, false);
  assert.equal(policy.forceMfaLocalOnly, false);
  assert.equal(policy.mfaInitSkipLifetime, "0s");
  assert.equal(policy.passwordCheckLifetime, "3600s");
  assert.equal(policy.ignoreUnknownUsernames, true);
  assert.equal(policy.defaultRedirectUri, "https://localhost:14301/login");
  assert.equal(policy.details, undefined);
  assert.equal(policy.secondFactors, undefined);
  assert.equal(current.forceMfa, true);
  for (const org of [
    { name: "TESSERIX", id: "qa-org" },
    { name: "Helivanta Local QA", id: "other" },
  ]) {
    assert.throws(
      () => passwordOnlyQAPolicy(org, "qa-org", current, "https://localhost:14301"),
      /dedicated QA organization/,
    );
  }
});
