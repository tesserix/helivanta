import { test, expect, type Page } from "@playwright/test";

import { webClientId } from "./support/id-token";
import { SHELL_PORT, ZITADEL_ORIGIN, webOrigin } from "./support/hosts";
import { login, specAdmin, specPharmacist } from "./support/login";
import { signOut } from "./support/sign-out";

// The IdP's origin and the app's, read from tests/support/hosts.ts. They are
// different REGISTRABLE DOMAINS on purpose — see
// e2e/tests/cross-site-harness.spec.ts.
const WEB_ORIGIN = webOrigin(SHELL_PORT);

// Every key in script-readable storage that could carry an IdP credential:
// oidc-client-ts's `oidc.` entries, or any value naming an id_token.
async function storedCredentialKeys(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const found: string[] = [];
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
// ended Zitadel's own session, not only Helivanta's.
test("the browser holds no IdP credential, and sign-out ends the Zitadel session", async ({
  page,
}) => {
  await login(page);
  expect(await storedCredentialKeys(page), "after sign-in").toEqual([]);

  await signOutToLanding(page);
  expect(await storedCredentialKeys(page), "after sign-out").toEqual([]);

  // A surviving Zitadel session would sign the next person at a shared
  // terminal in silently. It has to be checked with an authorize request
  // carrying NO prompt: every Helivanta start sends prompt=login, which
  // forces a credential form whether or not a session survives, so only a
  // plain authorize can fail this.
  const plainAuthorize =
    `${ZITADEL_ORIGIN}/oauth/v2/authorize?client_id=${webClientId()}` +
    `&redirect_uri=${encodeURIComponent(`${WEB_ORIGIN}/api/v1/auth/oidc/callback`)}` +
    `&response_type=code&scope=openid&state=s&nonce=n` +
    `&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256`;
  await page.goto(plainAuthorize);
  await expect(
    page.getByLabel("Email or username", { exact: true }),
    "a plain authorize after sign-out must prompt for credentials; reaching the callback " +
      "silently means Zitadel's session outlived sign-out (DELETE /v2/sessions/{sid} failed)",
  ).toBeVisible({ timeout: 15_000 });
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
test("after a sign-out, a different person signs in", async ({ page }) => {
  await login(page, specAdmin());
  await signOutToLanding(page);

  await login(page, specPharmacist());
  const email = await page.evaluate(async () => {
    const res = await fetch("/api/v1/iam/me/profile");
    return res.ok ? ((await res.json()) as { email?: string }).email : `status ${res.status}`;
  });
  expect(email).toBe(specPharmacist().email);
});
