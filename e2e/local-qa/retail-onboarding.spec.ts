import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";

test.beforeEach(async ({ page }) => {
  await page.context().route("**/*", (route) => {
    const url = new URL(route.request().url());
    if (!["helivanta.localhost", "auth.tesserix.localhost"].includes(url.hostname))
      return route.abort("blockedbyclient");
    return route.continue();
  });
  const start = await page.request.get("/api/v1/auth/oidc/start?purpose=email-login", {
    maxRedirects: 0,
  });
  expect(start.status(), "Local identity must be available before creating a signup").toBe(302);
  const issuer = new URL(start.headers().location!);
  expect(issuer.origin, "Never send local signup data to the production identity owner").toBe(
    "http://auth.tesserix.localhost:20080",
  );

  const initialStatus = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/api/v1/auth/signup" &&
      response.request().method() === "GET",
  );
  await page.goto("/signup");
  expect(
    (await initialStatus).status(),
    "A new local visitor must be able to read signup state",
  ).toBe(200);
});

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
});

test("fresh retail signup reaches its real local owner instead of a mocked receipt", async ({
  page,
}) => {
  await expect(page.getByRole("heading", { name: "Your organisation", exact: true })).toBeVisible();
  await page
    .getByLabel("Organisation name", { exact: true })
    .fill(`TEST Local Retail ${randomUUID()}`);
  await page.getByRole("combobox", { name: "Workspace type", exact: true }).click();
  await page.getByRole("option", { name: "Independent pharmacy", exact: true }).click();
  await page.getByRole("combobox", { name: "State", exact: true }).click();
  await page.getByRole("option", { name: "Odisha", exact: true }).click();
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByLabel("Given name", { exact: true }).fill("TEST");
  await page.getByLabel("Family name", { exact: true }).fill("Retail owner");
  await page
    .getByLabel("Owner email", { exact: true })
    .fill(`qa-retail-${randomUUID()}@helivanta.invalid`);
  const submitted = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/api/v1/auth/signup" &&
      response.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  const response = await submitted;
  expect(
    response.status(),
    "Fresh local signup needs the real local onboarding owner; see #1982",
  ).toBe(202);
  const receipt = (await response.json()) as { state: string };
  expect(["provisioning", "email_action_required"]).toContain(receipt.state);
  await expect(page.getByRole("heading", { name: "Check your email", exact: true })).toBeVisible();
});
