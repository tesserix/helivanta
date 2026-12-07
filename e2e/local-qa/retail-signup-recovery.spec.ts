import { withPausedRetailProvisioner } from "./support/retail-provisioner";
import { createHash } from "node:crypto";
import { expect, test, type Page, type Route } from "@playwright/test";
import {
  completeNativeRetailOutlet,
  finishNativeRetailOutlet,
  localVerificationLink,
  prepareNativeRetailSignup,
  prepareNativeRetailPassword,
  startNativeRetailSignup,
  signupRetailOutlet,
} from "./support/retail-owner";

import {
  nativeSignupCheck,
  nativeSignupPhase,
  observeNativeSignup,
} from "./support/native-signup-diagnostic";
const origin = "http://helivanta.localhost:4301";
const observers = new WeakMap<Page, () => void>();

function applicationAlerts(page: Page) {
  return page.getByRole("alert").and(page.locator(":not(#__next-route-announcer__)"));
}
async function expectReadyOwnerContinuation(page: Page) {
  await expect(page).toHaveURL(/\/dashboard$|\/login\?[^#]*authRequest=/, { timeout: 60_000 });
  const current = new URL(page.url());
  expect(current.origin).toBe(origin);
  expect(current.hash).toBe("");
  if (current.pathname === "/login") {
    await expect(page.getByLabel("Email or username", { exact: true })).toBeVisible();
    await expect(page.getByLabel("Password", { exact: true })).toBeVisible();
    const request = new URL(page.url()).searchParams.get("authRequest");
    expect(Boolean(request)).toBe(true);
    const active = await page.request.get(
      `/api/v1/auth/login/request/${encodeURIComponent(request!)}`,
    );
    await nativeSignupCheck(active, "continuation_request");
    expect(active.status()).toBe(200);
    await expect(applicationAlerts(page)).toHaveCount(0);
  }
}
test.beforeEach(async ({ page }) => {
  const observer = observeNativeSignup(page);
  observers.set(page, observer.stop);
  expect(observer.sourceMatch).toBe(true);
  await nativeSignupPhase(page, "started");
});
test.afterEach(async ({ page }, info) => {
  if (info.status !== info.expectedStatus) await nativeSignupPhase(page, "failed");
  observers.get(page)?.();
});

async function receiptBinding(page: Page) {
  const cookie = (await page.context().cookies(origin)).find(
    ({ name }) => name === "__Host-helivanta-signup",
  );
  return cookie ? createHash("sha256").update(cookie.value).digest("hex") : null;
}

test("RET01-02A: a lost committed signup response recovers the original retail workspace", async ({
  page,
  browser,
}, testInfo) => {
  await startNativeRetailSignup(page);
  const applicant = await prepareNativeRetailSignup(page);
  const originalBinding = await receiptBinding(page);
  expect(originalBinding, "Initial status must issue the private browser receipt").not.toBeNull();
  let signupPosts = 0;
  let newReceipts = 0;
  page.on("request", (request) => {
    if (request.method() !== "POST") return;
    const pathname = new URL(request.url()).pathname;
    if (pathname === "/api/v1/auth/signup") signupPosts++;
    if (pathname === "/api/v1/auth/signup/new") newReceipts++;
  });

  let committed!: (result: { status: number; state: string }) => void;
  let failed!: (error: Error) => void;
  const outcome = new Promise<{ status: number; state: string }>((resolve, reject) => {
    committed = resolve;
    failed = reject;
  });
  const loseResponse = async (route: Route) => {
    const request = route.request();
    if (request.method() !== "POST") return route.fallback();
    try {
      const url = new URL(request.url());
      if (url.origin !== origin || url.pathname !== "/api/v1/auth/signup")
        throw new Error("Response-loss test escaped the isolated signup boundary");
      // Node fetch has no browser cookie jar: aborting also loses Set-Cookie.
      const response = await fetch(url, {
        method: "POST",
        headers: await request.allHeaders(),
        body: request.postData(),
        redirect: "manual",
        signal: AbortSignal.timeout(45_000),
      });
      const receipt = await response.json();
      await route.abort("connectionreset");
      committed({ status: response.status, state: receipt.state });
    } catch {
      failed(new Error("Could not observe and drop the real isolated signup response"));
      await route.abort("failed").catch(() => undefined);
    }
  };
  await page.route("**/api/v1/auth/signup", loseResponse);
  try {
    const dropped = page.waitForEvent(
      "requestfailed",
      (request) =>
        request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/auth/signup",
    );
    await page.getByRole("button", { name: "Create workspace", exact: true }).click();
    const result = await outcome;
    expect(result.status).toBe(202);
    expect(["provisioning", "email_action_required"]).toContain(result.state);
    await nativeSignupPhase(page, "signup_commit_lost");
    await dropped;
    expect(await receiptBinding(page)).toBe(originalBinding);
  } finally {
    await page.unroute("**/api/v1/auth/signup", loseResponse);
  }

  await page.reload();
  await expect(page.getByRole("heading", { name: "Check your email", exact: true })).toBeVisible();
  const recovered = await page.request.get("/api/v1/auth/signup");
  expect(recovered.status()).toBe(200);
  expect((await recovered.json()).state).toBe("email_action_required");
  await nativeSignupPhase(page, "signup_recovered");
  await page.screenshot({ path: testInfo.outputPath("recovered-original-signup.png") });

  const unproved = await browser.newContext({ baseURL: origin });
  try {
    const hidden = await unproved.request.get("/api/v1/auth/signup");
    expect(hidden.status()).toBe(200);
    expect(await hidden.json()).toEqual({ state: "not_started" });
  } finally {
    await unproved.close();
  }

  const { scope } = await completeNativeRetailOutlet(page, applicant);
  expect(scope.subject).toBe(`owner-${scope.tenant}`);
  expect(signupPosts).toBe(1);
  expect(newReceipts).toBe(0);
  await page.screenshot({ path: testInfo.outputPath("original-pharmacy-and-outlet.png") });
});

test("RET01-02B: a lost committed email proof recovers through ordinary native sign-in", async ({
  page,
}, testInfo) => {
  await startNativeRetailSignup(page);
  const applicant = await prepareNativeRetailSignup(page);
  let newReceipts = 0;
  let signupPosts = 0;
  let proofPosts = 0;
  page.on("request", (request) => {
    if (request.method() !== "POST") return;
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/auth/signup/new") newReceipts++;
    if (path === "/api/v1/auth/signup") signupPosts++;
    if (path === "/api/v1/auth/signup/verify-email") proofPosts++;
  });
  const started = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/auth/signup",
  );
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  expect((await started).status()).toBe(202);
  await expect(page.getByRole("heading", { name: "Check your email", exact: true })).toBeVisible();
  const originalBinding = await receiptBinding(page);
  expect(originalBinding).not.toBeNull();
  const link = await localVerificationLink(page, applicant.email);
  const owner = new URLSearchParams(new URL(link).hash.slice(1)).get("userId");
  if (!owner || !/^owner-[a-f0-9-]{36}$/.test(owner))
    throw new Error("Synthetic signup delivery did not identify its original native owner");
  const originalTenant = owner.slice("owner-".length);
  await page.goto(link).catch(() => {
    throw new Error("Local verification navigation failed");
  });
  await expect(page.getByRole("heading", { name: "Set your password", exact: true })).toBeVisible();
  await page.getByLabel("New password", { exact: true }).fill(applicant.password);
  await page.getByLabel("Confirm password", { exact: true }).fill(applicant.password);
  let committed!: (status: number) => void;
  let failed!: (error: Error) => void;
  const outcome = new Promise<number>((resolve, reject) => {
    committed = resolve;
    failed = reject;
  });
  const loseProof = async (route: Route) => {
    if (route.request().method() !== "POST") return route.fallback();
    try {
      const request = route.request();
      const url = new URL(request.url());
      if (url.origin !== origin || url.pathname !== "/api/v1/auth/signup/verify-email")
        throw new Error("Proof response escaped the isolated signup boundary");
      const response = await fetch(url, {
        method: "POST",
        headers: await request.allHeaders(),
        body: request.postData(),
        redirect: "manual",
        signal: AbortSignal.timeout(45_000),
      });
      const hasRotatedReceipt = response.headers
        .get("set-cookie")
        ?.includes("__Host-helivanta-signup=");
      await response.arrayBuffer();
      await route.abort("connectionreset");
      if (!hasRotatedReceipt) throw new Error("Committed proof did not rotate its browser receipt");
      committed(response.status);
    } catch {
      failed(new Error("Could not observe and drop the committed isolated email-proof response"));
      await route.abort("failed").catch(() => undefined);
    }
  };
  await page.route("**/api/v1/auth/signup/verify-email", loseProof);
  try {
    const dropped = page.waitForEvent(
      "requestfailed",
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname === "/api/v1/auth/signup/verify-email",
    );
    await page.getByRole("button", { name: "Set password", exact: true }).click();
    expect(await outcome).toBe(200);
    await nativeSignupPhase(page, "email_proof_lost");
    await dropped;
    expect(await receiptBinding(page)).toBe(originalBinding);
  } finally {
    await page.unroute("**/api/v1/auth/signup/verify-email", loseProof);
  }
  // The browser receives neither the rotated receipt nor any parked setup session.
  await nativeSignupPhase(page, "ordinary_signin_started");
  await page.goto("/login");
  await page.getByLabel("Email or username", { exact: true }).fill(applicant.email);
  await page.getByLabel("Password", { exact: true }).fill(applicant.password);
  const passwordResponse = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/auth/login/password",
  );
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await nativeSignupPhase(page, "ordinary_credentials_submitted");
  const admitted = await passwordResponse;
  await nativeSignupCheck(admitted, "login_password");
  expect(admitted.status(), "Native password admission must complete before MFA setup").toBe(200);
  const { scope } = await finishNativeRetailOutlet(page, applicant, originalTenant);
  expect(scope.tenant).toBe(originalTenant);
  expect(scope.subject).toBe(owner);
  expect(signupPosts).toBe(1);
  expect(newReceipts).toBe(0);
  expect(proofPosts).toBe(1);
  await page.screenshot({
    path: testInfo.outputPath("original-workspace-after-lost-email-proof.png"),
  });
});

test("RET01-02F: private signup receipts cannot cross native pharmacy owners", async ({
  page,
  browser,
}, testInfo) => {
  await startNativeRetailSignup(page);
  const first = await signupRetailOutlet(page);
  const firstBinding = await receiptBinding(page);
  expect(firstBinding).not.toBeNull();
  const secondContext = await browser.newContext({ baseURL: origin });
  const unproved = await browser.newContext({ baseURL: origin });
  try {
    const secondPage = await secondContext.newPage();
    await startNativeRetailSignup(secondPage);
    const second = await signupRetailOutlet(secondPage);
    const secondBinding = await receiptBinding(secondPage);
    expect(secondBinding).not.toBeNull();
    expect(secondBinding).not.toBe(firstBinding);
    expect(second.scope.tenant).not.toBe(first.scope.tenant);
    expect(second.scope.subject).not.toBe(first.scope.subject);

    for (const [current, own, foreign, binding] of [
      [page, first.scope, second.scope, firstBinding],
      [secondPage, second.scope, first.scope, secondBinding],
    ] as const) {
      const headers = {
        "X-Helivanta-Expected-Tenant": own.tenant,
        "X-Helivanta-Expected-Subject": own.subject,
      };
      const ownReadiness = await current.request.get(own.outletPath + "/operating-readiness", {
        headers,
      });
      expect(ownReadiness.status()).toBe(200);
      expect((await ownReadiness.json()).tenant_id).toBe(own.tenant);

      const hidden = await current.request.get(
        `/api/v1/auth/signup?userId=${encodeURIComponent(foreign.subject)}`,
      );
      expect(hidden.status()).toBe(200);
      expect(await hidden.json()).toEqual({ state: "not_started" });
      const denied = await current.request.get(foreign.outletPath + "/operating-readiness", {
        headers,
      });
      expect(denied.status()).toBe(404);
      expect(await receiptBinding(current)).toBe(binding);

      const retained = await current.request.get(
        `/api/v1/auth/signup?userId=${encodeURIComponent(own.subject)}`,
      );
      expect(retained.status()).toBe(200);
      const receipt = await retained.json();
      expect(receipt.state).toBe("ready");
      expect(receipt.kind).toBe("pharmacy");
      expect(receipt.tenantId).toBe(own.tenant);
      const permissions = await current.request.get("/api/v1/iam/me/permissions");
      expect(permissions.status()).toBe(200);
      const identity = await permissions.json();
      expect(identity.tenant_id).toBe(own.tenant);
      expect(identity.subject).toBe(own.subject);
      const workspace = await current.request.get("/api/v1/workforce/workspace-context");
      expect(workspace.status()).toBe(200);
      expect(await workspace.json()).toEqual({
        kind: "pharmacy",
        tenant_id: own.tenant,
        subject: own.subject,
      });
    }

    for (const scope of [first.scope, second.scope]) {
      const hidden = await unproved.request.get(
        `/api/v1/auth/signup?userId=${encodeURIComponent(scope.subject)}`,
      );
      expect(hidden.status()).toBe(200);
      expect(await hidden.json()).toEqual({ state: "not_started" });
      expect((await unproved.request.get(scope.outletPath + "/operating-readiness")).status()).toBe(
        401,
      );
    }
    expect((await unproved.request.get("/api/v1/iam/me/permissions")).status()).toBe(401);
    await page.reload();
    await expect(page.getByText("TEST-MAIN · India", { exact: true })).toBeVisible();
    await expect(page.getByText("Your access here: editor", { exact: true })).toBeVisible();
    await page.screenshot({
      path: testInfo.outputPath("original-owner-after-foreign-receipt-denial.png"),
    });
  } finally {
    await Promise.all([secondContext.close(), unproved.close()]);
  }
});

test("RET01-02D: a used email link recovers only its original owner", async ({
  page,
  browser,
}, testInfo) => {
  await startNativeRetailSignup(page);
  const original = await signupRetailOutlet(page);
  const usedLink = await localVerificationLink(page, original.email);
  const owner = new URLSearchParams(new URL(usedLink).hash.slice(1)).get("userId");
  expect(owner).toBe(original.scope.subject);
  let newReceipts = 0;
  let signupPosts = 0;
  let ownProofPosts = 0;
  page.on("request", (request) => {
    if (request.method() !== "POST") return;
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/auth/signup/new") newReceipts++;
    if (path === "/api/v1/auth/signup") signupPosts++;
    if (path === "/api/v1/auth/signup/verify-email") ownProofPosts++;
  });
  await page.goto(usedLink).catch(() => {
    throw new Error("Used local email-link navigation failed");
  });
  await expectReadyOwnerContinuation(page);
  await nativeSignupPhase(page, "owner_continuation_verified");
  expect(new URL(page.url()).hash).toBe("");
  expect(ownProofPosts).toBe(0);
  expect(signupPosts).toBe(0);
  expect(newReceipts).toBe(0);

  const unproved = await browser.newContext({ baseURL: origin });
  try {
    const unprovedPage = await unproved.newPage();
    await startNativeRetailSignup(unprovedPage);
    const binding = await receiptBinding(unprovedPage);
    expect(binding).not.toBeNull();
    let attempts = 0;
    unprovedPage.on("request", (request) => {
      if (request.method() !== "POST") return;
      const path = new URL(request.url()).pathname;
      if (path === "/api/v1/auth/signup/new") newReceipts++;
      if (path === "/api/v1/auth/signup") signupPosts++;
      if (path === "/api/v1/auth/signup/verify-email") attempts++;
    });
    await unprovedPage.goto(usedLink).catch(() => {
      throw new Error("Unproved local email-link navigation failed");
    });
    await expect(
      unprovedPage.getByRole("heading", { name: "Set your password", exact: true }),
    ).toBeVisible();
    expect(new URL(unprovedPage.url()).hash).toBe("");
    await unprovedPage.getByLabel("New password", { exact: true }).fill(original.password);
    await unprovedPage.getByLabel("Confirm password", { exact: true }).fill(original.password);
    const refused = unprovedPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === "/api/v1/auth/signup/verify-email",
    );
    await unprovedPage.getByRole("button", { name: "Set password", exact: true }).click();
    const response = await refused;
    expect(response.status()).toBe(400);
    expect((await response.json()).error).toBe("signup_refused");
    await nativeSignupPhase(page, "spent_proof_response_refused");
    await expect(applicationAlerts(unprovedPage)).toHaveText(
      "This link has expired or was already used.",
    );
    await nativeSignupPhase(page, "spent_proof_alert_verified");
    expect(await receiptBinding(unprovedPage)).toBe(binding);
    expect(attempts).toBe(1);
    expect((await unproved.request.get("/api/v1/iam/me/permissions")).status()).toBe(401);
    const hidden = await unproved.request.get(
      `/api/v1/auth/signup?userId=${encodeURIComponent(original.scope.subject)}`,
    );
    expect(hidden.status()).toBe(200);
    expect(await hidden.json()).toEqual({ state: "not_started" });
    await unprovedPage.screenshot({ path: testInfo.outputPath("spent-email-proof-refused.png") });
  } finally {
    await unproved.close();
  }
  const permissions = await page.request.get("/api/v1/iam/me/permissions");
  expect(permissions.status()).toBe(200);
  const identity = await permissions.json();
  expect(identity.tenant_id).toBe(original.scope.tenant);
  expect(identity.subject).toBe(original.scope.subject);
  const retained = await page.request.get(
    `/api/v1/auth/signup?userId=${encodeURIComponent(original.scope.subject)}`,
  );
  expect(retained.status()).toBe(200);
  const receipt = await retained.json();
  expect(receipt.state).toBe("ready");
  expect(receipt.kind).toBe("pharmacy");
  expect(receipt.tenantId).toBe(original.scope.tenant);
  const readiness = await page.request.get(original.scope.outletPath + "/operating-readiness", {
    headers: {
      "X-Helivanta-Expected-Tenant": original.scope.tenant,
      "X-Helivanta-Expected-Subject": original.scope.subject,
    },
  });
  expect(readiness.status()).toBe(200);
  expect((await readiness.json()).tenant_id).toBe(original.scope.tenant);
  expect(ownProofPosts).toBe(0);
  expect(signupPosts).toBe(0);
  expect(newReceipts).toBe(0);
});

test("RET01-02C: a lost committed password proof recovers its original workspace", async ({
  page,
}, testInfo) => {
  await startNativeRetailSignup(page);
  let signupPosts = 0;
  let newReceipts = 0;
  let passwordPosts = 0;
  page.on("request", (request) => {
    if (request.method() !== "POST") return;
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/auth/signup") signupPosts++;
    if (path === "/api/v1/auth/signup/new") newReceipts++;
    if (path === "/api/v1/auth/signup/password") passwordPosts++;
  });
  const { applicant, owner, originalTenant } = await prepareNativeRetailPassword(page);
  expect(new URL(page.url()).hash).toBe("");
  await page.getByLabel("New password", { exact: true }).fill(applicant.password);
  await page.getByLabel("Confirm password", { exact: true }).fill(applicant.password);
  const originalBinding = await receiptBinding(page);
  expect(originalBinding).not.toBeNull();
  let committed!: (status: number) => void;
  let failed!: (error: Error) => void;
  const outcome = new Promise<number>((resolve, reject) => {
    committed = resolve;
    failed = reject;
  });
  const loseProof = async (route: Route) => {
    if (route.request().method() !== "POST") return route.fallback();
    try {
      const request = route.request();
      const url = new URL(request.url());
      if (url.origin !== origin || url.pathname !== "/api/v1/auth/signup/password")
        throw new Error("Password proof escaped the isolated signup boundary");
      const response = await fetch(url, {
        method: "POST",
        headers: await request.allHeaders(),
        body: request.postData(),
        redirect: "manual",
        signal: AbortSignal.timeout(45_000),
      });
      const hasRotatedReceipt = response.headers
        .get("set-cookie")
        ?.includes("__Host-helivanta-signup=");
      await response.arrayBuffer();
      await route.abort("connectionreset");
      if (!hasRotatedReceipt)
        throw new Error("Committed password proof did not rotate its browser receipt");
      committed(response.status);
    } catch {
      failed(
        new Error("Could not observe and drop the committed isolated password-proof response"),
      );
      await route.abort("failed").catch(() => undefined);
    }
  };
  await page.route("**/api/v1/auth/signup/password", loseProof);
  try {
    const dropped = page.waitForEvent(
      "requestfailed",
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname === "/api/v1/auth/signup/password",
    );
    await page.getByRole("button", { name: "Set password", exact: true }).click();
    expect(await outcome).toBe(200);
    await nativeSignupPhase(page, "password_proof_lost");
    await dropped;
    expect(await receiptBinding(page)).toBe(originalBinding);
  } finally {
    await page.unroute("**/api/v1/auth/signup/password", loseProof);
  }
  await nativeSignupPhase(page, "ordinary_signin_started");
  await page.goto("/login");
  await page.getByLabel("Email or username", { exact: true }).fill(applicant.email);
  await page.getByLabel("Password", { exact: true }).fill(applicant.password);
  const passwordResponse = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/auth/login/password",
  );
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await nativeSignupPhase(page, "ordinary_credentials_submitted");
  const admitted = await passwordResponse;
  await nativeSignupCheck(admitted, "login_password");
  expect(admitted.status(), "Native password admission must complete before MFA setup").toBe(200);
  const { scope } = await finishNativeRetailOutlet(page, applicant, originalTenant);
  expect(scope.tenant).toBe(originalTenant);
  expect(scope.subject).toBe(owner);
  expect(signupPosts).toBe(1);
  expect(newReceipts).toBe(0);
  expect(passwordPosts).toBe(1);
  await page.screenshot({
    path: testInfo.outputPath("original-workspace-after-lost-password-proof.png"),
  });
});

test("RET01-02D-password: a used password link recovers only its original owner", async ({
  page,
  browser,
}, testInfo) => {
  await startNativeRetailSignup(page);
  let signupPosts = 0;
  let newReceipts = 0;
  let passwordPosts = 0;
  page.on("request", (request) => {
    if (request.method() !== "POST") return;
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/auth/signup") signupPosts++;
    if (path === "/api/v1/auth/signup/new") newReceipts++;
    if (path === "/api/v1/auth/signup/password") passwordPosts++;
  });
  const { applicant, owner, originalTenant, passwordLink } =
    await prepareNativeRetailPassword(page);
  expect(new URL(page.url()).hash).toBe("");
  await page.getByLabel("New password", { exact: true }).fill(applicant.password);
  await page.getByLabel("Confirm password", { exact: true }).fill(applicant.password);
  const accepted = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/auth/signup/password",
  );
  await page.getByRole("button", { name: "Set password", exact: true }).click();
  expect((await accepted).status()).toBe(200);
  const { scope } = await finishNativeRetailOutlet(page, applicant, originalTenant);
  expect(scope.subject).toBe(owner);
  await page.goto(passwordLink).catch(() => {
    throw new Error("Used local password-link navigation failed");
  });
  await expectReadyOwnerContinuation(page);
  await nativeSignupPhase(page, "owner_continuation_verified");
  expect(new URL(page.url()).hash).toBe("");
  expect(passwordPosts).toBe(1);

  const unproved = await browser.newContext({ baseURL: origin });
  try {
    const unprovedPage = await unproved.newPage();
    await startNativeRetailSignup(unprovedPage);
    const binding = await receiptBinding(unprovedPage);
    expect(binding).not.toBeNull();
    let attempts = 0;
    unprovedPage.on("request", (request) => {
      if (request.method() !== "POST") return;
      const path = new URL(request.url()).pathname;
      if (path === "/api/v1/auth/signup") signupPosts++;
      if (path === "/api/v1/auth/signup/new") newReceipts++;
      if (path === "/api/v1/auth/signup/password") attempts++;
    });
    await unprovedPage.goto(passwordLink).catch(() => {
      throw new Error("Unproved local password-link navigation failed");
    });
    await expect(
      unprovedPage.getByRole("heading", { name: "Set your password", exact: true }),
    ).toBeVisible();
    expect(new URL(unprovedPage.url()).hash).toBe("");
    await unprovedPage.getByLabel("New password", { exact: true }).fill(applicant.password);
    await unprovedPage.getByLabel("Confirm password", { exact: true }).fill(applicant.password);
    const refused = unprovedPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === "/api/v1/auth/signup/password",
    );
    await unprovedPage.getByRole("button", { name: "Set password", exact: true }).click();
    const response = await refused;
    expect(response.status()).toBe(400);
    expect((await response.json()).error).toBe("signup_refused");
    await nativeSignupPhase(page, "spent_proof_response_refused");
    await expect(applicationAlerts(unprovedPage)).toHaveText(
      "This link has expired or was already used.",
    );
    await nativeSignupPhase(page, "spent_proof_alert_verified");
    expect(await receiptBinding(unprovedPage)).toBe(binding);
    expect(attempts).toBe(1);
    expect((await unproved.request.get("/api/v1/iam/me/permissions")).status()).toBe(401);
    const hidden = await unproved.request.get(
      `/api/v1/auth/signup?userId=${encodeURIComponent(owner)}`,
    );
    expect(hidden.status()).toBe(200);
    expect(await hidden.json()).toEqual({ state: "not_started" });
    await unprovedPage.screenshot({
      path: testInfo.outputPath("spent-password-proof-refused.png"),
    });
  } finally {
    await unproved.close();
  }
  const permissions = await page.request.get("/api/v1/iam/me/permissions");
  expect(permissions.status()).toBe(200);
  const identity = await permissions.json();
  expect(identity.tenant_id).toBe(originalTenant);
  expect(identity.subject).toBe(owner);
  const retained = await page.request.get(
    `/api/v1/auth/signup?userId=${encodeURIComponent(owner)}`,
  );
  expect(retained.status()).toBe(200);
  const receipt = await retained.json();
  expect(receipt.state).toBe("ready");
  expect(receipt.kind).toBe("pharmacy");
  expect(receipt.tenantId).toBe(originalTenant);
  const readiness = await page.request.get(scope.outletPath + "/operating-readiness", {
    headers: {
      "X-Helivanta-Expected-Tenant": originalTenant,
      "X-Helivanta-Expected-Subject": owner,
    },
  });
  expect(readiness.status()).toBe(200);
  expect((await readiness.json()).tenant_id).toBe(originalTenant);
  expect(signupPosts).toBe(1);
  expect(newReceipts).toBe(0);
  expect(passwordPosts).toBe(1);
});

test("RET01-02E: paused provisioning retains its original signup", async ({ page }, testInfo) => {
  await startNativeRetailSignup(page);
  const applicant = await prepareNativeRetailSignup(page);
  let signupPosts = 0;
  let newReceipts = 0;
  page.on("request", (request) => {
    if (request.method() !== "POST") return;
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/auth/signup") signupPosts++;
    if (path === "/api/v1/auth/signup/new") newReceipts++;
  });
  await withPausedRetailProvisioner(async (resume) => {
    await nativeSignupPhase(page, "provisioner_paused");
    const started = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === "/api/v1/auth/signup",
    );
    await page.getByRole("button", { name: "Create workspace", exact: true }).click();
    expect([202, 503]).toContain((await started).status());
    const binding = await receiptBinding(page);
    expect(binding).not.toBeNull();
    for (let observation = 0; observation < 3; observation++) {
      const pending = await page.request.get("/api/v1/auth/signup");
      expect([200, 503]).toContain(pending.status());
      if (pending.status() === 200) {
        const status = await pending.json();
        expect([
          "provisioning",
          "email_action_required",
          "password_action_required",
          "needs_support",
        ]).toContain(status.state);
        expect(status.state).not.toBe("ready");
      }
      expect((await page.request.get("/api/v1/iam/me/permissions")).status()).toBe(401);
    }
    await nativeSignupPhase(page, "provisioning_observed");
    await page.screenshot({
      path: testInfo.outputPath("paused-provisioner-does-not-admit-owner.png"),
    });
    resume();
    await nativeSignupPhase(page, "provisioner_restored");
    expect(await receiptBinding(page)).toBe(binding);
    const delivery = await localVerificationLink(page, applicant.email);
    const owner = new URLSearchParams(new URL(delivery).hash.slice(1)).get("userId");
    if (!owner || !/^owner-[a-f0-9-]{36}$/.test(owner))
      throw new Error("Original isolated signup delivery did not identify its native owner");
    const tenant = owner.slice("owner-".length);
    const { scope } = await completeNativeRetailOutlet(page, applicant);
    expect(scope.tenant).toBe(tenant);
    expect(scope.subject).toBe(owner);
    expect(signupPosts).toBe(1);
    expect(newReceipts).toBe(0);
    await page.screenshot({
      path: testInfo.outputPath("original-workspace-after-controller-resume.png"),
    });
  });
});
