import { randomUUID } from "node:crypto";

import { expect, test, type Page } from "@playwright/test";

import { login, specPharmacist } from "./support/login";

// #1767 D3: signup no longer collects the organisation's contacts and
// addresses, so the dashboard asks a hospital manager for them until they are
// saved, and never asks someone who cannot save them.

async function account(page: Page) {
  const permissions = await page.request.get("/api/v1/iam/me/permissions");
  expect(permissions.status()).toBe(200);
  return (await permissions.json()) as { tenant_id: string; subject: string };
}

test("a hospital manager is prompted for missing details until they are saved", async ({
  page,
}) => {
  await login(page);
  const { tenant_id, subject } = await account(page);
  const headers = {
    "X-Helivanta-Expected-Tenant": tenant_id,
    "X-Helivanta-Expected-Subject": subject,
  };
  const hospital = randomUUID();
  const name = `TEST Profile hospital ${hospital.slice(0, 8)}`;
  const root = `/api/v1/workforce/hospitals/${hospital}`;
  expect((await page.request.put(root, { headers, data: { name } })).status()).toBe(200);
  expect(
    (
      await page.request.put(`${root}/access/${encodeURIComponent(subject)}`, {
        headers,
        data: { level: "manager" },
      })
    ).status(),
  ).toBe(200);

  await page.goto("/dashboard");
  const prompt = page
    .getByRole("navigation", { name: "Finish setting up" })
    .getByRole("link", { name: new RegExp(`Add organisation details for ${name}`) });
  await expect(prompt).toBeVisible();
  await expect(prompt.getByText("Add details")).toBeVisible();
  await prompt.click();
  // #1938: a page holding only this hospital's details, the first field focused.
  await expect(page).toHaveURL(new RegExp(`/workforce/hospitals/${hospital}/details$`));
  await expect(
    page.getByText("Add your organisation's contact details and addresses."),
  ).toBeVisible();
  await expect(page.getByRole("heading", { name })).toBeVisible();
  await expect(page.getByText("Manager access")).toBeVisible();
  await expect(page.getByLabel("Organisation phone")).toBeFocused();
  await expect(page.getByLabel("Hospital name")).toHaveCount(0);

  await page.getByLabel("Organisation phone").fill("+919876543210");
  await page.getByLabel("Organisation email").fill("office@example.test");
  await page.getByLabel("Head office address line 1").fill("10 Headquarters Road");
  await page.getByLabel("Head office city").fill("Pune");
  await page.getByLabel("Head office district").fill("Pune");
  await page.getByLabel("Head office PIN code").fill("411001");
  await expect(page.getByRole("combobox", { name: "State", exact: true })).toHaveText(
    "Select a state",
  );
  await page.getByRole("combobox", { name: "State", exact: true }).click();
  await page.getByRole("option", { name: "Maharashtra", exact: true }).click();
  const saved = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === `${root}/business-profile` &&
      response.request().method() === "PUT",
  );
  await page.getByRole("button", { name: "Save details" }).click();
  expect((await saved).status()).toBe(200);
  await expect(page.getByText("Organisation details saved.")).toBeVisible();

  // The bytes the owner stored, read back through the audited owner endpoint.
  const stored = await page.request.get(`${root}/business-profile`, { headers });
  expect(stored.status()).toBe(200);
  expect(await stored.json()).toMatchObject({
    version: 1,
    profile: {
      contact: { phone: "+919876543210", email: "office@example.test" },
      headOffice: { line1: "10 Headquarters Road", postalCode: "411001", stateCode: "MH" },
      mainBranch: { name: "Main branch", address: { line1: "10 Headquarters Road" } },
    },
  });

  // Wait for the filtered list the prompt reads, so "no prompt" is the settled answer.
  const listed = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/api/v1/workforce/hospitals" &&
      new URL(response.url()).searchParams.get("business_profile") === "missing" &&
      response.ok(),
  );
  await page.goto("/dashboard");
  const rows = (await (await listed).json()) as { data: Array<{ id: string }> };
  expect(rows.data.map((row) => row.id)).not.toContain(hospital);
  await expect(
    page.getByRole("link", { name: new RegExp(`Add organisation details for ${name}`) }),
  ).toHaveCount(0);
});

test("someone who cannot edit organisation details is never prompted", async ({ page }) => {
  await login(page, specPharmacist());
  // The prompt's inputs: the account's permissions, the release snapshot and, only
  // for someone who may edit, the two filtered lists. Wait for each before
  // asserting absence, so "no prompt" is the settled answer.
  const listRequests: Array<Promise<unknown>> = [];
  page.on("request", (request) => {
    if (
      /\/api\/v1\/(workforce\/hospitals|pharmacy\/pharmacies)\?business_profile=missing/.test(
        request.url(),
      )
    )
      listRequests.push(request.response());
  });
  const permissions = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/v1/iam/me/permissions",
  );
  const release = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/v1/workspace/release-capabilities",
  );
  await page.goto("/dashboard");
  await permissions;
  await release;
  await expect(page.getByRole("navigation", { name: "Department shortcuts" })).toBeVisible();
  await Promise.all(listRequests);
  await expect(page.getByRole("navigation", { name: "Finish setting up" })).toHaveCount(0);
});
