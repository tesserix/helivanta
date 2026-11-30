import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { test, expect, type Page } from "@playwright/test";

import { SHELL_PORT, ZITADEL_ORIGIN, webOrigin } from "./support/hosts";
import { login, specAdmin, specPharmacist } from "./support/login";
import { signOut } from "./support/sign-out";
import { recordedZitadelSession, zitadelSessionStatus } from "./support/zitadel-session";

// The OIDC client the shell's Zitadel app is, as scripts/zitadel-bootstrap.mjs
// wrote it. Read at run time: make's -include of this file is parsed before
// dev-infra creates it on a fresh clone.
function webClientId(): string {
  const env = readFileSync(resolve(process.cwd(), "../dev/zitadel/secrets/zitadel.env"), "utf8");
  const id = /^ZITADEL_CLIENT_ID=(.+)$/m.exec(env)?.[1]?.trim();
  if (!id) throw new Error("dev/zitadel/secrets/zitadel.env sets no ZITADEL_CLIENT_ID");
  return id;
}

// The IdP's origin and the app's, read from tests/support/hosts.ts. They are
// different REGISTRABLE DOMAINS on purpose — see
// e2e/tests/cross-site-harness.spec.ts.
const WEB_ORIGIN = webOrigin(SHELL_PORT);

// Everything script can read that could carry a credential: oidc-client-ts's
// `oidc.` entries, any storage value naming an id_token or verifier, and any
// script-readable cookie that is a session, handshake or token.
async function storedCredentialKeys(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const found: string[] = [];
    for (const cookie of document.cookie.split(";")) {
      const [name = "", value = ""] = cookie.trim().split("=");
      if (/^helivanta_(session|oidc)$|token/i.test(name) || /^eyJ/.test(value)) {
        found.push(`cookie:${name}`);
      }
    }
    for (const store of [window.sessionStorage, window.localStorage]) {
      for (let i = 0; i < store.length; i++) {
        const key = store.key(i) ?? "";
        const value = store.getItem(key) ?? "";
        if (key.startsWith("oidc.") || /id_token|code_verifier/.test(key + value)) found.push(key);
      }
    }
    return found;
  });
}

async function signOutToLanding(page: Page): Promise<void> {
  await signOut(page);
  // POST /logout revokes (#781), ends the Zitadel session and sets the
  // session-end cookie before the browser navigates (#915 spec D4/D5), so
  // the landing is the signed-out one with its button, never a start (#847).
  await page.waitForURL(`${WEB_ORIGIN}/login`, { timeout: 15_000 });
  await expect(page.getByText("You are signed out.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
}

// #781's replay test, rewritten for #915: the browser no longer holds an
// id_token at all, so there is nothing in it to replay. What is asserted is
// the absence itself, after sign-in and after sign-out, and that sign-out
// deleted the Zitadel session the Helivanta session recorded (spec D4),
// checked at Zitadel itself as spike 1 did.
test("the browser holds no IdP credential, and sign-out deletes the Zitadel session", async ({
  page,
}) => {
  await login(page);
  expect(await storedCredentialKeys(page), "after sign-in").toEqual([]);
  const sid = await recordedZitadelSession(page.context());
  expect(sid, "the session records the Zitadel session it came from").toBeTruthy();
  expect(await zitadelSessionStatus(sid!), "the Zitadel session lives before sign-out").toBe(200);

  await signOutToLanding(page);
  expect(await storedCredentialKeys(page), "after sign-out").toEqual([]);
  expect(
    await zitadelSessionStatus(sid!),
    "sign-out must delete the Zitadel session (DELETE /v2/sessions/{sid}), not only Helivanta's",
  ).toBe(404);

  // UI-level only, on top of the check above: a plain authorize (no
  // prompt) after sign-out shows the credential card rather than silently
  // reaching the callback.
  const plainAuthorize =
    `${ZITADEL_ORIGIN}/oauth/v2/authorize?client_id=${webClientId()}` +
    `&redirect_uri=${encodeURIComponent(`${WEB_ORIGIN}/api/v1/auth/oidc/callback`)}` +
    `&response_type=code&scope=openid&state=s&nonce=n` +
    `&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256`;
  await page.goto(plainAuthorize);
  await expect(page.getByLabel("Email or username", { exact: true })).toBeVisible({
    timeout: 15_000,
  });
});

// Clearing the browser protects the shared workstation; only the watermark
// protects a credential that has already left it. The session cookie is the
// only credential left, so it is the one held across the sign-out and
// replayed: only the server-side revocation can refuse it
// (docs/superpowers/specs/2026-08-13-credential-revocation-design.md D1/D2).
test("a session captured before sign-out is refused afterwards", async ({ page, playwright }) => {
  await login(page);
  const captured = (await page.context().cookies()).find(
    (cookie) => cookie.name === "helivanta_session",
  )?.value;
  expect(captured, "precondition: a session cookie was issued").toBeTruthy();

  // A context of its own, holding only the replayed cookie.
  const replay = await playwright.request.newContext({
    baseURL: WEB_ORIGIN,
    extraHTTPHeaders: { cookie: `helivanta_session=${captured}` },
  });
  try {
    const probe = () => replay.get("/api/v1/iam/me/permissions");
    expect((await probe()).status(), "the captured session works before sign-out").toBe(200);

    await signOutToLanding(page);

    expect(
      (await probe()).status(),
      "a session captured before sign-out was still accepted afterwards; the watermark is not being written",
    ).toBe(401);
  } finally {
    await replay.dispose();
  }
});

// #847: signing out and then signing in as a DIFFERENT person is the
// ordinary end of a shift on a shared terminal. A start racing the previous
// session's teardown once failed it with "User not found in the system".
// The next person uses the landing's own button, and nothing starts until
// they press it.
test("after a sign-out, a different person signs in from the landing's button", async ({
  page,
}) => {
  await login(page, specAdmin());
  const starts: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/v1/auth/oidc/start") starts.push(request.url());
  });
  await signOutToLanding(page);
  // The landing stays put: no sign-in starts on arrival.
  await page.waitForTimeout(2_000);
  expect(starts, "nothing may start a sign-in while the signed-out landing is shown").toEqual([]);
  await expect(page.getByText("You are signed out.")).toBeVisible();

  await page.getByRole("button", { name: "Sign in" }).click();
  const next = specPharmacist();
  await page.getByLabel("Email or username", { exact: true }).fill(next.email);
  await page.getByLabel("Password", { exact: true }).fill(next.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible({
    timeout: 30_000,
  });
  expect(starts, "the button started exactly one, unscoped, sign-in").toEqual([
    `${WEB_ORIGIN}/api/v1/auth/oidc/start?purpose=email-login`,
  ]);
  const email = await page.evaluate(async () => {
    const res = await fetch("/api/v1/iam/me/profile");
    return res.ok ? ((await res.json()) as { email?: string }).email : `status ${res.status}`;
  });
  expect(email).toBe(next.email);
});
