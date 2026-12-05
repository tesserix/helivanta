import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { nativeRetailOwner, startNativeRetailSignup } from "./support/retail-owner";

test.beforeEach(async ({ page }) => startNativeRetailSignup(page));

test("retail details validate before submission and survive moving back between steps", async ({
  page,
}) => {
  let submissions = 0;
  page.on("request", (request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/auth/signup")
      submissions++;
  });
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByText("Enter your organisation's name.", { exact: true })).toBeVisible();
  const name = `TEST Local Retail ${randomUUID()}`;
  await page.getByLabel("Organisation name", { exact: true }).fill(name);
  await page.getByRole("combobox", { name: "Workspace type", exact: true }).click();
  await page.getByRole("option", { name: "Independent pharmacy", exact: true }).click();
  await page.getByRole("combobox", { name: "State", exact: true }).click();
  await page.getByRole("option", { name: "Odisha", exact: true }).click();
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  for (const message of [
    "Enter your given name.",
    "Enter your family name.",
    "Enter a valid email address.",
  ]) {
    await expect(page.getByText(message, { exact: true })).toBeVisible();
  }
  await page.getByLabel("Given name", { exact: true }).fill("TEST");
  await page.getByLabel("Family name", { exact: true }).fill("Retail owner");
  await page.getByLabel("Owner email", { exact: true }).fill("invalid-email");
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  await expect(page.getByText("Enter a valid email address.", { exact: true })).toBeVisible();
  expect(submissions).toBe(0);
  await page.getByLabel("Owner email", { exact: true }).fill("qa-retail@helivanta.invalid");
  await page.getByRole("button", { name: "Back", exact: true }).click();
  await expect(page.getByLabel("Organisation name", { exact: true })).toHaveValue(name);
  await expect(page.getByRole("combobox", { name: "Workspace type", exact: true })).toHaveText(
    "Independent pharmacy",
  );
  await expect(page.getByRole("combobox", { name: "State", exact: true })).toHaveText("Odisha");
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByLabel("Given name", { exact: true })).toHaveValue("TEST");
  await expect(page.getByLabel("Family name", { exact: true })).toHaveValue("Retail owner");
  await expect(page.getByLabel("Owner email", { exact: true })).toHaveValue(
    "qa-retail@helivanta.invalid",
  );
  expect(submissions).toBe(0);
  await page.screenshot({ path: test.info().outputPath("signup-validation.png"), fullPage: true });
});

test("fresh independent pharmacy verifies, enrolls MFA, sets up an outlet and signs in again", async ({
  page,
}) => {
  test.setTimeout(240_000);
  await nativeRetailOwner(page);
  await page.getByRole("button", { name: "Open TEST-MAIN", exact: true }).click();
  const checklist = page.getByRole("region", { name: "Outlet setup evidence" });
  await expect(checklist.getByText("Business details recorded", { exact: false })).toBeVisible();
  await page.screenshot({
    path: test.info().outputPath("retail-setup-desktop.png"),
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await checklist.scrollIntoViewIfNeeded();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
  const refreshed = page.waitForResponse(
    (response) =>
      response.request().method() === "GET" &&
      new URL(response.url()).pathname.endsWith("/operating-readiness"),
  );
  await page.getByRole("button", { name: "Refresh setup evidence", exact: true }).focus();
  await page.keyboard.press("Enter");
  expect((await refreshed).status()).toBe(200);
  await expect(checklist.getByText("Business details recorded", { exact: false })).toBeVisible();
  await page.screenshot({
    path: test.info().outputPath("retail-setup-mobile-keyboard.png"),
    fullPage: true,
  });
});
