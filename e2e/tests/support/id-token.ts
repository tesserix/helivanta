import { createHash, randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import type { Page } from "@playwright/test";

import { SHELL_PORT, ZITADEL_ORIGIN, webOrigin } from "./hosts";
import type { Credentials } from "./login";

// The OIDC client the shell's Zitadel app is, as scripts/zitadel-bootstrap.mjs
// wrote it. Read at run time: make's -include of this file is parsed before
// dev-infra creates it on a fresh clone.
export function webClientId(): string {
  const env = readFileSync(resolve(process.cwd(), "../dev/zitadel/secrets/zitadel.env"), "utf8");
  const id = /^ZITADEL_CLIENT_ID=(.+)$/m.exec(env)?.[1]?.trim();
  if (!id) throw new Error("dev/zitadel/secrets/zitadel.env sets no ZITADEL_CLIENT_ID");
  return id;
}

// The browser no longer holds an id_token (#915 spec D6), but POST
// /v1/auth/login still takes one until slice 4 removes it. A spec about that
// route gets its token the way the old browser flow did, run by the test
// instead: PKCE against the still-registered old redirect URI, reading the
// code off the request Zitadel redirects there, then the token endpoint. shortcut: deleted with POST /v1/auth/login's id_token path in
// #915 slice 4.
export async function signInForIdToken(page: Page, user: Credentials): Promise<string> {
  const clientId = webClientId();
  const redirectUri = `${webOrigin(SHELL_PORT)}/api/auth/callback`;
  const verifier = randomBytes(32).toString("base64url");
  const state = randomBytes(16).toString("base64url");
  const challenge = createHash("sha256").update(verifier).digest("base64url");

  const authorize = new URL(`${ZITADEL_ORIGIN}/oauth/v2/authorize`);
  authorize.search = new URLSearchParams({
    client_id: clientId,
    redirect_uri: redirectUri,
    response_type: "code",
    // Pinned to the fixture workspace, as support/login.ts signs in.
    scope:
      "openid profile email urn:zitadel:iam:org:id:helivanta-11111111-1111-1111-1111-111111111111",
    state,
    nonce: randomBytes(16).toString("base64url"),
    prompt: "login",
    code_challenge: challenge,
    code_challenge_method: "S256",
  }).toString();
  await page.goto(authorize.toString());
  await page.getByLabel("Email or username", { exact: true }).fill(user.email);
  await page.getByLabel("Password", { exact: true }).fill(user.password);
  // A hop of Zitadel's redirect chain, so observed rather than routed. The
  // retired callback then sends the browser on to a fresh sign-in card,
  // which only leaves the page on the shell's origin for the caller.
  const returned = page.waitForRequest(
    (request) =>
      request.url().startsWith(`${redirectUri}?`) &&
      new URL(request.url()).searchParams.get("state") === state,
    { timeout: 30_000 },
  );
  await page.getByRole("button", { name: "Sign in" }).click();
  const code = new URL((await returned).url()).searchParams.get("code");
  if (!code) throw new Error("Zitadel returned no authorization code");
  await page.waitForURL(/\/login\?authRequest=/, { timeout: 30_000 });

  const res = await fetch(`${ZITADEL_ORIGIN}/oauth/v2/token`, {
    method: "POST",
    signal: AbortSignal.timeout(10_000),
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({
      grant_type: "authorization_code",
      code,
      redirect_uri: redirectUri,
      client_id: clientId,
      code_verifier: verifier,
    }),
  });
  const body = (await res.json()) as { id_token?: string };
  if (!res.ok || !body.id_token) throw new Error(`token exchange answered ${res.status}`);
  return body.id_token;
}
