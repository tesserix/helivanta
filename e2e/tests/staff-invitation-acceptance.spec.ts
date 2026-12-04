import { expect, test, type Page } from "@playwright/test";

// Browser consumer contract for a Workforce sign-in invitation (#1948) with
// the identity owner stubbed at the proxy. The e2e stack runs no identity
// owner, so the real invite → email → password → authenticator → dashboard
// journey needs the pilot's live acceptance (spec section 8).
const invitation = "019a7777-7777-7777-8777-777777777777";
const ticket = "A".repeat(43);

async function stubSetup(page: Page, completion: { pending: boolean }) {
  const actions: string[] = [];
  await page.route("**/api/v1/auth/staff-setup/*", async (route) => {
    const action = new URL(route.request().url()).pathname.split("/").at(-1)!;
    actions.push(action);
    if (action === "status") {
      await route.fulfill({
        json: {
          state: "email_action_required",
          invitation_id: invitation,
          phase: "email",
          expires_at: new Date(Date.now() + 30 * 60_000).toISOString(),
        },
      });
      return;
    }
    await route.fulfill({
      json: { state: "complete" },
      headers: completion.pending ? { "Helivanta-Workspace-Access": "pending" } : {},
    });
  });
  return actions;
}

async function setPassword(page: Page) {
  await page.goto(
    `/staff/accept#invitation=${invitation}&ticket=${ticket}&phase=email&code=synthetic-code`,
  );
  await expect(page.getByRole("heading", { name: "Choose your password" })).toBeVisible();
  await page.getByLabel("New password", { exact: true }).fill("Synthetic-password-only-42!");
  await page.getByLabel("Confirm password", { exact: true }).fill("Synthetic-password-only-42!");
  await page.getByRole("button", { name: "Set password" }).click();
}

test("an invitation that can no longer give access shows pending and never signs in", async ({
  page,
}) => {
  const actions = await stubSetup(page, { pending: true });
  const signIns: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.startsWith("/api/v1/auth/oidc"))
      signIns.push(request.url());
  });
  await setPassword(page);
  await expect(page.getByRole("heading", { name: "Your account is ready" })).toBeVisible();
  await expect(
    page.getByText(
      "Your administrator hasn't finished giving you access to this workspace. Ask them to check your invitation.",
    ),
  ).toBeVisible();
  await expect(page.getByText(/will confirm your staff access/)).toHaveCount(0);
  await expect(page).toHaveURL(/\/staff\/accept/);
  expect(actions).toEqual(["status", "email"]);
  expect(signIns).toEqual([]);
});
