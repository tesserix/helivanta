import assert from "node:assert/strict";
import { test } from "node:test";
import { createServer } from "node:http";
import { once } from "node:events";
import { createApiGuard, qaConfig } from "./remote-qa.mjs";

test("remote write mode requires a QA tenant pin", () => {
  assert.throws(
    () =>
      qaConfig({
        QA_KUBE_CONTEXT: "synthetic",
        QA_ZITADEL_CLIENT_ID: "synthetic",
        QA_TLS_CERT: "cert",
        QA_TLS_KEY: "key",
        QA_ACCESS: "write",
      }),
    /QA_TENANT_ID/,
  );
});

test("write guard rejects other tenants before forwarding, including forged scope headers", async (t) => {
  const tenant = "11111111-1111-4111-8111-111111111111";
  let calls = 0;
  const upstream = createServer((_, res) => {
    calls++;
    res.end("ok");
  });
  upstream.listen(0, "127.0.0.1");
  await once(upstream, "listening");
  t.after(() => upstream.close());
  const guard = createServer(
    createApiGuard({
      access: "write",
      tenant,
      origin: "https://localhost:14301",
      upstream: `http://127.0.0.1:${upstream.address().port}`,
    }),
  );
  guard.listen(0, "127.0.0.1");
  await once(guard, "listening");
  t.after(() => guard.close());
  const token = (id) =>
    `header.${Buffer.from(JSON.stringify({ tenant_id: id })).toString("base64url")}.synthetic-signature`;
  const url = `http://127.0.0.1:${guard.address().port}/v1/pharmacy/outlets`;
  let response = await fetch(url, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token("22222222-2222-4222-8222-222222222222")}`,
      "X-Helivanta-Expected-Tenant": tenant,
    },
  });
  assert.equal(response.status, 403);
  assert.equal(calls, 0);
  response = await fetch(url, {
    method: "POST",
    headers: { Authorization: `Bearer ${token(tenant)}` },
  });
  assert.equal(response.status, 200);
  assert.equal(calls, 1);
  // This filter only narrows requests; the real API still verifies JWT signatures.
});
