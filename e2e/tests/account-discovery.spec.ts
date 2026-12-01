import { expect, test } from "@playwright/test";

// #1947 D3/D4: the unscoped card offers Sign in and Forgot password? only, and
// an old finder bookmark is decided like plain /login, so it lands on the card.
test("the unscoped card has one recovery link and old finder bookmarks reach it", async ({
  page,
}) => {
  await page.goto("/login");
  await expect(page.getByLabel("Email or username", { exact: true })).toBeVisible();
  // One Forgot-password flow for both cards (#1939).
  await expect(page.getByRole("link", { name: "Forgot password?" })).toHaveAttribute(
    "href",
    /^\/recover-password\?authRequest=/,
  );
  await expect(page.getByRole("link", { name: "Find my accounts by email" })).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "Remember my username" })).toHaveCount(0);
  await page.goto("/login?find=accounts");
  await expect(page.getByLabel("Email or username", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Email", { exact: true })).toHaveCount(0);
});

// Browser consumer-contract tests: the mailbox/identity owner is stubbed here.
// Owner proof, eligibility and rate-limit behavior is tested with PostgreSQL in its CI.
test("email discovery keeps choices private until proof and shows named accounts", async ({
  page,
}) => {
  const tenant = "11111111-1111-4111-8111-111111111111";
  await page.route("**/api/v1/auth/accounts", (route) =>
    route.fulfill({
      status: route.request().method() === "POST" ? 202 : 200,
      json:
        route.request().method() === "POST"
          ? { state: "check_email" }
          : {
              accounts: [
                { tenantId: tenant, name: "Test hospital", account: "person@example.test" },
                {
                  tenantId: "22222222-2222-4222-8222-222222222222",
                  name: "Test independent pharmacy",
                  account: "person@example.test",
                },
              ],
            },
    }),
  );
  await page.route("**/api/v1/auth/accounts/verify", (route) =>
    route.fulfill({ status: 200, json: { state: "verified" } }),
  );
  // The emailed code is now only the unscoped recovery step (#1939, #1947 D4).
  await page.route("**/api/v1/auth/login/request/*", (route) =>
    route.fulfill({
      json: {
        id: "V2_recovery",
        client_id: "synthetic-recovery-client",
        redirect_uri: "http://localhost/api/v1/auth/oidc/callback",
        scope: ["openid"],
        policies: { allow_password: true, second_factors: [], ignore_unknown_usernames: false },
      },
    }),
  );
  await page.route("**/api/v1/auth/password-recovery**", (route) =>
    route.fulfill({ status: 404, json: { error: "password_recovery_expired" } }),
  );
  await page.goto("/recover-password?authRequest=V2_recovery");
  await expect(page.getByLabel("Workspace ID")).toHaveCount(0);
  await expect(page.getByText("Test hospital")).toHaveCount(0);
  await page.getByLabel("Email", { exact: true }).fill("person@example.test");
  await page.getByRole("button", { name: "Send code", exact: true }).click();
  await expect(page.getByText("Test hospital")).toHaveCount(0);
  // The code is MfaCodeForm's digit group (#1854 D2); it submits on the eighth digit.
  await page
    .getByRole("group", { name: "Email verification code", exact: true })
    .getByRole("textbox", { name: "Digit 1", exact: true })
    .pressSequentially("12345678");
  await expect(page.getByRole("heading", { name: "Choose an account" })).toBeVisible();
  await expect(page.getByRole("button", { name: /Test hospital/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /Test independent pharmacy/ })).toBeVisible();
});
