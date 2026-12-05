import { readFileSync } from "node:fs";
import path from "node:path";
import { expect, test } from "@playwright/test";
import { freshNativeRetailOwner, startNativeRetailSignup } from "./support/retail-owner";

test("fresh retail owner retains scanned licence bytes without self-review authority", async ({
  page,
  browser,
}) => {
  test.setTimeout(420_000);
  await startNativeRetailSignup(page);
  const account = await freshNativeRetailOwner(page);
  await page.getByRole("button", { name: "Open TEST-MAIN", exact: true }).click();
  const number = "TEST-NATIVE-RETAIL-LICENCE";
  for (const [label, value] of [
    ["Form label", "TEST synthetic form"],
    ["Licence number", number],
    ["Issuing authority", "TEST local evidence authority"],
    ["Valid from", "2026-01-01"],
    ["Valid until", "2027-12-31"],
    ["Pharmacist name", "TEST Unverified Professional"],
    ["Pharmacist registration", "TEST-NOT-A-PROFESSIONAL-SOURCE"],
  ])
    await page.getByLabel(label, { exact: true }).fill(value);
  const recorded = page.waitForResponse(
    (r) => r.request().method() === "PUT" && /\/licences\/[^/]+$/.test(new URL(r.url()).pathname),
  );
  await page.getByRole("button", { name: "Record licence declaration", exact: true }).click();
  const declaration = await recorded;
  expect(declaration.status()).toBe(201);
  const licencePath = new URL(declaration.url()).pathname;
  await page.getByText(`${number} · Awaiting independent review`, { exact: true }).click();
  const image = readFileSync(path.join(__dirname, "../fixtures/licence-test-page.png"));
  await page
    .getByLabel("Licence image (PNG or JPEG, up to 10 MiB)", { exact: true })
    .setInputFiles({ name: "TEST-native-licence.png", mimeType: "image/png", buffer: image });
  const uploaded = page.waitForResponse(
    (r) => r.request().method() === "PUT" && new URL(r.url()).pathname.endsWith("/content"),
  );
  await page.getByRole("button", { name: "Upload licence image", exact: true }).click();
  expect(
    (await uploaded).status(),
    "Real upload must reach the configured private evidence pipeline",
  ).toBe(202);
  await expect(
    page.getByText("Image: TEST-native-licence.png · Clean scan complete", { exact: true }),
  ).toBeVisible({ timeout: 60_000 });
  const headers = {
    "X-Helivanta-Expected-Tenant": account.tenant,
    "X-Helivanta-Expected-Subject": account.subject,
  };
  const files = await page.request.get(`${licencePath}/evidence`, { headers });
  expect(files.status()).toBe(200);
  const evidence = (await files.json()).data;
  expect(evidence).toHaveLength(1);
  expect(evidence[0]).toMatchObject({
    status: "available",
    size: image.length,
    filename: "TEST-native-licence.png",
  });
  expect(evidence[0].scanned_at).toBeTruthy();
  expect(evidence[0].source_generation).toBeUndefined();
  expect(evidence[0].released_generation).toBeUndefined();
  const downloadEvent = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download licence image", exact: true }).click();
  const downloaded = await downloadEvent;
  expect(downloaded.suggestedFilename()).toBe("TEST-native-licence.png");
  const stream = await downloaded.createReadStream();
  const chunks: Buffer[] = [];
  for await (const chunk of stream) chunks.push(Buffer.from(chunk));
  expect(Buffer.concat(chunks).equals(image)).toBe(true);
  await expect(
    page.getByText("Another authorized owner must review this declaration.", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Record independent licence review", exact: true }),
  ).toHaveCount(0);
  const selfReview = await page.request.post(`${licencePath}/review`, {
    headers,
    data: { decision: "approved", reason: "TEST maker must not review own retained evidence" },
  });
  expect(selfReview.status()).toBe(409);
  expect((await selfReview.json()).error).toBe("four_eyes");
  const licences = await page.request.get(`${account.outletPath}/licences`, { headers });
  expect(licences.status()).toBe(200);
  expect(
    (await licences.json()).data.find(
      (entry: { licence_number: string }) => entry.licence_number === number,
    ).decision,
  ).toBeNull();
  const readiness = await page.request.get(`${account.outletPath}/operating-readiness`, {
    headers,
  });
  expect(readiness.status()).toBe(200);
  const checks = (await readiness.json()).checks;
  expect(checks).toContainEqual({
    code: "retail_licence",
    status: "blocked",
    reason: "retail_licence_missing",
  });
  expect(checks).toContainEqual({
    code: "professional_authority",
    status: "unknown",
    reason: "professional_source_unverified",
  });
  await page.screenshot({
    path: test.info().outputPath("released-licence-self-review-denied.png"),
    fullPage: true,
  });
  const otherContext = await browser.newContext({ baseURL: "http://helivanta.localhost:4301" });
  try {
    const otherPage = await otherContext.newPage();
    await startNativeRetailSignup(otherPage);
    const other = await freshNativeRetailOwner(otherPage);
    expect(other.tenant).not.toBe(account.tenant);
    const otherHeaders = {
      "X-Helivanta-Expected-Tenant": other.tenant,
      "X-Helivanta-Expected-Subject": other.subject,
    };
    const filePath = `${licencePath}/evidence/${evidence[0].id}/download`;
    const ownerDownload = await page.request.get(filePath, { headers });
    expect(
      ownerDownload.status(),
      "The actual protected download route must exist for its owner",
    ).toBe(200);
    expect((await ownerDownload.body()).equals(image)).toBe(true);
    for (const path of [`${licencePath}/evidence`, filePath]) {
      const foreign = await otherPage.request.get(path, { headers: otherHeaders });
      expect(
        foreign.status(),
        "Another genuine retail owner must not discover retained licence files",
      ).toBe(404);
      expect(await foreign.text()).not.toContain("TEST-native-licence.png");
    }
    const forged = await otherPage.request.get(filePath, { headers });
    expect(
      forged.status(),
      "Forged account assertions must fail the current-account precondition",
    ).toBe(409);
    expect(await forged.text()).not.toContain("TEST-native-licence.png");
    const refusedNavigation = await otherPage.goto(filePath);
    expect(refusedNavigation?.status()).toBe(404);
    await otherPage.screenshot({
      path: test.info().outputPath("foreign-file-denied.png"),
      fullPage: true,
    });
  } finally {
    await otherContext.close();
  }
});
