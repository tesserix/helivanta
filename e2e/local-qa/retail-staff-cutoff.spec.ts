import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { expect, test, type BrowserContext } from "@playwright/test";
import { uuidv7 } from "../tests/support/pharmacy";

type Fixture = {
  tenant: string;
  owner: string;
  subject: string;
  employer: string;
  governance: string;
  target: { subject: string; staff: string; link: string; decision: string };
};
type SavedCommand = { path: string; input: Record<string, unknown> };
type Run = {
  completed: string[];
  commands: Record<string, SavedCommand>;
  initialLink?: string;
  removedEpoch?: number;
  finished?: boolean;
};
const statePath = ".local-qa/retail01-staff-cutoff-private.json";
const eventsPath = ".local-qa/retail01-staff-cutoff-events.json";
const screenshots = ".local-qa/retail01-staff-cutoff-screenshots";
const ownerSession = ".local-qa/retail01-reviewer-owner-session.json";
const reviewerSession = ".local-qa/retail01-reviewer-session.json";

test("retail Staff cutoffs preserve original recovery and require fresh identity", async ({
  browser,
}) => {
  const fixture: Fixture = JSON.parse(
    readFileSync(".local-qa/retail01-reviewer-private.json", "utf8"),
  );
  const run: Run = existsSync(statePath)
    ? JSON.parse(readFileSync(statePath, "utf8"))
    : { completed: [], commands: {} };
  expect(
    run.finished,
    "Archive a completed private fixture before a fresh acceptance run",
  ).not.toBe(true);
  const save = () => writeFileSync(statePath, JSON.stringify(run), { mode: 0o600 });
  const record = (step: string, result: string) => {
    const events = existsSync(eventsPath) ? JSON.parse(readFileSync(eventsPath, "utf8")) : [];
    events.push({ step, result, at: new Date().toISOString() });
    writeFileSync(eventsPath, JSON.stringify(events, null, 2), { mode: 0o600 });
    test.info().annotations.push({ type: "qa-step", description: `${step}: ${result}` });
  };
  const contexts: BrowserContext[] = [];
  const open = async (storageState: string) => {
    const context = await browser.newContext({
      baseURL: "http://helivanta.localhost:4301",
      storageState,
    });
    contexts.push(context);
    return context.newPage();
  };
  let owner = await open(ownerSession);
  const reviewer = await open(reviewerSession);
  const headers = (subject: string) => ({
    "X-Helivanta-Expected-Tenant": fixture.tenant,
    "X-Helivanta-Expected-Subject": subject,
  });
  const ownerHeaders = headers(fixture.owner);
  const reviewerHeaders = headers(fixture.subject);
  const staff = `/api/v1/workforce/pharmacies/${fixture.employer}/staff/${fixture.target.staff}`;
  const get = async (path: string) => {
    const response = await owner.request.get(path, { headers: ownerHeaders });
    expect(response.status()).toBe(200);
    return response.json();
  };
  const put = async (name: string, path: string, input: Record<string, unknown>) => {
    run.commands[name] ??= { path, input };
    save();
    const command = run.commands[name]!;
    const response = await owner.request.put(command.path, {
      headers: ownerHeaders,
      data: command.input,
    });
    expect([200, 201, 202]).toContain(response.status());
    return response.json();
  };
  const step = async (name: string, action: () => Promise<void>) => {
    if (run.completed.includes(name)) return;
    try {
      await action();
      run.completed.push(name);
      save();
      record(name, "PASS");
    } catch (error) {
      record(name, "FAILED; original IDs and intent retained for recovery");
      throw error;
    }
  };
  const screenshot = async (name: string) => {
    await owner.goto("/pharmacy/staff");
    await owner
      .getByRole("button", { name: "Edit TEST Independent Review Target", exact: true })
      .click();
    await owner
      .getByRole("heading", { name: "Reviewed accounts", exact: true })
      .scrollIntoViewIfNeeded();
    await expect(owner.locator('[aria-busy="true"]')).toHaveCount(0);
    const status = name.startsWith("02-") ? "revoked" : "active";
    await expect(
      owner
        .locator("p")
        .filter({ hasText: `TEST Review Target · ${status}` })
        .first(),
    ).toBeVisible({ timeout: 45_000 });
    mkdirSync(screenshots, { recursive: true, mode: 0o700 });
    await owner.screenshot({ path: `${screenshots}/${name}.png`, fullPage: true });
  };
  try {
    await step("retained native identities and expired source", async () => {
      for (const [page, subject] of [
        [owner, fixture.owner],
        [reviewer, fixture.subject],
      ] as const) {
        const current = await page.request.get("/api/v1/iam/me/permissions");
        expect(current.status()).toBe(200);
        const body = await current.json();
        expect(body.subject).toBe(subject);
        expect(body.tenant_id).toBe(fixture.tenant);
      }
      const denied = await reviewer.request.get(
        `${staff}/account-links/${fixture.target.link}/commands/${fixture.target.decision}`,
        { headers: reviewerHeaders },
      );
      expect(denied.status()).toBe(403);
    });
    await step("bounded pharmacy reviewer source", async () => {
      const candidates = await get("/api/v1/iam/membership-candidates?limit=200");
      const candidate = candidates.data.find(
        (row: { subject: string }) => row.subject === fixture.subject,
      );
      expect(candidate).toBeTruthy();
      const grant = await put("grant", `/api/v1/iam/governance-grants/${uuidv7()}`, {
        subject: fixture.subject,
        expected_membership_epoch: candidate.membership_epoch,
        template_key: "workforce.account_link_reviewer.v1",
        scope_kind: "pharmacy",
        scope_id: fixture.employer,
        reason: "TEST bounded Staff cutoff acceptance reviewer",
        valid_from: new Date(Date.now() - 60_000).toISOString(),
        expires_at: new Date(Date.now() + 1_200_000).toISOString(),
      });
      expect(grant.status).toBe("provisional_active");
      expect(grant.input.scope_kind).toBe("pharmacy");
      const commandPath = `${staff}/account-links/${fixture.target.link}/commands/${fixture.target.decision}`;
      await expect
        .poll(
          async () => {
            const response = await reviewer.request.get(commandPath, { headers: reviewerHeaders });
            expect([200, 403]).toContain(response.status());
            return response.status();
          },
          {
            timeout: 45_000,
            message: "Wait for the accepted reviewer source to reach routing admission",
          },
        )
        .toBe(200);
      const recovered = await reviewer.request.get(commandPath, { headers: reviewerHeaders });
      expect(recovered.status()).toBe(200);
      expect((await recovered.json()).actor_subject).toBe(fixture.subject);
    });
    await step("current independently reviewed Staff link", async () => {
      const links = await get(`${staff}/account-links?limit=200`);
      const active = links.data.find(
        (row: { link: { status: string } }) => row.link.status === "active",
      );
      expect(active).toBeTruthy();
      run.initialLink = active.link.id;
      save();
      await screenshot("01-current-reviewed-link");
    });
    const initialPath = `${staff}/account-links/${run.initialLink}`;
    await step("lost response and fresh-context exact recovery", async () => {
      const current = await get(initialPath);
      run.commands.revoke ??= {
        path: `${initialPath}/commands/${uuidv7()}`,
        input: {
          expected_version: current.link.version,
          decision: "revoke",
          reason: "TEST retire native target account link; retain original command",
        },
      };
      save();
      const original = run.commands.revoke;
      await owner.goto("/dashboard");
      await owner.route(`**${original.path}`, async (route) => {
        const committed = await route.fetch();
        expect([200, 201]).toContain(committed.status());
        await route.abort("failed");
      });
      const outcome = await owner.evaluate(
        async ({ command, headers }) => {
          try {
            await fetch(command.path, {
              method: "PUT",
              headers: {
                ...headers,
                "Content-Type": "application/json",
              },
              body: JSON.stringify(command.input),
            });
            return "response received";
          } catch {
            return "unknown outcome";
          }
        },
        { command: original, headers: ownerHeaders },
      );
      expect(outcome).toBe("unknown outcome");
      const restart = uuidv7();
      writeFileSync(
        ".local-qa/retail01-staff-restart-request.json",
        JSON.stringify({ id: restart }),
        { mode: 0o600 },
      );
      await expect
        .poll(
          () => {
            const path = ".local-qa/retail01-staff-restart-complete.json";
            return existsSync(path) ? JSON.parse(readFileSync(path, "utf8")).id : null;
          },
          {
            timeout: 120_000,
            message: "Task-owned API/Global restart must finish before receipt recovery",
          },
        )
        .toBe(restart);
      await owner.context().close();
      owner = await open(ownerSession);
      await expect
        .poll(async () => (await owner.request.get("/api/v1/iam/me/permissions")).status(), {
          timeout: 30_000,
        })
        .toBe(200);
      const command = run.commands.revoke!;
      const receipt = await get(command.path);
      expect(receipt.actor_subject).toBe(fixture.owner);
      expect(receipt.result.link.status).toBe("revoked");
      expect(await put("revoke", command.path, command.input)).toEqual(receipt);
      const conflict = await owner.request.put(command.path, {
        headers: ownerHeaders,
        data: { ...command.input, reason: "TEST changed retained command intent" },
      });
      expect(conflict.status()).toBe(409);
      const hidden = await reviewer.request.get(command.path, { headers: reviewerHeaders });
      expect(hidden.status()).toBe(404);
    });
    await step("membership removal refuses new link but retains command", async () => {
      const candidates = await get("/api/v1/iam/membership-candidates?limit=200");
      const candidate = candidates.data.find(
        (row: { subject: string; role_key: string }) =>
          row.subject === fixture.target.subject && row.role_key === "staff_member",
      );
      const removal = await put("remove", `/api/v1/iam/membership-commands/${uuidv7()}`, {
        operation: "remove",
        basis_id: candidate?.id,
        subject: fixture.target.subject,
        role_key: "staff_member",
        expected_membership_epoch: candidate?.membership_epoch,
        reason: "TEST native ordinary membership cutoff",
      });
      run.removedEpoch = removal.result_membership_epoch;
      save();
      const person = await get(`${staff}?directory_context=v1`);
      const refused = await owner.request.put(`${staff}/account-links/${uuidv7()}`, {
        headers: ownerHeaders,
        data: {
          expected_staff_version: person.version,
          subject: fixture.target.subject,
          reason: "TEST removed member cannot receive new identity link",
        },
      });
      expect(refused.status()).toBe(404);
      const retained = await get(run.commands.revoke!.path);
      expect(await put("revoke", run.commands.revoke!.path, run.commands.revoke!.input)).toEqual(
        retained,
      );
    });
    await step("recover ordinary membership without reviving old link", async () => {
      const restored = await put("recoverMember", `/api/v1/iam/membership-commands/${uuidv7()}`, {
        operation: "recover",
        basis_id: run.commands.remove!.path.split("/").at(-1),
        subject: fixture.target.subject,
        role_key: "staff_member",
        expected_membership_epoch: run.removedEpoch,
        reason: "TEST restore only ordinary membership after cutoff validation",
      });
      expect(restored.role_key).toBe("staff_member");
      expect((await get(initialPath)).link.status).toBe("revoked");
    });
    await step("Staff inactivation atomically revokes fresh provisional link", async () => {
      const person = await get(`${staff}?directory_context=v1`);
      run.commands.beforeInactive ??= {
        path: `${staff}/account-links/${uuidv7()}`,
        input: {
          expected_staff_version: person.version,
          subject: fixture.target.subject,
          reason: "TEST fresh exact Staff basis before lifecycle cutoff",
        },
      };
      save();
      const command = run.commands.beforeInactive;
      await expect
        .poll(
          async () => {
            const response = await owner.request.put(command.path, {
              headers: ownerHeaders,
              data: command.input,
            });
            expect([200, 201, 404]).toContain(response.status());
            return response.status() !== 404;
          },
          {
            timeout: 45_000,
            message: "Wait for the accepted membership recovery to reach the current source",
          },
        )
        .toBe(true);
      const path = command.path;
      const proposal = await get(`${path}/proposal-receipt`);
      expect(proposal.input).toEqual(command.input);
      expect(proposal.prepared_by).toBe(fixture.owner);
      if (!run.commands.inactivate)
        expect((await get(path)).link.status).toBe("provisional_active");
      await put("inactivate", `${staff}?directory_context=v1`, {
        expected_version: person.version,
        directory_context_version: "v1",
        employee_code: person.employee_code,
        display_name: person.display_name,
        job_category: person.job_category,
        employment_status: "inactive",
      });
      expect((await get(path)).link.status).toBe("revoked");
      expect(await get(`${path}/proposal-receipt`)).toEqual(proposal);
      expect(await put("beforeInactive", path, run.commands.beforeInactive!.input)).toEqual(
        proposal,
      );
      await screenshot("02-inactive-staff-retains-revoked-links");
    });
    await step("reactivated Staff needs fresh independently reviewed link", async () => {
      const person = await get(`${staff}?directory_context=v1`);
      await put("reactivate", `${staff}?directory_context=v1`, {
        expected_version: person.version,
        directory_context_version: "v1",
        employee_code: person.employee_code,
        display_name: person.display_name,
        job_category: person.job_category,
        employment_status: "active",
      });
      expect((await get(run.commands.beforeInactive!.path)).link.status).toBe("revoked");
      const current = await get(`${staff}?directory_context=v1`);
      await put("restoreLink", `${staff}/account-links/${uuidv7()}`, {
        expected_staff_version: current.version,
        subject: fixture.target.subject,
        reason: "TEST new identity basis after ordinary Staff reactivation",
      });
      const restoredPath = run.commands.restoreLink!.path;
      const link = (await get(restoredPath)).link;
      run.commands.approve ??= {
        path: `${restoredPath}/commands/${uuidv7()}`,
        input: {
          expected_version: link.version,
          decision: "approve",
          reason: "TEST separate reviewer confirms fresh current Staff basis",
        },
      };
      save();
      const approved = await reviewer.request.put(run.commands.approve.path, {
        headers: reviewerHeaders,
        data: run.commands.approve.input,
      });
      expect([200, 201]).toContain(approved.status());
      expect((await approved.json()).result.link.status).toBe("active");
      await screenshot("03-fresh-reviewed-link-old-history-retained");
    });
    await step("revoked reviewer source refuses retained receipt", async () => {
      const grant = await get(run.commands.grant!.path);
      await put("endGrant", `${run.commands.grant!.path}/decisions/${uuidv7()}`, {
        expected_version: grant.version,
        decision: "revoke",
        reason: "TEST end temporary QA reviewer source after acceptance",
      });
      for (const method of ["GET", "PUT"]) {
        const command = run.commands.approve!;
        const response = await reviewer.request.fetch(command.path, {
          method,
          headers: reviewerHeaders,
          ...(method === "PUT" ? { data: command.input } : {}),
        });
        expect(response.status()).toBe(403);
        expect(await response.text()).not.toContain("TEST separate reviewer confirms");
      }
      const retained = await get(run.commands.revoke!.path);
      expect(retained.result.link.status).toBe("revoked");
    });
    run.finished = true;
    save();
  } finally {
    for (const context of contexts) await context.close();
  }
});
