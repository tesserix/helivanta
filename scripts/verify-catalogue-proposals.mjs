import assert from "node:assert/strict";
import { mkdir } from "node:fs/promises";
import { chromium } from "@playwright/test";

const chunks = [];
for await (const chunk of process.stdin) chunks.push(chunk);
const fixture = JSON.parse(Buffer.concat(chunks).toString("utf8"));
const browser = await chromium.launch({ headless: true });
const artifactDir = new URL("../artifacts/catalogue-proposals/", import.meta.url);
await mkdir(artifactDir, { recursive: true });
const importPath = `/v1/pharmacy/pharmacies/${fixture.pharmacy}/outlets/${fixture.outlet}/catalogue/imports/${fixture.batch}`;
const rowPath = `${importPath}/previews/${fixture.preview}/rows/${fixture.row}`;
const selectionPath = `${rowPath}/selections`;
const writes = [];
const validationPath = `${importPath}/previews/${fixture.preview}/validations`;
const identityWrites = [];
let dropPreparationResponse = true;
let dropChunkResponse = true;
let dropSelectionResponse = true;
let activePage;

async function session(actor) {
  const context = await browser.newContext({
    viewport:
      fixture.ownership === "hospital_owned"
        ? { width: 390, height: 844 }
        : { width: 1440, height: 1000 },
  });
  await context.addCookies([
    {
      name: "helivanta_session",
      value: fixture.tokens[actor],
      url: fixture.app_url,
      httpOnly: true,
    },
  ]);
  await context.route("**/api/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace(/^\/api/, "");
    const headers = { ...request.headers(), authorization: `Bearer ${fixture.tokens[actor]}` };
    delete headers.host;
    delete headers.cookie;
    const response = await context.request.fetch(`${fixture.gateway_url}${path}${url.search}`, {
      method: request.method(),
      headers,
      data: request.postDataBuffer() ?? undefined,
      failOnStatusCode: false,
    });
    if (actor === "owner" && path.startsWith(selectionPath) && request.method() === "PUT") {
      assert.equal(request.headers()["x-helivanta-expected-tenant"], fixture.tenant_id);
      assert.equal(request.headers()["x-helivanta-expected-subject"], "user-owner");
      assert.equal(response.status(), 201, await response.text());
      writes.push({ path, body: request.postDataJSON(), receipt: await response.json() });
      if (dropSelectionResponse) {
        dropSelectionResponse = false;
        await route.abort("failed");
        return;
      }
    }
    if (actor === "owner" && path.startsWith(`${validationPath}/`) && request.method() === "PUT") {
      assert.equal(request.headers()["x-helivanta-expected-tenant"], fixture.tenant_id);
      assert.equal(request.headers()["x-helivanta-expected-subject"], "user-owner");
      assert.equal(response.status(), 201, await response.text());
      identityWrites.push({ path, body: request.postDataJSON(), receipt: await response.json() });
      const chunk = path.includes("/chunks/");
      if ((chunk && dropChunkResponse) || (!chunk && dropPreparationResponse)) {
        if (chunk) dropChunkResponse = false;
        else dropPreparationResponse = false;
        await route.abort("failed");
        return;
      }
    }
    await route.fulfill({ response });
  });
  return context;
}

async function request(context, actor, path, status = 200, headers = {}) {
  const response = await context.request.get(`${fixture.gateway_url}${path}`, {
    headers: {
      authorization: `Bearer ${fixture.tokens[actor]}`,
      "cache-control": "no-store",
      ...headers,
    },
  });
  assert.equal(response.status(), status, `${actor} ${path}: ${await response.text()}`);
  return response;
}

try {
  const context = await session("owner");
  const page = await context.newPage();
  activePage = page;
  page.setDefaultTimeout(20_000);
  page.on("dialog", async (dialog) => {
    await dialog.accept();
  });
  const pageURL = `${fixture.app_url}/pharmacy/catalogue-proposals?pharmacy=${fixture.pharmacy}&outlet=${fixture.outlet}`;
  await page.goto(pageURL);
  await page.getByRole("heading", { name: "Catalogue proposals", exact: true }).waitFor();
  if (fixture.ownership === "hospital_owned")
    await page.getByRole("button", { name: "Open menu", exact: true }).click();
  await page.getByRole("link", { name: "Catalogue proposals", exact: true }).waitFor();
  if (fixture.ownership === "hospital_owned")
    await page.getByRole("button", { name: "Close menu", exact: true }).click();
  await page.getByRole("button", { name: "Inspect TEST proposal.csv", exact: true }).click();
  await page.getByRole("button", { name: "Show retained rows", exact: true }).click();
  await page.getByText("TEST private medicine row", { exact: true }).waitFor();
  await page.getByText("TEST source maker", { exact: true }).waitFor();
  await page.getByRole("button", { name: "Review source proposal for row 2", exact: true }).click();
  const proposalRegion = page.getByRole("region", {
    name: "Source proposal for row 2",
    exact: true,
  });
  await proposalRegion.waitFor();
  assert.equal(
    await proposalRegion.evaluate((element) => element === element.ownerDocument.activeElement),
    true,
    "Opening a proposal must move focus to its details.",
  );
  await page.getByLabel("Published medicine name or barcode").fill("TEST Stock");
  const candidates = page.waitForResponse((response) =>
    new URL(response.url()).pathname.endsWith(`/rows/${fixture.row}/candidates`),
  );
  await page.getByRole("button", { name: "Search published packs", exact: true }).click();
  assert.equal((await candidates).status(), 200);
  await page.getByRole("button", { name: /^Choose TEST Stock ·/ }).click();
  await page
    .getByLabel("Proposal reason")
    .fill("TEST deliberate browser proposal for retained private source row.");
  await page.getByRole("button", { name: "Record proposal", exact: true }).click();
  await page.getByText("The original proposal could not be confirmed.", { exact: false }).waitFor();
  assert.equal(writes.length, 1);
  await page.reload();
  await page.getByRole("button", { name: "Inspect TEST proposal.csv", exact: true }).click();
  await page.getByRole("button", { name: "Show retained rows", exact: true }).click();
  await page.getByRole("button", { name: "Review source proposal for row 2", exact: true }).click();
  await page.getByRole("heading", { name: "Source proposal for row 2", exact: true }).waitFor();
  await page.getByRole("button", { name: "Check original proposal", exact: true }).click();
  await page
    .getByText("Proposal recorded. Review and import are still required.", { exact: true })
    .waitFor();
  assert.equal(writes.length, 1, "original-reference recovery must not create another command");
  const history = await (await request(context, "owner", selectionPath)).json();
  assert.equal(history.data.length, 1);
  assert.equal(history.data[0].id, writes[0].receipt.id);
  assert.equal(history.data[0].input.version_id, writes[0].body.version_id);
  assert.equal(history.data[0].input.formulation_version_id, writes[0].body.formulation_version_id);
  const retained = await (
    await request(context, "owner", `${importPath}/previews/${fixture.preview}/rows`)
  ).json();
  const originalRow = retained.data.find((row) => row.id === fixture.row);
  assert.ok(originalRow, "The original physical source row must remain available");
  assert.equal(originalRow.source_row, 2);
  assert.deepEqual(
    originalRow.fields.filter((field) => field.field === "manufacturer").map((field) => field.text),
    ["  TEST source maker  "],
    "The Global API must preserve exact manufacturer source evidence after reload",
  );
  assert.ok(originalRow.concerns.length > 0, "proposal must preserve unresolved source concerns");
  await request(context, "reader", `${rowPath}/candidates?q=TEST%20Stock`, 404);
  await request(context, "reader", `${selectionPath}/${history.data[0].id}`, 404);
  await request(context, "foreign", importPath, 404);
  await request(
    context,
    "owner",
    `/v1/pharmacy/pharmacies/${fixture.pharmacy}/outlets/${fixture.outlet}/catalogue/drugmaster?search=TEST`,
    404,
  );
  await request(
    context,
    "owner",
    `/v1/pharmacy/pharmacies/${fixture.pharmacy}/outlets/${fixture.outlet}/catalogue/products`,
    404,
  );
  const readerContext = await session("reader");
  const reader = await readerContext.newPage();
  reader.setDefaultTimeout(20_000);
  await reader.goto(pageURL);
  await reader.getByRole("heading", { name: "Catalogue proposals", exact: true }).waitFor();
  await reader.getByRole("button", { name: "Inspect TEST proposal.csv", exact: true }).click();
  await reader.getByRole("button", { name: "Show retained rows", exact: true }).click();
  await reader.getByText("TEST private medicine row", { exact: true }).waitFor();
  assert.equal(
    await reader.getByRole("button", { name: "Prepare source", exact: true }).count(),
    0,
  );
  assert.equal(
    await reader
      .getByRole("button", { name: "Review source proposal for row 2", exact: true })
      .count(),
    0,
  );
  const proposalPanel = page
    .getByRole("heading", { name: "Source proposal for row 2", exact: true })
    .locator("..");
  await proposalPanel.scrollIntoViewIfNeeded();
  const bounds = await proposalPanel.boundingBox();
  const viewport = page.viewportSize();
  assert.ok(
    bounds && viewport && bounds.x >= 0 && bounds.x + bounds.width <= viewport.width + 1,
    "Proposal details must fit the viewport independently of the source table.",
  );
  assert.equal(
    await proposalPanel.evaluate((element) => element.scrollWidth <= element.clientWidth + 1),
    true,
    "Proposal text must wrap inside its panel.",
  );
  await page.screenshot({
    path: new URL(`${fixture.ownership}.png`, artifactDir).pathname,
    fullPage: true,
  });
  await page.getByRole("button", { name: "Close source proposal", exact: true }).click();
  await page
    .getByRole("region", { name: "Source proposal for row 2", exact: true })
    .waitFor({ state: "detached" });
  assert.equal(
    await page
      .getByRole("button", { name: "Review source proposal for row 2", exact: true })
      .evaluate((element) => element === element.ownerDocument.activeElement),
    true,
    "Closing a proposal must return focus to its original row.",
  );
  assert.equal(
    await reader.getByRole("region", { name: "Medicine identity check", exact: true }).count(),
    0,
    "Another actor must not open the original private identity workflow",
  );
  let identity = page.getByRole("region", { name: "Medicine identity check", exact: true });
  await identity.getByRole("button", { name: "Prepare identity check", exact: true }).click();
  await identity
    .getByText("The original check could not be confirmed.", { exact: false })
    .waitFor();
  assert.equal(identityWrites.length, 1);
  const validation = identityWrites[0].receipt.id;
  await page.reload();
  await page.getByRole("button", { name: "Inspect TEST proposal.csv", exact: true }).click();
  identity = page.getByRole("region", { name: "Medicine identity check", exact: true });
  await identity.getByRole("button", { name: "Check saved identity status", exact: true }).click();
  await identity.getByRole("button", { name: "Run identity check", exact: true }).waitFor();
  assert.equal(identityWrites.length, 1, "Preparation recovery must not allocate another write");
  await identity.getByRole("button", { name: "Run identity check", exact: true }).click();
  await identity
    .getByText("The original check could not be confirmed.", { exact: false })
    .waitFor();
  assert.equal(identityWrites.length, 2);
  assert.deepEqual(identityWrites[1].body, { expected_offset: 0 });
  await page.reload();
  await page.getByRole("button", { name: "Inspect TEST proposal.csv", exact: true }).click();
  identity = page.getByRole("region", { name: "Medicine identity check", exact: true });
  await identity.getByRole("button", { name: "Check saved identity status", exact: true }).click();
  await identity.getByText("Identity check finished. Review required.", { exact: true }).waitFor();
  assert.equal(
    identityWrites.length,
    2,
    "Chunk recovery must use the original GET and create no new identity",
  );
  await identity.getByRole("button", { name: "Show identity results", exact: true }).click();
  await identity.getByText("Identity matched; review required", { exact: true }).waitFor();
  await identity.getByText("Needs correction", { exact: true }).waitFor();
  assert.equal(await identity.getByRole("button", { name: /approve|commit|import/i }).count(), 0);
  const progress = await (
    await request(context, "owner", `${validationPath}/${validation}/progress`)
  ).json();
  assert.equal(progress.processing_complete, true);
  assert.equal(progress.state, "review_required");
  assert.equal(progress.row_count, 2);
  assert.equal(progress.processed_row_count, 2);
  assert.equal(progress.matched_row_count, 1);
  assert.equal(progress.rejected_row_count, 1);
  const outcomes = await (
    await request(context, "owner", `${validationPath}/${validation}/rows?limit=100`)
  ).json();
  assert.deepEqual(
    outcomes.data.map((row) => [row.source_row, row.status]),
    [
      [2, "invalid"],
      [3, "matched"],
    ],
  );
  const afterIdentity = await (
    await request(context, "owner", `${importPath}/previews/${fixture.preview}/rows`)
  ).json();
  assert.deepEqual(
    afterIdentity.data,
    retained.data,
    "Identity outcomes must preserve original raw rows and concerns",
  );
  await request(context, "reader", `${validationPath}/${validation}`, 404);
  await request(context, "foreign", `${validationPath}/${validation}/rows`, 404);
  await identity.scrollIntoViewIfNeeded();
  const identityBounds = await identity.boundingBox();
  assert.ok(
    identityBounds &&
      viewport &&
      identityBounds.x >= 0 &&
      identityBounds.x + identityBounds.width <= viewport.width + 1,
    "Identity controls must fit the viewport independently of scrollable results",
  );
  await page.screenshot({
    path: new URL(`${fixture.ownership}-identity.png`, artifactDir).pathname,
    fullPage: true,
  });
  const normalBoundary = await context.request.post(
    `${fixture.control_url}/v1/_fixture/normal-policy`,
    { headers: { authorization: `Bearer ${fixture.tokens.owner}` } },
  );
  assert.equal(normalBoundary.status(), 204, await normalBoundary.text());
  const normalCapabilities = await (
    await request(context, "owner", "/v1/workspace/release-capabilities", 200, {
      "x-helivanta-expected-tenant": fixture.tenant_id,
      "x-helivanta-expected-subject": "user-owner",
    })
  ).json();
  assert.equal(
    normalCapabilities.capabilities.find((item) => item.key === "pharmacy_catalogue_identity")
      ?.available,
    false,
  );
  assert.equal(
    normalCapabilities.capabilities.find((item) => item.key === "pharmacy_catalogue_proposals")
      ?.available,
    true,
  );
  await request(context, "owner", `${validationPath}/${validation}/progress`, 404);
  await page.reload();
  await page.getByRole("button", { name: "Inspect TEST proposal.csv", exact: true }).click();
  await page.getByRole("button", { name: "Show retained rows", exact: true }).waitFor();
  assert.equal(
    await page.getByRole("region", { name: "Medicine identity check", exact: true }).count(),
    0,
    "Normal eligibility must hide the workflow even with every provider flag on",
  );
  await page.screenshot({
    path: new URL(`${fixture.ownership}-identity-locked.png`, artifactDir).pathname,
    fullPage: true,
  });
  const manufacturerMapping = page.getByRole("combobox", { name: "Map Maker", exact: true });
  await manufacturerMapping.click();
  await page.getByRole("option", { name: "Manufacturer", exact: true }).click();
  await manufacturerMapping.getByText("Manufacturer", { exact: true }).waitFor();
  await page.getByRole("button", { name: "Show retained rows", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Discard", exact: true }).click();
  await page.getByText("TEST source maker", { exact: true }).waitFor();
  const afterMapping = await (
    await request(context, "owner", `${importPath}/previews/latest`)
  ).json();
  assert.equal(
    afterMapping.preview.id,
    fixture.preview,
    "An unsaved mapping must not replace the retained preview",
  );
  await readerContext.unrouteAll({ behavior: "wait" });
  await readerContext.close();
  await context.unrouteAll({ behavior: "wait" });
  await context.close();
  console.log(
    JSON.stringify({
      ownership: fixture.ownership,
      retained_preview: true,
      lost_response_recovered: true,
      selection_commands: writes.length,
      reader_and_foreign_denied: true,
      broad_catalogue_locked: true,
      synthetic_identity_preparation_recovered: true,
      synthetic_identity_chunk_recovered: true,
      identity_commands: identityWrites.length,
      original_rows_preserved: true,
      identity_result: "review_required",
      identity_production_eligibility: false,
      normal_policy_and_ui_lock: true,
    }),
  );
} catch (error) {
  if (activePage && !activePage.isClosed()) {
    await activePage.screenshot({
      path: new URL(`${fixture.ownership}-failure.png`, artifactDir).pathname,
      fullPage: true,
    });
  }
  throw error;
} finally {
  await browser.close();
}
