import { NextRequest, NextResponse } from "next/server";

import { globalApiURL } from "../../lib/global-api-url";
import { SESSION_ENDED_COOKIE, type SessionEnded } from "../../lib/login-decision";

const SESSION_COOKIE = "helivanta_session";
// A token whose sign-out failed, held so "Sign out again" can still revoke it
// (#915). Sent only to this route (Path=/logout, SameSite=Strict); nothing
// reads it as a session: authn and middleware.ts read helivanta_session only.
const PENDING_COOKIE = "helivanta_signout_pending";
const PENDING_MAX_AGE = 15 * 60;
const API_URL = globalApiURL(process.env.API_URL, process.env.NODE_ENV === "production");

/**
 * POST, not GET, and same-origin checked — the same `sec-fetch-site` check
 * `/api/session` already uses.
 *
 * While logout only cleared a cookie, CSRF against it was an annoyance:
 * `<img src="/logout">` logged someone out and they signed back in. Now
 * that it revokes every session for the subject
 * (`backend/internal/modules/iam/signout.go`, #781), the same trivial
 * attack is a remote denial of service against a clinician mid-shift.
 * `packages/ui/src/hms-shell.tsx` renders sign-out as a form for the same
 * reason; see docs/standards/frontend.md §6 for the documented exception.
 */
// The session-end cookie (#915 spec D5) /login reads, once, to show the
// landing and its wording instead of starting a sign-in (#847). This route is
// what answers the browser, so it sets the cookie; the API's own sign-out sets
// the same one for a caller that reaches it directly.
function markEnded(res: NextResponse, ended: SessionEnded) {
  res.cookies.set(SESSION_ENDED_COOKIE, ended, {
    path: "/login",
    maxAge: 300,
    httpOnly: true,
    secure: true,
    sameSite: "lax",
  });
}

// Seconds until the token's own exp, for how long the pending cookie may
// hold it. Read without verifying: it only bounds a lifetime, and the API
// verifies the token when the retry presents it. Unreadable or past is 0.
function secondsLeft(token: string): number {
  try {
    const { exp } = JSON.parse(Buffer.from(token.split(".")[1] ?? "", "base64url").toString()) as {
      exp?: unknown;
    };
    return typeof exp === "number" ? Math.floor(exp - Date.now() / 1000) : 0;
  } catch {
    return 0;
  }
}

function holdPending(res: NextResponse, token: string) {
  const maxAge = Math.min(secondsLeft(token), PENDING_MAX_AGE);
  if (maxAge <= 0) return;
  res.cookies.set(PENDING_COOKIE, token, {
    path: "/logout",
    maxAge,
    httpOnly: true,
    secure: true,
    sameSite: "strict",
  });
}

type Refusal = { error?: unknown; message?: unknown };

async function readRefusal(res: Response): Promise<Refusal> {
  try {
    return ((await res.json()) as Refusal) ?? {};
  } catch {
    return {};
  }
}

// The 401s that prove the token is dead everywhere, so a sign-out has
// nothing left to revoke (#915). Exactly the codes the API emits for them:
// pkg/authn and the iam identity guard for a revoked credential, pkg/authn
// for a token past its exp, and pkg/authn's idle refusal when idle teardown
// asked (its token is refused everywhere but sign-out by its own deadline).
// Any other 401 (a signature or key it could not check, no credential, an
// unknown code) proves nothing about the token: a failure.
function deadEverywhere({ error, message }: Refusal, reason: string | null): boolean {
  return (
    (error === "unauthenticated" && message === "credential revoked") ||
    error === "session_expired" ||
    (reason === "idle" && error === "session_idle")
  );
}

function clearCredentials(res: NextResponse) {
  res.cookies.set(SESSION_COOKIE, "", { path: "/", maxAge: 0 });
  res.cookies.set(PENDING_COOKIE, "", {
    path: "/logout",
    maxAge: 0,
    httpOnly: true,
    secure: true,
    sameSite: "strict",
  });
  res.cookies.set("__Host-helivanta-accounts", "", {
    path: "/",
    maxAge: 0,
    secure: true,
    httpOnly: true,
    sameSite: "strict",
  });
}

/**
 * `?ended=idle` is HmsShell's idle teardown (#848 D6) and `?ended=none` a
 * session that ended for another reason; no parameter is a sign-out.
 */
export async function POST(req: NextRequest) {
  const fetchSite = req.headers.get("sec-fetch-site");
  if (fetchSite && fetchSite !== "same-origin") {
    return NextResponse.json({ error: "invalid_request" }, { status: 403 });
  }
  const reason = req.nextUrl.searchParams.get("ended");
  if (reason !== null && reason !== "idle" && reason !== "none") {
    return NextResponse.json({ error: "invalid_request" }, { status: 400 });
  }
  // The session cookie, or on "Sign out again" the token a failed sign-out
  // left pending.
  const token = req.cookies.get(SESSION_COOKIE)?.value || req.cookies.get(PENDING_COOKIE)?.value;

  // A failed revoke is never reported as a sign-out (502, no `ok`), and the
  // browser still stops holding the credential as a session (#915 C1, fail
  // closed for the terminal): leaving it would let /login's session check
  // resume the previous person's session. It moves to the pending cookie so a
  // retry can still revoke it. Never for idle teardown: that ends only this
  // session (#848 D6), its token is already refused by its idle deadline,
  // and a retry would revoke everywhere. The idle wording is still true.
  const failed = () => {
    const out = NextResponse.json({ error: "sign_out_failed" }, { status: 502 });
    clearCredentials(out);
    if (reason === "idle") markEnded(out, "idle");
    else if (token) holdPending(out, token);
    return out;
  };

  if (token) {
    let res: Response;
    try {
      // Idle teardown ends this session alone; a sign-out ends every one.
      res = await fetch(
        `${API_URL}/v1/iam/me/sign-out${reason === "idle" ? "?scope=session" : ""}`,
        {
          method: "POST",
          headers: { Authorization: `Bearer ${token}` },
        },
      );
    } catch {
      return failed();
    }
    if (!res.ok && !(res.status === 401 && deadEverywhere(await readRefusal(res), reason))) {
      return failed();
    }
  }

  const out = NextResponse.json({ ok: true });
  clearCredentials(out);
  if (reason !== "none") markEnded(out, reason === "idle" ? "idle" : "signed_out");
  return out;
}
