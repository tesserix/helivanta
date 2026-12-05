import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { uuidv7 } from "../tests/support/pharmacy";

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
      "PASS; ungranted outlet404, distinct actual reviewer denied, stale tenant/account409",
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
