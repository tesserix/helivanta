import test from "node:test";
import assert from "node:assert/strict";
import { nativeStaffRecipientLink } from "../../e2e/local-qa/support/native-staff-recipient-link.ts";

const fragment =
  "#invitation=0199e000-0000-7000-8000-000000000021&ticket=TEST-opaque-ticket&phase=email&code=TEST%2BCode%2F%3D%3D%23";
const production = `https://helivanta.app/staff/accept${fragment}`;
const local = `http://helivanta.localhost:4301/staff/accept${fragment}`;

test("route the trusted mail template to isolated UI without changing proof bytes", () => {
  const result = nativeStaffRecipientLink(`TEST invitation\n${production}\nTEST expiry`);
  assert.equal(result, local);
  assert.equal(new URL(result).hash, new URL(production).hash);
  assert.equal(nativeStaffRecipientLink(`TEST invitation\n${local}\n`), local);
});

test("reject foreign, credential-bearing, query and unrelated proof destinations", () => {
  for (const link of [
    `https://evil.invalid/staff/accept${fragment}`,
    `https://helivanta.app.evil.invalid/staff/accept${fragment}`,
    `https://helivanta.app@evil.invalid/staff/accept${fragment}`,
    `https://user:password@helivanta.app/staff/accept${fragment}`,
    `http://helivanta.app/staff/accept${fragment}`,
    `https://helivanta.app:444/staff/accept${fragment}`,
    `http://helivanta.localhost:4302/staff/accept${fragment}`,
    `https://helivanta.app/signup/verify${fragment}`,
    `https://helivanta.app/staff/accept/extra${fragment}`,
    `https://helivanta.app/staff/accept?redirect=other${fragment}`,
    "https://helivanta.app/staff/accept",
    "/staff/accept" + fragment,
  ])
    assert.equal(nativeStaffRecipientLink(link), undefined);
});

test("ignore malformed or absent bounded mail text without exposing it", () => {
  for (const body of [
    undefined,
    null,
    {},
    "",
    "PRIVATE ".repeat(10000),
    "https://[invalid/staff/accept#PRIVATE",
  ]) {
    assert.equal(nativeStaffRecipientLink(body), undefined);
  }
  assert.equal(nativeStaffRecipientLink(`https://[invalid/\n${production}`), local);
});

test("select only the invitation admitted by this delivery, even among older messages", () => {
  const expected = "0199e000-0000-7000-8000-000000000099";
  const current = production.replace("0199e000-0000-7000-8000-000000000021", expected);
  assert.equal(nativeStaffRecipientLink(production, expected), undefined);
  assert.equal(
    nativeStaffRecipientLink(`${production}\n${current}`, expected),
    current.replace("https://helivanta.app", "http://helivanta.localhost:4301"),
  );
  assert.equal(nativeStaffRecipientLink(production, ""), undefined);
  assert.equal(nativeStaffRecipientLink(production, "PRIVATE"), undefined);
});
