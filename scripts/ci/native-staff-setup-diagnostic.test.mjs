import test from "node:test";
import assert from "node:assert/strict";
import {
  nativeStaffLinkShape,
  nativeStaffStatus,
  sanitizeNativeStaffDiagnostic,
} from "../../e2e/local-qa/support/native-staff-setup-diagnostic.ts";

const id = "0199e000-0000-7000-8000-000000000021";
const ticket = "a".repeat(43);
const link = `http://helivanta.localhost:4301/staff/accept#invitation=${id}&ticket=${ticket}&phase=email&code=TEST%2BCode`;

test("diagnose only link shape and approved status values", () => {
  assert.deepEqual(nativeStaffLinkShape(link), {
    phase: "email",
    fields: true,
    invitation: true,
    ticket: true,
    code: true,
  });
  assert.deepEqual(
    nativeStaffStatus(200, { state: "email_action_required", ticket: "PRIVATE", code: "PRIVATE" }),
    { status: 200, state: "email_action_required" },
  );
  assert.deepEqual(nativeStaffStatus(503, { state: "PRIVATE", message: "PRIVATE" }), {
    status: 503,
    state: "unknown",
  });
  const report = sanitizeNativeStaffDiagnostic({
    link: nativeStaffLinkShape(link),
    response: nativeStaffStatus(503, { state: "unavailable" }),
    private: "PRIVATE",
  });
  assert.equal(JSON.stringify(report).includes(ticket), false);
  assert.equal(JSON.stringify(report).includes(id), false);
  assert.equal(JSON.stringify(report).includes("PRIVATE"), false);
});

test("distinguish rejected shapes without exporting original values", () => {
  for (const [part, replacement, field] of [
    ["phase=email", "phase=PRIVATE", "phase"],
    ["code=TEST%2BCode", "code=" + "x".repeat(21), "code"],
    ["ticket=" + ticket, "ticket=PRIVATE", "ticket"],
    ["invitation=" + id, "invitation=PRIVATE", "invitation"],
    ["&ticket=", "&amp;ticket=", "fields"],
  ]) {
    const result = nativeStaffLinkShape(link.replace(part, replacement));
    assert.equal(result[field], field === "phase" ? "unknown" : false);
    assert.equal(JSON.stringify(result).includes("PRIVATE"), false);
  }
  assert.equal(nativeStaffLinkShape("PRIVATE").fields, false);
  assert.deepEqual(
    sanitizeNativeStaffDiagnostic({
      link: { phase: "PRIVATE", fields: "PRIVATE" },
      response: { status: 123456789, state: "PRIVATE" },
    }),
    {
      link: { phase: "unknown", fields: false, invitation: false, ticket: false, code: false },
      response: { status: null, state: "unknown" },
    },
  );
});
