import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { expect, test } from "@playwright/test";
import { uuidv7 } from "../tests/support/pharmacy";
import { login, SEEDED_PASSWORD } from "../tests/support/login";

const root = ".local-qa";
test("native retail registration recovers its original intent and stale profile edits cannot overwrite", async ({
  browser,
}) => {
  const actor = JSON.parse(readFileSync(`${root}/retail01-reviewer-private.json`, "utf8"));
  const context = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: `${root}/retail01-reviewer-owner-session.json`,
  });
  const foreignContext = await browser.newContext({ baseURL: "http://helivanta.localhost:4301" });
  const page = await context.newPage();
  const events: { step: string; result: string }[] = [];
  const run = uuidv7();
  const record = (step: string, result: string) => {
    events.push({ step, result });
    writeFileSync(`${root}/retail01-registry-${run}.json`, JSON.stringify(events, null, 2), {
      mode: 0o600,
    });
  };
  const screenshots = `${root}/retail01-registry-screenshots`;
  mkdirSync(screenshots, { recursive: true, mode: 0o700 });
  let stage = "actual current retail owner";
  try {
    const me = await page.request.get("/api/v1/iam/me/permissions");
    expect(me.status()).toBe(200);
    const principal = await me.json();
    expect(principal.tenant_id).toBe(actor.tenant);
    expect(principal.subject).toBe(actor.owner);
    const code = `TEST-REPLAY-${run.slice(-8)}`.toUpperCase();
    const name = `TEST Registry Recovery ${run}`;
    let path = "";
    let original: Record<string, unknown> = {};
    let intent: Record<string, unknown> = {};
    const attempts: string[] = [];
    await page.route(/\/api\/v1\/pharmacy\/pharmacies\/[^/]+$/, async (route) => {
      if (route.request().method() !== "PUT") return route.continue();
      attempts.push(new URL(route.request().url()).pathname);
      if (attempts.length === 1) {
        path = attempts[0]!;
        intent = route.request().postDataJSON();
        record("retained registration intent", `ISSUED ${path}; ${code}`);
        const accepted = await route.fetch();
        expect(accepted.status()).toBe(200);
        original = await accepted.json();
        record(
          "owner committed before response loss",
          "PASS; actual owner returned200, browser response dropped",
        );
        await route.abort("failed");
      } else await route.continue();
    });
    await page.goto("/pharmacy/setup");
    const form = page
      .locator("form")
      .filter({ has: page.getByLabel("Pharmacy code", { exact: true }) });
    await form.getByLabel("Pharmacy code", { exact: true }).fill(code);
    await form.getByLabel("Pharmacy name", { exact: true }).fill(name);
    stage = "unknown registration outcome retains UUID and safe inputs";
    await form.getByRole("button", { name: "Register pharmacy", exact: true }).click();
    await expect(form.getByRole("alert")).toBeVisible();
    await expect(form.getByLabel("Pharmacy code", { exact: true })).toHaveValue(code);
    await expect(form.getByLabel("Pharmacy name", { exact: true })).toHaveValue(name);
    await form.scrollIntoViewIfNeeded();
    await page.screenshot({
      path: `${screenshots}/01-registration-unknown-outcome.png`,
      fullPage: true,
    });
    const retry = page.waitForResponse(
      (r) => r.request().method() === "PUT" && new URL(r.url()).pathname === path,
    );
    await form.getByRole("button", { name: "Register pharmacy", exact: true }).click();
    expect((await retry).status()).toBe(200);
    expect(attempts).toEqual([path, path]);
    await expect(form.getByLabel("Pharmacy code", { exact: true })).toHaveValue("");
    const replay = await page.request.put(path, { data: intent });
    expect(replay.status()).toBe(200);
    expect(await replay.json()).toEqual(original);
    expect(
      (await page.request.put(path, { data: { ...intent, name: `${name} changed` } })).status(),
    ).toBe(409);
    const retained = await page.request.get(path);
    expect(retained.status()).toBe(200);
    expect((await retained.json()).name).toBe(name);
    record(
      stage,
      "PASS; same UUID twice, exact stored replay, changed intent409, original identity unchanged",
    );

    stage = "current profile version, identical replay and competing writers";
    const baseProfile = await page.request.get(
      `/api/v1/pharmacy/pharmacies/${actor.employer}/business-profile`,
    );
    expect(baseProfile.status()).toBe(200);
    const profile = (await baseProfile.json()).profile;
    const profilePath = `${path}/business-profile`;
    const initial = await page.request.put(profilePath, { data: { profile, expectedVersion: 0 } });
    expect(initial.status()).toBe(200);
    expect((await initial.json()).version).toBe(1);
    const same = await page.request.put(profilePath, { data: { profile, expectedVersion: 0 } });
    expect(same.status()).toBe(200);
    expect((await same.json()).version).toBe(1);
    const contenders = ["A", "B"].map((suffix) => ({
      ...profile,
      mainBranch: { ...profile.mainBranch, name: `TEST Competing ${suffix} ${run}` },
    }));
    const race = await Promise.all(
      contenders.map((profile) =>
        page.request.put(profilePath, { data: { profile, expectedVersion: 1 } }),
      ),
    );
    expect(race.map((r) => r.status()).sort()).toEqual([200, 409]);
    const winner = await (await page.request.get(profilePath)).json();
    expect(winner.version).toBe(2);
    expect(contenders).toContainEqual(winner.profile);
    record(
      stage,
      "PASS; initial/replay version1; real concurrent writes produce200/409 and one retained version2",
    );

    stage = "stale native editor preserves draft and explicitly reloads current owner facts";
    const id = path.split("/").at(-1);
    await page.goto(`/pharmacy/setup/${id}/details`);
    const panel = page.getByRole("region", { name: "Organisation contact and addresses" });
    await panel.getByRole("button", { name: "Edit details", exact: true }).click();
    const draft = `TEST Retained Draft ${run}`;
    await panel.getByLabel("Main branch name", { exact: true }).fill(draft);
    const next = {
      ...winner.profile,
      mainBranch: { ...winner.profile.mainBranch, name: `TEST Current Owner ${run}` },
    };
    const competing = await page.request.put(profilePath, {
      data: { profile: next, expectedVersion: 2 },
    });
    expect(competing.status()).toBe(200);
    const stale = page.waitForResponse(
      (r) => r.request().method() === "PUT" && new URL(r.url()).pathname === profilePath,
    );
    await panel.getByRole("button", { name: "Save details", exact: true }).click();
    expect((await stale).status()).toBe(409);
    await expect(panel.getByRole("alert")).toContainText("Someone else changed these details");
    await expect(panel.getByLabel("Main branch name", { exact: true })).toHaveValue(draft);
    await panel.scrollIntoViewIfNeeded();
    await page.screenshot({
      path: `${screenshots}/02-stale-profile-retains-draft.png`,
      fullPage: true,
    });
    await panel.getByRole("button", { name: "Reload details", exact: true }).click();
    await expect(
      panel.getByRole("heading", { name: next.mainBranch.name, exact: true }),
    ).toBeVisible();
    await expect(panel.getByLabel("Main branch name", { exact: true })).toHaveCount(0);
    const final = await page.request.get(profilePath);
    expect(await final.json()).toEqual({ profile: next, version: 3 });
    await page.screenshot({
      path: `${screenshots}/03-current-profile-after-explicit-reload.png`,
      fullPage: true,
    });
    record(
      stage,
      "PASS; stale save409 retains draft; explicit reload shows unchanged current version3",
    );

    stage = "real foreign tenant cannot read or change retained registry/profile";
    const foreign = await foreignContext.newPage();
    await login(foreign, { email: "test@helivanta.dev", password: SEEDED_PASSWORD });
    const other = await (await foreign.request.get("/api/v1/iam/me/permissions")).json();
    expect(other.tenant_id).not.toBe(actor.tenant);
    expect((await foreign.request.get(path)).status()).toBe(404);
    expect((await foreign.request.get(profilePath)).status()).toBe(404);
    const refused = await foreign.request.put(profilePath, {
      data: { profile, expectedVersion: 3 },
    });
    expect([403, 404]).toContain(refused.status());
    expect(await (await page.request.get(profilePath)).json()).toEqual({
      profile: next,
      version: 3,
    });
    record(
      stage,
      `PASS; actual distinct tenant GET org/profile404, PUT${refused.status()}, current owner version3 unchanged`,
    );
  } catch (error) {
    record(stage, "FAILED; original QA intent/history retained; no source or credential reset");
    throw error;
  } finally {
    await context.close();
    await foreignContext.close();
  }
});
