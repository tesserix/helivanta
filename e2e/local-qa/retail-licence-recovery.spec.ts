import { randomUUID } from "node:crypto";
import { existsSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import path from "node:path";
import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import type { PharmacyLicence, PharmacyLicenceEvidence } from "@helivanta/api";
import { retailReviewerFixture, type NativeRetailReviewerState } from "./support/retail-reviewer";
import { readRetailRuntime, restartRetailApi } from "./support/retail-api-restart";
import { choose, temporaryPharmacyOwner } from "../tests/support/pharmacy-counter";

type Run = {
  licence?: { path: string; number: string };
  receipt?: PharmacyLicence;
  responses: { subject: string; status: number }[];
  droppedWinner?: boolean;
  finished?: boolean;
  restart?: ReturnType<typeof restartRetailApi>;
  runtimeAttempts?: ReturnType<typeof readRetailRuntime>[];
};
const runFile = ".local-qa/retail01-licence-recovery-private.json";
const first = retailReviewerFixture({
  prefix: ".local-qa/retail01-licence-race-first",
  name: "Licence Race First",
  employeeCode: "TEST-RET01-RACE-FIRST",
});

test("two native pharmacy reviewers preserve one decision through response loss and API restart", async ({
  browser,
}) => {
  let run: Run = existsSync(runFile)
    ? JSON.parse(readFileSync(runFile, "utf8"))
    : { responses: [] };
  if (process.env.HELIVANTA_LOCAL_QA_FRESH_EVIDENCE === "1" && existsSync(runFile)) {
    expect(run.finished, "Recover and clean up an incomplete race before starting another").toBe(
      true,
    );
    renameSync(runFile, `${runFile}.completed-${randomUUID()}`);
    run = { responses: [] };
    first.record(
      "explicit fresh synthetic race cycle",
      "completed private result archived; native recipients retained; a new declaration/evidence cycle is required",
    );
  }
  expect(run.finished, "Set HELIVANTA_LOCAL_QA_FRESH_EVIDENCE=1 for an explicit new race").not.toBe(
    true,
  );
  const runtime = readRetailRuntime();
  run.runtimeAttempts = [...(run.runtimeAttempts ?? []), runtime];
  writeFileSync(runFile, JSON.stringify(run), { mode: 0o600 });
  first.record("verified local runtime before native mutations", JSON.stringify(runtime));
  await first.setupReviewer(browser);
  const state: NativeRetailReviewerState = JSON.parse(readFileSync(first.stateFile, "utf8"));
  const second = retailReviewerFixture({
    prefix: ".local-qa/retail01-licence-race-second",
    name: "Licence Race Second",
    employeeCode: "TEST-RET01-RACE-SECOND",
    existingOwner: { state, session: first.ownerSession },
  });
  await second.setupReviewer(browser);
  const other: NativeRetailReviewerState = JSON.parse(readFileSync(second.stateFile, "utf8"));
  expect(other.tenant).toBe(state.tenant);
  expect(other.outletPath).toBe(state.outletPath);
  expect(new Set([state.owner, state.subject, other.subject]).size).toBe(3);
  const save = () => writeFileSync(runFile, JSON.stringify(run), { mode: 0o600 });
  const contexts: BrowserContext[] = [];
  const open = async (session: string) => {
    const context = await browser.newContext({
      baseURL: "http://helivanta.localhost:4301",
      storageState: session,
    });
    contexts.push(context);
    return context.newPage();
  };
  const owner = await open(first.ownerSession);
  const reviewers = [await open(first.reviewerSession), await open(second.reviewerSession)];
  const subjects = [state.subject!, other.subject!];
  const headers = (subject: string) => ({
    "X-Helivanta-Expected-Tenant": state.tenant,
    "X-Helivanta-Expected-Subject": subject,
  });
  const ownerHeaders = headers(state.owner);
  const setup = `/pharmacy/setup?pharmacy=${state.employer}&outlet=${state.outletPath.split("/").at(-1)}&open=${state.outletPath.split("/").at(-1)}`;
  const image = readFileSync(path.resolve("e2e/fixtures/licence-test-page.png"));
  const cleanup: (() => Promise<void>)[] = [];
  let stage = "fresh maker declaration and exact released evidence";
  let accepted = false;
  const journeyErrors: unknown[] = [];
  const cleanupErrors: unknown[] = [];
  const get = async (page: Page, url: string, subject: string) => {
    const response = await page.request.get(url, { headers: headers(subject) });
    expect(response.status()).toBe(200);
    return response;
  };
  const current = async (page: Page, subject: string) => {
    const response = await get(page, `${state.outletPath}/licences`, subject);
    const rows: PharmacyLicence[] = (await response.json()).data;
    const row = rows.find((row) => run.licence!.path.endsWith(row.id));
    expect(row, "the original declaration remains readable").toBeDefined();
    return row!;
  };
  const exactEvidence = async (page: Page, subject: string) => {
    const listed = await get(page, `${run.licence!.path}/evidence`, subject);
    const files: PharmacyLicenceEvidence[] = (await listed.json()).data;
    expect(files).toHaveLength(1);
    expect(files[0]!.status).toBe("available");
    const response = await get(
      page,
      `${run.licence!.path}/evidence/${files[0]!.id}/download`,
      subject,
    );
    expect((await response.body()).equals(image)).toBe(true);
    return files[0]!.id;
  };
  try {
    await owner.goto(setup);
    if (!run.licence) {
      const number = `TEST-RACE-${randomUUID().slice(0, 8)}`;
      for (const [label, value] of [
        ["Form label", "TEST synthetic form"],
        ["Licence number", number],
        ["Issuing authority", "TEST local QA evidence authority"],
        ["Valid from", "2026-01-01"],
        ["Valid until", "2027-12-31"],
        ["Pharmacist name", "TEST Unverified Professional"],
        ["Pharmacist registration", "TEST-NOT-A-PROFESSIONAL-SOURCE"],
      ])
        await owner.getByLabel(label!, { exact: true }).fill(value!);
      const declaration = owner.waitForResponse(
        (r) =>
          r.request().method() === "PUT" && /\/licences\/[^/]+$/.test(new URL(r.url()).pathname),
      );
      await owner.getByRole("button", { name: "Record licence declaration", exact: true }).click();
      const response = await declaration;
      run.licence = { path: new URL(response.url()).pathname, number };
      save();
      expect(response.status()).toBe(201);
    }
    await owner.locator("summary").filter({ hasText: run.licence.number }).click();
    const files = await get(owner, `${run.licence.path}/evidence`, state.owner);
    if (!(await files.json()).data.length) {
      await owner
        .getByLabel("Licence image (PNG or JPEG, up to 10 MiB)", { exact: true })
        .setInputFiles({ name: "TEST-race-licence.png", mimeType: "image/png", buffer: image });
      const upload = owner.waitForResponse(
        (r) => r.request().method() === "PUT" && new URL(r.url()).pathname.endsWith("/content"),
      );
      await owner.getByRole("button", { name: "Upload licence image", exact: true }).click();
      expect((await upload).status()).toBe(202);
    }
    await expect(
      owner.getByText("Image: TEST-race-licence.png · Clean scan complete", { exact: true }),
    ).toBeVisible({ timeout: 60_000 });
    const maker = await owner.request.post(`${run.licence.path}/review`, {
      headers: ownerHeaders,
      data: { decision: "approved", reason: "TEST maker cannot review own evidence" },
    });
    expect(maker.status()).toBe(409);
    expect((await maker.json()).error).toBe("four_eyes");
    await first.safeScreenshot(owner, "maker-clean-evidence-and-independent-review-required");
    first.record(
      stage,
      "fresh TEST evidence released; maker denied409; original declaration retained",
    );
    stage = "temporary current role and exact outlet scope for each distinct reviewer";
    for (const [i, reviewer] of reviewers.entries()) {
      const subject = subjects[i]!;
      await reviewer.goto("/dashboard");
      cleanup.push(await temporaryPharmacyOwner(owner, reviewer));
      const grant = await owner.request.put(`${state.outletPath}/access/${subject}`, {
        headers: ownerHeaders,
        data: { level: "editor" },
      });
      expect(grant.status()).toBe(200);
      cleanup.push(async () => {
        const removed = await owner.request.delete(`${state.outletPath}/access/${subject}`, {
          headers: ownerHeaders,
        });
        expect(removed.status()).toBe(200);
      });
      await reviewer.goto(setup);
      await reviewer.locator("summary").filter({ hasText: run.licence!.number }).click();
    }
    const evidence = await Promise.all(
      reviewers.map((reviewer, i) => exactEvidence(reviewer, subjects[i]!)),
    );
    expect(evidence[0]).toBe(evidence[1]);
    first.record(
      stage,
      "both native recipients downloaded identical exact bytes under temporary product role and exact outlet grant",
    );
    stage = "competing native decisions with post-commit response loss";
    const decisions = ["approved", "rejected"] as const;
    const reasons = subjects.map(
      (_, i) => `TEST exact synthetic licence review by independent reviewer ${i + 1}`,
    );
    if (!run.receipt) {
      expect((await current(owner, state.owner)).decision).toBeNull();
      let release!: () => void;
      const barrier = new Promise<void>((resolve) => {
        release = resolve;
      });
      let arrivals = 0;
      let completed = 0;
      for (const [i, reviewer] of reviewers.entries()) {
        await choose(reviewer, "Review decision", i === 0 ? "Approve" : "Reject");
        await reviewer.getByLabel("Licence review reason", { exact: true }).fill(reasons[i]!);
        await reviewer.route(`**${run.licence.path}/review`, async (route) => {
          expect(route.request().method()).toBe("POST");
          expect(route.request().headers()["x-helivanta-expected-tenant"]).toBe(state.tenant);
          expect(route.request().headers()["x-helivanta-expected-subject"]).toBe(subjects[i]);
          expect(route.request().postDataJSON()).toEqual({
            decision: decisions[i],
            reason: reasons[i],
          });
          arrivals++;
          if (arrivals === 2) release();
          await barrier;
          const response = await route.fetch();
          run.responses.push({ subject: subjects[i]!, status: response.status() });
          save();
          if (response.status() === 200) {
            run.receipt = await response.json();
            save();
            await route.abort("connectionreset");
            run.droppedWinner = true;
            save();
          } else await route.fulfill({ response });
          completed++;
        });
      }
      await Promise.all(
        reviewers.map((reviewer) =>
          reviewer
            .getByRole("button", { name: "Record independent licence review", exact: true })
            .click(),
        ),
      );
      await expect.poll(() => arrivals, { timeout: 20_000 }).toBe(2);
      await expect.poll(() => completed, { timeout: 30_000 }).toBe(2);
      await Promise.all(reviewers.map((reviewer) => reviewer.unrouteAll({ behavior: "wait" })));
    }
    expect(run.responses.map((response) => response.status).sort()).toEqual([200, 409]);
    expect(run.droppedWinner).toBe(true);
    const receipt = run.receipt!;
    const winner = subjects.indexOf(receipt.reviewed_by!);
    expect(winner).toBeGreaterThanOrEqual(0);
    expect(receipt.entered_by).toBe(state.owner);
    expect(receipt.decision).toBe(decisions[winner]);
    expect(receipt.decision_reason).toBe(reasons[winner]);
    expect(receipt.reviewed_at).toMatch(/^\d{4}-\d{2}-\d{2}T/);
    expect(receipt.reviewed_evidence_file_id).toBe(evidence[0]);
    expect(await current(owner, state.owner)).toEqual(receipt);
    first.record(
      stage,
      "one durable200 and one409; successful response dropped after actual owner commit; exact immutable decision recovered",
    );
    stage = "actual API and Global API process restart and fresh-context recovery";
    const restarted = restartRetailApi();
    run.restart = restarted;
    save();
    first.record(stage, JSON.stringify(restarted));
    for (const [i, session] of [first.reviewerSession, second.reviewerSession].entries()) {
      const fresh = await open(session);
      await expect
        .poll(async () => (await fresh.request.get("/api/v1/iam/me/permissions")).status(), {
          timeout: 45_000,
        })
        .toBe(200);
      expect(await current(fresh, subjects[i]!)).toEqual(receipt);
      expect(await exactEvidence(fresh, subjects[i]!)).toBe(receipt.reviewed_evidence_file_id);
      for (const reason of [reasons[i]!, "TEST changed immutable review intent"]) {
        const repeated = await fresh.request.post(`${run.licence.path}/review`, {
          headers: headers(subjects[i]!),
          data: { decision: decisions[i], reason },
        });
        expect(repeated.status()).toBe(409);
        expect(await current(fresh, subjects[i]!)).toEqual(receipt);
      }
      await fresh.goto(setup);
      await fresh.locator("summary").filter({ hasText: run.licence.number }).click();
      await expect(fresh.getByText(receipt.decision_reason!, { exact: true })).toBeVisible();
      await expect(
        fresh.getByRole("button", { name: "Record independent licence review", exact: true }),
      ).toHaveCount(0);
      await first.safeScreenshot(fresh, `reviewer-${i + 1}-original-decision-after-restart`);
    }
    const readiness = await get(owner, `${state.outletPath}/operating-readiness`, state.owner);
    expect((await readiness.json()).checks).toContainEqual({
      code: "professional_authority",
      status: "unknown",
      reason: "professional_source_unverified",
    });
    first.record(
      stage,
      "both fresh native contexts recover exact actor/reason/time/evidence and bytes after actual restart; duplicate/changed POST409; professional source unknown",
    );
    accepted = true;
  } catch (error) {
    first.record(
      stage,
      "FAILED; original private fixture, declaration, response statuses and decision retained",
    );
    journeyErrors.push(error);
  } finally {
    const failures = cleanupErrors;
    for (const restore of cleanup.reverse()) {
      try {
        await restore();
      } catch (error) {
        failures.push(error);
      }
    }
    if (!failures.length) {
      for (const [i, reviewer] of reviewers.entries()) {
        try {
          const permissions = await get(reviewer, "/api/v1/iam/me/permissions", subjects[i]!);
          expect((await permissions.json()).data).not.toContain("pharmacy.licence.review");
          const denied = await reviewer.request.get(`${state.outletPath}/operating-readiness`, {
            headers: headers(subjects[i]!),
          });
          expect([403, 404]).toContain(denied.status());
        } catch (error) {
          failures.push(error);
        }
      }
    }
    for (const context of contexts) {
      try {
        await context.close();
      } catch (error) {
        failures.push(error);
      }
    }
    if (failures.length) {
      first.record(
        "restore temporary authority",
        "FAILED; inspect retained synthetic grants before any further run",
      );
    } else {
      first.record(
        "restore temporary authority",
        "temporary exact outlet grants and product roles removed; ordinary recipients and immutable history retained",
      );
      if (accepted && !journeyErrors.length) {
        run.finished = true;
        save();
      }
    }
  }
  const errors = [...journeyErrors, ...cleanupErrors];
  if (errors.length)
    throw new AggregateError(errors, "Native licence journey or authority restoration failed");
});
