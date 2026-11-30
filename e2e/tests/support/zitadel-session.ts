import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import type { BrowserContext } from "@playwright/test";

import { ZITADEL_ORIGIN } from "./hosts";

// The Zitadel session a Helivanta session recorded (#915 spec D4): the
// `zitadel_sid` claim of helivanta_session, an EdDSA JWS whose payload is
// readable without the key. Undefined when there is no cookie or no claim.
export async function recordedZitadelSession(context: BrowserContext): Promise<string | undefined> {
  const raw = (await context.cookies()).find((c) => c.name === "helivanta_session")?.value;
  const payload = raw?.split(".")[1];
  if (!payload) return undefined;
  const claims = JSON.parse(Buffer.from(payload, "base64url").toString()) as {
    zitadel_sid?: unknown;
  };
  return typeof claims.zitadel_sid === "string" ? claims.zitadel_sid : undefined;
}

// GET /v2/sessions/{id} on the login-client PAT, as #915 spike 1 checked:
// 200 while the Zitadel session lives, 404 once sign-out deleted it.
export async function zitadelSessionStatus(sessionId: string): Promise<number> {
  const pat = readFileSync(
    resolve(__dirname, "../../../dev/zitadel/secrets/login-client.pat"),
    "utf8",
  ).trim();
  const res = await fetch(`${ZITADEL_ORIGIN}/v2/sessions/${encodeURIComponent(sessionId)}`, {
    redirect: "error",
    signal: AbortSignal.timeout(10_000),
    headers: { Authorization: `Bearer ${pat}` },
  });
  return res.status;
}
