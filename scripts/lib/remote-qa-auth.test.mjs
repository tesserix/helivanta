import assert from "node:assert/strict";
import { once } from "node:events";
import { createServer } from "node:http";
import { test } from "node:test";
import { createApiGuard, createAuthorizationHandoff } from "./remote-qa.mjs";

const cfg = {
  origin: "https://localhost:14301",
  remoteOrigin: "https://helivanta.app",
  issuer: "https://auth.tesserix.app",
  clientId: "synthetic-client",
  access: "readonly",
};
const params = (redirect = `${cfg.remoteOrigin}/api/v1/auth/oidc/callback`) =>
  new URLSearchParams({
    client_id: cfg.clientId,
    redirect_uri: redirect,
    response_type: "code",
    code_challenge_method: "S256",
    code_challenge: "a".repeat(43),
    state: "synthetic-state",
  });
async function serve(t, server) {
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => server.close());
  return `http://127.0.0.1:${server.address().port}`;
}

test("old browser authorization URLs without nonce restart through the current server flow", async (t) => {
  const edge = await serve(t, createServer(createAuthorizationHandoff(cfg)));
  const response = await fetch(
    `${edge}/__qa/authorize?${params(`${cfg.origin}/api/auth/callback`)}`,
    { redirect: "manual" },
  );
  assert.equal(response.status, 303);
  assert.equal(response.headers.get("location"), `${cfg.origin}/login?again=1`);
});

test("server-issued state, PKCE and optional nonce pass unchanged to the real issuer boundary", async (t) => {
  let seen;
  const issuer = await serve(
    t,
    createServer((req, res) => {
      seen = new URL(req.url, "http://test").searchParams;
      res.writeHead(302, { Location: `${cfg.remoteOrigin}/login?authRequest=synthetic-request` });
      res.end();
    }),
  );
  const edge = await serve(t, createServer(createAuthorizationHandoff({ ...cfg, issuer })));
  const request = params();
  let response = await fetch(`${edge}/__qa/authorize?${request}`, { redirect: "manual" });
  assert.equal(response.status, 302);
  assert.equal(
    response.headers.get("location"),
    `${cfg.origin}/login?authRequest=synthetic-request`,
  );
  assert.equal(seen.get("state"), request.get("state"));
  assert.equal(seen.get("redirect_uri"), request.get("redirect_uri"));
  assert.equal(seen.get("code_challenge"), request.get("code_challenge"));
  assert.equal(seen.has("nonce"), false);
  request.set("nonce", "synthetic-nonce");
  response = await fetch(`${edge}/__qa/authorize?${request}`, { redirect: "manual" });
  assert.equal(response.status, 302);
  assert.equal(seen.get("nonce"), "synthetic-nonce");
  for (const [key, value] of [
    ["client_id", "foreign"],
    ["redirect_uri", "https://evil.test/callback"],
    ["code_challenge_method", "plain"],
    ["state", ""],
  ]) {
    const invalid = params();
    invalid.set(key, value);
    assert.equal(
      (await fetch(`${edge}/__qa/authorize?${invalid}`, { redirect: "manual" })).status,
      400,
    );
  }
  const duplicate = params();
  duplicate.append("redirect_uri", "https://evil.test/callback");
  assert.equal(
    (await fetch(`${edge}/__qa/authorize?${duplicate}`, { redirect: "manual" })).status,
    400,
  );
});

test("remote BFF start and callback retain HttpOnly cookies and return every auth navigation locally", async (t) => {
  let callbackCookie;
  const upstream = await serve(
    t,
    createServer((req, res) => {
      if (req.url.startsWith("/v1/auth/oidc/start")) {
        res.writeHead(302, {
          Location: `${cfg.issuer}/oauth/v2/authorize?${params()}`,
          "Set-Cookie":
            "helivanta_oidc=synthetic-sealed; Secure; HttpOnly; SameSite=Lax; Path=/api/v1/auth/oidc",
        });
        res.end();
      } else if (req.url === "/v1/auth/login/password") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(
          JSON.stringify({
            callback_url: `${cfg.remoteOrigin}/api/v1/auth/oidc/callback?code=synthetic-code&state=synthetic-state`,
          }),
        );
      } else {
        callbackCookie = req.headers.cookie;
        res.writeHead(302, {
          Location: `${cfg.remoteOrigin}/dashboard`,
          "Set-Cookie": "helivanta_session=synthetic-session; Secure; HttpOnly; Path=/",
        });
        res.end();
      }
    }),
  );
  const guard = await serve(t, createServer(createApiGuard({ ...cfg, upstream })));
  let response = await fetch(`${guard}/v1/auth/oidc/start?purpose=email-login`, {
    redirect: "manual",
  });
  const target = new URL(response.headers.get("location"));
  assert.equal(target.origin, cfg.origin);
  assert.equal(target.pathname, "/__qa/authorize");
  assert.equal(
    target.searchParams.get("redirect_uri"),
    `${cfg.remoteOrigin}/api/v1/auth/oidc/callback`,
  );
  assert.match(
    response.headers.get("set-cookie"),
    /HttpOnly; SameSite=Lax; Path=\/api\/v1\/auth\/oidc/,
  );
  response = await fetch(`${guard}/v1/auth/login/password`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Origin: cfg.origin },
    body: "{}",
  });
  assert.equal(
    (await response.json()).callback_url,
    `${cfg.origin}/api/v1/auth/oidc/callback?code=synthetic-code&state=synthetic-state`,
  );
  response = await fetch(
    `${guard}/v1/auth/oidc/callback?code=synthetic-code&state=synthetic-state`,
    { headers: { Cookie: "helivanta_oidc=synthetic-sealed" }, redirect: "manual" },
  );
  assert.equal(callbackCookie, "helivanta_oidc=synthetic-sealed");
  assert.equal(response.headers.get("location"), `${cfg.origin}/dashboard`);
  assert.match(response.headers.get("set-cookie"), /helivanta_session=.*Secure; HttpOnly/);
});
