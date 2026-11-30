// The API-level auth round trip scripts/verify-local.sh drives: Helivanta's
// own GET /v1/auth/oidc/start → a real Zitadel password sign-in → the API's
// GET /v1/auth/oidc/callback (#915) → a Helivanta session that works on a
// /v1 route. Deliberately API-level, not through the shell: it proves the
// part of the chain the server owns — the API seals PKCE and state into its
// handshake cookie, exchanges the real code with Zitadel, verifies the
// id_token and mints a real Helivanta session, and that session actually
// resolves a permission through OpenFGA. Until #915 slice 4 it exchanged
// the code itself and posted the id_token to POST /v1/auth/login, which
// that slice removed.
//
// #854 Task 7: the Zitadel half used to drive Zitadel's hosted login UI
// with a headless Playwright browser (hostedUILogin). #854 Task 1
// repointed helivanta-web's login redirect at Helivanta's own /login.
// passwordLoginCallback (scripts/lib/zitadel.mjs) replaces the browser
// with Zitadel's own v2 session APIs — no browser, and no dependency on
// which login UI is on the other end of the redirect.
//
// THE CHECK THAT MATTERS MOST HERE is that the callback really minted a
// session, and it must never be weakened to "a callback_url was
// generated": every early check of the #854 login chain stopped at `POST
// /v1/auth/login/password` returning a callback_url, and NONE drove the
// `POST /oauth/v2/token` exchange that follows. That exchange was silently
// broken (invalid_client: empty client secret; see zitadel-bootstrap.mjs's
// LOGIN_VERSION comment) until a script actually finished it. The API's
// callback performs that exchange now, so this script asserts its outcome:
// a 302 to /dashboard carrying a helivanta_session cookie, never the
// start-again landing every refusal answers with.
//
// Usage: node scripts/zitadel-verify-login.mjs
// Env: ZITADEL_ISSUER_URL, API_URL (both have the same dev defaults the
// Makefile uses).
import { passwordLoginCallback, readLoginClientPAT } from "./lib/zitadel.mjs";

const ISSUER = process.env.ZITADEL_ISSUER_URL ?? "http://auth.tesserix.localhost:20080";
const API_URL = process.env.API_URL ?? "http://localhost:8080";

const SEED_USER = "test@helivanta.dev";
// Must match scripts/seed-dev.mjs's PASSWORD — password123 (the old
// GIP-emulator value) fails Zitadel's complexity policy outright, so any
// account seed-dev.mjs actually created uses this value instead.
const SEED_PASSWORD = "HmsDev123!";
const EXPECT_PERMISSION = "medicore.visit.read";

function step(name, ok, detail) {
  const mark = ok ? "  ok   " : "  FAIL ";
  console.log(`${mark} ${name}${detail ? `  ${detail}` : ""}`);
  return ok;
}

// cookieValue returns name's value from a response's Set-Cookie headers.
function cookieValue(res, name) {
  for (const header of res.headers.getSetCookie()) {
    const [pair] = header.split(";");
    const eq = pair.indexOf("=");
    if (pair.slice(0, eq).trim() === name) return pair.slice(eq + 1);
  }
  return undefined;
}

async function main() {
  let loginClientPAT;
  try {
    loginClientPAT = readLoginClientPAT();
  } catch (err) {
    return step("preconditions", false, err.message);
  }

  const startRes = await fetch(`${API_URL}/v1/auth/oidc/start?purpose=email-login`, {
    redirect: "manual",
  });
  const handshake = cookieValue(startRes, "helivanta_oidc");
  const authorizeUrl = startRes.headers.get("location");
  if (startRes.status !== 302 || !handshake || !authorizeUrl) {
    return step(
      "GET /v1/auth/oidc/start",
      false,
      `HTTP ${startRes.status}, handshake cookie ${handshake ? "set" : "missing"}, Location=${authorizeUrl ?? "(none)"}`,
    );
  }
  step("GET /v1/auth/oidc/start", true, "sealed a handshake and redirected to Zitadel");

  let callbackUrl;
  try {
    callbackUrl = await passwordLoginCallback({
      issuer: ISSUER,
      authorizeUrl,
      loginClientPAT,
      email: SEED_USER,
      password: SEED_PASSWORD,
    });
  } catch (err) {
    return step("zitadel password login", false, err.message);
  }
  step("zitadel password login", true, `got an authorization code for ${SEED_USER}`);

  // The callback is reached through the shell's proxy in a browser; called
  // on the API directly here, with the cookie the browser would carry.
  const callbackRes = await fetch(`${API_URL}/v1/auth/oidc/callback${callbackUrl.search}`, {
    redirect: "manual",
    headers: { Cookie: `helivanta_oidc=${handshake}` },
  });
  const sessionCookie = cookieValue(callbackRes, "helivanta_session");
  const landing = callbackRes.headers.get("location");
  if (callbackRes.status !== 302 || landing !== "/dashboard" || !sessionCookie) {
    return step(
      "GET /v1/auth/oidc/callback",
      false,
      `HTTP ${callbackRes.status}, Location=${landing ?? "(none)"}, session cookie ${sessionCookie ? "set" : "missing"} ` +
        "(a refusal lands on /login; the API log names the stage)",
    );
  }
  step(
    "GET /v1/auth/oidc/callback",
    true,
    "exchanged the code and minted a helivanta_session cookie",
  );

  const meRes = await fetch(`${API_URL}/v1/iam/me/permissions`, {
    headers: { Cookie: `helivanta_session=${sessionCookie}` },
  });
  const meBody = await meRes.text();
  if (meRes.status !== 200) {
    return step("GET /v1/iam/me/permissions", false, `HTTP ${meRes.status} ${meBody}`);
  }
  if (!meBody.includes(EXPECT_PERMISSION)) {
    return step(
      "GET /v1/iam/me/permissions",
      false,
      `200 but ${EXPECT_PERMISSION} missing — OpenFGA tuples may not be rebuilt; run 'make seed'`,
    );
  }
  return step("GET /v1/iam/me/permissions", true, `resolved ${EXPECT_PERMISSION}`);
}

main()
  .then((ok) => process.exit(ok ? 0 : 1))
  .catch((err) => {
    console.error("  FAIL  auth round trip", err);
    process.exit(1);
  });
