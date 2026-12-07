import { expect, test, type Page } from "@playwright/test";

// The recovery page reads the sign-in request to learn whether it names an
// organisation (#1939). Scoped unless a test passes another scope.
async function stubSignInRequest(page: Page, scope: string[]) {
  await page.route("**/api/v1/auth/login/request/*", (route) =>
    route.fulfill({
      json: {
        id: "V2_recovery",
        client_id: "synthetic-recovery-client",
        redirect_uri: "http://localhost/api/v1/auth/oidc/callback",
        scope,
        policies: { allow_password: true, second_factors: [], ignore_unknown_usernames: false },
      },
    }),
  );
}
const SCOPED = ["openid", "urn:zitadel:iam:org:id:helivanta-11111111-1111-4111-8111-111111111111"];

test.beforeEach(async ({ page }) => {
  await stubSignInRequest(page, SCOPED);
});

// Browser consumer contracts with a stubbed owner. Native reset/new-password
// sign-in and retained owner commands require separate deployed acceptance.
test("an uncertain password is never resubmitted after refresh or reload", async ({ page }) => {
  let state = "ready";
  const writes: { action: string; body: Record<string, string> }[] = [];
  await page.route("**/api/v1/auth/password-recovery**", async (route) => {
    const request = route.request();
    const action = new URL(request.url()).pathname.split("/").at(-1)!;
    if (request.method() === "GET") {
      await route.fulfill({ status: 200, json: { state } });
      return;
    }
    writes.push({ action, body: request.postDataJSON() });
    if (action === "prepare") state = "prepared";
    if (action === "cancel") state = "cancelled";
    if (action === "password") {
      await route.fulfill({ status: 503, json: { error: "password_recovery_unavailable" } });
      return;
    }
    await route.fulfill({ status: 200, json: { state } });
  });
  await page.goto("/recover-password?authRequest=V2_recovery");
  await expect(page.getByRole("heading", { name: "Recover your password" })).toBeVisible();
  // The form follows the verified status without a click (#1947 D1).
  await page.getByLabel("New password", { exact: true }).fill("Synthetic-password-only-42!");
  await page
    .getByLabel("Confirm new password", { exact: true })
    .fill("Synthetic-password-only-42!");
  await page.getByRole("button", { name: "Set new password" }).click();
  await expect(page.getByText(/couldn't confirm whether that worked/i)).toBeVisible();
  await expect(page.getByLabel("New password", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Check again" }).click();
  await expect(page.getByRole("button", { name: "Cancel and start again" })).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("New password", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Cancel and start again" }).click();
  // Cancelled is a new decision point: one fresh command and its form.
  await expect(page.getByLabel("New password", { exact: true })).toBeVisible();
  expect(writes.map(({ action }) => action)).toEqual(["prepare", "password", "cancel", "prepare"]);
  expect(writes[0]?.body).not.toHaveProperty("password");
  expect(writes[1]?.body.command_id).toBe(writes[0]?.body.command_id);
  expect(writes[2]?.body).toEqual({});
  expect(writes[3]?.body.command_id).not.toBe(writes[0]?.body.command_id);
  expect(
    await page.evaluate(() => JSON.stringify([window.localStorage, window.sessionStorage])),
  ).not.toContain("Synthetic-password-only-42!");
});

test("verified mailbox recovery stops resends and completes through a prepared password attempt", async ({
  page,
}) => {
  let verified = false;
  let state = "ready";
  const writes: string[] = [];
  await page.route("**/api/v1/auth/password-recovery**", async (route) => {
    const request = route.request();
    const action = new URL(request.url()).pathname.split("/").at(-1)!;
    if (request.method() === "GET") {
      await route.fulfill(
        verified
          ? { status: 200, json: { state } }
          : { status: 404, json: { error: "password_recovery_expired" } },
      );
      return;
    }
    if (action === "adopt") {
      // No recovery-purpose proof in this browser: the scoped page sends its own code.
      await route.fulfill({ status: 404, json: { error: "password_recovery_expired" } });
      return;
    }
    writes.push(action);
    if (action === "password-recovery") {
      await route.fulfill({ status: 202, json: { state: "check_email" } });
      return;
    }
    if (action === "verify") {
      expect(request.postDataJSON()).toEqual({ code: "01234567" });
      verified = true;
      await route.fulfill({ status: 200, json: { state: "verified" } });
      return;
    }
    state = action === "prepare" ? "prepared" : "completed";
    await route.fulfill({ status: 200, json: { state } });
  });
  await page.goto("/recover-password?authRequest=V2_recovery");
  await page.getByLabel("Email", { exact: true }).fill("person@example.test");
  await page.getByRole("button", { name: "Send recovery code" }).click();
  const code = page.getByRole("group", { name: "Recovery email code" });
  await expect(code.getByRole("textbox")).toHaveCount(8);
  await code.getByRole("textbox", { name: "Digit 1", exact: true }).pressSequentially("01234567");
  await expect(page.getByRole("button", { name: "Send a new code" })).toHaveCount(0);
  await page.getByLabel("New password", { exact: true }).fill("Synthetic-password-only-42!");
  await page
    .getByLabel("Confirm new password", { exact: true })
    .fill("Synthetic-password-only-42!");
  await page.getByRole("button", { name: "Set new password" }).click();
  await expect(page.getByRole("heading", { name: "Password updated" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Sign in", exact: true })).toHaveAttribute(
    "href",
    "/login?authRequest=V2_recovery",
  );
  expect(writes).toEqual(["password-recovery", "verify", "prepare", "password"]);
});

test("unscoped forgotten password sends one code and chooses the only account (#1939)", async ({
  page,
}) => {
  await stubSignInRequest(page, ["openid"]);
  const tenant = "22222222-2222-4222-8222-222222222222";
  let adopted = false;
  let state = "ready";
  const writes: { action: string; body: Record<string, string> }[] = [];
  await page.route("**/api/v1/auth/accounts**", async (route) => {
    const request = route.request();
    const action = new URL(request.url()).pathname.split("/").at(-1)!;
    if (request.method() === "GET") {
      await route.fulfill({
        json: {
          accounts: [{ tenantId: tenant, name: "Test hospital", account: "person@example.test" }],
        },
      });
      return;
    }
    writes.push({ action, body: request.postDataJSON() });
    await route.fulfill(
      action === "verify"
        ? { status: 200, json: { state: "verified" } }
        : { status: 202, json: { state: "check_email" } },
    );
  });
  await page.route("**/api/v1/auth/password-recovery**", async (route) => {
    const request = route.request();
    const action = new URL(request.url()).pathname.split("/").at(-1)!;
    if (request.method() === "GET") {
      await route.fulfill(
        adopted
          ? { status: 200, json: { state } }
          : { status: 404, json: { error: "password_recovery_expired" } },
      );
      return;
    }
    writes.push({ action, body: request.postDataJSON() });
    if (action === "adopt") {
      adopted = true;
      await route.fulfill({ status: 200, json: { state: "verified" } });
      return;
    }
    state = action === "prepare" ? "prepared" : "completed";
    await route.fulfill({ status: 200, json: { state } });
  });
  await page.goto("/recover-password?authRequest=V2_recovery");
  await expect(
    page.getByText("Enter the email for your account. We'll send a code to check it's yours."),
  ).toBeVisible();
  await page.getByLabel("Email", { exact: true }).fill("person@example.test");
  await page.getByRole("button", { name: "Send code" }).click();
  const code = page.getByRole("group", { name: "Email verification code" });
  await code.getByRole("textbox", { name: "Digit 1", exact: true }).pressSequentially("01234567");
  await page.getByLabel("New password", { exact: true }).fill("Synthetic-password-only-42!");
  await page
    .getByLabel("Confirm new password", { exact: true })
    .fill("Synthetic-password-only-42!");
  await page.getByRole("button", { name: "Set new password" }).click();
  await expect(page.getByRole("heading", { name: "Password updated" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Sign in", exact: true })).toHaveAttribute(
    "href",
    "/login?authRequest=V2_recovery",
  );
  expect(writes.map(({ action }) => action)).toEqual([
    "accounts",
    "verify",
    "adopt",
    "prepare",
    "password",
  ]);
  expect(writes[0]?.body).toEqual({ email: "person@example.test", purpose: "password_recovery" });
  expect(writes[2]?.body).toMatchObject({ auth_request_id: "V2_recovery", tenant_id: tenant });
});
