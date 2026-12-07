import test from "node:test";
import assert from "node:assert/strict";
import { nativeSignupLink } from "../../e2e/local-qa/support/native-signup-link.ts";

const base = "http://helivanta.localhost:4301/signup/verify";
const owner = "owner-TEST-original";
const email = `${base}#phase=email&userId=${owner}&code=TEST%2Bproof`;
const password = `${base}#phase=password&userId=${owner}&code=TEST%2Fproof`;

test("select a phase and owner without rewriting opaque proof bytes", () => {
  assert.equal(nativeSignupLink(`TEST mail ${email}`, "email"), email);
  assert.equal(nativeSignupLink(`TEST mail ${email} ${password}`, "password", owner), password);
  assert.equal(nativeSignupLink(`${password} ${password}`, "password", owner), password);
  assert.equal(nativeSignupLink(password, "password"), undefined);
  assert.equal(nativeSignupLink(password, "password", "owner-TEST-foreign"), undefined);
  assert.equal(nativeSignupLink(email, "password", owner), undefined);
});

test("reject credentials, query redirects, wrong host, port, path and duplicate fields", () => {
  for (const value of [
    email.replace("http://", "https://"),
    email.replace("helivanta.localhost:4301", "helivanta.localhost:4302"),
    email.replace("helivanta.localhost", "foreign.invalid"),
    email.replace("http://", "http://user:password@"),
    email.replace("/verify#", "/verify?redirect=foreign#"),
    email.replace("/verify#", "/verify/extra#"),
    email + "&phase=password",
    email + "&userId=owner-TEST-foreign",
    email + "&code=TEST-other",
    email + "&redirect=foreign",
    email.replace("code=TEST%2Bproof", "code="),
  ])
    assert.equal(nativeSignupLink(value, "email", owner), undefined);
});

test("refuse ambiguous, malformed and unbounded delivery text", () => {
  for (const value of [
    undefined,
    null,
    {},
    "",
    "PRIVATE ".repeat(10000),
    email + " " + email.replace("TEST%2Bproof", "TEST-other"),
    email.replace("TEST%2Bproof", "x".repeat(21)),
  ])
    assert.equal(nativeSignupLink(value, "email", owner), undefined);
  assert.equal(nativeSignupLink(`https://[invalid/ ${email}`, "email", owner), email);
});
