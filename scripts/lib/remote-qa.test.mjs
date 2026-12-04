import assert from "node:assert/strict";
import { test } from "node:test";
import { createServer } from "node:http";
import { once } from "node:events";
import { qaConfig, requestAllowed, createApiGuard, oidcUpdate } from "./remote-qa.mjs";

const env = {
  QA_KUBE_CONTEXT: "test-context",
  QA_ZITADEL_CLIENT_ID: "synthetic-client",
  QA_TLS_CERT: "/synthetic/cert.pem",
  QA_TLS_KEY: "/synthetic/key.pem",
};

test("defaults to remote UI and read-only, requiring explicit cluster and identity", () => {
  const cfg = qaConfig(env);
  assert.equal(cfg.mode, "ui");
  assert.equal(cfg.access, "readonly");
  assert.equal(cfg.origin, "https://localhost:14301");
  assert.throws(() => qaConfig({ ...env, QA_KUBE_CONTEXT: "" }), /QA_KUBE_CONTEXT/);
  assert.throws(() => qaConfig({ ...env, QA_ACCESS: "typo" }), /QA_ACCESS/);
  assert.throws(() => qaConfig({ ...env, QA_ORIGIN: "https://example.com" }), /localhost/);
});

test("hybrid selects only known owners and requires explicit local Global API destinations", () => {
  assert.throws(() => qaConfig({ ...env, QA_MODE: "hybrid" }), /QA_LOCAL_OWNERS/);
  const cfg = qaConfig({
    ...env,
    QA_MODE: "hybrid",
    QA_LOCAL_OWNERS: '{"pharmacy":"http://127.0.0.1:18081"}',
  });
  assert.equal(cfg.upstreams.pharmacy, "http://127.0.0.1:18081");
  assert.equal(cfg.upstreams.platform, "http://127.0.0.1:14311");
  for (const raw of [
    '{"unknown":"http://127.0.0.1:9"}',
    '{"pharmacy":"http://external.test"}',
    '{"pharmacy":"http://user:secret@localhost:9"}',
  ]) {
    assert.throws(() => qaConfig({ ...env, QA_MODE: "hybrid", QA_LOCAL_OWNERS: raw }));
  }
});

test("read-only admits session operations but blocks business writes and arbitrary auth commands", () => {
  for (const path of [
    "/v1/auth/accounts",
    "/v1/auth/accounts/verify",
    "/v1/auth/login",
    "/v1/auth/renew",
    "/v1/iam/me/sign-out",
    "/v1/iam/me/tenant",
  ]) {
    assert.equal(requestAllowed("readonly", "POST", path), true, path);
  }
  for (const path of [
    "/v1/pharmacy/outlets",
    "/v1/auth/signup",
    "/v1/auth/login/enroll",
    "/v1/iam/subjects/a/revoke",
  ]) {
    assert.equal(requestAllowed("readonly", "POST", path), false, path);
  }
  assert.equal(requestAllowed("readonly", "GET", "/v1/pharmacy/outlets"), true);
  assert.equal(requestAllowed("readonly", "POST", "/v1/auth/login/../signup"), false);
  assert.equal(requestAllowed("write", "DELETE", "/v1/pharmacy/outlets/a"), true);
  assert.equal(requestAllowed("write", "CONNECT", "/v1/pharmacy/outlets"), false);
});

test("OIDC redirect additions preserve the complete existing writable configuration", () => {
  const original = {
    clientId: "public-id",
    redirectUris: ["https://helivanta.app/api/auth/callback"],
    postLogoutRedirectUris: ["https://helivanta.app/login"],
    authMethodType: "OIDC_AUTH_METHOD_TYPE_NONE",
    loginVersion: { loginV2: { baseUri: "https://helivanta.app/login" } },
    grantTypes: ["OIDC_GRANT_TYPE_AUTHORIZATION_CODE"],
    clockSkew: "5s",
  };
  const updated = oidcUpdate(original, "https://localhost:14301");
  assert.equal(updated.clientId, undefined);
  assert.deepEqual(updated.loginVersion, original.loginVersion);
  assert.equal(updated.clockSkew, "5s");
  assert.deepEqual(updated.redirectUris, [
    ...original.redirectUris,
    "https://localhost:14301/api/v1/auth/oidc/callback",
  ]);
  assert.deepEqual(oidcUpdate(updated, "https://localhost:14301"), updated);
  assert.equal(original.redirectUris.length, 1);
});

test("API guard blocks before contacting upstream and preserves real upstream cookies/errors", async (t) => {
  let calls = 0;
  let seen;
  const upstream = createServer((req, res) => {
    calls++;
    seen = {
      origin: req.headers.origin,
      cookie: req.headers.cookie,
      forged: req.headers["x-tenant-id"],
    };
    res.writeHead(409, {
      "Set-Cookie": "helivanta_session=synthetic; Secure; HttpOnly; Path=/",
      "Content-Type": "application/json",
    });
    res.end('{"error":"conflict"}');
  });
  upstream.listen(0, "127.0.0.1");
  await once(upstream, "listening");
  t.after(() => upstream.close());
  const guard = createServer(
    createApiGuard({
      access: "readonly",
      origin: "https://localhost:14301",
      upstream: `http://127.0.0.1:${upstream.address().port}`,
      remoteOrigin: "https://helivanta.app",
    }),
  );
  guard.listen(0, "127.0.0.1");
  await once(guard, "listening");
  t.after(() => guard.close());
  const base = `http://127.0.0.1:${guard.address().port}`;
  let result = await fetch(`${base}/v1/pharmacy/outlets`, { method: "POST" });
  assert.equal(result.status, 403);
  assert.equal(calls, 0);
  result = await fetch(`${base}/v1/auth/login`, {
    method: "POST",
    headers: { Origin: "https://evil.test" },
  });
  assert.equal(result.status, 403);
  assert.equal(calls, 0);
  result = await fetch(`${base}/v1/auth/login`, {
    method: "POST",
    headers: {
      Origin: "https://localhost:14301",
      Cookie: "helivanta_session=synthetic",
      "X-Tenant-ID": "forged",
    },
  });
  assert.equal(result.status, 409);
  assert.match(result.headers.get("set-cookie"), /Secure; HttpOnly/);
  assert.deepEqual(await result.json(), { error: "conflict" });
  assert.equal(calls, 1);
  assert.deepEqual(seen, {
    origin: "https://helivanta.app",
    cookie: "helivanta_session=synthetic",
    forged: undefined,
  });
});
