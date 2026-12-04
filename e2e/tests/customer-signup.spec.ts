import { test, expect } from "@playwright/test";

test.beforeEach(async ({ page }) => {
  await page.route("**/api/v1/auth/signup?userId=*", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ state: "email_action_required" }),
    }),
  );
});

test("reopened verified email shows password setup without reusing its code", async ({ page }) => {
  await page.route("**/api/v1/auth/signup?userId=*", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ state: "password_action_required" }),
    }),
  );
  const writes: string[] = [];
  page.on("request", (request) => {
    if (request.method() === "POST" && request.url().includes("/auth/signup"))
      writes.push(request.url());
  });
  await page.goto("/signup/verify#phase=email&userId=owner-synthetic&code=used-proof");
  await expect(page.getByRole("heading", { name: "Your email is already verified" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Verify email" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Send password link" })).toBeVisible();
  expect(writes).toEqual([]);
  expect(new URL(page.url()).hash).toBe("");
});

// #1763 D4: once the workspace is ready the page starts the pinned sign-in at
// once, instead of a seven-second countdown. The API starts it (#915 D1):
// prompt=login, with freshness enforced by the callback's auth_time check
// rather than the browser flow's max_age=0.
test("password setup starts its confirmed workspace's sign-in at once", async ({ page }) => {
  const tenantId = "11111111-1111-4111-8111-111111111111";
  let passwordSet = false;
  let workspaceReady = false;
  await page.route("**/api/v1/auth/signup?userId=*", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(
        workspaceReady
          ? {
              state: "ready",
              name: "QA",
              kind: "hospital",
              tenantId,
              resourceId: "1aee9771-66c3-445c-8b3e-b18f472ca409",
            }
          : { state: passwordSet ? "provisioning" : "password_action_required" },
      ),
    }),
  );
  await page.route("**/api/v1/auth/signup/password", (route) => {
    passwordSet = true;
    return route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({ state: "provisioning" }),
    });
  });
  await page.route("**/oauth/v2/authorize?**", (route) =>
    route.fulfill({
      status: 200,
      contentType: "text/html",
      body: "<p>Captured sign-in request</p>",
    }),
  );
  const resumeMarks: string[] = [];
  await page.exposeFunction("recordSetupResume", (value: string) => resumeMarks.push(value));
  await page.addInitScript(() => {
    const set = Storage.prototype.setItem;
    Storage.prototype.setItem = function (key: string, value: string) {
      if (this === window.sessionStorage && key === "helivanta.setupResume")
        void (
          window as unknown as { recordSetupResume(v: string): Promise<void> }
        ).recordSetupResume(value);
      return set.call(this, key, value);
    };
  });
  await page.goto("/signup/verify#phase=password&userId=owner-synthetic&code=one-use-proof");
  const origin = new URL(page.url()).origin;
  await page.getByLabel("New password", { exact: true }).fill("Synthetic-password-only-42!");
  await page.getByLabel("Confirm password", { exact: true }).fill("Synthetic-password-only-42!");
  const preparing = page.waitForResponse(
    async (response) =>
      response.url().includes("/api/v1/auth/signup?userId=") &&
      (await response.json()).state === "provisioning",
  );
  await page.getByRole("button", { name: "Set password", exact: true }).click();
  await preparing;
  await expect(page.getByRole("heading", { name: "Setting up your workspace" })).toBeVisible();
  expect(new URL(page.url()).pathname).toBe("/signup/verify");
  workspaceReady = true;
  const authorize = page.waitForRequest(
    (request) => new URL(request.url()).pathname === "/oauth/v2/authorize",
  );
  const url = new URL((await authorize).url());
  expect(url.searchParams.get("scope")?.split(" ")).toContain(
    `urn:zitadel:iam:org:id:helivanta-${tenantId}`,
  );
  expect(url.searchParams.get("prompt")).toBe("login");
  expect(url.searchParams.get("redirect_uri")).toBe(
    new URL("/api/v1/auth/oidc/callback", origin).toString(),
  );
  // #1778: the tab is marked so /login resumes the session the server parked.
  // Recorded as it is written: by now the page has left for the authorize URL.
  expect(resumeMarks).toEqual(["signup"]);
});

test("new tenant signup requires its own account instead of adopting another organisation's user", async ({
  page,
}) => {
  await page.route("**/api/v1/auth/signup", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ state: "email_action_required" }),
    }),
  );
  await page.goto("/signup");
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeFocused();
  await expect(page.getByRole("button", { name: "Continue with an existing account" })).toHaveCount(
    0,
  );
});

test("ready workspace sign-in pins the native organisation with PKCE", async ({ page }) => {
  const tenant = "11111111-1111-4111-8111-111111111111";
  await page.route("**/api/v1/auth/signup", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        state: "ready",
        name: "TEST Hospital",
        kind: "hospital",
        tenantId: tenant,
        resourceId: "0199e000-0000-7000-8000-000000000010",
      }),
    }),
  );
  await page.route("**/oauth/v2/authorize?**", (route) =>
    route.fulfill({
      status: 200,
      contentType: "text/html",
      body: "<p>Captured sign-in request</p>",
    }),
  );
  await page.goto("/signup");
  const origin = new URL(page.url()).origin;
  const authorization = page.waitForRequest(
    (request) => new URL(request.url()).pathname === "/oauth/v2/authorize",
  );
  await page.getByRole("button", { name: "Open workspace" }).click();
  const url = new URL((await authorization).url());
  expect(url.searchParams.get("scope")?.split(" ")).toContain(
    `urn:zitadel:iam:org:id:helivanta-${tenant}`,
  );
  // Started by the API (#915): prompt=login and its auth_time check force a
  // fresh authentication, and the code returns to the API's own callback.
  expect(url.searchParams.get("prompt")).toBe("login");
  expect(url.searchParams.get("code_challenge_method")).toBe("S256");
  expect(url.searchParams.get("code_challenge")).toBeTruthy();
  expect(url.searchParams.get("redirect_uri")).toBe(
    new URL("/api/v1/auth/oidc/callback", origin).toString(),
  );
});

test("new owners can reach signup and choose their own independent pharmacy", async ({ page }) => {
  await page.goto("/signup");
  await expect(page.getByText("Step 1 of 2")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Your organisation", exact: true })).toBeVisible();
  await page.getByRole("combobox", { name: "Workspace type" }).click();
  await page.getByRole("option", { name: "Independent pharmacy" }).click();
  await page.getByRole("combobox", { name: "State" }).click();
  await page.getByRole("option", { name: "Odisha" }).click();
  // #1767 D3: contacts and addresses are asked for after sign-in, not here.
  await expect(page.getByLabel("Head office address line 1")).toHaveCount(0);
  await expect(page.getByLabel("Organisation phone")).toHaveCount(0);
  await expect(page.getByLabel("Owner email")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Continue" })).toBeVisible();
  await expect(page.getByText("Self-service signup is coming soon")).toHaveCount(0);
});

test("signup never reports readiness when its provisioner is unavailable", async ({ page }) => {
  await page.route("**/api/v1/auth/signup", (route) =>
    route.fulfill({
      status: 503,
      contentType: "application/json",
      body: JSON.stringify({
        error: "onboarding_unavailable",
        message: "Workspace setup is temporarily unavailable.",
      }),
    }),
  );
  await page.goto("/signup");
  await expect(page.getByText("Workspace setup is unavailable. Try again.")).toBeVisible();
  await expect(page.getByText(/is ready$/)).toHaveCount(0);
});

test("pharmacy signup validates both steps and preserves the submission after a temporary refusal", async ({
  page,
}) => {
  const submissions: unknown[] = [];
  await page.route("**/api/v1/auth/signup", async (route) => {
    if (route.request().method() !== "POST")
      return route.fulfill({ json: { state: "not_started" } });
    submissions.push(route.request().postDataJSON());
    return route.fulfill(
      submissions.length === 1
        ? {
            status: 503,
            json: { error: "onboarding_unavailable", message: "Synthetic temporary refusal" },
          }
        : { status: 202, json: { state: "provisioning" } },
    );
  });
  await page.goto("/signup");
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByText("Enter your organisation's name.", { exact: true })).toBeVisible();
  await expect(page.getByText("Step 1 of 2")).toBeVisible();
  expect(submissions).toEqual([]);

  await page.getByLabel("Organisation name").fill("SYN Pharmacy onboarding validation");
  await page.getByRole("combobox", { name: "Workspace type" }).click();
  await page.getByRole("option", { name: "Independent pharmacy" }).click();
  await page.getByRole("combobox", { name: "State", exact: true }).click();
  await page.getByRole("option", { name: "Odisha", exact: true }).click();
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  await expect(page.getByText("Enter your given name.", { exact: true })).toBeVisible();
  await expect(page.getByText("Enter your family name.", { exact: true })).toBeVisible();
  await expect(page.getByText("Enter a valid email address.", { exact: true })).toBeVisible();
  expect(submissions).toEqual([]);

  await page.getByLabel("Given name").fill("Synthetic");
  await page.getByLabel("Family name").fill("Owner");
  await page.getByLabel("Owner email").fill("invalid-email");
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  await expect(page.getByText("Enter a valid email address.", { exact: true })).toBeVisible();
  expect(submissions).toEqual([]);
  await page.getByLabel("Owner email").fill("owner@example.test");
  await page.getByRole("button", { name: "Back", exact: true }).click();
  await expect(page.getByLabel("Organisation name")).toHaveValue(
    "SYN Pharmacy onboarding validation",
  );
  await expect(page.getByRole("combobox", { name: "Workspace type" })).toHaveText(
    "Independent pharmacy",
  );
  await expect(page.getByRole("combobox", { name: "State", exact: true })).toHaveText("Odisha");
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  await expect(
    page.getByRole("alert").filter({ hasText: "We could not submit your workspace." }),
  ).toBeVisible();
  await expect(page.getByLabel("Given name")).toHaveValue("Synthetic");
  await expect(page.getByLabel("Family name")).toHaveValue("Owner");
  await expect(page.getByLabel("Owner email")).toHaveValue("owner@example.test");
  await expect(page.getByRole("heading", { name: "Setting up your workspace" })).toHaveCount(0);
  expect(submissions).toHaveLength(1);

  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Setting up your workspace" })).toBeVisible();
  const expected = {
    name: "SYN Pharmacy onboarding validation",
    kind: "pharmacy",
    countryCode: "IN",
    stateCode: "OD",
    owner: { givenName: "Synthetic", familyName: "Owner", email: "owner@example.test" },
  };
  expect(submissions).toEqual([expected, expected]);
});

for (const kind of ["hospital", "pharmacy"] as const) {
  test(`${kind} signup takes two steps and sends no organisation profile`, async ({ page }) => {
    let submitted: unknown;
    await page.route("**/api/v1/auth/signup", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      submitted = route.request().postDataJSON();
      await route.fulfill({
        status: 202,
        contentType: "application/json",
        body: JSON.stringify({ state: "provisioning" }),
      });
    });
    await page.goto("/signup");
    await page.getByLabel("Organisation name").fill("TEST Signup Organisation");
    if (kind === "pharmacy") {
      await page.getByRole("combobox", { name: "Workspace type" }).click();
      await page.getByRole("option", { name: "Independent pharmacy" }).click();
    }
    await page.getByRole("combobox", { name: "State" }).click();
    await page.getByRole("option", { name: "Odisha" }).click();
    await page.getByRole("button", { name: "Continue" }).click();
    await expect(page.getByRole("heading", { name: "You", exact: true })).toBeFocused();
    await expect(page.getByText("Step 2 of 2")).toBeVisible();
    await page.getByLabel("Given name").fill("Test");
    await page.getByRole("button", { name: "Back" }).click();
    await expect(page.getByLabel("Organisation name")).toHaveValue("TEST Signup Organisation");
    await page.getByRole("button", { name: "Continue" }).click();
    await expect(page.getByLabel("Given name")).toHaveValue("Test");
    await page.getByLabel("Family name").fill("Owner");
    await page.getByLabel("Owner email").fill("owner@example.test");
    await page.getByRole("button", { name: "Create workspace" }).click();
    await expect
      .poll(() => submitted)
      .toEqual({
        name: "TEST Signup Organisation",
        kind,
        countryCode: "IN",
        stateCode: "OD",
        owner: { givenName: "Test", familyName: "Owner", email: "owner@example.test" },
      });
    await expect(page.getByRole("heading", { name: "Setting up your workspace" })).toBeVisible();
  });
}

test("expired email proof offers a new verification link without up-front delivery limits", async ({
  page,
}) => {
  const deliveries: string[] = [];
  await page.route("**/api/v1/auth/signup/verify-email", (route) =>
    route.fulfill({
      status: 400,
      contentType: "application/json",
      body: JSON.stringify({ error: "invalid_request", message: "Invalid proof" }),
    }),
  );
  await page.route("**/api/v1/auth/signup/*-link", (route) => {
    deliveries.push(new URL(route.request().url()).pathname);
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ state: "email_action_required" }),
    });
  });
  await page.goto("/signup/verify#phase=email&userId=owner-synthetic&code=expired-proof");
  // #1762: the email limits are told only when a resend is refused, never up front.
  await expect(page.getByText(/emails per hour/)).toHaveCount(0);
  await expect.poll(() => new URL(page.url()).hash).toBe("");
  expect(deliveries).toEqual([]);
  // #1767: no resend control until the link is refused.
  await expect(page.getByRole("button", { name: "Send a new link" })).toHaveCount(0);
  // #1763: the email link opens the password form; submitting it is the proof.
  await page.getByLabel("New password", { exact: true }).fill("Synthetic-password-only-42!");
  await page.getByLabel("Confirm password", { exact: true }).fill("Synthetic-password-only-42!");
  await page.getByRole("button", { name: "Set password", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "This link has expired" })).toHaveText(
    "This link has expired or was already used.",
  );
  await page.getByRole("button", { name: "Send a new link" }).click();
  await expect.poll(() => deliveries).toEqual(["/api/v1/auth/signup/email-link"]);
  await expect(page.getByRole("status")).toContainText("If this address can receive email");
});

test("another workspace opens a blank signup without provisioning or deleting the existing one", async ({
  page,
}) => {
  let fresh = false;
  const commands: string[] = [];
  await page.route("**/api/v1/auth/signup**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() === "POST") {
      commands.push(path);
      expect(path).toBe("/api/v1/auth/signup/new");
      expect(request.postDataJSON()).toEqual({});
      fresh = true;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(
        fresh
          ? { state: "not_started" }
          : {
              state: "ready",
              name: "Existing hospital",
              kind: "hospital",
              tenantId: "11111111-1111-4111-8111-111111111111",
              resourceId: "0199e000-0000-7000-8000-000000000010",
            },
      ),
    });
  });
  await page.goto("/signup");
  await page.getByRole("button", { name: "Create another workspace" }).click();
  await expect(page.getByRole("heading", { name: "Your organisation", exact: true })).toBeFocused();
  await expect(page.getByLabel("Organisation name")).toHaveValue("");
  expect(commands).toEqual(["/api/v1/auth/signup/new"]);
});
