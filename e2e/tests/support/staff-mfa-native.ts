import { randomUUID } from "node:crypto";
import { lstatSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, test, type Page, type APIRequestContext, type Browser } from "@playwright/test";
import { specAdmin, specPharmacist, type Credentials } from "./login";
import { uuidv7 } from "./pharmacy";
import { generateTOTP } from "./totp";
import { ZITADEL_ORIGIN } from "./hosts";
import { chooseAuthenticatorApp } from "./enrol-step";
import { renewRecoveredNativeSession } from "./native-session-renewal";
import nativeStaffTenants from "../../../scripts/lib/native-staff-fixture-tenants.json" with { type: "json" };

const permissions = "/api/v1/iam/me/permissions";

async function identity(request: APIRequestContext, tenant: string) {
  const response = await request.get(permissions);
  expect(response.status()).toBe(200);
  const result = (await response.json()) as { tenant_id: string; subject: string };
  expect(result.tenant_id).toBe(tenant);
  return {
    subject: result.subject,
    headers: {
      "X-Helivanta-Expected-Tenant": result.tenant_id,
      "X-Helivanta-Expected-Subject": result.subject,
    },
  };
}
export async function signInNativeStaff(page: Page, account: Credentials, tenant: string) {
  // A workspace link starts the scoped sign-in on arrival (#1947 D5).
  await page.goto(`/login?workspace=${tenant}`);
  await page.getByLabel("Email or username", { exact: true }).fill(account.email);
  await page.getByLabel("Password", { exact: true }).fill(account.password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
}
async function code(page: Page, label: string, secret: string) {
  const group = page.getByRole("group", { name: label, exact: true });
  await expect(group).toBeVisible();
  await group
    .getByRole("textbox", { name: "Digit 1", exact: true })
    .pressSequentially(generateTOTP(secret));
}

// Registers a security key for the user through Zitadel's native API, with the
// page's virtual authenticator answering. Helivanta's registry never sees it.
async function registerNativeKey(
  page: Page,
  native: (path: string, data?: unknown) => Promise<unknown>,
  subject: string,
) {
  const domain = new URL(test.info().project.use.baseURL!).hostname;
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "usb",
      hasResidentKey: false,
      hasUserVerification: true,
      isUserVerified: true,
    },
  });
  const registration = (await native(`/v2/users/${subject}/u2f`, { domain })) as {
    u2fId: string;
    publicKeyCredentialCreationOptions: {
      publicKey: { challenge: string; user: { id: string }; excludeCredentials?: { id: string }[] };
    };
  };
  const credential = await page.evaluate(async (options) => {
    const decode = (v: string) =>
      Uint8Array.from(atob(v.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
    const encode = (b: ArrayBuffer) =>
      btoa(String.fromCharCode(...new Uint8Array(b)))
        .replace(/\+/g, "-")
        .replace(/\//g, "_")
        .replace(/=+$/, "");
    const pk = options.publicKey;
    const created = (await navigator.credentials.create({
      publicKey: {
        ...pk,
        challenge: decode(pk.challenge),
        user: { ...pk.user, id: decode(pk.user.id) },
        excludeCredentials: (pk.excludeCredentials ?? []).map((d: { id: string }) => ({
          ...d,
          id: decode(d.id),
        })),
      } as unknown as PublicKeyCredentialCreationOptions,
    })) as PublicKeyCredential;
    const response = created.response as AuthenticatorAttestationResponse;
    return {
      id: created.id,
      rawId: encode(created.rawId),
      type: created.type,
      response: {
        attestationObject: encode(response.attestationObject),
        clientDataJSON: encode(response.clientDataJSON),
      },
    };
  }, registration.publicKeyCredentialCreationOptions);
  await native(`/v2/users/${subject}/u2f/${registration.u2fId}`, {
    publicKeyCredential: credential,
    tokenName: "Original synthetic key",
  });
}

// factor "security_key" (#1905) starts the colleague with only a natively
// registered security key and re-enrols with a key on Helivanta's page.
export async function exerciseNativeStaffMFARecovery(
  { page, browser }: { page: Page; browser: Browser },
  kind: "hospital" | "pharmacy",
  factor: "totp" | "security_key" = "totp",
) {
  const tenant = nativeStaffTenants[kind];
  const slug = kind === "hospital" ? "staff-mfa-recovery-native" : "staff-mfa-pharmacy-native";
  if (
    process.env.HELIVANTA_STAFF_MFA_RECOVERY_FIXTURE !== "true" ||
    new URL(test.info().project.use.baseURL!).origin !== "http://helivanta.localhost:4301" ||
    ZITADEL_ORIGIN !== "http://auth.tesserix.localhost:20080"
  )
    throw new Error("native Staff MFA recovery requires the isolated explicit fixture");
  const target = specPharmacist();
  if (target.email !== `e2e-${slug}-pharmacist@helivanta.dev`)
    throw new Error("native Staff MFA account is not isolated");
  const file = resolve(__dirname, "../../../dev/zitadel/secrets/native-staff-setup.pat");
  const info = lstatSync(file);
  if (
    !info.isFile() ||
    info.isSymbolicLink() ||
    (info.mode & 0o777) !== 0o600 ||
    info.size < 1 ||
    info.size > 8192
  )
    throw new Error("private local native setup credential unavailable");
  const pat = readFileSync(file, "utf8").trim();
  async function native(path: string, data?: unknown, org?: string, method?: string) {
    const response = await fetch(ZITADEL_ORIGIN + path, {
      method: method ?? (data === undefined ? "GET" : "POST"),
      redirect: "error",
      signal: AbortSignal.timeout(10_000),
      headers: {
        Authorization: `Bearer ${pat}`,
        "Content-Type": "application/json",
        ...(org ? { "x-zitadel-orgid": org } : {}),
      },
      ...(data === undefined ? {} : { body: JSON.stringify(data) }),
    });
    expect(response.status).toBe(200);
    return await response.json();
  }
  // A previous run leaves a real factor enrolled. Reset only this exact,
  // explicitly enabled synthetic subject after live organization proof.
  const found = await native("/v2/users", {
    queries: [{ userNameQuery: { userName: target.email, method: "TEXT_QUERY_METHOD_EQUALS" } }],
  });
  expect(found.result).toHaveLength(1);
  const setupUser = found.result[0];
  expect(setupUser.userId).toMatch(/^[A-Za-z0-9_-]{1,200}$/);
  const setupProof = await native(`/v2/users/${setupUser.userId}`);
  expect(setupProof.user.userId).toBe(setupUser.userId);
  expect(setupProof.user.username).toBe(target.email);
  expect(setupProof.user.human.email.email).toBe(target.email);
  expect(setupProof.user.details.resourceOwner).toBe(`helivanta-${tenant}`);
  const setupFactorsPath = `/management/v1/users/${setupUser.userId}/auth_factors/_search`;
  const setupFactors = await native(setupFactorsPath, {}, `helivanta-${tenant}`);
  for (const registered of setupFactors.result ?? []) {
    if (registered.u2f?.id) {
      expect(registered.u2f.id).toMatch(/^[A-Za-z0-9_-]{1,200}$/);
      await native(
        `/v2/users/${setupUser.userId}/u2f/${registered.u2f.id}`,
        undefined,
        undefined,
        "DELETE",
      );
    } else if (registered.otp) {
      await native(`/v2/users/${setupUser.userId}/totp`, undefined, undefined, "DELETE");
    } else {
      throw new Error("Unexpected factor on isolated native Staff fixture");
    }
  }
  const remaining = await native(setupFactorsPath, {}, `helivanta-${tenant}`);
  expect(remaining.result ?? []).toHaveLength(0);
  const targetContext = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  const reviewerContext = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  const foreignContext =
    kind === "pharmacy"
      ? await browser.newContext({ baseURL: test.info().project.use.baseURL })
      : null;
  try {
    const targetPage = await targetContext.newPage();
    const reviewerPage = await reviewerContext.newPage();
    await signInNativeStaff(targetPage, target, tenant);
    await targetPage.waitForURL((url) => url.pathname === "/dashboard");
    const colleague = await identity(targetPage.request, tenant);
    const nativeUser = await native(`/v2/users/${colleague.subject}`);
    expect(nativeUser.user.details.resourceOwner).toBe(`helivanta-${tenant}`);
    expect(nativeUser.user.human.email.email).toBe(target.email);
    expect(typeof nativeUser.user.human.passwordChanged).toBe("string");
    const members = await native(
      "/management/v1/orgs/me/members/_search",
      { query: { limit: 1 }, queries: [{ userIdQuery: { userId: colleague.subject } }] },
      `helivanta-${tenant}`,
    );
    const details = members.details ?? {};
    const membershipProof = {
      memberCount: Array.isArray(members.result) ? members.result.length : 0,
      total: "totalResult" in details ? details.totalResult : "omitted",
      sequence: "processedSequence" in details ? details.processedSequence : "omitted",
      hasTimestamp: typeof details.viewTimestamp === "string",
    };
    expect(members.result === undefined || Array.isArray(members.result)).toBe(true);
    expect(membershipProof.memberCount).toBe(0);
    expect(membershipProof.sequence, JSON.stringify(membershipProof)).toMatch(
      /^(?:omitted|0|[1-9][0-9]*)$/,
    );
    if (membershipProof.total !== "omitted") expect(membershipProof.total).toBe("0");
    if (
      membershipProof.total === "omitted" ||
      membershipProof.sequence === "omitted" ||
      membershipProof.sequence === "0"
    ) {
      const timestamp = Date.parse(details.viewTimestamp);
      expect(
        membershipProof.hasTimestamp &&
          Number.isFinite(timestamp) &&
          timestamp > 0 &&
          timestamp <= Date.now(),
        JSON.stringify(membershipProof),
      ).toBe(true);
    }
    // A natively registered key is not in Helivanta's registry, so it cannot
    // sign in there; the password-only session before it is the old session.
    let originalSecret = "";
    if (factor === "security_key") {
      await registerNativeKey(targetPage, native, colleague.subject);
    } else {
      const initial = await native(`/v2/users/${colleague.subject}/totp`, {});
      if (typeof initial.secret !== "string" || !/^[A-Z2-7]+$/.test(initial.secret))
        throw new Error("native initial factor unavailable");
      originalSecret = initial.secret as string;
      await native(`/v2/users/${colleague.subject}/totp/verify`, {
        code: generateTOTP(originalSecret),
      });
      await targetContext.clearCookies();
      await signInNativeStaff(targetPage, target, tenant);
      await code(targetPage, "Verification code", originalSecret);
      await targetPage.waitForURL((url) => url.pathname === "/dashboard");
      await identity(targetPage.request, tenant);
    }
    const old = (await targetContext.cookies()).find(
      (cookie) => cookie.name === "helivanta_session",
    );
    if (!old?.value) throw new Error("normal native sign-in did not establish a session");
    const oldCookie = `helivanta_session=${old.value}`;
    await signInNativeStaff(page, specAdmin(), tenant);
    await page.waitForURL((url) => url.pathname === "/dashboard");
    const actor = await identity(page.request, tenant);
    await signInNativeStaff(
      reviewerPage,
      { email: `e2e-${slug}-reviewer@helivanta.dev`, password: target.password },
      tenant,
    );
    await reviewerPage.waitForURL((url) => url.pathname === "/dashboard");
    const reviewer = await identity(reviewerPage.request, tenant);
    const hospital = kind === "hospital" ? randomUUID() : uuidv7(),
      staff = randomUUID(),
      link = uuidv7();
    const root = `/api/v1/workforce/${kind === "hospital" ? "hospitals" : "pharmacies"}/${hospital}`;
    const name = `Synthetic native recovery ${hospital.slice(0, 8)}`;
    const staffName = "Synthetic Native Recovery Colleague";
    if (kind === "pharmacy") {
      const pharma = await page.request.put(`/api/v1/pharmacy/pharmacies/${hospital}`, {
        headers: actor.headers,
        data: { code: `NATIVE-MFA-${hospital.slice(-8)}`, name, ownership_type: "independent" },
      });
      expect(pharma.status()).toBe(200);
    }
    expect(
      (
        await page.request.put(root, {
          headers: actor.headers,
          data: kind === "hospital" ? { name } : {},
        })
      ).status(),
    ).toBe(200);
    const putStaff = () =>
      page.request.put(
        `${root}/staff/${staff}${kind === "pharmacy" ? "?directory_context=v1" : ""}`,
        {
          headers: actor.headers,
          data: {
            ...(kind === "pharmacy"
              ? { expected_version: 0, directory_context_version: "v1" }
              : {}),
            employee_code: "NATIVE-MFA-01",
            display_name: staffName,
            job_category: "pharmacist",
            employment_status: "active",
          },
        },
      );
    expect((await putStaff()).status()).toBe(404);
    for (const subject of [actor.subject, reviewer.subject]) {
      expect(
        (
          await page.request.put(`${root}/access/${subject}`, {
            headers: actor.headers,
            data: { level: "manager" },
          })
        ).status(),
      ).toBe(200);
    }
    expect((await putStaff()).status()).toBe(200);
    const links = `${root}/staff/${staff}/${kind === "hospital" ? "login-links" : "account-links"}`;
    const proposalInput = {
      ...(kind === "pharmacy" ? { expected_staff_version: 1 } : {}),
      subject: colleague.subject,
      reason: "Verified isolated native Staff account",
    };
    const propose = () =>
      page.request.put(`${links}/${link}`, {
        headers: actor.headers,
        data: proposalInput,
      });
    const proposal = await propose();
    expect(proposal.status()).toBe(kind === "hospital" ? 200 : 201);
    if (kind === "pharmacy") {
      const replay = await propose();
      expect(replay.status()).toBe(200);
      expect(await replay.json()).toEqual(await proposal.json());
    }
    const decisionPath = `${links}/${link}/${kind === "hospital" ? "decision" : `commands/${uuidv7()}`}`;
    const decisionInput = {
      expected_version: 1,
      decision: "approve",
      reason: "Independent synthetic identity review",
    };
    const approve = () =>
      reviewerPage.request.fetch(decisionPath, {
        method: kind === "hospital" ? "POST" : "PUT",
        headers: reviewer.headers,
        data: decisionInput,
      });
    const decision = await approve();
    expect(decision.status()).toBe(kind === "hospital" ? 200 : 201);
    if (kind === "pharmacy") {
      const replay = await approve();
      expect(replay.status()).toBe(200);
      expect(await replay.json()).toEqual(await decision.json());
    }
    const stale = uuidv7();
    expect(
      (
        await page.request.put(`${root}/staff/${staff}/mfa-recoveries/${stale}`, {
          headers: actor.headers,
          data: {
            commandId: stale,
            expectedLinkId: link,
            expectedLinkVersion: 3,
            expectedStaffVersion: 1,
            reason: "Stale source must not remove a factor",
          },
        })
      ).status(),
    ).toBe(409);
    if (foreignContext) {
      const foreignPage = await foreignContext.newPage();
      const foreignTenant = nativeStaffTenants.hospital;
      await signInNativeStaff(
        foreignPage,
        { email: "e2e-staff-mfa-pharmacy-native-foreign@helivanta.dev", password: target.password },
        foreignTenant,
      );
      await foreignPage.waitForURL((url) => url.pathname === "/dashboard");
      const foreign = await identity(foreignPage.request, foreignTenant);
      const command = uuidv7();
      expect(
        (
          await foreignPage.request.put(`${root}/staff/${staff}/mfa-recoveries/${command}`, {
            headers: foreign.headers,
            data: {
              commandId: command,
              expectedLinkId: link,
              expectedLinkVersion: 2,
              expectedStaffVersion: 1,
              reason: "Foreign tenant cannot reset this Staff account",
            },
          })
        ).status(),
      ).toBe(404);
      expect(
        (
          await page.request.get(`/api/v1/workforce/hospitals/${hospital}/staff/${staff}`, {
            headers: actor.headers,
          })
        ).status(),
      ).toBe(404);
    }
    const before = await native(`/v2/users/${colleague.subject}/authentication_methods`);
    expect(before.authMethodTypes.includes("AUTHENTICATION_METHOD_TYPE_TOTP")).toBe(
      factor === "totp",
    );
    expect(before.authMethodTypes.includes("AUTHENTICATION_METHOD_TYPE_U2F")).toBe(
      factor === "security_key",
    );
    expect(
      (await targetPage.request.get(permissions, { headers: { Cookie: oldCookie } })).status(),
    ).toBe(200);

    await page.goto(kind === "hospital" ? "/workforce" : "/pharmacy/staff");
    await page
      .getByRole("combobox", {
        name: kind === "hospital" ? "Hospital" : "Pharmacy employer",
        exact: true,
      })
      .click();
    await page.getByRole("option", { name, exact: true }).click();
    await page
      .getByRole("button", {
        name: kind === "hospital" ? `Sign-in access for ${staffName}` : `Edit ${staffName}`,
        exact: true,
      })
      .click();
    await page.getByRole("button", { name: "Reset authenticator", exact: true }).click();
    await page
      .getByLabel("Reason for authenticator reset", { exact: true })
      .fill("Verified synthetic Staff lost their authenticator");
    await page
      .getByRole("checkbox", { name: "I verified the Staff member and authorize this reset." })
      .check();
    const dispatch = page.waitForResponse(
      (response) =>
        response.request().method() === "PUT" &&
        new URL(response.url()).pathname.startsWith(`${root}/staff/${staff}/mfa-recoveries/`),
    );
    await page.getByRole("button", { name: "Confirm authenticator reset", exact: true }).click();
    const acknowledged = await dispatch;
    expect(acknowledged.status()).toBe(202);
    expect((await acknowledged.json()).state).toBe("awaiting_enrollment");
    await expect(
      page.getByRole("status").filter({ hasText: "The authenticator reset was acknowledged." }),
    ).toBeVisible();
    const removed = await native(`/v2/users/${colleague.subject}/authentication_methods`);
    expect((removed.authMethodTypes ?? []).includes("AUTHENTICATION_METHOD_TYPE_TOTP")).toBe(false);
    expect((removed.authMethodTypes ?? []).includes("AUTHENTICATION_METHOD_TYPE_U2F")).toBe(false);
    expect(
      (await targetPage.request.get(permissions, { headers: { Cookie: oldCookie } })).status(),
    ).toBe(401);
    expect(
      (
        await targetPage.request.post("/api/v1/auth/renew", { headers: { Cookie: oldCookie } })
      ).status(),
    ).toBe(401);

    // Native auth_time has whole-second precision; cross the committed revocation cutoff.
    await targetPage.waitForTimeout(1100);
    await targetContext.clearCookies();
    await signInNativeStaff(targetPage, target, tenant);
    if (factor === "totp") {
      await chooseAuthenticatorApp(targetPage);
      const replacement = (
        await targetPage.getByLabel("Authenticator setup key", { exact: true }).textContent()
      )?.trim();
      if (!replacement || !/^[A-Z2-7]+$/.test(replacement) || replacement === originalSecret)
        throw new Error("native recovery did not issue a replacement factor");
      expect((await targetPage.request.get(permissions)).status()).toBe(401);
      await code(targetPage, "Confirmation code", replacement);
    } else {
      // Registers the replacement key (create), then signs in with it (get).
      await expect(
        targetPage.getByRole("heading", { name: "Set up two-step verification", exact: true }),
      ).toBeVisible();
      expect((await targetPage.request.get(permissions)).status()).toBe(401);
      await targetPage.getByLabel("Key name", { exact: true }).fill("Replacement synthetic key");
      await targetPage.getByRole("button", { name: "Security key", exact: true }).click();
    }
    await targetPage.waitForURL((url) => url.pathname === "/dashboard", { timeout: 35000 });
    await identity(targetPage.request, tenant);
    await renewRecoveredNativeSession(targetPage.request);
    await identity(targetPage.request, tenant);
    await page.getByRole("button", { name: "Check recovery status", exact: true }).click();
    await expect(
      page.getByRole("status").filter({ hasText: "This recovery request is complete." }),
    ).toBeVisible();
    if (factor === "security_key") {
      const replaced = await native(`/v2/users/${colleague.subject}/authentication_methods`);
      expect(replaced.authMethodTypes).toContain("AUTHENTICATION_METHOD_TYPE_U2F");
      expect(replaced.authMethodTypes).not.toContain("AUTHENTICATION_METHOD_TYPE_TOTP");
    }
    expect(
      (await targetPage.request.get(permissions, { headers: { Cookie: oldCookie } })).status(),
    ).toBe(401);
  } finally {
    await foreignContext?.close();
    await reviewerContext.close();
    await targetContext.close();
  }
}
