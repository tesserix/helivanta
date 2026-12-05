import { randomBytes, randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { generateTOTP } from "../tests/support/totp";
import { signOut } from "../tests/support/sign-out";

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

test("fresh independent pharmacy verifies, enrolls MFA, sets up an outlet and signs in again", async ({
  page,
}) => {
  test.setTimeout(240_000);
  const email = `qa-retail-${randomUUID()}@helivanta.invalid`;
  const password = `${randomBytes(24).toString("base64url")}!Aa42`;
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
  await page.getByLabel("Owner email", { exact: true }).fill(email);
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
  const verificationLink = await localVerificationLink(page, email);
  await page.goto(verificationLink).catch(() => {
    throw new Error("Local verification navigation failed");
  });
  await expect(page.getByRole("heading", { name: "Set your password", exact: true })).toBeVisible();
  await page.getByLabel("New password", { exact: true }).fill(password);
  await page.getByLabel("Confirm password", { exact: true }).fill(password);
  const proof = page.waitForResponse(
    (r) =>
      new URL(r.url()).pathname === "/api/v1/auth/signup/verify-email" &&
      r.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Set password", exact: true }).click();
  expect((await proof).status()).toBe(200);
  await page
    .getByRole("button", { name: "Authenticator app", exact: true })
    .click({ timeout: 120_000 });
  const secret = (
    await page.getByLabel("Authenticator setup key", { exact: true }).textContent()
  )?.trim();
  if (!secret || !/^[A-Z2-7]+$/.test(secret))
    throw new Error("Native MFA enrollment key unavailable");
  const enrolledCounter = Math.floor(Date.now() / 30_000);
  await enterCode(page, "Confirmation code", secret);
  await expect(page).toHaveURL(/\/dashboard$/, { timeout: 60_000 });
  const ready = await (await page.request.get("/api/v1/auth/signup")).json();
  expect(ready.state).toBe("ready");
  expect(ready.kind).toBe("pharmacy");
  await assertRetailSession(page, ready.tenantId);
  await expect(page.getByRole("link", { name: "Hospital overview", exact: true })).toHaveCount(0);

  await page.getByRole("link").filter({ hasText: "Add details" }).click();
  await page.getByLabel("Organisation phone", { exact: true }).fill("+919000000001");
  await page.getByLabel("Organisation email", { exact: true }).fill(email);
  await page
    .getByLabel("Head office address line 1", { exact: true })
    .fill("TEST QA Premises, 1 Local Test Road");
  await page.getByLabel("Head office city", { exact: true }).fill("Bhubaneswar");
  await page.getByLabel("Head office district", { exact: true }).fill("Khordha");
  await page.getByLabel("Head office PIN code", { exact: true }).fill("751001");
  await page.getByRole("combobox", { name: "State", exact: true }).click();
  await page.getByRole("option", { name: "Odisha", exact: true }).click();
  await page.getByLabel("Main branch name", { exact: true }).fill("TEST Main Retail Outlet");
  const profileSave = page.waitForResponse(
    (r) =>
      r.request().method() === "PUT" && new URL(r.url()).pathname.endsWith("/business-profile"),
  );
  await page.getByRole("button", { name: "Save details", exact: true }).click();
  expect((await profileSave).status()).toBe(200);
  const profilePath = new URL(page.url()).pathname;
  await page.reload();
  await expect(page.getByText("TEST QA Premises, 1 Local Test Road", { exact: true })).toHaveCount(
    2,
  );

  await page.getByRole("link", { name: "Outlets & access", exact: true }).click();
  await page.getByRole("button", { name: "Register outlet", exact: true }).click();
  await page.getByLabel("Outlet code", { exact: true }).fill("TEST-MAIN");
  await page.getByLabel("Outlet name", { exact: true }).fill("TEST Main Retail Outlet");
  await expect(page.getByLabel("IANA time zone", { exact: true })).toHaveValue("Asia/Kolkata");
  const outletSave = page.waitForResponse(
    (r) => r.request().method() === "PUT" && new URL(r.url()).pathname.includes("/outlets/"),
  );
  await page
    .locator("form")
    .filter({ has: page.getByLabel("Outlet code", { exact: true }) })
    .getByRole("button", { name: "Register outlet", exact: true })
    .click();
  const createdOutlet = await outletSave;
  expect(createdOutlet.status()).toBe(200);
  const readinessPath = new URL(createdOutlet.url()).pathname + "/operating-readiness";
  const expectedAccount = {
    "X-Helivanta-Expected-Tenant": ready.tenantId,
    "X-Helivanta-Expected-Subject": `owner-${ready.tenantId}`,
  };
  expect((await page.request.get(readinessPath, { headers: expectedAccount })).status()).toBe(404);
  await expect(page.getByText("TEST-MAIN · India", { exact: true })).toBeVisible();
  await expect(
    page.getByText("You don't have access to this outlet yet.", { exact: true }),
  ).toBeVisible();
  await page.getByRole("combobox", { name: "Person", exact: true }).click();
  await page.getByRole("option").filter({ hasText: "TEST Retail owner — Tenant Admin" }).click();
  await page
    .getByRole("checkbox", { name: "Confirm this is the outlet to grant access at", exact: true })
    .check();
  const accessSave = page.waitForResponse(
    (r) => r.request().method() === "PUT" && new URL(r.url()).pathname.includes("/access/"),
  );
  await page.getByRole("button", { name: "Grant pharmacy access", exact: true }).click();
  expect((await accessSave).status()).toBe(200);
  await expect(page.getByText("Your access here: editor", { exact: true })).toBeVisible();
  await expect(page.getByText("No licence declaration recorded.", { exact: true })).toBeVisible();
  const readinessResponse = await page.request.get(readinessPath, { headers: expectedAccount });
  expect(readinessResponse.status()).toBe(200);
  const readiness = await readinessResponse.json();
  expect(readiness.tenant_id).toBe(ready.tenantId);
  expect(readiness.business_profile_version).toBe(1);
  expect(readiness.checks).toEqual([
    { code: "business_setup", status: "ready", reason: "business_profile_recorded" },
    { code: "retail_licence", status: "blocked", reason: "retail_licence_missing" },
    { code: "professional_authority", status: "unknown", reason: "professional_source_unverified" },
  ]);
  expect(JSON.stringify(readiness)).not.toContain(email);
  expect(
    (
      await page.request.get(readinessPath, {
        headers: {
          ...expectedAccount,
          "X-Helivanta-Expected-Tenant": "11111111-1111-1111-1111-111111111111",
        },
      })
    ).status(),
  ).toBe(409);
  await expect(
    page
      .getByRole("region", { name: "Outlet setup evidence" })
      .getByRole("listitem")
      .filter({ hasText: "Professional authority is not verified by this checklist." }),
  ).toBeVisible();

  await signOut(page);
  await expect(page.getByText("You are signed out.", { exact: true })).toBeVisible();
  expect((await page.request.get("/api/v1/iam/me/permissions")).status()).toBe(401);
  await expect
    .poll(() => Math.floor(Date.now() / 30_000), {
      timeout: 35_000,
      message: "Use a fresh native authenticator time step after enrollment",
    })
    .toBeGreaterThan(enrolledCounter);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByLabel("Email or username", { exact: true }).fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await enterCode(page, "Verification code", secret);
  await expect(page).toHaveURL(/\/dashboard$/, { timeout: 60_000 });
  await assertRetailSession(page, ready.tenantId);
  await page.goto(profilePath);
  await expect(page.getByText("TEST QA Premises, 1 Local Test Road", { exact: true })).toHaveCount(
    2,
  );
  await page.getByRole("link", { name: "Outlets & access", exact: true }).click();
  await expect(page.getByText("TEST-MAIN · India", { exact: true })).toBeVisible();
});

async function enterCode(page: Page, label: string, secret: string) {
  await page
    .getByRole("group", { name: label, exact: true })
    .getByRole("textbox", { name: "Digit 1", exact: true })
    .pressSequentially(generateTOTP(secret));
}

async function assertRetailSession(page: Page, tenant: string) {
  const permissionResponse = await page.request.get("/api/v1/iam/me/permissions");
  expect(permissionResponse.status()).toBe(200);
  const permission = await permissionResponse.json();
  expect(permission.tenant_id).toBe(tenant);
  expect(permission.subject).toBe(`owner-${tenant}`);
  const contextResponse = await page.request.get("/api/v1/workforce/workspace-context");
  expect(contextResponse.status()).toBe(200);
  expect(await contextResponse.json()).toEqual({
    kind: "pharmacy",
    tenant_id: tenant,
    subject: permission.subject,
  });
}

async function localVerificationLink(page: Page, email: string) {
  let link: string | undefined;
  await expect
    .poll(
      async () => {
        const list = await page.request.get(
          `http://127.0.0.1:4304/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`,
        );
        if (!list.ok()) return false;
        const inbox = await list.json();
        const message = inbox.messages?.find((entry: { To?: { Address: string }[] }) =>
          entry.To?.some((to) => to.Address === email),
        );
        if (!message) return false;
        const detail = await page.request.get(`http://127.0.0.1:4304/api/v1/message/${message.ID}`);
        if (!detail.ok()) return false;
        const body = await detail.json();
        link = body.Text?.match(/http:\/\/helivanta\.localhost:4301\/signup\/verify#[^\s<>]+/)?.[0];
        return Boolean(link);
      },
      { timeout: 120_000, message: "Native verification email must reach the local SMTP inbox" },
    )
    .toBe(true);
  if (!link || new URL(link).origin !== "http://helivanta.localhost:4301")
    throw new Error("Verification escaped the local app");
  return link;
}
