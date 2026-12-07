import { randomBytes, randomUUID } from "node:crypto";
import { expect, type Page } from "@playwright/test";
import { generateTOTP } from "../../tests/support/totp";
import { signOut } from "../../tests/support/sign-out";
import { nativeSignupCheck, nativeSignupPhase } from "./native-signup-diagnostic";
import { nativeSignupLink } from "./native-signup-link";

export async function startNativeRetailSignup(page: Page) {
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
}

export async function prepareNativeRetailSignup(page: Page) {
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
  return { email, password };
}

export async function prepareNativeRetailPassword(page: Page) {
  const applicant = await prepareNativeRetailSignup(page);
  const started = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/auth/signup",
  );
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  expect((await started).status()).toBe(202);
  const emailLink = await localVerificationLink(page, applicant.email);
  const fields = new URLSearchParams(new URL(emailLink).hash.slice(1));
  const owner = fields.get("userId");
  if (!owner || !/^owner-[a-f0-9-]{36}$/.test(owner))
    throw new Error("Synthetic signup delivery did not identify its original native owner");
  const originalTenant = owner.slice("owner-".length);
  // The published proof API allows email verification separately from password setup.
  const verified = await page.request.post("/api/v1/auth/signup/verify-email", {
    headers: { Origin: "http://helivanta.localhost:4301" },
    data: { userId: owner, code: fields.get("code") },
  });
  expect(verified.status()).toBe(200);
  expect((await verified.json()).state).toBe("password_action_required");
  await page.goto(emailLink).catch(() => {
    throw new Error("Verified local email-link navigation failed");
  });
  await expect(
    page.getByRole("heading", { name: "Your email is already verified", exact: true }),
  ).toBeVisible();
  const requested = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/auth/signup/password-link",
  );
  await page.getByRole("button", { name: "Send password link", exact: true }).click();
  expect((await requested).status()).toBe(202);
  const passwordLink = await localVerificationLink(page, applicant.email, "password", owner);
  await page.goto(passwordLink).catch(() => {
    throw new Error("Local password-link navigation failed");
  });
  await expect(page.getByRole("heading", { name: "Set your password", exact: true })).toBeVisible();
  return { applicant, owner, originalTenant, passwordLink };
}

export async function signupRetailOutlet(page: Page) {
  const applicant = await prepareNativeRetailSignup(page);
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
  return completeNativeRetailOutlet(page, applicant);
}

export async function completeNativeRetailOutlet(
  page: Page,
  { email, password }: { email: string; password: string },
) {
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
  await nativeSignupPhase(page, "email_proved");
  return finishNativeRetailOutlet(page, { email, password });
}

export async function finishNativeRetailOutlet(
  page: Page,
  { email, password }: { email: string; password: string },
  expectedTenant?: string,
) {
  await page
    .getByRole("button", { name: "Authenticator app", exact: true })
    .click({ timeout: 120_000 });
  await nativeSignupPhase(page, "mfa_setup");
  const secret = (
    await page.getByLabel("Authenticator setup key", { exact: true }).textContent()
  )?.trim();
  if (!secret || !/^[A-Z2-7]+$/.test(secret))
    throw new Error("Native MFA enrollment key unavailable");
  const enrolledCounter = Math.floor(Date.now() / 30_000);
  await enterCode(page, "Confirmation code", secret);
  await nativeSignupPhase(page, "mfa_added");
  await expect(page).toHaveURL(/\/dashboard$/, { timeout: 60_000 });
  await nativeSignupPhase(page, "dashboard");
  let tenant = expectedTenant;
  if (tenant === undefined) {
    const ready = await (await page.request.get("/api/v1/auth/signup")).json();
    expect(ready.state).toBe("ready");
    expect(ready.kind).toBe("pharmacy");
    tenant = ready.tenantId as string;
  }
  await assertRetailSession(page, tenant);
  await nativeSignupPhase(page, "scope_verified");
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
  await nativeSignupPhase(page, "profile_saved");
  const profilePath = new URL(page.url()).pathname;
  await page.reload();
  await expect(page.getByText("TEST QA Premises, 1 Local Test Road", { exact: true })).toHaveCount(
    2,
  );

  await page.getByRole("link", { name: "Outlets & access", exact: true }).click();
  await page.getByRole("button", { name: "Register outlet", exact: true }).click();
  await nativeSignupPhase(page, "outlet_opened");
  await page.getByLabel("Outlet code", { exact: true }).fill("TEST-MAIN");
  await page.getByLabel("Outlet name", { exact: true }).fill("TEST Main Retail Outlet");
  await expect(page.getByLabel("IANA time zone", { exact: true })).toHaveValue("Asia/Kolkata");
  const outletSave = page.waitForResponse(
    (r) => r.request().method() === "PUT" && new URL(r.url()).pathname.includes("/outlets/"),
  );
  await nativeSignupPhase(page, "outlet_submitted");
  await page
    .locator("form")
    .filter({ has: page.getByLabel("Outlet code", { exact: true }) })
    .getByRole("button", { name: "Register outlet", exact: true })
    .click();
  const createdOutlet = await outletSave;
  expect(createdOutlet.status()).toBe(200);
  await nativeSignupPhase(page, "outlet_saved");
  const readinessPath = new URL(createdOutlet.url()).pathname + "/operating-readiness";
  const expectedAccount = {
    "X-Helivanta-Expected-Tenant": tenant,
    "X-Helivanta-Expected-Subject": `owner-${tenant}`,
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
  expect(readiness.tenant_id).toBe(tenant);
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

  await nativeSignupPhase(page, "completed");
  return {
    scope: {
      tenant: tenant as string,
      subject: `owner-${tenant}`,
      outletPath: new URL(createdOutlet.url()).pathname,
    },
    email,
    password,
    secret,
    enrolledCounter,
    profilePath,
  };
}

export async function freshNativeRetailOwner(page: Page) {
  return (await signupRetailOutlet(page)).scope;
}

export async function nativeRetailOwner(page: Page) {
  const { scope, email, password, secret, enrolledCounter, profilePath } =
    await signupRetailOutlet(page);

  await signOut(page);
  const signedOutSecond = Math.floor(Date.now() / 1000);
  await expect(page.getByText("You are signed out.", { exact: true })).toBeVisible();
  expect((await page.request.get("/api/v1/iam/me/permissions")).status()).toBe(401);
  await expect
    .poll(
      () =>
        Math.floor(Date.now() / 1000) > signedOutSecond &&
        Math.floor(Date.now() / 30_000) > enrolledCounter,
      {
        timeout: 35_000,
        message:
          "Use a fresh credential issue second after sign-out and an unused authenticator time step",
      },
    )
    .toBe(true);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByLabel("Email or username", { exact: true }).fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await enterCode(page, "Verification code", secret);
  await expect(page).toHaveURL(/\/dashboard$/, { timeout: 60_000 });
  await assertRetailSession(page, scope.tenant);
  await page.goto(profilePath);
  await expect(page.getByText("TEST QA Premises, 1 Local Test Road", { exact: true })).toHaveCount(
    2,
  );
  await page.getByRole("link", { name: "Outlets & access", exact: true }).click();
  await expect(page.getByText("TEST-MAIN · India", { exact: true })).toBeVisible();
  return scope;
}

async function enterCode(page: Page, label: string, secret: string) {
  await page
    .getByRole("group", { name: label, exact: true })
    .getByRole("textbox", { name: "Digit 1", exact: true })
    .pressSequentially(generateTOTP(secret));
}

async function assertRetailSession(page: Page, tenant: string) {
  await nativeSignupPhase(page, "scope_check_started");
  await expect(page.getByRole("region", { name: "Workspace overview", exact: true })).toBeVisible({
    timeout: 90_000,
  });
  const permissionResponse = await page.request.get("/api/v1/iam/me/permissions");
  await nativeSignupCheck(permissionResponse, "session_permissions");
  expect(permissionResponse.status()).toBe(200);
  await nativeSignupPhase(page, "session_permissions_received");
  const permission = await permissionResponse.json();
  expect(permission.tenant_id).toBe(tenant);
  await nativeSignupPhase(page, "session_tenant_verified");
  expect(permission.subject).toBe(`owner-${tenant}`);
  await nativeSignupPhase(page, "session_subject_verified");
  const contextResponse = await page.request.get("/api/v1/workforce/workspace-context");
  await nativeSignupCheck(contextResponse, "workspace_context");
  if (contextResponse.status() === 503) {
    // Observe asynchronous initialization without replacing the original assertion.
    await expect
      .poll(
        async () => {
          const later = await page.request.get("/api/v1/workforce/workspace-context", {
            timeout: 5_000,
          });
          await nativeSignupCheck(later, "workspace_context");
          return later.status();
        },
        { timeout: 30_000, intervals: [1_000, 2_000, 5_000] },
      )
      .toBe(200)
      .catch(() => undefined);
  }
  expect(contextResponse.status()).toBe(200);
  await nativeSignupPhase(page, "workspace_context_received");
  const workspace = await contextResponse.json();
  expect(workspace.kind).toBe("pharmacy");
  await nativeSignupPhase(page, "workspace_kind_verified");
  expect(workspace.tenant_id).toBe(tenant);
  await nativeSignupPhase(page, "workspace_tenant_verified");
  expect(workspace.subject).toBe(permission.subject);
  await nativeSignupPhase(page, "workspace_subject_verified");
  expect(workspace).toEqual({
    kind: "pharmacy",
    tenant_id: tenant,
    subject: permission.subject,
  });
}

export async function localVerificationLink(
  page: Page,
  email: string,
  phase: "email" | "password" = "email",
  owner?: string,
) {
  let link: string | undefined;
  await expect
    .poll(
      async () => {
        const list = await page.request.get(
          `http://127.0.0.1:4304/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`,
        );
        if (!list.ok()) return false;
        const inbox = await list.json();
        const messages = Array.isArray(inbox.messages) ? inbox.messages : [];
        for (const message of messages
          .filter((entry: { To?: { Address: string }[] }) =>
            entry.To?.some((to) => to.Address === email),
          )
          .slice(0, 32)) {
          const detail = await page.request.get(
            `http://127.0.0.1:4304/api/v1/message/${message.ID}`,
          );
          if (!detail.ok()) continue;
          const body = await detail.json();
          link = nativeSignupLink(body.Text, phase, owner);
          if (link) break;
        }
        return Boolean(link);
      },
      { timeout: 120_000, message: "Native verification email must reach the local SMTP inbox" },
    )
    .toBe(true);
  if (!link || new URL(link).origin !== "http://helivanta.localhost:4301")
    throw new Error("Verification escaped the local app");
  return link;
}
