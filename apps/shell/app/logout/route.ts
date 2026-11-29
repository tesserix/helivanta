import { NextRequest, NextResponse } from "next/server";

import { globalApiURL } from "../../lib/global-api-url";
import { SESSION_ENDED_COOKIE, type SessionEnded } from "../../lib/login-decision";

const SESSION_COOKIE = "helivanta_session";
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
  // A failed revoke is never reported as a sign-out. The idle wording is
  // still true: the session ended through inactivity whether or not the
  // revoke answered (an idled-out session is refused by the API itself).
  const failed = () => {
    const out = NextResponse.json({ error: "sign_out_failed" }, { status: 502 });
    if (reason === "idle") markEnded(out, "idle");
    return out;
  };

  // Server-side revocation first. If this fails the session stays live,
  // and telling the caller they are signed out when they are not is the
  // failure this endpoint exists to prevent — the cookie below is only
  // ever cleared once the API call has actually succeeded.
  const session = req.cookies.get(SESSION_COOKIE)?.value;
  if (session) {
    let res: Response;
    try {
      res = await fetch(`${API_URL}/v1/iam/me/sign-out`, {
        method: "POST",
        headers: { Authorization: `Bearer ${session}` },
      });
    } catch {
      return failed();
    }
    if (!res.ok) {
      return failed();
    }
  }

  const out = NextResponse.json({ ok: true });
  out.cookies.set(SESSION_COOKIE, "", { path: "/", maxAge: 0 });
  out.cookies.set("__Host-helivanta-accounts", "", {
    path: "/",
    maxAge: 0,
    secure: true,
    httpOnly: true,
    sameSite: "strict",
  });
  if (reason !== "none") markEnded(out, reason === "idle" ? "idle" : "signed_out");
  return out;
}
