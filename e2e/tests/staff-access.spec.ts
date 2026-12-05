import { test, expect } from "@playwright/test";
import { randomBytes, randomUUID } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { uuidv7 } from "./support/pharmacy";
import { ZITADEL_ORIGIN } from "./support/hosts";
import { login, specPharmacist } from "./support/login";

test("tenant administrator can open the reviewed assignment workspace", async ({ page }) => {
  await login(page);
  const assignments = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/v1/iam/assignment-proposals",
  );
  await page.goto("/workforce/access");
  const response = await assignments;
  expect(response.status()).toBe(200);
  expect(response.headers()["cache-control"]).toContain("no-store");
  await expect(page.getByRole("heading", { name: "Staff access", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Refresh assignments" })).toBeEnabled();
  await page.getByRole("button", { name: "Propose assignment", exact: true }).click();
  await expect(page.getByRole("form", { name: "Propose assignment" })).toBeVisible();
  await page.getByRole("button", { name: "Submit proposal" }).click();
  await expect(page.getByLabel("Staff account", { exact: true })).toHaveAttribute(
    "aria-invalid",
    "true",
  );
  await expect(page.getByLabel("Reason", { exact: true })).toHaveAttribute("aria-invalid", "true");
  await expect(page.getByRole("button", { name: "Close form" })).toBeEnabled();
});

test("a member without assignment administration sees a restricted state", async ({ page }) => {
  const privateRequests: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.startsWith("/api/v1/iam/assignment-proposals"))
      privateRequests.push(request.url());
  });
  await login(page, specPharmacist());
  await page.goto("/workforce/access");
  await expect(
    page.getByText("Assignment administration is not available for this account."),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Propose assignment", exact: true })).toHaveCount(
    0,
  );
  await expect(page.getByRole("button", { name: "Approve", exact: true })).toHaveCount(0);
  expect(privateRequests).toHaveLength(0);
  await expect(page.getByRole("form", { name: "Staff membership enrollment" })).toHaveCount(0);
});

test("an owner prepares hospital assignments through qualified Staff discovery", async ({
  page,
}) => {
  await login(page);
  const permissions = await page.request.get("/api/v1/iam/me/permissions");
  expect(permissions.status()).toBe(200);
  const account = (await permissions.json()) as { tenant_id: string; subject: string };
  const hospital = randomUUID();
  const name = `Synthetic assignment hospital ${hospital.slice(0, 8)}`;
  const created = await page.request.put(`/api/v1/workforce/hospitals/${hospital}`, {
    headers: {
      "X-Helivanta-Expected-Tenant": account.tenant_id,
      "X-Helivanta-Expected-Subject": account.subject,
    },
    data: { name },
  });
  expect(created.status()).toBe(200);
  await page.goto("/workforce/access");
  await page.getByRole("button", { name: `Open ${name}`, exact: true }).click();
  const selection = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname ===
      `/api/v1/iam/hospitals/${hospital}/assignment-target-choices`,
  );
  await page.getByRole("button", { name: "Prepare assignment", exact: true }).click();
  const response = await selection;
  expect(response.status()).toBe(200);
  expect(response.headers()["cache-control"]).toContain("no-store");
  expect(await response.json()).toEqual({ data: [], page: { has_more: false, next_cursor: null } });
  await expect(
    page.getByRole("heading", { name: "Choose a colleague", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("No eligible colleagues on this page.", { exact: true }),
  ).toBeVisible();
  const preparation = page.getByRole("region", { name: "Choose staff for assignment" });
  await expect(
    preparation.getByLabel(/account ID|Staff ID|membership epoch|department ID/i),
  ).toHaveCount(0);
  await expect(
    preparation.getByRole("button", { name: "Submit proposal", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "Close preparation", exact: true }).click();
  await expect(page.getByRole("button", { name: "Prepare assignment", exact: true })).toBeVisible();
});

test("administrator first-enrolls a verified identity without business permissions", async ({
  page,
  browser,
}) => {
  // Authorized local setup, not evidence of a recipient verifying contact.
  const issuer = new URL(ZITADEL_ORIGIN);
  if (
    !["localhost", "127.0.0.1", "[::1]"].includes(issuer.hostname) &&
    !issuer.hostname.endsWith(".localhost")
  )
    throw new Error("Enrollment fixtures require a local identity provider.");
  const secretDir = resolve(__dirname, "../../dev/zitadel/secrets");
  const pat = readFileSync(join(secretDir, "helivanta-seed.pat"), "utf8").trim();
  const tenant = "11111111-1111-1111-1111-111111111111";
  const organizationId = `helivanta-${tenant}`;
  const existingOrg = await fetch(`${ZITADEL_ORIGIN}/admin/v1/orgs/${organizationId}`, {
    headers: { Authorization: `Bearer ${pat}` },
  });
  if (existingOrg.status === 404) {
    const createdOrg = await fetch(`${ZITADEL_ORIGIN}/v2/organizations`, {
      method: "POST",
      headers: { Authorization: `Bearer ${pat}`, "Content-Type": "application/json" },
      body: JSON.stringify({
        organizationId,
        name: `[${tenant}] Synthetic enrollment tenant`,
        admins: [
          {
            human: {
              userId: `owner-${tenant}`,
              username: `owner-${tenant}`,
              profile: { givenName: "Synthetic", familyName: "Tenant Owner" },
              email: { email: `e2e-org-owner-${randomUUID()}@helivanta.dev`, isVerified: true },
            },
          },
        ],
      }),
    });
    expect(createdOrg.ok, `Synthetic tenant creation status ${createdOrg.status}`).toBe(true);
  } else {
    expect(existingOrg.ok, `Synthetic tenant read status ${existingOrg.status}`).toBe(true);
  }
  const email = `e2e-enrollment-${randomUUID()}@helivanta.dev`;
  const familyName = `Enrollment ${randomUUID()}`;
  const displayName = `Synthetic ${familyName}`;
  const password = randomBytes(24).toString("base64url") + "Aa1!";
  const foreign = await fetch(`${ZITADEL_ORIGIN}/v2/users/human`, {
    method: "POST",
    headers: { Authorization: `Bearer ${pat}`, "Content-Type": "application/json" },
    body: JSON.stringify({
      username: `foreign-${randomUUID()}`,
      profile: { givenName: "Synthetic", familyName: "Foreign" },
      email: { email, isVerified: true },
      password: { password, changeRequired: false },
    }),
  });
  expect(foreign.ok, `Synthetic foreign identity creation status ${foreign.status}`).toBe(true);
  const foreignIdentity = (await foreign.json()) as { userId: string };
  expect(foreignIdentity.userId).toBeTruthy();
  const created = await fetch(`${ZITADEL_ORIGIN}/v2/users/human`, {
    method: "POST",
    headers: { Authorization: `Bearer ${pat}`, "Content-Type": "application/json" },
    body: JSON.stringify({
      organization: { orgId: organizationId },
      username: email,
      profile: { givenName: "Synthetic", familyName },
      email: { email, isVerified: true },
      password: { password, changeRequired: false },
    }),
  });
  expect(created.ok, `Synthetic identity creation status ${created.status}`).toBe(true);
  const identity = (await created.json()) as { userId?: string };
  if (!identity.userId)
    throw new Error("Synthetic identity creation did not return its account ID.");
  const subject = identity.userId;
  const nativeUser = await fetch(`${ZITADEL_ORIGIN}/v2/users/${subject}`, {
    headers: { Authorization: `Bearer ${pat}` },
  });
  expect(nativeUser.ok).toBe(true);
  expect(
    ((await nativeUser.json()) as { user: { details: { resourceOwner: string } } }).user.details
      .resourceOwner,
  ).toBe(organizationId);

  writeFileSync(
    join(secretDir, `staff-enrollment-${randomUUID()}.json`),
    JSON.stringify({ email, password, subject, synthetic: true }, null, 2) + "\n",
    { mode: 0o600, flag: "wx" },
  );
  const context = await browser.newContext();
  try {
    await login(page);
    await page.goto("/workforce/access");
    await expect(page.getByLabel("Existing account ID", { exact: true })).toHaveCount(0);
    await expect(page.getByText(/Start with verified Staff account setup/)).toBeVisible();
    const actorResponse = await page.request.get("/api/v1/iam/me/permissions");
    expect(actorResponse.status()).toBe(200);
    const actor = (await actorResponse.json()) as { tenant_id: string; subject: string };
    const headers = {
      "X-Helivanta-Expected-Tenant": actor.tenant_id,
      "X-Helivanta-Expected-Subject": actor.subject,
    };
    const presentation = await page.request.post("/api/v1/iam/account-presentations", {
      headers,
      data: { subjects: [subject, foreignIdentity.userId] },
    });
    expect(presentation.status()).toBe(200);
    expect((await presentation.json()).data).toEqual([
      { subject, available: true, name: displayName, email, roles: [] },
    ]);
    const rejected = await page.request.put(`/api/v1/iam/membership-enrollments/${uuidv7()}`, {
      headers,
      data: {
        subject: foreignIdentity.userId,
        reason: "Reject a same-email foreign organisation account",
      },
    });
    expect(rejected.status()).toBe(409);
    const legacyStatus = await page.evaluate(
      async ({ subject, tenantId }) => {
        const response = await fetch("/api/v1/iam/members", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json", "X-Helivanta-Expected-Tenant": tenantId },
          body: JSON.stringify({ subject, role_key: "staff_member" }),
        });
        return response.status;
      },
      { subject: foreignIdentity.userId, tenantId: tenant },
    );
    expect(legacyStatus).toBe(409);
    const response = await page.request.put(`/api/v1/iam/membership-enrollments/${uuidv7()}`, {
      headers,
      data: { subject, reason: "Synthetic verified account first enrollment" },
    });
    expect(response.status()).toBe(202);
    const enrollment = (await response.json()) as {
      subject: string;
      id: string;
      membership_id: string;
    };
    expect(enrollment.subject).toBe(subject);
    await page.reload();
    const history = page.getByRole("region", { name: "Enrollment history", exact: true });
    await expect(history.getByText(displayName, { exact: true })).toBeVisible({
      timeout: 20_000,
    });
    await expect(history).not.toContainText(enrollment.id);
    await expect(history).not.toContainText(enrollment.membership_id);
    await expect(page.getByText(subject, { exact: false })).toHaveCount(0);
    await expect(page.getByText(foreignIdentity.userId, { exact: false })).toHaveCount(0);
    const member = await context.newPage();
    await expect(async () => {
      await login(member, { email, password });
    }).toPass({ timeout: 30000 });
    const after = await member.request.get("/api/v1/iam/me/permissions");
    expect(after.status()).toBe(200);
    expect((await after.json()).data).toEqual([]);
  } finally {
    await context.close();
  }
});

test("native operating access opens qualified employer discovery without legacy catalogues", async ({
  page,
}) => {
  await login(page);
  // login() lands on the dashboard, whose own requests (the organisation
  // details prompt lists pharmacies, #1767) can still be in flight. Leave for
  // the public home page, which starts none, so only operating access's own
  // requests are recorded.
  await page.goto("/");
  await page.waitForLoadState("load");
  const legacy: string[] = [];
  page.on("request", (request) => {
    const path = new URL(request.url()).pathname;
    if (
      path.startsWith("/api/v1/supply/parties") ||
      path.startsWith("/api/v1/pharmacy/pharmacies") ||
      path.includes("/account-links")
    )
      legacy.push(path);
  });
  const discovery = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/api/v1/workforce/operating-authority-scopes",
  );
  await page.goto("/workforce/operating-access");
  const response = await discovery;
  expect(response.status()).toBe(200);
  expect(response.headers()["cache-control"]).toContain("no-store");
  await expect(
    page.getByRole("heading", { name: "Independent Staff access", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Choose an employer", exact: true }),
  ).toBeVisible();
  const body = (await response.json()) as {
    data: unknown[];
    page: { has_more: boolean; next_cursor: string | null };
  };
  expect(body.data.length).toBeLessThanOrEqual(20);
  expect(typeof body.page.has_more).toBe("boolean");
  expect(legacy).toEqual([]);
  await expect(page.getByLabel(/employer ID|Staff ID|subject ID/i)).toHaveCount(0);
});

test("a member without operating governance cannot discover independent employers", async ({
  page,
}) => {
  await login(page, specPharmacist());
  const privateRequests: string[] = [];
  page.on("request", (request) => {
    const path = new URL(request.url()).pathname;
    if (
      path.includes("/operating-authority-scopes") ||
      path.includes("/operating-governance-employers/")
    )
      privateRequests.push(path);
  });
  await page.goto("/workforce/operating-access");
  await expect(
    page.getByText(
      "Current independent Staff access could not be verified. Restore your account access before continuing.",
    ),
  ).toBeVisible();
  await expect(page.getByRole("heading", { name: "Choose an employer", exact: true })).toHaveCount(
    0,
  );
  expect(privateRequests).toEqual([]);
});
