import assert from "node:assert/strict";
import { once } from "node:events";
import { createServer, request } from "node:http";
import { test } from "node:test";
import { createHmrUpgrade } from "./remote-qa.mjs";

test("development websocket relay only admits same-origin Next HMR upgrades", async (t) => {
  let calls = 0;
  const upstream = createServer();
  upstream.on("upgrade", (_, socket) => {
    calls++;
    socket.end(
      "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\nqa-hmr",
    );
  });
  upstream.listen(0, "127.0.0.1");
  await once(upstream, "listening");
  t.after(() => upstream.close());
  const edge = createServer();
  edge.on(
    "upgrade",
    createHmrUpgrade({ origin: "https://localhost:14301", port: upstream.address().port }),
  );
  edge.listen(0, "127.0.0.1");
  await once(edge, "listening");
  t.after(() => edge.close());
  const upgrade = (path, origin) =>
    new Promise((resolve, reject) => {
      const req = request({
        host: "127.0.0.1",
        port: edge.address().port,
        path,
        headers: { Connection: "Upgrade", Upgrade: "websocket", Origin: origin },
      });
      req.on("upgrade", (res, socket, head) => {
        socket.destroy();
        resolve({ status: res.statusCode, body: head.toString() });
      });
      req.on("response", (res) => {
        res.resume();
        resolve({ status: res.statusCode });
      });
      req.on("error", reject);
      req.end();
    });
  assert.equal((await upgrade("/_next/hmr?id=synthetic", "https://evil.test")).status, 403);
  assert.equal((await upgrade("/api/v1/pharmacy/outlets", "https://localhost:14301")).status, 403);
  assert.equal(calls, 0);
  assert.deepEqual(await upgrade("/_next/hmr?id=synthetic", "https://localhost:14301"), {
    status: 101,
    body: "qa-hmr",
  });
  assert.equal(calls, 1);
});
