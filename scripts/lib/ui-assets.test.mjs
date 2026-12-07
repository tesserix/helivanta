import assert from "node:assert/strict";
import { once } from "node:events";
import { createServer } from "node:http";
import { test } from "node:test";
import { verifyUiAssets } from "./ui-assets.mjs";

test("HTML success with missing CSS or JavaScript does not pass UI readiness", async (t) => {
  let failure = "css";
  const server = createServer((req, res) => {
    if (req.url === "/") {
      res.setHeader("Content-Type", "text/html");
      res.end(
        '<link rel="stylesheet" href="/_next/static/app.css"><script src="/_next/static/app.js"></script>',
      );
      return;
    }
    const css = req.url.endsWith(".css");
    res.statusCode = failure === (css ? "css" : "js") ? 500 : 200;
    res.setHeader("Content-Type", css ? "text/css" : "application/javascript");
    res.end(css ? "body{margin:0}" : "window.loaded=true");
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => new Promise((done) => server.close(done)));
  const origin = `http://127.0.0.1:${server.address().port}`;
  await assert.rejects(verifyUiAssets(origin), /app.css/);
  failure = "js";
  await assert.rejects(verifyUiAssets(origin), /app.js/);
  failure = "";
  assert.deepEqual(await verifyUiAssets(origin), { stylesheets: 1, scripts: 1 });
});

test("refuses an HTML error page or a page with no application assets", async (t) => {
  const server = createServer((_req, res) => {
    res.setHeader("Content-Type", "text/html");
    res.end("<h1>Application unavailable</h1>");
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => new Promise((done) => server.close(done)));
  await assert.rejects(verifyUiAssets(`http://127.0.0.1:${server.address().port}`), /assets/);
});
