import { expect, test } from "@playwright/test";

import { WEB_HOST } from "./support/hosts";
import { specAdmin } from "./support/login";

// #915 slice 2 (docs/superpowers/specs/2026-11-20-server-side-oidc-handshake-design.md,
// D1/D2): a sign-in started by the API, against the real Zitadel, reaches the
// dashboard with the code exchanged server-side. The browser flow is
// untouched; this spec enters through the new start route directly.
test("a sign-in started by the API reaches the dashboard without a browser token", async ({
  page,
}) => {
  const user = specAdmin();
  await page.goto("/api/v1/auth/oidc/start?purpose=email-login");
  await expect(page).toHaveURL(/\/login\?authRequest=/, { timeout: 20_000 });

  // The credential card's labels are its e2e contract (support/login.ts).
  await page.getByLabel("Email or username", { exact: true }).fill(user.email);
  await page.getByLabel("Password", { exact: true }).fill(user.password);
  const callback = page.waitForResponse(
    (response) => new URL(response.url()).pathname === "/api/v1/auth/oidc/callback",
  );
  await page.getByRole("button", { name: "Sign in" }).click();

  // The API, not a page, answers the callback: a redirect to the dashboard.
  const answer = await callback;
  expect(answer.status()).toBe(302);
  expect(answer.headers()["location"]).toBe("/dashboard");
  await expect(page).toHaveURL(
    (url) => url.hostname === WEB_HOST && url.pathname === "/dashboard",
    { timeout: 30_000 },
  );
  await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible({
    timeout: 30_000,
  });

  // The session is real only if the API accepts it (support/login.ts).
  const probe = await page.request.get("/api/v1/iam/me/permissions");
  expect(probe.status()).toBe(200);

  // Nothing of the handshake reached script-readable storage.
  const stored = await page.evaluate(() => {
    const found: string[] = [];
    for (const store of [window.sessionStorage, window.localStorage]) {
      for (let i = 0; i < store.length; i++) {
        const key = store.key(i) ?? "";
        const value = store.getItem(key) ?? "";
        if (key.startsWith("oidc.") || /id_token|code_verifier/.test(key + value)) found.push(key);
      }
    }
    return found;
  });
  expect(stored).toEqual([]);

  // The handshake cookie was single-use: the callback expired it.
  const cookies = await page.context().cookies();
  expect(cookies.map((cookie) => cookie.name)).not.toContain("helivanta_oidc");
  expect(cookies.find((cookie) => cookie.name === "helivanta_session")?.httpOnly).toBe(true);
});
