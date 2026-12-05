import { readFileSync, writeFileSync, existsSync, mkdirSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { uuidv7 } from "../tests/support/pharmacy";
import { temporaryPharmacyOwner } from "../tests/support/pharmacy-counter";
import { login, SEEDED_PASSWORD } from "../tests/support/login";

const stateFile = ".local-qa/retail01-revocation-private.json";
const eventsFile = ".local-qa/retail01-revocation-events.json";
function record(step: string, result: string) {
  const events = existsSync(eventsFile) ? JSON.parse(readFileSync(eventsFile, "utf8")) : [];
  events.push({ step, result, at: new Date().toISOString() });
  writeFileSync(eventsFile, JSON.stringify(events, null, 2), { mode: 0o600 });
  test.info().annotations.push({ type: "qa-step", description: `${step}: ${result}` });
}
async function screenshot(page: Page, name: string) {
  mkdirSync(".local-qa/retail01-revocation-screenshots", { recursive: true, mode: 0o700 });
  await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
  await expect(page.getByText(/Loading account names and roles/)).toHaveCount(0);
  await page.screenshot({
    path: `.local-qa/retail01-revocation-screenshots/${name}.png`,
    fullPage: true,
  });
}

test("retail revocation retains the original receipt and denies current outlet use", async ({
  browser,
}) => {
  const identity = JSON.parse(readFileSync(".local-qa/retail01-reviewer-private.json", "utf8"));
  const previous = existsSync(stateFile) ? JSON.parse(readFileSync(stateFile, "utf8")) : undefined;
  const state =
    previous && !previous.completed
      ? previous
      : { outlet: uuidv7(), other: uuidv7(), licence: uuidv7(), command: uuidv7() };
  if (previous?.completed) {
    const historyFile = ".local-qa/retail01-revocation-history.json";
    const history = existsSync(historyFile) ? JSON.parse(readFileSync(historyFile, "utf8")) : [];
    history.push(previous);
    writeFileSync(historyFile, JSON.stringify(history), { mode: 0o600 });
  }
  state.code ??=
    previous && !previous.completed ? "TEST-REVOKE" : `TEST-REV-${state.outlet.slice(-8)}`;
  state.otherCode ??=
    previous && !previous.completed ? "TEST-PRIVATE" : `TEST-PRIVATE-${state.other.slice(-8)}`;
  writeFileSync(stateFile, JSON.stringify(state), { mode: 0o600 });
  const ownerContext = await browser.newContext({
    storageState: ".local-qa/retail01-reviewer-owner-session.json",
    baseURL: "http://helivanta.localhost:4301",
  });
  const reviewerContext = await browser.newContext({
    storageState: ".local-qa/retail01-reviewer-session.json",
    baseURL: "http://helivanta.localhost:4301",
  });
  const foreignContext = await browser.newContext({ baseURL: "http://helivanta.localhost:4301" });
  const owner = await ownerContext.newPage(),
    reviewer = await reviewerContext.newPage(),
    foreign = await foreignContext.newPage();
  const ownerHeaders = {
    "X-Helivanta-Expected-Tenant": identity.tenant,
    "X-Helivanta-Expected-Subject": identity.owner,
  };
  const reviewerHeaders = {
    "X-Helivanta-Expected-Tenant": identity.tenant,
    "X-Helivanta-Expected-Subject": identity.subject,
  };
  const root = `/api/v1/pharmacy/pharmacies/${identity.employer}`;
  const outlet = `${root}/outlets/${state.outlet}`;
  const other = `${root}/outlets/${state.other}`;
  const licence = `${outlet}/licences/${state.licence}`;
  const command = `${licence}/revocations/${state.command}`;
  const setup = `/pharmacy/setup?pharmacy=${identity.employer}&outlet=${state.outlet}&open=${state.outlet}`;
  const reason = "TEST retained local retail licence withdrawal";
  let endRole: (() => Promise<void>) | undefined;
  let granted = false;
  const failures: unknown[] = [];
  try {
    await test.step("Retained native actors and isolated retail outlets", async () => {
      await owner.goto("/dashboard");
      await reviewer.goto("/dashboard");
      const me = await owner.request.get("/api/v1/iam/me/permissions");
      expect(me.status()).toBe(200);
      expect((await me.json()).tenant_id).toBe(identity.tenant);
      for (const [path, code, name] of [
        [outlet, state.code, "TEST Retail Revocation Outlet"],
        [other, state.otherCode, "TEST Other Revocation Premise"],
      ]) {
        const created = await owner.request.put(path!, {
          headers: ownerHeaders,
          data: { code, name, country_code: "IN", timezone: "Asia/Kolkata" },
        });
        expect(created.status()).toBe(200);
        const access = await owner.request.put(`${path}/access/${identity.owner}`, {
          headers: ownerHeaders,
          data: { level: "editor" },
        });
        expect(access.status()).toBe(200);
      }
      record(
        "isolated retail outlets",
        "two named outlets under the existing independent pharmacy; native personal owner/reviewer sessions; explicit owner outlet grants",
      );
    });
    await test.step("Original evidence and independent licence approval", async () => {
      await owner.goto(setup);
      const current = await owner.request.get(`${outlet}/licences`, { headers: ownerHeaders });
      expect(current.status()).toBe(200);
      if (!(await current.json()).data.some((row: { id: string }) => row.id === state.licence)) {
        const declared = await owner.request.put(licence, {
          headers: ownerHeaders,
          data: {
            licence_kind: "retail",
            form_label: "TEST synthetic retail form",
            licence_number: `TEST-REVOKE-${state.licence.slice(-8)}`,
            issuing_authority: "TEST local evidence authority",
            valid_from: "2026-01-01",
            valid_until: "2027-12-31",
            pharmacist_name: "TEST Unverified Professional",
            pharmacist_registration: "TEST-NOT-A-PROFESSIONAL-SOURCE",
          },
        });
        expect(declared.status()).toBe(201);
        await owner.reload();
      }
      const number = `TEST-REVOKE-${state.licence.slice(-8)}`;
      await owner.locator("summary").filter({ hasText: number }).click();
      const files = await owner.request.get(`${licence}/evidence`, { headers: ownerHeaders });
      expect(files.status()).toBe(200);
      if (!(await files.json()).data.length) {
        await owner
          .getByLabel("Licence image (PNG or JPEG, up to 10 MiB)", { exact: true })
          .setInputFiles(`${__dirname}/../fixtures/licence-test-page.png`);
        const uploaded = owner.waitForResponse(
          (r) => r.request().method() === "PUT" && new URL(r.url()).pathname.endsWith("/content"),
        );
        await owner.getByRole("button", { name: "Upload licence image", exact: true }).click();
        expect((await uploaded).status()).toBe(202);
      }
      await expect(
        owner.getByText(/Image: licence-test-page.png · Clean scan complete/),
      ).toBeVisible({ timeout: 60_000 });
      endRole = await temporaryPharmacyOwner(owner, reviewer);
      const access = await owner.request.put(`${outlet}/access/${identity.subject}`, {
        headers: ownerHeaders,
        data: { level: "editor" },
      });
      expect(access.status()).toBe(200);
      granted = true;
      await reviewer.goto(setup);
      await reviewer.locator("summary").filter({ hasText: number }).click();
      const listed = await owner.request.get(`${outlet}/licences`, { headers: ownerHeaders });
      expect(listed.status()).toBe(200);
      const declaration = (await listed.json()).data.find(
        (row: { id: string }) => row.id === state.licence,
      );
      if (!declaration.decision) {
        await reviewer
          .getByLabel("Licence review reason", { exact: true })
          .fill("TEST independent exact synthetic licence review for revocation QA");
        const reviewed = reviewer.waitForResponse(
          (r) =>
            r.request().method() === "POST" && new URL(r.url()).pathname === `${licence}/review`,
        );
        await reviewer
          .getByRole("button", { name: "Record independent licence review", exact: true })
          .click();
        expect((await reviewed).status()).toBe(200);
      }
      record(
        "independent licence evidence",
        "real local private upload/scan and second-person approval; no verified professional authority inferred",
      );
    });
    await test.step("Revocation, current readiness and safe receipt recovery", async () => {
      const existing = await owner.request.get(command, { headers: ownerHeaders });
      expect([200, 404]).toContain(existing.status());
      if (existing.status() === 404) {
        const before = await owner.request.get(`${outlet}/licence-status`, {
          headers: ownerHeaders,
        });
        expect(before.status()).toBe(200);
        expect((await before.json()).in_force).toBe(true);
        await owner.goto(setup);
        const panel = owner.getByRole("region", { name: "Outlet setup evidence" });
        await expect(
          panel.getByRole("listitem").filter({ hasText: "Reviewed retail licence in force" }),
        ).toBeVisible();
        await panel.scrollIntoViewIfNeeded();
        await screenshot(owner, "01-reviewed-licence-before-revocation");
      }
      const revoked = await owner.request.put(command, { headers: ownerHeaders, data: { reason } });
      expect(revoked.status()).toBe(existing.status() === 404 ? 201 : 200);
      const receipt = await revoked.json();
      expect(receipt.id).toBe(state.command);
      expect(receipt.actor_subject).toBe(identity.owner);
      const recovered = await owner.request.get(command, { headers: ownerHeaders });
      expect(recovered.status()).toBe(200);
      expect(await recovered.json()).toEqual(receipt);
      const replay = await owner.request.put(command, { headers: ownerHeaders, data: { reason } });
      expect(replay.status()).toBe(200);
      expect(await replay.json()).toEqual(receipt);
      expect(
        (
          await owner.request.put(command, {
            headers: ownerHeaders,
            data: { reason: "TEST changed withdrawal intent" },
          })
        ).status(),
      ).toBe(409);
      const status = await owner.request.get(`${outlet}/licence-status`, { headers: ownerHeaders });
      expect(status.status()).toBe(200);
      expect((await status.json()).in_force).toBe(false);
      const readiness = await owner.request.get(`${outlet}/operating-readiness`, {
        headers: ownerHeaders,
      });
      expect(readiness.status()).toBe(200);
      expect((await readiness.json()).checks).toContainEqual({
        code: "retail_licence",
        status: "blocked",
        reason: "retail_licence_missing",
      });
      const lines = [{ product_id: uuidv7(), quantity_units: 1 }];
      for (const [path, data] of [
        [`${outlet}/sales/quote`, { lines }],
        [
          `${outlet}/sales/${uuidv7()}`,
          { lines, tenders: [{ kind: "cash", amount_minor: 100, tendered_minor: 100 }] },
        ],
      ] as const) {
        const denied = path.endsWith("/quote")
          ? await owner.request.post(path, { headers: ownerHeaders, data })
          : await owner.request.put(path, { headers: ownerHeaders, data });
        expect(denied.status()).toBe(409);
        expect(await denied.text()).toContain("no reviewed retail drug licence valid today");
      }
      await owner.goto(setup);
      const panel = owner.getByRole("region", { name: "Outlet setup evidence" });
      await expect(
        panel.getByRole("listitem").filter({ hasText: "No reviewed retail licence is in force" }),
      ).toBeVisible();
      await panel.scrollIntoViewIfNeeded();
      await screenshot(owner, "02-revocation-blocks-current-retail-setup");
      record(
        "retained revocation and consumers",
        "original receipt recovered and exact replay stable; changed intent 409; status and setup blocked; quote/new-sale deny the current licence; history retained",
      );
    });
    await test.step("A separately approved eligible licence preserves the original withdrawal", async () => {
      const originalResponse = await owner.request.get(command, { headers: ownerHeaders });
      expect(originalResponse.status()).toBe(200);
      const originalReceipt = await originalResponse.json();
      state.alternate ??= uuidv7();
      writeFileSync(stateFile, JSON.stringify(state), { mode: 0o600 });
      const alternate = `${outlet}/licences/${state.alternate}`;
      const number = `TEST-ALTERNATE-${state.alternate.slice(-8)}`;
      const listed = await owner.request.get(`${outlet}/licences`, { headers: ownerHeaders });
      expect(listed.status()).toBe(200);
      let current = (await listed.json()).data.find(
        (row: { id: string }) => row.id === state.alternate,
      );
      if (!current) {
        const created = await owner.request.put(alternate, {
          headers: ownerHeaders,
          data: {
            licence_kind: "retail",
            form_label: "TEST alternate synthetic retail form",
            licence_number: number,
            issuing_authority: "TEST local evidence authority",
            valid_from: "2026-01-01",
            valid_until: "2027-12-31",
            pharmacist_name: "TEST Unverified Professional",
            pharmacist_registration: "TEST-NOT-A-PROFESSIONAL-SOURCE",
          },
        });
        expect(created.status()).toBe(201);
      }
      await owner.goto(setup);
      await owner.locator("summary").filter({ hasText: number }).click();
      const files = await owner.request.get(`${alternate}/evidence`, { headers: ownerHeaders });
      expect(files.status()).toBe(200);
      if (!(await files.json()).data.length) {
        await owner
          .getByLabel("Licence image (PNG or JPEG, up to 10 MiB)", { exact: true })
          .setInputFiles(`${__dirname}/../fixtures/licence-test-page.png`);
        const upload = owner.waitForResponse(
          (r) => r.request().method() === "PUT" && new URL(r.url()).pathname.endsWith("/content"),
        );
        await owner.getByRole("button", { name: "Upload licence image", exact: true }).click();
        expect((await upload).status()).toBe(202);
      }
      await expect(
        owner.getByText("Image: licence-test-page.png · Clean scan complete", { exact: true }),
      ).toBeVisible({ timeout: 60_000 });
      await reviewer.goto(setup);
      await reviewer.locator("summary").filter({ hasText: number }).click();
      const declarations = await owner.request.get(`${outlet}/licences`, { headers: ownerHeaders });
      expect(declarations.status()).toBe(200);
      current = (await declarations.json()).data.find(
        (row: { id: string }) => row.id === state.alternate,
      );
      if (!current.decision) {
        await reviewer
          .getByLabel("Licence review reason", { exact: true })
          .fill("TEST independent review of separately retained alternate evidence");
        const saved = reviewer.waitForResponse(
          (r) =>
            r.request().method() === "POST" && new URL(r.url()).pathname === `${alternate}/review`,
        );
        await reviewer
          .getByRole("button", { name: "Record independent licence review", exact: true })
          .click();
        expect((await saved).status()).toBe(200);
      }
      const status = await owner.request.get(`${outlet}/licence-status`, { headers: ownerHeaders });
      expect(status.status()).toBe(200);
      expect((await status.json()).in_force).toBe(true);
      const retained = await owner.request.get(command, { headers: ownerHeaders });
      expect(retained.status()).toBe(200);
      expect(await retained.json()).toEqual(originalReceipt);
      await owner.goto(setup);
      const panel = owner.getByRole("region", { name: "Outlet setup evidence" });
      await expect(
        panel.getByRole("listitem").filter({ hasText: "Reviewed retail licence in force" }),
      ).toBeVisible();
      await panel.scrollIntoViewIfNeeded();
      await expect(owner.getByText(/Loading account names and roles/)).toHaveCount(0);
      await screenshot(owner, "03-alternate-licence-qualifies-original-revocation-retained");
      record(
        "alternate eligible retail licence",
        "second-person approval of separate clean evidence restores retail licence eligibility; original withdrawal receipt remains identical",
      );
    });
    await test.step("Current actor, premise and foreign tenant refusal", async () => {
      for (const method of ["get", "put"] as const) {
        const input = method === "put" ? { data: { reason } } : {};
        const stale = await owner.request[method](command, {
          ...input,
          headers: { ...ownerHeaders, "X-Helivanta-Expected-Subject": identity.subject },
        });
        expect(stale.status()).toBe(409);
        expect((await stale.json()).error).toBe("session_changed");
        const hidden = await owner.request[method](command.replace(outlet, other), {
          ...input,
          headers: ownerHeaders,
        });
        expect(hidden.status()).toBe(404);
        expect(await hidden.text()).not.toContain(reason);
      }
      const otherActor = await reviewer.request.get(command, { headers: reviewerHeaders });
      expect(otherActor.status()).toBe(404);
      expect(await otherActor.text()).not.toContain(reason);
      await login(foreign, { email: "test@helivanta.dev", password: SEEDED_PASSWORD });
      const me = await foreign.request.get("/api/v1/iam/me/permissions");
      expect(me.status()).toBe(200);
      const actor = await me.json();
      expect(actor.tenant_id).not.toBe(identity.tenant);
      const hidden = await foreign.request.get(command, {
        headers: {
          "X-Helivanta-Expected-Tenant": actor.tenant_id,
          "X-Helivanta-Expected-Subject": actor.subject,
        },
      });
      expect(hidden.status()).toBe(404);
      expect(await hidden.text()).not.toContain(reason);
      record(
        "current-account and object isolation",
        "same-tenant changed account rejected 409 on GET/PUT; wrong premise and other actor/tenant cannot recover the private receipt",
      );
    });
  } catch (error) {
    failures.push(error);
    record(
      "native revocation journey",
      "FAILED; original fixture, command and evidence retained for investigation",
    );
  } finally {
    const cleanupStart = failures.length;
    if (granted) {
      try {
        expect(
          (
            await owner.request.delete(`${outlet}/access/${identity.subject}`, {
              headers: ownerHeaders,
            })
          ).status(),
        ).toBe(200);
      } catch (error) {
        failures.push(error);
      }
    }
    if (endRole) {
      try {
        await endRole();
      } catch (error) {
        failures.push(error);
      }
    }
    if (granted || endRole)
      record(
        "restore temporary reviewer authority",
        failures.length > cleanupStart
          ? "FAILED; inspect retained task-owned grant/role before further QA"
          : "temporary product role and exact target-outlet grant removed; original evidence and withdrawal retained",
      );
    const closed = await Promise.allSettled([
      ownerContext.close(),
      reviewerContext.close(),
      foreignContext.close(),
    ]);
    for (const result of closed) if (result.status === "rejected") failures.push(result.reason);
  }
  if (failures.length)
    throw new AggregateError(failures, "Native revocation journey or cleanup failed");
  state.completed = true;
  writeFileSync(stateFile, JSON.stringify(state), { mode: 0o600 });
});
