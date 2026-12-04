import assert from "node:assert/strict";
import { createServer } from "node:http";
import { once } from "node:events";
import { spawn } from "node:child_process";
import { test } from "node:test";

const script = new URL("./zitadel-login-health.mjs", import.meta.url).pathname;
async function probe(url) {
  const child = spawn(process.execPath, [script, url], { stdio: "ignore" });
  const [code] = await once(child, "exit");
  return code;
}

test("login readiness fails on unavailable and redirecting dependencies", async (t) => {
  let status = 503;
  const server = createServer((_req, res) => {
    res.writeHead(status, status === 302 ? { Location: "/sign-in" } : {});
    res.end("synthetic readiness");
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => new Promise((done) => server.close(done)));
  const url = `http://127.0.0.1:${server.address().port}/ui/v2/login/ready`;
  assert.equal(await probe(url), 1);
  status = 302;
  assert.equal(await probe(url), 1);
  status = 200;
  assert.equal(await probe(url), 0);
});

test("login readiness fails when the dependency cannot be reached", async () => {
  const server = createServer();
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const port = server.address().port;
  await new Promise((done) => server.close(done));
  assert.equal(await probe(`http://127.0.0.1:${port}/ui/v2/login/ready`), 1);
});

test("login readiness times out instead of hanging startup", async (t) => {
  const server = createServer(() => {});
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => new Promise((done) => server.close(done)));
  assert.equal(await probe(`http://127.0.0.1:${server.address().port}/ui/v2/login/ready`), 1);
});
