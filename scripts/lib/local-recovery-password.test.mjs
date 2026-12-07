import assert from "node:assert/strict";
import { test } from "node:test";
import { verifyRecoveryFixturePassword } from "./local-recovery-password.mjs";

const options = {
  enabled: true,
  environment: "dev",
  issuer: "http://auth.tesserix.localhost:20080",
  email: "e2e-password-recovery-native-admin@helivanta.dev",
  subject: "1234",
  tenantId: "11111111-1111-1111-1111-111111111111",
  pat: "fixture",
  password: "fixture",
};
const invalid = new Error("HTTP 400 Password is invalid (COMMAND-3M0fs)");
const proof = (owner = options.tenantId, email = options.email) => ({
  ok: true,
  json: async () => ({
    user: {
      userId: options.subject,
      username: email,
      state: "USER_STATE_ACTIVE",
      details: { resourceOwner: `helivanta-${owner}` },
      human: { email: { email } },
    },
  }),
});

test("only the explicitly enabled local recovery fixture can restore its password", async () => {
  let checks = 0;
  const calls = [];
  await verifyRecoveryFixturePassword({
    ...options,
    verify: async () => {
      if (++checks === 1) throw invalid;
    },
    fetcher: async (url, init) => {
      calls.push([url, init]);
      return calls.length === 1 ? proof() : { ok: true };
    },
  });
  assert.equal(checks, 2);
  assert.equal(calls[1][1].method, "POST");
  assert.deepEqual(JSON.parse(calls[1][1].body), {
    newPassword: { password: "fixture", changeRequired: false },
  });
  for (const override of [
    { enabled: false },
    { environment: "prod" },
    { issuer: "https://auth.example.com" },
    { email: "test@helivanta.dev" },
    { subject: "../users" },
    { tenantId: "other" },
  ]) {
    await assert.rejects(
      verifyRecoveryFixturePassword({
        ...options,
        ...override,
        verify: async () => {
          throw invalid;
        },
        fetcher: async () => assert.fail("must not mutate"),
      }),
      /COMMAND-3M0fs/,
    );
  }
});

test("valid passwords and dependency failures do not trigger resets; owner mismatch fails closed", async () => {
  await verifyRecoveryFixturePassword({
    ...options,
    verify: async () => {},
    fetcher: async () => assert.fail(),
  });
  await assert.rejects(
    verifyRecoveryFixturePassword({
      ...options,
      verify: async () => {
        throw new Error("HTTP 503");
      },
      fetcher: async () => assert.fail(),
    }),
    /503/,
  );
  for (const response of [proof("other"), proof(options.tenantId, "other@helivanta.dev")]) {
    let calls = 0;
    await assert.rejects(
      verifyRecoveryFixturePassword({
        ...options,
        verify: async () => {
          throw invalid;
        },
        fetcher: async () => {
          assert.equal(++calls, 1);
          return response;
        },
      }),
      /ownership/,
    );
  }
});
