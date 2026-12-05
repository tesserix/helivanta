import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { uuidv7 } from "../tests/support/pharmacy";
import { login, SEEDED_PASSWORD } from "../tests/support/login";
import { generateTOTP } from "../tests/support/totp";
import { signupRetailOutlet, startNativeRetailSignup } from "./support/retail-owner";

const privateRoot = ".local-qa";
const fixturePath = `${privateRoot}/retail01-readiness-private.json`;
const eventsPath = `${privateRoot}/retail01-readiness-events.json`;
const screenshots = `${privateRoot}/retail01-readiness-screenshots`;
type Identity = { tenant: string; owner: string; subject: string; employer: string };
type Fixture = { outlet: string; hidden: string; code: string; name: string };
function record(step: string, result: string) {
  const events = existsSync(eventsPath) ? JSON.parse(readFileSync(eventsPath, "utf8")) : [];
  events.push({ step, result, at: new Date().toISOString() });
  writeFileSync(eventsPath, JSON.stringify(events, null, 2), { mode: 0o600 });
  test.info().annotations.push({ type: "qa-step", description: `${step}: ${result}` });
}
async function capture(page: Page, name: string) {
  mkdirSync(screenshots, { recursive: true, mode: 0o700 });
  const panel = page.getByRole("region", { name: "Outlet setup evidence" });
  if (await panel.count()) await panel.scrollIntoViewIfNeeded();
  await page.screenshot({ path: `${screenshots}/${name}.png`, fullPage: true });
}
async function world(browser: Browser) {
  const identity: Identity = JSON.parse(
    readFileSync(`${privateRoot}/retail01-reviewer-private.json`, "utf8"),
  );
  const fixture: Fixture = existsSync(fixturePath)
    ? JSON.parse(readFileSync(fixturePath, "utf8"))
    : {
        outlet: uuidv7(),
        hidden: uuidv7(),
        code: `TEST-SETUP-${uuidv7().slice(-8)}`,
        name: `TEST Retail ${"LongOutletName".repeat(10)}`,
      };
  writeFileSync(fixturePath, JSON.stringify(fixture), { mode: 0o600 });
  const context = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: `${privateRoot}/retail01-reviewer-owner-session.json`,
  });
  const page = await context.newPage();
  const headers = {
    "X-Helivanta-Expected-Tenant": identity.tenant,
    "X-Helivanta-Expected-Subject": identity.owner,
  };
  const outlet = `/api/v1/pharmacy/pharmacies/${identity.employer}/outlets/${fixture.outlet}`;
  const hidden = outlet.replace(fixture.outlet, fixture.hidden);
  const setup = `/pharmacy/setup?pharmacy=${identity.employer}&outlet=${fixture.outlet}&open=${fixture.outlet}`;
  const me = await page.request.get("/api/v1/iam/me/permissions");
  expect(me.status()).toBe(200);
  const principal = await me.json();
  expect(principal.subject).toBe(identity.owner);
  expect(principal.tenant_id).toBe(identity.tenant);
  for (const [path, code, name] of [
    [outlet, fixture.code, fixture.name],
    [hidden, `${fixture.code}-H`, "TEST Readiness Ungranted Outlet"],
  ]) {
    const created = await page.request.put(path!, {
      headers,
      data: { code, name, country_code: "IN", timezone: "Asia/Kolkata" },
    });
    expect(created.status()).toBe(200);
  }
  const grant = await page.request.put(`${outlet}/access/${identity.owner}`, {
    headers,
    data: { level: "editor" },
  });
  expect(grant.status()).toBe(200);
  return { page, context, identity, fixture, headers, outlet, hidden, setup };
}

test("native retail setup reads remain scoped and long outlet names reflow", async ({
  browser,
}) => {
  const w = await world(browser);
  const reviewerContext = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: `${privateRoot}/retail01-reviewer-session.json`,
  });
  const reviewer = await reviewerContext.newPage();
  const foreignContext = await browser.newContext({ baseURL: "http://helivanta.localhost:4301" });
  const foreign = await foreignContext.newPage();
  let stage = "native current facts and unknown professional authority";
  try {
    const response = await w.page.request.get(`${w.outlet}/operating-readiness`, {
      headers: w.headers,
    });
    expect(response.status()).toBe(200);
    const body = await response.json();
    expect(body.tenant_id).toBe(w.identity.tenant);
    expect(body.outlet_id).toBe(w.fixture.outlet);
    expect(body.checks).toEqual([
      { code: "business_setup", status: "ready", reason: "business_profile_recorded" },
      { code: "retail_licence", status: "blocked", reason: "retail_licence_missing" },
      {
        code: "professional_authority",
        status: "unknown",
        reason: "professional_source_unverified",
      },
    ]);
    expect(body.business_profile_version).toBeGreaterThan(0);
    expect(Object.keys(body).sort()).toEqual([
      "business_profile_version",
      "checks",
      "evaluated_at",
      "next_steps",
      "outlet_id",
      "tenant_id",
    ]);
    record(
      stage,
      "PASS; real owner facts, missing licence blocked, professional authority unknown",
    );
    stage = "native scope, permission and stale-account denials";
    const noGrant = await w.page.request.get(`${w.hidden}/operating-readiness`, {
      headers: w.headers,
    });
    expect(noGrant.status()).toBe(404);
    const me = await reviewer.request.get("/api/v1/iam/me/permissions");
    expect(me.status()).toBe(200);
    expect((await me.json()).subject).toBe(w.identity.subject);
    const denied = await reviewer.request.get(`${w.outlet}/operating-readiness`, {
      headers: {
        "X-Helivanta-Expected-Tenant": w.identity.tenant,
        "X-Helivanta-Expected-Subject": w.identity.subject,
      },
    });
    expect([403, 404]).toContain(denied.status());
    expect(await denied.text()).not.toContain("business_profile_version");
    await login(foreign, { email: "test@helivanta.dev", password: SEEDED_PASSWORD });
    const foreignMe = await foreign.request.get("/api/v1/iam/me/permissions");
    expect(foreignMe.status()).toBe(200);
    const foreignActor = await foreignMe.json();
    expect(foreignActor.tenant_id).not.toBe(w.identity.tenant);
    const foreignRead = await foreign.request.get(`${w.outlet}/operating-readiness`, {
      headers: {
        "X-Helivanta-Expected-Tenant": foreignActor.tenant_id,
        "X-Helivanta-Expected-Subject": foreignActor.subject,
      },
    });
    expect(foreignRead.status()).toBe(404);
    expect(await foreignRead.text()).not.toContain("business_profile_version");
    for (const change of [
      { "X-Helivanta-Expected-Subject": w.identity.subject },
      { "X-Helivanta-Expected-Tenant": uuidv7() },
    ]) {
      const stale = await w.page.request.get(`${w.outlet}/operating-readiness`, {
        headers: { ...w.headers, ...change },
      });
      expect(stale.status()).toBe(409);
      expect((await stale.json()).error).toBe("session_changed");
    }
    record(
      stage,
      "PASS; ungranted outlet404, distinct actual reviewer denied, real foreign tenant404, stale tenant/account409",
    );
    stage = "native keyboard and long-name narrow layout";
    await w.page.goto(w.setup);
    const panel = w.page.getByRole("region", { name: "Outlet setup evidence" });
    await expect(
      panel.getByText("No reviewed retail licence is in force", { exact: false }),
    ).toBeVisible();
    await expect(w.page.getByRole("heading", { name: w.fixture.name, exact: true })).toBeVisible();
    await w.page.setViewportSize({ width: 390, height: 844 });
    await panel.scrollIntoViewIfNeeded();
    expect(await w.page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true,
    );
    const refresh = panel.getByRole("button", { name: "Refresh setup evidence", exact: true });
    await refresh.focus();
    const refreshed = w.page.waitForResponse(
      (r) =>
        r.request().method() === "GET" &&
        new URL(r.url()).pathname.endsWith("/operating-readiness"),
    );
    await w.page.keyboard.press("Enter");
    expect((await refreshed).status()).toBe(200);
    await expect(panel).toHaveAttribute("aria-busy", "false");
    await expect(refresh).toBeFocused();
    await expect(
      panel.getByText("Professional authority is not verified by this checklist.", {
        exact: false,
      }),
    ).toBeVisible();
    await capture(w.page, "01-native-long-name-mobile");
    record(
      stage,
      "PASS;390px reflow, real keyboard refresh200, named outlet and explicit unknown authority",
    );
  } catch (error) {
    record(stage, "FAILED; fixture retained");
    throw error;
  } finally {
    await reviewerContext.close();
    await foreignContext.close();
    await w.context.close();
  }
});

test("browser checklist handles delayed, failed and refused reads without stale facts", async ({
  browser,
}) => {
  const w = await world(browser);
  type Mode =
    { kind: "live" } | { kind: "hold"; gate: Promise<void> } | { kind: "error"; status: number };
  let mode: Mode = { kind: "live" };
  let release = () => {};
  const hold = () => {
    mode = {
      kind: "hold",
      gate: new Promise<void>((resolve) => {
        release = resolve;
      }),
    };
  };
  const finish = () => {
    mode = { kind: "live" };
    release();
  };
  let stage = "controlled initial loading";
  await w.page.route(`**${w.outlet}/operating-readiness`, async (route) => {
    const current = mode;
    if (current.kind === "hold") {
      await current.gate;
      await route.continue();
    } else if (current.kind === "error")
      await route.fulfill({
        status: current.status,
        contentType: "application/json",
        body: JSON.stringify({
          error: current.status === 409 ? "session_changed" : "TEST_controlled_read_failure",
        }),
      });
    else await route.continue();
  });
  try {
    hold();
    await w.page.goto(w.setup);
    const panel = w.page.getByRole("region", { name: "Outlet setup evidence" });
    await expect(panel.getByRole("status")).toHaveText("Loading current setup evidence…");
    await expect(panel.getByText("Business details recorded", { exact: false })).toHaveCount(0);
    await expect(panel).toHaveAttribute("aria-busy", "true");
    await capture(w.page, "02-controlled-initial-loading");
    finish();
    await expect(panel.getByText("Business details recorded", { exact: false })).toBeVisible();
    record(
      stage,
      "PASS; only readiness GET delayed; normal owner response retained; no fabricated completion",
    );
    stage = "controlled pending keyboard refresh";
    hold();
    const refresh = panel.getByRole("button", { name: "Refresh setup evidence", exact: true });
    await refresh.focus();
    await w.page.keyboard.press("Enter");
    await expect(panel.getByRole("status")).toHaveText("Refreshing current setup evidence…");
    await expect(panel.getByText("Business details recorded", { exact: false })).toHaveCount(0);
    await expect(refresh).toBeDisabled();
    await capture(w.page, "03-controlled-pending-refresh");
    finish();
    await expect(panel.getByText("Business details recorded", { exact: false })).toBeVisible();
    await expect(refresh).toBeFocused();
    record(
      stage,
      "PASS; old facts withheld and duplicate refresh disabled until actual read completes",
    );
    for (const status of [503, 409, 403, 404]) {
      stage = `controlled HTTP${status} and safe recovery`;
      mode = { kind: "error", status };
      await refresh.focus();
      await w.page.keyboard.press("Enter");
      await expect(panel.getByRole("alert")).toBeVisible();
      await expect(panel.getByText("Business details recorded", { exact: false })).toHaveCount(0);
      await expect(panel.getByRole("heading", { name: "Next steps" })).toHaveCount(0);
      if ([403, 404].includes(status)) {
        await expect(panel.getByRole("button", { name: "Try again" })).toHaveCount(0);
        await expect(refresh).toHaveCount(0);
        mode = { kind: "live" };
        await w.page.reload();
      } else {
        await capture(w.page, `04-controlled-${status}`);
        mode = { kind: "live" };
        const retry = panel.getByRole("button", { name: "Try again", exact: true });
        await retry.focus();
        await w.page.keyboard.press("Enter");
        await expect(panel.getByRole("heading", { name: "Outlet setup evidence" })).toBeFocused();
      }
      await expect(panel.getByText("Business details recorded", { exact: false })).toBeVisible();
      record(
        stage,
        "PASS; fault-injected readonly response; private facts hidden, permitted recovery only; normal data restored",
      );
    }
    stage = "settled browser after recovery";
    await w.page.setViewportSize({ width: 390, height: 844 });
    await panel.scrollIntoViewIfNeeded();
    expect(await w.page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true,
    );
    await capture(w.page, "05-controlled-recovery-mobile");
    record(stage, "PASS; actual normal owner response restored; no command/write was intercepted");
  } catch (error) {
    record(stage, "FAILED; controlled UI scenario, not a real backend acceptance result");
    throw error;
  } finally {
    finish();
    await w.context.close();
  }
});

test("native account switching discards a late checklist and reauthorizes the next person", async ({
  browser,
}) => {
  test.setTimeout(300_000);
  const retained = JSON.parse(
    readFileSync(`${privateRoot}/retail01-reviewer-private.json`, "utf8"),
  );
  const context = await browser.newContext({ baseURL: "http://helivanta.localhost:4301" });
  const page = await context.newPage();
  let releaseRead = () => {};
  let releaseLogout = () => {};
  let stage = "fresh isolated native owner for global sign-out";
  try {
    await startNativeRetailSignup(page);
    const first = await signupRetailOutlet(page);
    expect(first.scope.subject).not.toBe(retained.owner);
    expect(first.scope.tenant).not.toBe(retained.tenant);
    writeFileSync(
      `${privateRoot}/retail01-readiness-switch-owner-private.json`,
      JSON.stringify(first),
      { mode: 0o600 },
    );
    const panel = page.getByRole("region", { name: "Outlet setup evidence" });
    await expect(panel.getByText("Business details recorded", { exact: false })).toBeVisible();
    record(
      stage,
      "PASS; new real signup/email/MFA/profile/outlet; separate person and pharmacy tenant",
    );
    stage = "native switch while an actual owner read is delayed";
    const readGate = new Promise<void>((resolve) => {
      releaseRead = resolve;
    });
    const logoutGate = new Promise<void>((resolve) => {
      releaseLogout = resolve;
    });
    let captured = false;
    await page.route(`**${first.scope.outletPath}/operating-readiness`, async (route) => {
      const response = await route.fetch();
      expect(response.status()).toBe(200);
      captured = true;
      await readGate;
      try {
        await route.fulfill({ response });
      } catch (error) {
        if (!route.request().failure()) throw error;
      }
    });
    await page.route("**/logout", async (route) => {
      await logoutGate;
      await route.continue();
    });
    await panel.getByRole("button", { name: "Refresh setup evidence", exact: true }).click();
    await expect.poll(() => captured).toBe(true);
    await page.getByRole("button", { name: "Switch account", exact: true }).click();
    const confirmation = page.getByRole("dialog", { name: "Switch account?" });
    await expect(confirmation).toBeVisible();
    await confirmation.getByRole("button", { name: "Sign out and switch", exact: true }).click();
    await expect(
      page.getByRole("heading", { name: "Outlet setup evidence", exact: true }),
    ).toHaveCount(0);
    await expect(page.getByText("Business details recorded", { exact: false })).toHaveCount(0);
    releaseRead();
    await expect(page.getByText("Business details recorded", { exact: false })).toHaveCount(0);
    await capture(page, "06-native-account-transition");
    releaseLogout();
    await expect(page.getByLabel("Email or username", { exact: true })).toBeVisible({
      timeout: 60_000,
    });
    expect((await page.request.get("/api/v1/iam/me/permissions")).status()).toBe(401);
    record(
      stage,
      "PASS; actual switch withheld old facts before logout completed; late owner response could not repopulate; original session401",
    );
    stage = "separate reviewer's native password/MFA and new current context";
    if (!retained.mfa) throw new Error("Retained native reviewer MFA prerequisite is missing");
    await page.goto(`/login?workspace=${retained.tenant}&start=1`);
    await page.getByLabel("Email or username", { exact: true }).fill(retained.email);
    await page.getByLabel("Password", { exact: true }).fill(retained.password);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect
      .poll(() => Math.floor(Date.now() / 30_000), { timeout: 35_000 })
      .toBeGreaterThan(retained.mfaCounter ?? 0);
    await page
      .getByRole("group", { name: "Verification code", exact: true })
      .getByRole("textbox", { name: "Digit 1", exact: true })
      .pressSequentially(generateTOTP(retained.mfa));
    await expect(page).toHaveURL(/\/dashboard$/, { timeout: 60_000 });
    const current = await page.request.get("/api/v1/iam/me/permissions");
    expect(current.status()).toBe(200);
    const actor = await current.json();
    expect(actor.tenant_id).toBe(retained.tenant);
    expect(actor.subject).toBe(retained.subject);
    expect(actor.subject).not.toBe(first.scope.subject);
    expect(actor.data).not.toContain("iam.member.manage");
    const denied = await page.request.get(`${first.scope.outletPath}/operating-readiness`, {
      headers: {
        "X-Helivanta-Expected-Tenant": actor.tenant_id,
        "X-Helivanta-Expected-Subject": actor.subject,
      },
    });
    expect([403, 404]).toContain(denied.status());
    expect(await denied.text()).not.toContain("business_profile_version");
    await expect(page.getByText("Business details recorded", { exact: false })).toHaveCount(0);
    retained.mfaCounter = Math.floor(Date.now() / 30_000);
    writeFileSync(`${privateRoot}/retail01-reviewer-private.json`, JSON.stringify(retained), {
      mode: 0o600,
    });
    await expect(page.getByText("Loading account...", { exact: true })).toHaveCount(0);
    await expect(page.getByText("Loading account…", { exact: true })).toHaveCount(0);
    await capture(page, "07-native-next-account");
    record(
      stage,
      "PASS; distinct native reviewer authenticated in its own pharmacy; no inherited owner administration or old outlet facts",
    );
  } catch (error) {
    record(stage, "FAILED; isolated QA records retained; no credential reset");
    throw error;
  } finally {
    releaseRead();
    releaseLogout();
    await context.close();
  }
});

test("native outlet switching discards the previous outlet's late setup response", async ({
  browser,
}) => {
  const w = await world(browser);
  const approved = JSON.parse(
    readFileSync(`${privateRoot}/retail01-revocation-private.json`, "utf8"),
  );
  expect(
    approved.completed,
    "Existing independently reviewed retail-licence fixture is required",
  ).toBe(true);
  let release = () => {};
  let stage = "actual current facts for two separately scoped outlets";
  try {
    const nextPath = w.outlet.replace(w.fixture.outlet, approved.outlet);
    const nextOutlet = await w.page.request.get(nextPath, { headers: w.headers });
    expect(nextOutlet.status()).toBe(200);
    const nextRecord = await nextOutlet.json();
    const nextName = nextRecord.name;
    const current = await w.page.request.get(`${nextPath}/operating-readiness`, {
      headers: w.headers,
    });
    expect(current.status()).toBe(200);
    expect(
      (await current.json()).checks.find((c: { code: string }) => c.code === "retail_licence")
        .status,
    ).toBe("ready");
    await w.page.goto(w.setup);
    const panel = w.page.getByRole("region", { name: "Outlet setup evidence" });
    await expect(
      panel.getByText("No reviewed retail licence is in force", { exact: false }),
    ).toBeVisible();
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    let captured = false;
    await w.page.route(`**${w.outlet}/operating-readiness`, async (route) => {
      const response = await route.fetch();
      expect(response.status()).toBe(200);
      captured = true;
      await gate;
      try {
        await route.fulfill({ response });
      } catch (error) {
        if (!route.request().failure()) throw error;
      }
    });
    stage = "native outlet selection while the old actual source response is delayed";
    await panel.getByRole("button", { name: "Refresh setup evidence", exact: true }).click();
    await expect.poll(() => captured).toBe(true);
    await w.page.getByRole("button", { name: "Close outlet", exact: true }).click();
    await w.page.getByRole("button", { name: `Open ${nextRecord.code}`, exact: true }).click();
    await expect(w.page.getByRole("heading", { name: nextName, exact: true })).toBeVisible();
    await expect(
      panel.getByText("Reviewed retail licence in force", { exact: false }),
    ).toBeVisible();
    release();
    await expect(
      panel.getByText("No reviewed retail licence is in force", { exact: false }),
    ).toHaveCount(0);
    await expect(
      panel.getByText("Reviewed retail licence in force", { exact: false }),
    ).toBeVisible();
    await panel.scrollIntoViewIfNeeded();
    await capture(w.page, "08-native-current-outlet-after-late-response");
    record(
      stage,
      "PASS; actual unlicensed→independently reviewed outlet selection; late old read cancelled/ignored, new named scope and eligible fact retained",
    );
  } catch (error) {
    record(stage, "FAILED; original source data and fixture retained");
    throw error;
  } finally {
    release();
    await w.context.close();
  }
});
