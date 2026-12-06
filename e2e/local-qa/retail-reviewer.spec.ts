import { randomBytes, randomUUID } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { freshNativeRetailOwner, startNativeRetailSignup } from "./support/retail-owner";
import { temporaryPharmacyOwner } from "../tests/support/pharmacy-counter";
import { uuidv7 } from "../tests/support/pharmacy";
import { generateTOTP } from "../tests/support/totp";
import { login, SEEDED_PASSWORD } from "../tests/support/login";

const stateFile = ".local-qa/retail01-reviewer-private.json";
const ownerSession = ".local-qa/retail01-reviewer-owner-session.json";
const reviewerSession = ".local-qa/retail01-reviewer-session.json";
type State = {
  tenant: string;
  owner: string;
  outletPath: string;
  employer?: string;
  staff?: string;
  command?: string;
  subject?: string;
  email: string;
  password: string;
  mfa?: string;
  mfaCounter?: number;
  recipientComplete?: boolean;
  enrolled?: boolean;
  enrollment?: string;
};
const eventsFile = ".local-qa/retail01-reviewer-events.json";
function record(step: string, result: string) {
  const events = existsSync(eventsFile) ? JSON.parse(readFileSync(eventsFile, "utf8")) : [];
  events.push({ step, result, at: new Date().toISOString() });
  writeFileSync(eventsFile, JSON.stringify(events, null, 2), { mode: 0o600 });
  test.info().annotations.push({ type: "qa-step", description: `${step}: ${result}` });
}
function save(state: State) {
  writeFileSync(stateFile, JSON.stringify(state), { mode: 0o600 });
}
async function privateSession(page: Page, path: string) {
  writeFileSync(path, JSON.stringify(await page.context().storageState()), { mode: 0o600 });
}
async function safeScreenshot(page: Page, name: string) {
  mkdirSync(".local-qa/retail01-reviewer-screenshots", { recursive: true, mode: 0o700 });
  await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
  await expect(page.getByText("Checking current member names…", { exact: true })).toHaveCount(0);
  await page.screenshot({
    path: `.local-qa/retail01-reviewer-screenshots/${name}.png`,
    fullPage: true,
  });
}
async function recipientLink(page: Page, email: string) {
  let result: string | undefined;
  await expect
    .poll(
      async () => {
        const inbox = await page.request.get(
          `http://127.0.0.1:4304/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`,
        );
        if (!inbox.ok()) return false;
        const messages = (await inbox.json()).messages ?? [];
        for (const message of messages) {
          const response = await page.request.get(
            `http://127.0.0.1:4304/api/v1/message/${message.ID}`,
          );
          if (!response.ok()) continue;
          const body = await response.json();
          result = body.Text?.match(
            /http:\/\/helivanta\.localhost:4301\/staff\/accept#[^\s<>]+/,
          )?.[0];
          if (result) return true;
        }
        return false;
      },
      { timeout: 30_000, message: "Synthetic reviewer invitation reaches local Mailpit" },
    )
    .toBe(true);
  if (!result || new URL(result).origin !== "http://helivanta.localhost:4301")
    throw new Error("Local Staff invitation unavailable");
  return result;
}

async function setupReviewer(browser: Browser) {
  const resumed = existsSync(stateFile);
  let state: State;
  const ownerContext = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    ...(resumed ? { storageState: ownerSession } : {}),
  });
  const owner = await ownerContext.newPage();
  const recipientContext = await browser.newContext({ baseURL: "http://helivanta.localhost:4301" });
  const recipient = await recipientContext.newPage();
  let stage = "fresh independent owner";
  try {
    if (resumed) {
      state = JSON.parse(readFileSync(stateFile, "utf8"));
      await owner.goto("/dashboard");
      const permission = await owner.request.get("/api/v1/iam/me/permissions");
      expect(permission.status()).toBe(200);
      expect((await permission.json()).tenant_id).toBe(state.tenant);
      record(stage, "resumed current native owner session");
    } else {
      await startNativeRetailSignup(owner);
      const scope = await freshNativeRetailOwner(owner);
      state = {
        tenant: scope.tenant,
        owner: scope.subject,
        outletPath: scope.outletPath,
        email: `qa-reviewer-${randomUUID()}@helivanta.invalid`,
        password: `${randomBytes(24).toString("base64url")}!Aa42`,
      };
      expect(state.tenant).toMatch(/^[0-9a-f-]{19}[89ab]/);
      save(state);
      await privateSession(owner, ownerSession);
      record(stage, "signup, email, native MFA and independent outlet verified");
    }
    const headers = {
      "X-Helivanta-Expected-Tenant": state.tenant,
      "X-Helivanta-Expected-Subject": state.owner,
    };
    stage = "register pharmacy employer";
    if (!state.employer) {
      const pharmacy = state.outletPath.match(/\/pharmacies\/([^/]+)\/outlets\//)?.[1];
      if (!pharmacy) throw new Error("Retained owner outlet has no canonical pharmacy");
      const existing = await owner.request.get(`/api/v1/workforce/pharmacies/${pharmacy}`);
      expect([200, 404]).toContain(existing.status());
      await owner.goto("/pharmacy/setup");
      if (existing.status() === 200) {
        expect((await existing.json()).pharmacy_id).toBe(pharmacy);
        state.employer = pharmacy;
        record(stage, "normal signup already registered the canonical pharmacy employer");
      } else {
        const response = owner.waitForResponse(
          (r) =>
            r.request().method() === "PUT" &&
            /\/workforce\/pharmacies\/[^/]+$/.test(new URL(r.url()).pathname),
        );
        await owner.getByRole("button", { name: "Register as employer", exact: true }).click();
        const saved = await response;
        expect(saved.status()).toBe(200);
        state.employer = (await saved.json()).pharmacy_id;
        record(stage, "registered through UI");
      }
      save(state);
      await expect(owner.getByText(/Registered as an employer on/)).toBeVisible();
    }
    stage = "create distinct reviewer Staff record";
    if (!state.staff) {
      await owner.goto("/pharmacy/staff");
      await owner.getByRole("button", { name: "Add staff", exact: true }).click();
      await owner.getByLabel("Full name", { exact: true }).fill("TEST QA Licence Reviewer");
      await owner.getByLabel("Employee code", { exact: true }).fill("TEST-RET01-REVIEWER");
      const response = owner.waitForResponse(
        (r) => r.request().method() === "PUT" && /\/staff\/[^/]+$/.test(new URL(r.url()).pathname),
      );
      await owner.getByRole("button", { name: "Save staff", exact: true }).click();
      const saved = await response;
      expect(saved.status()).toBe(200);
      state.staff = (await saved.json()).id;
      save(state);
      await expect(owner.getByText("TEST QA Licence Reviewer", { exact: true })).toBeVisible();
      await safeScreenshot(owner, "01-native-reviewer-staff-record");
      record(stage, "saved in independent pharmacy directory; no authority implied");
    }
    stage = "protected native account creation";
    await owner.goto("/workforce/access");
    if (!state.command) {
      await owner.getByLabel("First name", { exact: true }).fill("TEST QA");
      await owner.getByLabel("Last name", { exact: true }).fill("Licence Reviewer");
      await owner.getByLabel("Work email", { exact: true }).fill(state.email);
      await owner
        .getByLabel("Account creation reason", { exact: true })
        .fill("TEST independent retail QA reviewer personal account");
      const response = owner.waitForResponse(
        (r) =>
          r.request().method() === "PUT" &&
          /\/staff-account-commands\/[^/]+$/.test(new URL(r.url()).pathname),
      );
      await owner.getByRole("button", { name: "Create staff account", exact: true }).click();
      const created = await response;
      state.command = new URL(created.url()).pathname.split("/").at(-1);
      save(state);
      record(stage, `original command HTTP ${created.status()}`);
      expect(created.status()).toBe(200);
      const receipt = await created.json();
      expect(receipt.command_state).toBe("created");
      state.subject = receipt.user_id;
      save(state);
    } else {
      await owner
        .getByLabel("Saved account command reference", { exact: true })
        .fill(state.command);
      await owner
        .getByRole("button", { name: "Recover saved account command", exact: true })
        .click();
    }
    await expect(
      owner.getByRole("button", { name: "Send private setup email", exact: true }),
    ).toBeVisible();
    await safeScreenshot(owner, "02-native-account-created");
    if (!state.recipientComplete) {
      stage = "private recipient invitation and setup";
      const delivery = owner.waitForResponse(
        (r) =>
          r.request().method() === "PUT" && new URL(r.url()).pathname.includes("/invitations/"),
      );
      await owner.getByRole("button", { name: "Send private setup email", exact: true }).click();
      expect((await delivery).status()).toBe(200);
      const link = await recipientLink(owner, state.email);
      await recipient.goto(link);
      await expect(recipient.getByLabel("New password", { exact: true })).toBeVisible();
      await recipient.getByLabel("New password", { exact: true }).fill(state.password);
      await recipient.getByLabel("Confirm password", { exact: true }).fill(state.password);
      const proof = recipient.waitForResponse(
        (r) =>
          r.request().method() === "POST" &&
          new URL(r.url()).pathname === "/api/v1/auth/staff-setup/email",
      );
      await recipient.getByRole("button", { name: "Set password", exact: true }).click();
      expect((await proof).status()).toBe(200);
      await expect(
        recipient.getByRole("heading", { name: "Your account is ready", exact: true }),
      ).toBeVisible();
      state.recipientComplete = true;
      save(state);
      await safeScreenshot(recipient, "03-recipient-completed-no-membership");
      record(stage, "local invitation delivered; native email and password verified");
    }
    stage = "ordinary membership admission";
    if (!state.enrolled) {
      const history = await owner.request.get("/api/v1/iam/membership-enrollments?limit=20", {
        headers,
      });
      expect(history.status()).toBe(200);
      const existing = (await history.json()).data.filter(
        (row: { subject: string }) => row.subject === state.subject,
      );
      expect(existing.length).toBeLessThanOrEqual(1);
      if (existing.length) {
        expect(existing[0].role_key).toBe("staff_member");
        state.enrollment = existing[0].id;
        record(stage, "recovered the original accepted membership receipt");
      } else {
        const observed = owner.waitForResponse(
          (r) =>
            r.request().method() === "POST" && new URL(r.url()).pathname.endsWith("/observations"),
        );
        await owner.getByRole("button", { name: "Check recipient setup", exact: true }).click();
        const observation = await observed;
        expect(observation.status()).toBe(200);
        const proof = await observation.json();
        expect(proof.observation.state).toBe("active");
        expect(proof.observation.email_verified).toBe(true);
        expect(proof.receipt.user_id).toBe(state.subject);
        const form = owner.getByRole("form", { name: "Staff membership enrollment", exact: true });
        await form
          .getByLabel("Enrollment reason", { exact: true })
          .fill("TEST verified QA reviewer ordinary membership only");
        await form
          .getByLabel("I understand this creates ordinary membership only.", { exact: true })
          .check();
        const enrollment = owner.waitForResponse(
          (r) =>
            r.request().method() === "PUT" &&
            new URL(r.url()).pathname.includes("/membership-enrollments/"),
        );
        await form.getByRole("button", { name: "Enroll staff member", exact: true }).click();
        const accepted = await enrollment;
        state.enrollment = new URL(accepted.url()).pathname.split("/").at(-1);
        save(state);
        expect(accepted.status()).toBe(202);
      }
      const retained = await owner.request.get(
        `/api/v1/iam/membership-enrollments/${state.enrollment}`,
        { headers },
      );
      expect(retained.status()).toBe(200);
      const receipt = await retained.json();
      expect(receipt.subject).toBe(state.subject);
      expect(receipt.role_key).toBe("staff_member");
      state.enrolled = true;
      save(state);
      record(stage, "current verified recipient has one retained staff_member admission");
      await safeScreenshot(owner, "04-ordinary-membership-recorded");
    }
    stage = "recipient personal native sign-in";
    await recipient.goto(`/login?workspace=${state.tenant}&start=1`);
    await recipient.getByLabel("Email or username", { exact: true }).fill(state.email);
    await recipient.getByLabel("Password", { exact: true }).fill(state.password);
    await recipient.getByRole("button", { name: "Sign in", exact: true }).click();
    if (state.mfa) {
      await expect
        .poll(() => Math.floor(Date.now() / 30_000), {
          timeout: 35_000,
          message: "Use a fresh native reviewer MFA time step",
        })
        .toBeGreaterThan(state.mfaCounter ?? 0);
      await recipient
        .getByRole("group", { name: "Verification code", exact: true })
        .getByRole("textbox", { name: "Digit 1", exact: true })
        .pressSequentially(generateTOTP(state.mfa));
    } else {
      await recipient.getByRole("button", { name: "Authenticator app", exact: true }).click();
      const secret = (
        await recipient.getByLabel("Authenticator setup key", { exact: true }).textContent()
      )?.trim();
      if (!secret || !/^[A-Z2-7]+$/.test(secret))
        throw new Error("Native reviewer MFA enrollment unavailable");
      const counter = Math.floor(Date.now() / 30_000);
      await recipient
        .getByRole("group", { name: "Confirmation code", exact: true })
        .getByRole("textbox", { name: "Digit 1", exact: true })
        .pressSequentially(generateTOTP(secret));
      await expect(recipient).toHaveURL(/\/dashboard$/, { timeout: 60_000 });
      state.mfa = secret;
      state.mfaCounter = counter;
      save(state);
    }
    await expect(recipient).toHaveURL(/\/dashboard$/, { timeout: 60_000 });
    const current = await recipient.request.get("/api/v1/iam/me/permissions");
    expect(current.status()).toBe(200);
    const permission = await current.json();
    expect(permission.tenant_id).toBe(state.tenant);
    expect(permission.subject).toBe(state.subject);
    expect(permission.subject).not.toBe(state.owner);
    expect(permission.data).not.toContain("pharmacy.licence.review");
    const denied = await recipient.request.get(`${state.outletPath}/operating-readiness`, {
      headers: {
        "X-Helivanta-Expected-Tenant": state.tenant,
        "X-Helivanta-Expected-Subject": state.subject!,
      },
    });
    expect([403, 404]).toContain(denied.status());
    state.mfaCounter = Math.floor(Date.now() / 30_000);
    save(state);
    await privateSession(recipient, reviewerSession);
    await safeScreenshot(recipient, "05-personal-login-without-review-authority");
    record(
      stage,
      "distinct recipient password/MFA/session verified; no premature licence or outlet authority",
    );
  } catch (error) {
    record(stage, "FAILED; frozen state retained for investigation");
    throw error;
  } finally {
    await privateSession(owner, ownerSession);
    await recipientContext.close();
    await ownerContext.close();
  }
}

async function appointReviewer(browser: Browser) {
  const state: State & { governance?: string; expiredGovernance?: string[] } = JSON.parse(
    readFileSync(stateFile, "utf8"),
  );
  const ownerContext = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: ownerSession,
  });
  const reviewerContext = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: reviewerSession,
  });
  const owner = await ownerContext.newPage();
  const reviewer = await reviewerContext.newPage();
  let stage = "bounded nonclinical reviewer appointment";
  try {
    await owner.goto("/workforce/access");
    await expect(
      owner.getByText("Manage pharmacy Staff accounts and scoped reviewer appointments.", {
        exact: true,
      }),
    ).toBeVisible();
    await expect(
      owner.getByRole("heading", { name: "Pharmacy reviewer appointments", exact: true }),
    ).toBeVisible();
    await expect(
      owner.getByRole("combobox", { name: "Appointment scope", exact: true }),
    ).toHaveText("Pharmacy");
    await expect(owner.getByRole("combobox", { name: "Hospital", exact: true })).toHaveCount(0);
    await owner.getByRole("combobox", { name: "Pharmacy", exact: true }).click();
    await owner.getByRole("option").filter({ hasText: "TEST Local Retail" }).click();
    await owner.getByRole("combobox", { name: "Pharmacy", exact: true }).scrollIntoViewIfNeeded();
    await safeScreenshot(owner, "09-pharmacy-specific-reviewer-form");
    record(
      "pharmacy-specific reviewer form",
      "verified Pharmacy default, pharmacy employer selector and no Hospital control",
    );
    if (state.governance) {
      const previous = await owner.request.get(
        `/api/v1/iam/governance-grants/${state.governance}`,
        {
          headers: {
            "X-Helivanta-Expected-Tenant": state.tenant,
            "X-Helivanta-Expected-Subject": state.owner,
          },
        },
      );
      expect(previous.status()).toBe(200);
      const receipt = await previous.json();
      expect(receipt.input.subject).toBe(state.subject);
      expect(receipt.input.scope_id).toBe(state.employer);
      expect(receipt.input.template_key).toBe("workforce.account_link_reviewer.v1");
      const expiry = Date.parse(receipt.input.expires_at);
      expect(Number.isFinite(expiry), "Retained appointment expiry must be explicit").toBe(true);
      if (expiry <= Date.now()) {
        state.expiredGovernance = [
          ...new Set([...(state.expiredGovernance ?? []), state.governance]),
        ];
        state.governance = undefined;
        save(state);
        record(
          "expired QA reviewer appointment",
          "original receipt retained; expired source grants no current authority; prepare a new explicit one-hour UI appointment",
        );
      }
    }
    if (!state.governance) {
      const form = owner.getByRole("form", { name: "Reviewer appointment", exact: true });
      await form.getByRole("combobox", { name: "Reviewer account", exact: true }).click();
      await owner.getByRole("option").filter({ hasText: state.email }).click();
      await form.getByRole("combobox", { name: "Appointment scope", exact: true }).click();
      await owner.getByRole("option", { name: "Pharmacy", exact: true }).click();
      await form.getByRole("combobox", { name: "Pharmacy", exact: true }).click();
      await owner.getByRole("option").filter({ hasText: "TEST Local Retail" }).click();
      await form
        .getByLabel("Starts at (UTC)", { exact: true })
        .fill(new Date(Date.now() - 60_000).toISOString().slice(0, 16));
      await form
        .getByLabel("Expires at (UTC)", { exact: true })
        .fill(new Date(Date.now() + 3_600_000).toISOString().slice(0, 16));
      await form
        .getByLabel("Appointment reason", { exact: true })
        .fill("TEST one-hour independent pharmacy account-link reviewer QA");
      await form
        .getByLabel("I have reviewed the account, role, exact scope and expiry.", { exact: true })
        .check();
      const submitted = owner.waitForResponse(
        (r) =>
          r.request().method() === "PUT" &&
          /\/governance-grants\/[^/]+$/.test(new URL(r.url()).pathname),
      );
      await form.getByRole("button", { name: "Submit appointment", exact: true }).click();
      const response = await submitted;
      state.governance = new URL(response.url()).pathname.split("/").at(-1);
      save(state);
      record(stage, `original appointment HTTP ${response.status()}`);
      expect(response.status()).toBe(202);
      const receipt = await response.json();
      expect(receipt.status).toBe("provisional_active");
      expect(receipt.input.subject).toBe(state.subject);
      expect(receipt.input.scope_kind).toBe("pharmacy");
      expect(receipt.input.scope_id).toBe(state.employer);
      expect(receipt.input.template_key).toBe("workforce.account_link_reviewer.v1");
    } else {
      await owner
        .getByLabel("Saved appointment command reference", { exact: true })
        .fill(state.governance);
      await owner.getByRole("button", { name: "Recover appointment", exact: true }).click();
    }
    const retainedGrant = await owner.request.get(
      `/api/v1/iam/governance-grants/${state.governance}`,
      {
        headers: {
          "X-Helivanta-Expected-Tenant": state.tenant,
          "X-Helivanta-Expected-Subject": state.owner,
        },
      },
    );
    expect(retainedGrant.status()).toBe(200);
    const grant = await retainedGrant.json();
    expect(grant.status).toBe("provisional_active");
    expect(grant.input.subject).toBe(state.subject);
    expect(grant.input.scope_kind).toBe("pharmacy");
    expect(grant.input.scope_id).toBe(state.employer);
    expect(grant.input.template_key).toBe("workforce.account_link_reviewer.v1");
    await expect(
      owner.getByText("Provisional authority: single-owner source, not independently approved.", {
        exact: true,
      }),
    ).toBeVisible();
    await owner
      .getByText("Provisional authority: single-owner source, not independently approved.", {
        exact: true,
      })
      .scrollIntoViewIfNeeded();
    await safeScreenshot(owner, "06-bounded-provisional-reviewer-appointment");
    stage = "reviewer authority and scope denial";
    await reviewer.goto("/dashboard");
    await expect
      .poll(
        async () => {
          const response = await reviewer.request.get("/api/v1/iam/me/permissions");
          if (response.status() !== 200) return false;
          const permission = await response.json();
          expect(permission.tenant_id).toBe(state.tenant);
          expect(permission.subject).toBe(state.subject);
          expect(permission.data).not.toContain("iam.member.manage");
          expect(permission.data).not.toContain("pharmacy.licence.review");
          return permission.data.includes("workforce.independent_login.review");
        },
        { timeout: 30_000 },
      )
      .toBe(true);
    const headers = {
      "X-Helivanta-Expected-Tenant": state.tenant,
      "X-Helivanta-Expected-Subject": state.subject!,
    };
    const path = `/api/v1/workforce/pharmacies/${state.employer}/staff/${state.staff}/account-links`;
    const own = await reviewer.request.get(path, { headers });
    expect(own.status()).toBe(200);
    const foreign = await reviewer.request.get(
      path.replace(state.employer!, "0199e000-0000-7000-8000-000000000099"),
      { headers },
    );
    expect(foreign.status()).toBe(403);
    const hiddenStaff = await reviewer.request.get(
      path.replace(state.staff!, "0199e000-0000-7000-8000-000000000098"),
      { headers },
    );
    expect(hiddenStaff.status()).toBe(404);
    const forbiddenGrant = await reviewer.request.get(
      `/api/v1/iam/governance-grants/${state.governance}`,
      { headers },
    );
    expect([403, 404]).toContain(forbiddenGrant.status());
    await privateSession(reviewer, reviewerSession);
    record(
      stage,
      "current narrow review grant; exact pharmacy readable; missing employer source denied 403; hidden Staff denied 404; no account administration or licence authority",
    );
  } catch (error) {
    record(stage, "FAILED; exact appointment retained");
    throw error;
  } finally {
    await ownerContext.close();
    await reviewerContext.close();
  }
}

type Target = {
  email: string;
  password: string;
  command: string;
  subject?: string;
  delivery: string;
  setup?: boolean;
  enrollment: string;
  staff: string;
  link: string;
  decision: string;
  expected?: number;
};

async function verifyIndependentStaffReview(browser: Browser) {
  const state: State & { target?: Target } = JSON.parse(readFileSync(stateFile, "utf8"));
  state.target ??= {
    email: `qa-review-target-${randomUUID()}@helivanta.invalid`,
    password: `${randomBytes(24).toString("base64url")}!Aa42`,
    command: uuidv7(),
    delivery: uuidv7(),
    enrollment: uuidv7(),
    staff: uuidv7(),
    link: uuidv7(),
    decision: uuidv7(),
  };
  save(state);
  const target = state.target;
  const ownerContext = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: ownerSession,
  });
  const reviewerContext = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: reviewerSession,
  });
  const targetContext = await browser.newContext({ baseURL: "http://helivanta.localhost:4301" });
  const owner = await ownerContext.newPage(),
    reviewer = await reviewerContext.newPage(),
    recipient = await targetContext.newPage();
  const ownerHeaders = {
    "X-Helivanta-Expected-Tenant": state.tenant,
    "X-Helivanta-Expected-Subject": state.owner,
  };
  const reviewerHeaders = {
    "X-Helivanta-Expected-Tenant": state.tenant,
    "X-Helivanta-Expected-Subject": state.subject!,
  };
  let stage = "third distinct recipient for independent review";
  try {
    const root = `/api/v1/iam/staff-account-commands/${target.command}`;
    if (!target.subject) {
      const created = await owner.request.put(root, {
        headers: ownerHeaders,
        data: {
          email: target.email,
          given_name: "TEST Review",
          family_name: "Target",
          reason: "TEST third native person for independent account-link review",
        },
      });
      expect(created.status()).toBe(200);
      const receipt = await created.json();
      expect(receipt.command_state).toBe("created");
      target.subject = receipt.user_id;
      expect(target.subject).not.toBe(state.owner);
      expect(target.subject).not.toBe(state.subject);
      save(state);
    }
    if (!target.setup) {
      const sent = await owner.request.put(`${root}/invitations/${target.delivery}`, {
        headers: ownerHeaders,
        data: {},
      });
      expect(sent.status()).toBe(200);
      await recipient.goto(await recipientLink(owner, target.email));
      await recipient.getByLabel("New password", { exact: true }).fill(target.password);
      await recipient.getByLabel("Confirm password", { exact: true }).fill(target.password);
      const proof = recipient.waitForResponse(
        (r) =>
          r.request().method() === "POST" &&
          new URL(r.url()).pathname === "/api/v1/auth/staff-setup/email",
      );
      await recipient.getByRole("button", { name: "Set password", exact: true }).click();
      expect((await proof).status()).toBe(200);
      await expect(
        recipient.getByRole("heading", { name: "Your account is ready", exact: true }),
      ).toBeVisible();
      target.setup = true;
      save(state);
    }
    const enrolled = await owner.request.put(
      `/api/v1/iam/membership-enrollments/${target.enrollment}`,
      {
        headers: ownerHeaders,
        data: {
          subject: target.subject,
          reason: "TEST verified native review target ordinary membership",
        },
      },
    );
    expect(enrolled.status()).toBe(202);
    expect((await enrolled.json()).role_key).toBe("staff_member");
    record(stage, "separate native account, private setup and ordinary membership verified");
    stage = "maker prepares current Staff/account link";
    const staffPath = `/api/v1/workforce/pharmacies/${state.employer}/staff/${target.staff}`;
    const existingStaff = await owner.request.get(`${staffPath}?directory_context=v1`, {
      headers: ownerHeaders,
    });
    if (existingStaff.status() === 404) {
      const staff = await owner.request.put(`${staffPath}?directory_context=v1`, {
        headers: ownerHeaders,
        data: {
          expected_version: 0,
          directory_context_version: "v1",
          employee_code: "TEST-RET01-REVIEW-TARGET",
          display_name: "TEST Independent Review Target",
          job_category: "other",
          employment_status: "active",
        },
      });
      expect(staff.status()).toBe(200);
    } else expect(existingStaff.status()).toBe(200);
    const linkPath = `${staffPath}/account-links/${target.link}`;
    const proposal = await owner.request.put(linkPath, {
      headers: ownerHeaders,
      data: {
        expected_staff_version: 1,
        subject: target.subject,
        reason: "TEST owner checks distinct native Staff account",
      },
    });
    expect([200, 201]).toContain(proposal.status());
    const proposed = await proposal.json();
    expect(proposed.input.subject).toBe(target.subject);
    const current = await owner.request.get(linkPath, { headers: ownerHeaders });
    expect(current.status()).toBe(200);
    const link = (await current.json()).link;
    expect(link.subject).toBe(target.subject);
    if (!target.expected) {
      target.expected = link.version;
      save(state);
    }
    const expectedVersion = target.expected;
    if (!expectedVersion) throw new Error("Retained proposal version unavailable");
    const input = {
      expected_version: expectedVersion,
      decision: "approve",
      reason: "TEST independent current-source Staff account review",
    };
    const ownDecision = await owner.request.put(`${linkPath}/commands/${uuidv7()}`, {
      headers: ownerHeaders,
      data: input,
    });
    expect(ownDecision.status()).toBe(409);
    const unchanged = await owner.request.get(linkPath, { headers: ownerHeaders });
    expect((await unchanged.json()).link.version).toBe(link.version);
    record(stage, "retained proposal; maker approval denied 409 without changing version");
    stage = "independent reviewer durable decision and replay";
    const decisionPath = `${linkPath}/commands/${target.decision}`;
    const approved = await reviewer.request.put(decisionPath, {
      headers: reviewerHeaders,
      data: input,
    });
    expect([200, 201]).toContain(approved.status());
    const receipt = await approved.json();
    expect(receipt.actor_subject).toBe(state.subject);
    expect(receipt.result.link.status).toBe("active");
    expect(receipt.result.link.subject).toBe(target.subject);
    expect(receipt.result.link.version).toBe(expectedVersion + 1);
    const replay = await reviewer.request.put(decisionPath, {
      headers: reviewerHeaders,
      data: input,
    });
    expect(replay.status()).toBe(200);
    expect(await replay.json()).toEqual(receipt);
    const conflict = await reviewer.request.put(decisionPath, {
      headers: reviewerHeaders,
      data: { ...input, reason: "TEST changed immutable decision intent" },
    });
    expect(conflict.status()).toBe(409);
    const final = await owner.request.get(linkPath, { headers: ownerHeaders });
    const finalLink = (await final.json()).link;
    expect(link.version).toBeGreaterThanOrEqual(expectedVersion);
    if (link.version > expectedVersion) {
      expect(finalLink).toEqual(link);
    } else {
      expect(finalLink).toEqual(receipt.result.link);
    }
    await owner.goto("/pharmacy/staff");
    await expect(owner.getByText("TEST Independent Review Target", { exact: true })).toBeVisible();
    await owner
      .getByRole("button", { name: "Edit TEST Independent Review Target", exact: true })
      .click();
    await owner
      .getByRole("heading", { name: "Reviewed accounts", exact: true })
      .scrollIntoViewIfNeeded();
    const activeLink = owner
      .locator("p")
      .filter({ hasText: /· active$/ })
      .first();
    await expect(activeLink).toBeVisible();
    await activeLink.scrollIntoViewIfNeeded();
    await safeScreenshot(owner, "07-independent-staff-link-approved");
    record(
      stage,
      `distinct reviewer receipt version ${receipt.result.link.version}; exact replay stable; changed intent denied; current version ${finalLink.version} ${link.version > expectedVersion ? "unchanged by historical replay" : "advanced once"}`,
    );
  } catch (error) {
    record(stage, "FAILED; original target, proposal and decision retained");
    throw error;
  } finally {
    await ownerContext.close();
    await reviewerContext.close();
    await targetContext.close();
  }
}

async function verifyLicenceReview(browser: Browser) {
  const state: State & {
    licence?: { path: string; number: string };
    previousQaEvidence?: { path: string; number: string }[];
  } = JSON.parse(readFileSync(stateFile, "utf8"));
  if (process.env.HELIVANTA_LOCAL_QA_FRESH_EVIDENCE === "1" && state.licence) {
    state.previousQaEvidence = [...(state.previousQaEvidence ?? []), state.licence];
    state.licence = undefined;
    save(state);
    record(
      "explicit fresh synthetic evidence cycle",
      "old declaration reference retained; temporary emulator bytes are not claimed durable; prepare new native TEST evidence",
    );
  }
  const ownerContext = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: ownerSession,
  });
  const reviewerContext = await browser.newContext({
    baseURL: "http://helivanta.localhost:4301",
    storageState: reviewerSession,
  });
  const owner = await ownerContext.newPage(),
    reviewer = await reviewerContext.newPage();
  const ownerHeaders = {
    "X-Helivanta-Expected-Tenant": state.tenant,
    "X-Helivanta-Expected-Subject": state.owner,
  };
  const reviewerHeaders = {
    "X-Helivanta-Expected-Tenant": state.tenant,
    "X-Helivanta-Expected-Subject": state.subject!,
  };
  const outlet = state.outletPath.split("/").at(-1);
  const setup = `/pharmacy/setup?pharmacy=${state.employer}&outlet=${outlet}&open=${outlet}`;
  const image = readFileSync(`${__dirname}/../fixtures/licence-test-page.png`);
  let endRole: (() => Promise<void>) | undefined;
  let grantAdded = false;
  let stage = "maker scanned licence evidence";
  try {
    await owner.goto(setup);
    if (!state.licence) {
      const number = `TEST-REVIEWER-${randomUUID().slice(0, 8)}`;
      for (const [label, value] of [
        ["Form label", "TEST synthetic form"],
        ["Licence number", number],
        ["Issuing authority", "TEST local QA evidence authority"],
        ["Valid from", "2026-01-01"],
        ["Valid until", "2027-12-31"],
        ["Pharmacist name", "TEST Unverified Professional"],
        ["Pharmacist registration", "TEST-NOT-A-PROFESSIONAL-SOURCE"],
      ]) {
        await owner.getByLabel(label!, { exact: true }).fill(value!);
      }
      const declaration = owner.waitForResponse(
        (r) =>
          r.request().method() === "PUT" && /\/licences\/[^/]+$/.test(new URL(r.url()).pathname),
      );
      await owner.getByRole("button", { name: "Record licence declaration", exact: true }).click();
      const response = await declaration;
      state.licence = { path: new URL(response.url()).pathname, number };
      save(state);
      expect(response.status()).toBe(201);
    }
    const licence = state.licence;
    await owner.locator("summary").filter({ hasText: licence.number }).click();
    const filesResponse = await owner.request.get(`${licence.path}/evidence`, {
      headers: ownerHeaders,
    });
    expect(filesResponse.status()).toBe(200);
    if (!(await filesResponse.json()).data.length) {
      await owner
        .getByLabel("Licence image (PNG or JPEG, up to 10 MiB)", { exact: true })
        .setInputFiles({ name: "TEST-reviewer-licence.png", mimeType: "image/png", buffer: image });
      const uploaded = owner.waitForResponse(
        (r) => r.request().method() === "PUT" && new URL(r.url()).pathname.endsWith("/content"),
      );
      await owner.getByRole("button", { name: "Upload licence image", exact: true }).click();
      expect((await uploaded).status()).toBe(202);
    }
    await expect(
      owner.getByText("Image: TEST-reviewer-licence.png · Clean scan complete", { exact: true }),
    ).toBeVisible({ timeout: 60_000 });
    const self = await owner.request.post(`${licence.path}/review`, {
      headers: ownerHeaders,
      data: { decision: "approved", reason: "TEST maker must not review own retained declaration" },
    });
    expect(self.status()).toBe(409);
    expect((await self.json()).error).toBe("four_eyes");
    record(stage, "clean generation released; maker self-review denied 409 four_eyes");
    stage = "temporary product role and exact outlet scope";
    await reviewer.goto("/dashboard");
    endRole = await temporaryPharmacyOwner(owner, reviewer);
    const grant = await owner.request.put(`${state.outletPath}/access/${state.subject}`, {
      headers: ownerHeaders,
      data: { level: "editor" },
    });
    expect(grant.status()).toBe(200);
    grantAdded = true;
    record(
      stage,
      "existing product role temporarily granted through IAM; exact outlet Editor; no tenant-admin grant",
    );
    stage = "independent native licence review";
    await reviewer.goto(setup);
    await reviewer.locator("summary").filter({ hasText: licence.number }).click();
    const download = await reviewer.request.get(`${licence.path}/evidence`, {
      headers: reviewerHeaders,
    });
    expect(download.status()).toBe(200);
    const files = (await download.json()).data;
    expect(files).toHaveLength(1);
    expect(files[0].status).toBe("available");
    const exact = await reviewer.request.get(`${licence.path}/evidence/${files[0].id}/download`, {
      headers: reviewerHeaders,
    });
    expect(exact.status()).toBe(200);
    expect((await exact.body()).equals(image)).toBe(true);
    const licences = await owner.request.get(`${state.outletPath}/licences`, {
      headers: ownerHeaders,
    });
    const current = (await licences.json()).data.find((row: { id: string }) =>
      licence.path.endsWith(row.id),
    );
    if (!current.decision) {
      await reviewer
        .getByLabel("Licence review reason", { exact: true })
        .fill("TEST independently verified exact local synthetic evidence bytes");
      const review = reviewer.waitForResponse(
        (r) =>
          r.request().method() === "POST" && new URL(r.url()).pathname === `${licence.path}/review`,
      );
      await reviewer
        .getByRole("button", { name: "Record independent licence review", exact: true })
        .click();
      expect((await review).status()).toBe(200);
    }
    const saved = await owner.request.get(`${state.outletPath}/licences`, {
      headers: ownerHeaders,
    });
    const reviewed = (await saved.json()).data.find((row: { id: string }) =>
      licence.path.endsWith(row.id),
    );
    expect(reviewed.decision).toBe("approved");
    const repeated = await reviewer.request.post(`${licence.path}/review`, {
      headers: reviewerHeaders,
      data: { decision: "approved", reason: "TEST original licence review must not be duplicated" },
    });
    expect(repeated.status()).toBe(409);
    const readiness = await owner.request.get(`${state.outletPath}/operating-readiness`, {
      headers: ownerHeaders,
    });
    expect(readiness.status()).toBe(200);
    const checks = (await readiness.json()).checks;
    expect(checks).toContainEqual({
      code: "retail_licence",
      status: "ready",
      reason: "retail_licence_in_force",
    });
    expect(checks).toContainEqual({
      code: "professional_authority",
      status: "unknown",
      reason: "professional_source_unverified",
    });
    await reviewer.reload();
    await expect(reviewer.locator("summary").filter({ hasText: licence.number })).toBeVisible();
    await reviewer.locator("summary").filter({ hasText: licence.number }).click();
    const currentDeclaration = reviewer.locator("details").filter({ hasText: licence.number });
    await expect(currentDeclaration).toHaveCount(1);
    await currentDeclaration.scrollIntoViewIfNeeded();
    await expect(
      currentDeclaration.getByText("Loading image status…", { exact: true }),
    ).toHaveCount(0);
    await expect(
      currentDeclaration.getByText("Image: TEST-reviewer-licence.png · Clean scan complete", {
        exact: true,
      }),
    ).toBeVisible();
    await safeScreenshot(reviewer, "08-independent-licence-review-retained");
    record(
      stage,
      `separate reviewer downloaded exact bytes; ${current.decision ? "retained" : "new"} approval verified; reload retained original decision; duplicate review denied; professional source still unknown`,
    );
  } catch (error) {
    record(stage, "FAILED; original licence and evidence retained");
    throw error;
  } finally {
    try {
      try {
        if (grantAdded) {
          const removed = await owner.request.delete(
            `${state.outletPath}/access/${state.subject}`,
            { headers: ownerHeaders },
          );
          expect(removed.status()).toBe(200);
        }
      } finally {
        if (endRole) await endRole();
      }
      if (endRole || grantAdded)
        record(
          "restore temporary licence QA authority",
          "outlet grant and temporary product role removed through owner APIs",
        );
    } finally {
      await ownerContext.close();
      await reviewerContext.close();
    }
  }
}

test("retail reviewer completes native setup, scoped Staff review and retained licence review", async ({
  browser,
}) => {
  await test.step("Native recipient setup, ordinary membership and MFA", () =>
    setupReviewer(browser));
  await test.step("Bounded pharmacy reviewer appointment and scope denials", () =>
    appointReviewer(browser));
  await test.step("Independent Staff decision, maker denial and exact replay", () =>
    verifyIndependentStaffReview(browser));
  await test.step("Private licence evidence, independent review and authority restoration", () =>
    verifyLicenceReview(browser));
});

test("shared seeded Staff form prefers Pharmacy without changing workspace authority", async ({
  page,
}) => {
  await login(page, { email: "test@helivanta.dev", password: SEEDED_PASSWORD });
  await page.goto("/workforce/access");
  await expect(page.getByRole("combobox", { name: "Appointment scope", exact: true })).toHaveText(
    "Pharmacy",
  );
  await expect(page.getByRole("combobox", { name: "Hospital", exact: true })).toHaveCount(0);
  const pharmacy = page.getByRole("combobox", { name: "Pharmacy", exact: true });
  await pharmacy.click();
  await page.getByRole("option").filter({ hasText: "TEST Retail Integration" }).click();
  await pharmacy.scrollIntoViewIfNeeded();
  await safeScreenshot(page, "10-shared-seeded-workspace-pharmacy-default");
  record(
    "shared seeded workspace Pharmacy default",
    "selected existing TEST pharmacy; no appointment submitted or workspace authority changed",
  );
});
