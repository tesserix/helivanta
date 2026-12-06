import { observeNativeStaffSetup } from "./native-staff-setup-diagnostic";
import { nativeStaffRecipientLink } from "./native-staff-recipient-link";
import { randomBytes, randomUUID } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { freshNativeRetailOwner, startNativeRetailSignup } from "./retail-owner";
import { generateTOTP } from "../../tests/support/totp";

export type NativeRetailReviewerState = {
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

type ReviewerOptions = {
  prefix: string;
  name: string;
  employeeCode: string;
  existingOwner?: {
    state: Pick<NativeRetailReviewerState, "tenant" | "owner" | "outletPath" | "employer">;
    session: string;
  };
};

export function retailReviewerFixture(options: ReviewerOptions) {
  const stateFile = `${options.prefix}-private.json`;
  const ownerSession = `${options.prefix}-owner-session.json`;
  const reviewerSession = `${options.prefix}-session.json`;

  const eventsFile = `${options.prefix}-events.json`;
  function record(step: string, result: string) {
    const events = existsSync(eventsFile) ? JSON.parse(readFileSync(eventsFile, "utf8")) : [];
    events.push({ step, result, at: new Date().toISOString() });
    writeFileSync(eventsFile, JSON.stringify(events, null, 2), { mode: 0o600 });
    test.info().annotations.push({ type: "qa-step", description: `${step}: ${result}` });
  }
  function save(state: NativeRetailReviewerState) {
    writeFileSync(stateFile, JSON.stringify(state), { mode: 0o600 });
  }
  async function privateSession(page: Page, path: string) {
    writeFileSync(path, JSON.stringify(await page.context().storageState()), { mode: 0o600 });
  }
  async function safeScreenshot(page: Page, name: string) {
    mkdirSync(`${options.prefix}-screenshots`, { recursive: true, mode: 0o700 });
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
    await expect(page.getByText("Checking current member names…", { exact: true })).toHaveCount(0);
    await page.screenshot({
      path: `${options.prefix}-screenshots/${name}.png`,
      fullPage: true,
    });
  }
  async function recipientLink(page: Page, email: string, expectedInvitation: string) {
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
            result = nativeStaffRecipientLink(body.Text, expectedInvitation);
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
    let state: NativeRetailReviewerState;
    const ownerContext = await browser.newContext({
      baseURL: "http://helivanta.localhost:4301",
      ...(resumed
        ? { storageState: ownerSession }
        : options.existingOwner
          ? { storageState: options.existingOwner.session }
          : {}),
    });
    const owner = await ownerContext.newPage();
    const recipientContext = await browser.newContext({
      baseURL: "http://helivanta.localhost:4301",
    });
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
        if (!options.existingOwner) await startNativeRetailSignup(owner);
        const scope = options.existingOwner
          ? { ...options.existingOwner.state, subject: options.existingOwner.state.owner }
          : await freshNativeRetailOwner(owner);
        state = {
          tenant: scope.tenant,
          owner: scope.subject,
          outletPath: scope.outletPath,
          employer: options.existingOwner?.state.employer,
          email: `qa-reviewer-${randomUUID()}@helivanta.invalid`,
          password: `${randomBytes(24).toString("base64url")}!Aa42`,
        };
        expect(state.tenant).toMatch(/^[0-9a-f-]{19}[89ab]/);
        if (options.existingOwner) {
          await owner.goto("/dashboard");
          const currentOwner = await owner.request.get("/api/v1/iam/me/permissions");
          expect(currentOwner.status()).toBe(200);
          expect(await currentOwner.json()).toMatchObject({
            tenant_id: state.tenant,
            subject: state.owner,
          });
        }
        save(state);
        await privateSession(owner, ownerSession);
        record(
          stage,
          options.existingOwner
            ? "reused the current owner for a distinct recipient in the same pharmacy"
            : "signup, email, native MFA and independent outlet verified",
        );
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
        await owner.getByLabel("Full name", { exact: true }).fill(`TEST QA ${options.name}`);
        await owner.getByLabel("Employee code", { exact: true }).fill(options.employeeCode);
        const response = owner.waitForResponse(
          (r) =>
            r.request().method() === "PUT" && /\/staff\/[^/]+$/.test(new URL(r.url()).pathname),
        );
        await owner.getByRole("button", { name: "Save staff", exact: true }).click();
        const saved = await response;
        expect(saved.status()).toBe(200);
        state.staff = (await saved.json()).id;
        save(state);
        await expect(owner.getByText(`TEST QA ${options.name}`, { exact: true })).toBeVisible();
        await safeScreenshot(owner, "01-native-reviewer-staff-record");
        record(stage, "saved in independent pharmacy directory; no authority implied");
      }
      stage = "protected native account creation";
      await owner.goto("/workforce/access");
      if (!state.command) {
        await owner.getByLabel("First name", { exact: true }).fill("TEST QA");
        await owner.getByLabel("Last name", { exact: true }).fill(options.name);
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
        const delivered = await delivery;
        expect(delivered.status()).toBe(200);
        const deliveryID = new URL(delivered.url()).pathname.split("/").at(-1) ?? "";
        expect(deliveryID).toMatch(
          /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i,
        );
        const link = await recipientLink(owner, state.email, deliveryID);
        const diagnostic = observeNativeStaffSetup(recipient, link);
        try {
          await recipient.goto(link);
          await expect(recipient.getByLabel("New password", { exact: true })).toBeVisible();
          diagnostic(false);
        } catch (error) {
          diagnostic(true);
          throw error;
        }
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
              r.request().method() === "POST" &&
              new URL(r.url()).pathname.endsWith("/observations"),
          );
          await owner.getByRole("button", { name: "Check recipient setup", exact: true }).click();
          const observation = await observed;
          expect(observation.status()).toBe(200);
          const proof = await observation.json();
          expect(proof.observation.state).toBe("active");
          expect(proof.observation.email_verified).toBe(true);
          expect(proof.receipt.user_id).toBe(state.subject);
          const form = owner.getByRole("form", {
            name: "Staff membership enrollment",
            exact: true,
          });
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

  return {
    stateFile,
    ownerSession,
    reviewerSession,
    record,
    save,
    privateSession,
    recipientLink,
    safeScreenshot,
    setupReviewer,
  };
}
