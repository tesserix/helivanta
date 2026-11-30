import { NextRequest, NextResponse } from "next/server";
import { CSP_REPORT_PATH, contentSecurityPolicy, createNonce } from "@/lib/csp";
import { CLIENT_ERROR_PATH } from "@/lib/frontend-errors-contract";
import { LOGIN_ENDED_HEADER, SESSION_ENDED_COOKIE, decideLogin } from "@/lib/login-decision";

// "/api/auth" covers app/api/auth/callback/route.ts, the retired browser
// redirect target Zitadel may still send an in-flight sign-in back to (#915
// D7); it only redirects to /login, and never has a session yet.
// "/api/session" (the old Firebase-era route that set the cookie from a
// raw ID token) is gone; the API sets the cookie itself now (design spec
// D1). There used to be a second route here,
// app/api/auth/silent-renew/page.tsx, loaded in a hidden iframe by
// lib/renew.ts for Zitadel-driven silent renewal — deleted by #916
// (design spec D1): that mechanism depended on Zitadel's SameSite=Lax
// session cookie travelling on a cross-site iframe request, which it
// never did. Renewal is now POST /v1/auth/renew, a same-origin call that
// carries the EXISTING helivanta_session cookie and is therefore covered
// by this middleware's normal, cookie-required path below, not by
// PUBLIC_PATHS.
//
// "/api/v1/auth/login" is the one exception carved out of the otherwise
// protected "/api/v1/*" surface: it is the exchange endpoint itself
// (backend/internal/modules/iam/login.go, mounted outside the API's own
// authenticated chain for the identical reason — see main.go's comment
// on bootstrap.MountUnauthenticated). Its id_token path stays until #915
// slice 4; a caller presents a Zitadel ID token,
// never an helivanta_session, so this middleware must not demand one
// either — the exact bug that produced a `role="alert"` reading "missing
// credentials" on every login attempt before this exemption existed
// (login was calling the very route that is supposed to hand out the
// credential middleware was demanding).
const BRAND_FILES = new Set([
  "/apple-icon.png",
  "/opengraph-image.png",
  "/manifest.webmanifest",
  "/icon-192.png",
  "/icon-512.png",
  "/maskable-icon-512.png",
  // The email header's lockup (#1857): mail clients fetch it without a session.
  "/email/helivanta-lockup.png",
]);
const PUBLIC_PATHS = ["/login", "/api/auth", "/api/v1/auth/login", "/api/v1/auth/branding/"];

export function middleware(req: NextRequest) {
  // A fresh nonce per request (#1113). Next.js reads it from the forwarded
  // request policy and stamps its own scripts; the root layout reads x-nonce.
  const nonce = createNonce();
  const policy = contentSecurityPolicy(nonce, { dev: process.env.NODE_ENV === "development" });
  const withPolicy = (response: NextResponse) => {
    response.headers.set("Content-Security-Policy", policy);
    if (req.nextUrl.pathname === "/docs" || req.nextUrl.pathname.startsWith("/docs/")) {
      response.headers.set("Cache-Control", "private, no-store, max-age=0");
      response.headers.set("X-Robots-Tag", "noindex, nofollow");
    }
    return response;
  };
  const next = (edit?: (headers: Headers) => void) => {
    const headers = new Headers(req.headers);
    edit?.(headers);
    headers.set("x-nonce", nonce);
    headers.set("Content-Security-Policy", policy);
    return withPolicy(NextResponse.next({ request: { headers } }));
  };

  const { pathname } = req.nextUrl;
  if (pathname === "/login") return login(req, withPolicy, next);
  // The API's start mints the handshake cookie, overwriting any sign-in in
  // flight, so only a document navigation may reach it (see isDocumentNavigation).
  if (pathname === "/api/v1/auth/oidc/start" && !isDocumentNavigation(req)) {
    return notStarted(withPolicy);
  }
  if (
    pathname === "/" ||
    pathname === "/workspace" ||
    pathname === "/roadmap" ||
    pathname === "/signup" ||
    pathname === "/signup/verify" ||
    pathname === "/staff/accept" ||
    pathname === "/recover-password" ||
    [
      "/api/v1/auth/password-recovery",
      "/api/v1/auth/password-recovery/verify",
      "/api/v1/auth/password-recovery/prepare",
      "/api/v1/auth/password-recovery/cancel",
      "/api/v1/auth/password-recovery/password",
      "/api/v1/auth/signup",
      "/api/v1/auth/signup/verify-email",
      "/api/v1/auth/signup/password",
      "/api/v1/auth/signup/email-link",
      "/api/v1/auth/signup/password-link",
      "/api/v1/auth/signup/sign-in",
      "/api/v1/auth/staff-setup/status",
      "/api/v1/auth/staff-setup/email",
      "/api/v1/auth/staff-setup/password",
      "/api/v1/auth/staff-setup/resend",
      // The server-side OIDC handshake (#915) runs before any session exists.
      "/api/v1/auth/oidc/start",
      "/api/v1/auth/oidc/callback",
    ].includes(pathname) ||
    pathname === "/icon.svg" ||
    // The brand file set (#1835 D6): a browser fetches the manifest and icons
    // without the session cookie. Exact paths only.
    BRAND_FILES.has(pathname) ||
    pathname === "/ambulance" ||
    pathname === "/api/emergency/access" ||
    // Violations happen on /login before any session exists (spec D6).
    pathname === CSP_REPORT_PATH ||
    pathname === CLIENT_ERROR_PATH
  ) {
    return next();
  }
  if (PUBLIC_PATHS.some((p) => pathname.startsWith(p))) {
    return next();
  }
  if (!req.cookies.get("helivanta_session")?.value) {
    if (pathname.startsWith("/api/") || pathname.startsWith("/docs/downloads/")) {
      return withPolicy(
        NextResponse.json(
          { error: "unauthenticated", message: "missing credentials" },
          { status: 401 },
        ),
      );
    }
    const login = new URL("/login", req.url);
    return withPolicy(NextResponse.redirect(login));
  }
  return next();
}

// /login decides here (#915 spec D3), so every redirect is a real 302 issued
// before anything renders: a redirect thrown by the page itself can stream as
// a 200 with a meta refresh under app/loading.tsx's Suspense boundary, which
// is the intermediate page D3 removes. The page re-runs the same decision for
// what it renders. helivanta_ended is one-shot: expired on this response, and
// handed to the page in a request header this function always overwrites, so
// a client cannot supply its own (Next can show the page a cookie this
// response deletes as already gone).
function login(
  req: NextRequest,
  withPolicy: (response: NextResponse) => NextResponse,
  next: (edit?: (headers: Headers) => void) => NextResponse,
) {
  const ended = req.cookies.get(SESSION_ENDED_COOKIE)?.value;
  const query: Record<string, string[]> = {};
  for (const key of req.nextUrl.searchParams.keys()) {
    query[key] = req.nextUrl.searchParams.getAll(key);
  }
  const decision = decideLogin(query, {
    ended,
    session: Boolean(req.cookies.get("helivanta_session")?.value),
  });
  // Only a document navigation starts a sign-in (#915 I3, #847): a prefetch
  // or RSC fetch that followed this 302 would mint a handshake cookie,
  // overwriting a sign-in in flight. It also leaves the session-end cookie
  // for the real visit.
  if (decision.kind === "redirect" && !isDocumentNavigation(req)) {
    return notStarted(withPolicy);
  }
  const response = noStore(
    decision.kind === "redirect"
      ? withPolicy(NextResponse.redirect(new URL(decision.location, req.url), 302))
      : next((headers) => {
          headers.delete(LOGIN_ENDED_HEADER);
          if (ended !== undefined) headers.set(LOGIN_ENDED_HEADER, ended);
        }),
  );
  if (ended !== undefined) {
    response.cookies.set(SESSION_ENDED_COOKIE, "", {
      path: "/login",
      maxAge: 0,
      httpOnly: true,
      secure: true,
      sameSite: "lax",
    });
  }
  return response;
}

// Both /login answers depend on the request's cookies (#915 M2).
function noStore(response: NextResponse) {
  response.headers.set("Cache-Control", "no-store");
  return response;
}

// A real top-level page load, the only request allowed to start a sign-in.
// Next 16 strips rsc, next-router-prefetch and the other flight headers before
// middleware runs (next/dist/server/web/adapter.js), so a router prefetch or
// RSC fetch is recognised by Fetch Metadata: sec-fetch-dest is "empty" for
// fetch() and never "document". Those Next does pass on, and explicit
// prefetch hints, also count. A browser that sends no Fetch Metadata at all
// is treated as navigating, or it could never sign in; every current browser
// sends it.
function isDocumentNavigation(req: NextRequest) {
  const h = req.headers;
  if (
    h.has("rsc") ||
    h.has("next-router-prefetch") ||
    h.get("purpose") === "prefetch" ||
    (h.get("sec-purpose") ?? "").includes("prefetch")
  ) {
    return false;
  }
  const dest = h.get("sec-fetch-dest");
  return dest === null || dest === "document";
}

// What a non-navigation gets instead of a start: nothing, and nothing to cache.
function notStarted(withPolicy: (response: NextResponse) => NextResponse) {
  return noStore(withPolicy(new NextResponse(null, { status: 204 })));
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|favicon.ico).*)"],
};
