import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { test, expect } from "@playwright/test";

import {
  IDLE_TIMEOUT_WEB_PORT,
  RENEWAL_WEB_PORT,
  SHELL_PORT,
  ZITADEL_ORIGIN,
  webOrigin,
} from "./support/hosts";

// #915 slice 1 (D7.1): every dev OIDC app accepts the API's server-side
// callback. Slice 4 (D7.3): none accepts the retired browser callback any
// more. Asked of Zitadel itself rather than read back from the app config:
// an authorize with a registered redirect_uri is sent on to Helivanta's
// login page with an auth request, and an unregistered one is not. The
// unregistered control is what lets the registered case fail, and the
// registered case is what lets the retired one's refusal mean something.
const APPS = [
  { env: "zitadel.env", port: SHELL_PORT },
  { env: "zitadel-idle-timeout.env", port: IDLE_TIMEOUT_WEB_PORT },
  { env: "zitadel-renewal.env", port: RENEWAL_WEB_PORT },
];

function clientId(env: string): string {
  // Same source and reason as signout.spec.ts: the bootstrap writes it.
  return readFileSync(resolve(process.cwd(), "../dev/zitadel/secrets", env), "utf8")
    .split("=")[1]
    .trim();
}

function authorize(client: string, redirectUri: string): string {
  return (
    `${ZITADEL_ORIGIN}/oauth/v2/authorize?client_id=${client}` +
    `&redirect_uri=${encodeURIComponent(redirectUri)}` +
    `&response_type=code&scope=openid&state=s&nonce=n&prompt=login` +
    `&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256`
  );
}

for (const { env, port } of APPS) {
  test(`${env}: Zitadel accepts the server-side callback and refuses the retired and an unregistered one`, async ({
    request,
  }) => {
    const origin = webOrigin(port);
    const client = clientId(env);
    const toLogin = `${origin}/login?authRequest=`;

    const registered = await request.get(authorize(client, `${origin}/api/v1/auth/oidc/callback`), {
      maxRedirects: 0,
    });
    expect(registered.status()).toBe(302);
    expect(registered.headers()["location"] ?? "").toContain(toLogin);

    for (const refused of [
      `${origin}/api/auth/callback`,
      `${origin}/api/v1/auth/oidc/unregistered`,
    ]) {
      const response = await request.get(authorize(client, refused), { maxRedirects: 0 });
      expect(response.headers()["location"] ?? "", refused).not.toContain(toLogin);
    }
  });
}
