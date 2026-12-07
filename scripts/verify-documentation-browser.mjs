import { createServer } from "node:http";
import { spawn } from "node:child_process";
import { mkdir, cp, readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { chromium, expect } from "@playwright/test";

if (!process.env.CI) throw new Error("Run this built-app acceptance only in hosted CI");
const root = resolve(import.meta.dirname, "..");
const contract = JSON.parse(
  await readFile(resolve(root, "contracts/release-capabilities.json"), "utf8"),
);
const corpus = JSON.parse(
  await readFile(resolve(root, "apps/shell/content/docs/pharmacy.json"), "utf8"),
);
const tenant = "550e8400-e29b-41d4-a716-446655440000";
let revoked = false;
let outage = false;
const gateway = createServer((req, res) => {
  const credential =
    req.headers.authorization?.replace(/^Bearer /, "") ??
    /helivanta_session=([^;]+)/.exec(req.headers.cookie ?? "")?.[1];
  const send = (status, body) => {
    res.writeHead(status, { "content-type": "application/json", "cache-control": "no-store" });
    res.end(JSON.stringify(body));
  };
  if (req.url === "/v1/iam/me/permissions") {
    if (outage) return send(503, { error: "unavailable" });
    if (revoked || credential !== "docs-ci-session") return send(401, { error: "unauthenticated" });
    return send(200, {
      subject: "documentation-reader",
      tenant_id: tenant,
      data: ["pharmacy.stock.read"],
    });
  }
  if (req.url === "/v1/workspace/release-capabilities")
    return send(200, {
      tenant_id: tenant,
      subject: "documentation-reader",
      policy_version: contract.policy_version,
      issued_at: new Date().toISOString(),
      expires_at: new Date(Date.now() + 30_000).toISOString(),
      capabilities: contract.capabilities.map(({ key }) => ({ key, available: false })),
    });
  if (req.url === "/v1/auth/session/activity")
    return send(200, { idle_deadline: new Date(Date.now() + 900_000).toISOString() });
  return send(404, { error: "not_found" });
});
await new Promise((done) => gateway.listen(8081, "127.0.0.1", done));
const standalone = resolve(root, "apps/shell/.next/standalone");
await cp(resolve(root, "apps/shell/.next/static"), resolve(standalone, "apps/shell/.next/static"), {
  recursive: true,
});
const server = spawn(process.execPath, [resolve(standalone, "apps/shell/server.js")], {
  env: { ...process.env, API_URL: "http://127.0.0.1:8081", HOSTNAME: "127.0.0.1", PORT: "4301" },
  stdio: "inherit",
});
let browser;
const url = "http://127.0.0.1:4301";
try {
  const deadline = Date.now() + 60_000;
  for (;;) {
    try {
      const response = await fetch(url + "/docs", { redirect: "manual" });
      if (response.status === 307) break;
    } catch (error) {
      if (Date.now() > deadline) throw error;
    }
    if (Date.now() > deadline || server.exitCode !== null)
      throw new Error("Built Shell did not become ready");
    await new Promise((done) => setTimeout(done, 250));
  }
  // Direct HTML, Flight and download requests must not expose corpus or search props.
  for (const cookie of ["", "forged", "expired", "revoked"]) {
    for (const path of [
      "/docs/pharmacy/stock",
      "/docs/search",
      "/docs/pharmacy/tests/PH-COUNT-08",
      "/docs/downloads/pharmacy-guide.pdf",
    ]) {
      const response = await fetch(url + path, {
        redirect: "manual",
        headers: { ...(cookie ? { cookie: `helivanta_session=${cookie}` } : {}), rsc: "1" },
      });
      const body = await response.text();
      expect(body).not.toContain("Expected stock money and evidence");
      expect(body).not.toContain("%PDF-");
      expect(body).not.toContain("Independent reviewer posts shortage and quarantines surplus");
      expect(response.headers.get("cache-control")).toContain("no-store");
    }
  }
  browser = await chromium.launch({ headless: true });
  const context = await browser.newContext({ viewport: { width: 1440, height: 1100 } });
  await context.addCookies([{ name: "helivanta_session", value: "docs-ci-session", url }]);
  const page = await context.newPage();
  page.setDefaultTimeout(20_000);
  const searchRequests = [];
  page.on("request", (req) => {
    if (req.url().includes("PH-COUNT-08") && !req.url().includes("/tests/PH-COUNT-08"))
      searchRequests.push(req.url());
  });
  for (const article of corpus.articles) {
    await page.goto(url + "/docs/pharmacy/" + article.slug);
    await expect(
      page.getByRole("heading", { level: 2, name: article.title, exact: true }),
    ).toBeVisible();
  }
  await page.goto(url + "/docs");
  await expect(page.getByRole("link", { name: "Back to workspace" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Zones" })).toHaveCount(0);
  await page
    .getByRole("navigation", { name: "Documentation topics" })
    .filter({ visible: true })
    .getByRole("link", { name: "Search documentation", exact: true })
    .click();
  await page.getByRole("searchbox", { name: "Search documentation" }).fill("PH-COUNT-08");
  await page
    .getByRole("region", { name: "Documentation search" })
    .getByRole("link", {
      name: "Independent reviewer posts shortage and quarantines surplus",
      exact: true,
    })
    .click();
  await expect(page.getByRole("heading", { level: 2 })).toContainText("PH-COUNT-08");
  await expect(page.getByText(/This procedure is NOT RUN/)).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { level: 2 })).toContainText("PH-COUNT-08");
  expect(searchRequests).toEqual([]);
  await page.goto(url + "/docs/pharmacy/stock");
  await expect(page.getByText(/Reading its guide does not enable it/)).toBeVisible();
  await expect(page.getByRole("link", { name: /^Open / })).toHaveCount(0);
  await mkdir(resolve(root, "artifacts/documentation"), { recursive: true });
  await page.screenshot({
    path: resolve(root, "artifacts/documentation/reader-desktop.png"),
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page
    .getByText("Browse documentation topics", { exact: true })
    .filter({ visible: true })
    .click();
  await expect(
    page.getByRole("navigation", { name: "Documentation topics" }).filter({ visible: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => globalThis.document.documentElement.scrollWidth <= globalThis.window.innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: resolve(root, "artifacts/documentation/reader-mobile.png"),
    fullPage: true,
  });
  for (const [file, type] of [
    ["pharmacy-guide.pdf", "application/pdf"],
    ["pharmacy-results.csv", "text/csv"],
  ]) {
    const result = await context.request.get(url + "/docs/downloads/" + file);
    expect(result.status()).toBe(200);
    expect(result.headers()["content-type"]).toContain(type);
    expect((await result.body()).length).toBeGreaterThan(1000);
  }
  await page.goto(url + "/docs/pharmacy/downloads");
  const [download] = await Promise.all([
    page.waitForEvent("download"),
    page.getByRole("link", { name: "Download pharmacy guide (PDF)" }).click(),
  ]);
  expect(download.suggestedFilename()).toBe("pharmacy-guide.pdf");
  expect(await download.failure()).toBeNull();
  revoked = true;
  expect((await context.request.get(url + "/docs/downloads/pharmacy-guide.pdf")).status()).toBe(
    401,
  );
  revoked = false;
  outage = true;
  expect((await context.request.get(url + "/docs/downloads/pharmacy-guide.pdf")).status()).toBe(
    503,
  );
  const unavailable = await context.request.get(url + "/docs/search");
  expect(await unavailable.text()).not.toContain(
    "Independent reviewer posts shortage and quarantines surplus",
  );
  console.log(
    "Built documentation reader passed: protected HTML/Flight/files, revoked/outage refusal, search/detail/reload, feature-off, desktop/mobile, traced downloads",
  );
} finally {
  await browser?.close();
  server.kill("SIGTERM");
  await new Promise((done) => gateway.close(done));
}
