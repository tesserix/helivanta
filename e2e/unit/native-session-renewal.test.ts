import assert from "node:assert/strict";
import { test } from "node:test";
import { renewRecoveredNativeSession } from "../tests/support/native-session-renewal.ts";

function fixture(statuses: number[], code: unknown = "identity_unavailable", cookie = false) {
  const calls: { path: string; timeout: number }[] = [];
  const waits: number[] = [];
  let disposed = 0;
  return {
    calls,
    waits,
    get disposed() {
      return disposed;
    },
    request: {
      async post(path: string, options: { timeout: number }) {
        calls.push({ path, ...options });
        const status = statuses.shift();
        assert.notEqual(status, undefined, "unexpected extra renewal");
        return {
          status: () => status!,
          headers: (): Record<string, string> => (cookie ? { "set-cookie": "synthetic" } : {}),
          json: async () => ({ error: code }),
          dispose: async () => {
            disposed++;
          },
        };
      },
    },
    wait: async (delay: number) => {
      waits.push(delay);
    },
  };
}

test("recovered session renews immediately when current identity is available", async () => {
  const f = fixture([200]);
  await renewRecoveredNativeSession(f.request, f.wait);
  assert.deepEqual(f.calls, [{ path: "/api/v1/auth/renew", timeout: 10_000 }]);
  assert.equal(f.disposed, 1);
  assert.deepEqual(f.waits, []);
});

test("temporary identity refusal is followed by a fully verified renewal", async () => {
  const f = fixture([503, 503, 200]);
  await renewRecoveredNativeSession(f.request, f.wait);
  assert.equal(f.calls.length, 3);
  assert.equal(f.disposed, 3);
  assert.deepEqual(f.waits, [250, 500]);
});

for (const status of [401, 403, 404, 429, 500]) {
  test(`renewal status ${status} fails immediately without another attempt`, async () => {
    const f = fixture([status, 200]);
    await assert.rejects(renewRecoveredNativeSession(f.request, f.wait), /renewal status/);
    assert.equal(f.calls.length, 1);
    assert.equal(f.disposed, 1);
    assert.deepEqual(f.waits, []);
  });
}

test("an identity outage remains a failure after the bounded attempts", async () => {
  const f = fixture([503, 503, 503, 503, 200]);
  await assert.rejects(renewRecoveredNativeSession(f.request, f.wait), /remained unavailable/);
  assert.equal(f.calls.length, 4);
  assert.equal(f.disposed, 4);
  assert.deepEqual(f.waits, [250, 500, 1000]);
});

test("a refusal issuing a session cookie fails without retry", async () => {
  const f = fixture([503, 200], "identity_unavailable", true);
  await assert.rejects(renewRecoveredNativeSession(f.request, f.wait), /issued a cookie/);
  assert.equal(f.calls.length, 1);
  assert.equal(f.disposed, 1);
  assert.deepEqual(f.waits, []);
});

for (const code of ["authz_unavailable", "session_unavailable", null]) {
  test(`unexpected 503 reason ${code} fails without retry`, async () => {
    const f = fixture([503, 200], code);
    await assert.rejects(renewRecoveredNativeSession(f.request, f.wait), /unexpected failure/);
    assert.equal(f.calls.length, 1);
    assert.equal(f.disposed, 1);
    assert.deepEqual(f.waits, []);
  });
}

test("malformed identity failure is not retried or logged", async () => {
  const f = fixture([503, 200]);
  const request = {
    async post(path: string, options: { timeout: number }) {
      const response = await f.request.post(path, options);
      return {
        ...response,
        json: async () => {
          throw new Error("invalid JSON");
        },
      };
    },
  };
  await assert.rejects(renewRecoveredNativeSession(request, f.wait), /invalid JSON/);
  assert.equal(f.calls.length, 1);
  assert.equal(f.disposed, 1);
  assert.deepEqual(f.waits, []);
});

test("transport failure is not hidden by another renewal attempt", async () => {
  let calls = 0;
  const request = {
    async post(): Promise<never> {
      calls++;
      throw new Error("request timeout");
    },
  };
  await assert.rejects(renewRecoveredNativeSession(request), /request timeout/);
  assert.equal(calls, 1);
});
