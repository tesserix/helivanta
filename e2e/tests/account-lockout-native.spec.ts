import { randomUUID } from "node:crypto";
import { lstatSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, test, type Page } from "@playwright/test";
import { specAdmin, specPharmacist, type Credentials } from "./support/login";
import { uuidv7 } from "./support/pharmacy";
import { ZITADEL_ORIGIN } from "./support/hosts";
import { signInNativeStaff } from "./support/staff-mfa-native";
import nativeStaffTenants from "../../scripts/lib/native-staff-fixture-tenants.json" with { type: "json" };

test.use({ trace: "off", video: "off", screenshot: "off" });
const tenant = nativeStaffTenants.hospital;
const permissionPath = "/api/v1/iam/me/permissions";

async function refusedSignIn(page: Page, account: Credentials) {
  const refusal = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/auth/login/password",
  );
  await signInNativeStaff(page, account, tenant);
  const response = await refusal;
  expect(response.status()).toBe(401);
  await expect(page.getByRole("main").getByRole("alert")).toContainText(
    /account is locked, contact your tenant administrator for recovery/i,
  );
  await expect(page.getByRole("main").getByRole("alert")).toContainText(
    /Tenant owners should contact Helivanta support/i,
  );
  return (await response.json()) as unknown;
}

test("a genuinely locked native account gets actionable recovery guidance without an account-existence oracle", async ({
  page,
  browser,
}) => {
  test.setTimeout(180_000);
  if (
    process.env.HELIVANTA_STAFF_MFA_RECOVERY_FIXTURE !== "true" ||
    new URL(test.info().project.use.baseURL!).origin !== "http://helivanta.localhost:4301" ||
    ZITADEL_ORIGIN !== "http://auth.tesserix.localhost:20080"
  )
    throw new Error("native lockout acceptance requires the isolated explicit fixture");
  const account = specPharmacist();
  if (account.email !== "e2e-account-lockout-native-pharmacist@helivanta.dev")
    throw new Error("native lockout account is not isolated");
  const file = resolve(__dirname, "../../dev/zitadel/secrets/native-staff-setup.pat");
  const info = lstatSync(file);
  if (
    !info.isFile() ||
    info.isSymbolicLink() ||
    (info.mode & 0o777) !== 0o600 ||
    info.size < 1 ||
    info.size > 8192
  )
    throw new Error("private local native setup credential unavailable");
  const pat = readFileSync(file, "utf8").trim();
  await signInNativeStaff(page, account, tenant);
  await page.waitForURL((url) => url.pathname === "/dashboard");
  const allowed = await page.request.get(permissionPath);
  expect(allowed.status()).toBe(200);
  const principal = (await allowed.json()) as { tenant_id: string; subject: string };
  expect(principal.tenant_id).toBe(tenant);
  if (!/^[A-Za-z0-9_-]{1,200}$/.test(principal.subject))
    throw new Error("normal native sign-in did not establish a bounded subject");
  const cookie = (await page.context().cookies()).find(
    (value) => value.name === "helivanta_session",
  );
  if (!cookie?.value) throw new Error("normal native sign-in did not establish a session");
  const oldCookie = `helivanta_session=${cookie.value}`;
  await page.context().clearCookies();
  const incorrect = await refusedSignIn(page, {
    email: account.email,
    password: `Wrong-local-${randomUUID()}!`,
  });

  async function nativeUser() {
    const response = await fetch(`${ZITADEL_ORIGIN}/v2/users/${principal.subject}`, {
      redirect: "error",
      signal: AbortSignal.timeout(10_000),
      headers: { Authorization: `Bearer ${pat}` },
    });
    expect(response.status).toBe(200);
    const { user } = await response.json();
    expect(user.userId).toBe(principal.subject);
    expect(user.details.resourceOwner).toBe(`helivanta-${tenant}`);
    expect(user.human.email.email).toBe(account.email);
    return user.state as string;
  }
  expect(await nativeUser()).toBe("USER_STATE_ACTIVE");
  expect(
    (await page.request.get(permissionPath, { headers: { Cookie: oldCookie } })).status(),
  ).toBe(200);
  const locked = await fetch(`${ZITADEL_ORIGIN}/v2/users/${principal.subject}/lock`, {
    method: "POST",
    redirect: "error",
    signal: AbortSignal.timeout(10_000),
    headers: { Authorization: `Bearer ${pat}`, "Content-Type": "application/json" },
    body: "{}",
  });
  expect(locked.status).toBe(200);
  await expect.poll(nativeUser, { timeout: 10_000 }).toBe("USER_STATE_LOCKED");
  expect(
    (await page.request.get(permissionPath, { headers: { Cookie: oldCookie } })).status(),
  ).toBe(401);
  const correctButLocked = await refusedSignIn(page, account);
  expect(correctButLocked).toEqual(incorrect);
  const absent = await refusedSignIn(page, {
    email: `absent-${randomUUID()}@helivanta.dev`,
    password: account.password,
  });
  expect(absent).toEqual(incorrect);

  // #855: an administrator unlocks the account from Workforce with a reason,
  // and the clinician signs in with the same password without waiting.
  const admin = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  const reviewer = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  try {
    const adminPage = await admin.newPage();
    const reviewerPage = await reviewer.newPage();
    const actor = await signedIn(adminPage, specAdmin());
    const review = await signedIn(reviewerPage, {
      email: "e2e-account-lockout-native-reviewer@helivanta.dev",
      password: account.password,
    });
    const hospital = randomUUID(),
      staff = randomUUID(),
      link = uuidv7();
    const root = `/api/v1/workforce/hospitals/${hospital}`;
    const name = `Synthetic lockout ${hospital.slice(0, 8)}`;
    const staffName = "Synthetic Locked Colleague";
    const put = (path: string, data: unknown) =>
      adminPage.request.put(path, { headers: actor.headers, data });
    expect((await put(root, { name })).status()).toBe(200);
    for (const subject of [actor.subject, review.subject])
      expect((await put(`${root}/access/${subject}`, { level: "manager" })).status()).toBe(200);
    expect(
      (
        await put(`${root}/staff/${staff}`, {
          employee_code: "NATIVE-LOCK-01",
          display_name: staffName,
          job_category: "pharmacist",
          employment_status: "active",
        })
      ).status(),
    ).toBe(200);
    const links = `${root}/staff/${staff}/login-links/${link}`;
    expect(
      (
        await put(links, {
          subject: principal.subject,
          reason: "Verified isolated lockout account",
        })
      ).status(),
    ).toBe(200);
    expect(
      (
        await reviewerPage.request.post(`${links}/decision`, {
          headers: review.headers,
          data: { expected_version: 1, decision: "approve", reason: "Independent identity review" },
        })
      ).status(),
    ).toBe(200);
    await adminPage.goto("/workforce");
    await adminPage.getByRole("combobox", { name: "Hospital", exact: true }).click();
    await adminPage.getByRole("option", { name, exact: true }).click();
    await adminPage
      .getByRole("button", { name: `Sign-in access for ${staffName}`, exact: true })
      .click();
    const lockedBadge = adminPage.getByText("Locked", { exact: true });
    await expect(lockedBadge).toBeVisible();
    await adminPage.getByRole("button", { name: "Unlock account", exact: true }).click();
    const dialog = adminPage.getByRole("dialog", { name: "Unlock account" });
    await expect(dialog).toContainText(
      `${staffName} can sign in again straight away. Their password and authenticator stay the same.`,
    );
    await dialog.getByLabel("Reason", { exact: true }).fill("Locked out during the shift");
    const unlocked = adminPage.waitForResponse(
      (response) =>
        response.request().method() === "PUT" &&
        new URL(response.url()).pathname.startsWith(`${root}/staff/${staff}/account-unlocks/`),
    );
    await dialog.getByRole("button", { name: "Unlock account", exact: true }).click();
    const answer = await unlocked;
    expect(answer.status()).toBe(200);
    expect((await answer.json()).result).toBe("completed");
    await expect(adminPage.getByText("Account unlocked")).toBeVisible();
    await expect(lockedBadge).toBeHidden();
    expect(await nativeUser()).toBe("USER_STATE_ACTIVE");
  } finally {
    await admin.close();
    await reviewer.close();
  }
  await page.context().clearCookies();
  await signInNativeStaff(page, account, tenant);
  await page.waitForURL((url) => url.pathname === "/dashboard");
});

async function signedIn(page: Page, account: Credentials) {
  await signInNativeStaff(page, account, tenant);
  await page.waitForURL((url) => url.pathname === "/dashboard");
  const response = await page.request.get(permissionPath);
  expect(response.status()).toBe(200);
  const { tenant_id, subject } = (await response.json()) as { tenant_id: string; subject: string };
  expect(tenant_id).toBe(tenant);
  return {
    subject,
    headers: { "X-Helivanta-Expected-Tenant": tenant_id, "X-Helivanta-Expected-Subject": subject },
  };
}
