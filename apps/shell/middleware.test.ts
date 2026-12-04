import { describe, expect, it } from "vitest";
import { NextRequest } from "next/server";
import { middleware } from "./middleware";
it("allows only the exact diagnostic collector before login", () => {
  expect(
    middleware(new NextRequest("https://helivanta.app/api/client-errors", { method: "POST" }))
      .status,
  ).toBe(200);
  for (const path of [
    "/api/client-errors/private",
    "/api/client-errors-backup",
    "/api/v1/workforce/staff",
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(401);
  }
});
it("allows only the exact staff recipient page and proof endpoints before login", () => {
  for (const path of [
    "/staff/accept",
    ...["status", "email", "password", "resend"].map(
      (action) => `/api/v1/auth/staff-setup/${action}`,
    ),
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(200);
  }
  for (const path of [
    "/staff/accept/private",
    "/staff/admin",
    "/api/v1/auth/staff-setup/reset",
    "/api/v1/auth/staff-setup/status/extra",
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(
      path.startsWith("/api/") ? 401 : 307,
    );
  }
});
it("allows published branding before login but protects workspace settings", () => {
  expect(
    middleware(
      new NextRequest(
        "https://helivanta.app/api/v1/auth/branding/11111111-1111-4111-8111-111111111111",
      ),
    ).status,
  ).toBe(200);
  expect(
    middleware(new NextRequest("https://helivanta.app/api/v1/workspace/branding")).status,
  ).toBe(401);
});

it("serves the public homepage, workspace page and signup without opening clinical routes", () => {
  for (const path of ["/", "/workspace", "/signup"]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(200);
  }
  for (const path of ["/dashboard", "/medicore/opd", "/pharmacy", "/lab", "/workspace/settings"]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(307);
  }
});

it("serves the favicon before login without opening similarly named routes", () => {
  expect(middleware(new NextRequest("https://helivanta.app/icon.svg?v=1")).status).toBe(200);
  for (const path of ["/icon.svg/private", "/icon.svg-backup", "/dashboard"]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(307);
  }
});

// #1835 D6: a manifest or icon fetch carries no session, so each brand file
// is public by exact path; lookalikes still go to sign-in.
it("serves the brand files before login without opening similarly named routes", () => {
  for (const path of [
    "/apple-icon.png",
    "/opengraph-image.png?abc123",
    "/manifest.webmanifest",
    "/icon-192.png",
    "/icon-512.png",
    "/maskable-icon-512.png",
    "/email/helivanta-lockup.png",
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status, path).toBe(200);
  }
  for (const path of [
    "/manifest.webmanifest/x",
    "/icon-512.png.bak",
    "/apple-icon.png/private",
    "/email/helivanta-lockup.png.bak",
    "/email/",
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status, path).toBe(307);
  }
});

// #1837: the roadmap is a public page, by exact path.
it("serves the roadmap before login without opening similarly named routes", () => {
  expect(middleware(new NextRequest("https://helivanta.app/roadmap")).status).toBe(200);
  for (const path of ["/roadmap/x", "/roadmaps"]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status, path).toBe(307);
  }
});

it("keeps only exact emergency access routes public", () => {
  for (const path of ["/ambulance", "/api/emergency/access?country=IN"]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(200);
  }
  for (const path of [
    "/ambulance/admin",
    "/ambulance-records",
    "/api/emergency/access/admin",
    "/api/emergency/access-token",
    "/api/v1/emergency/cases",
    "/api/v1/emergency/bases",
  ]) {
    const response = middleware(new NextRequest(`https://helivanta.app${path}`));
    expect(response.status).toBe(path.startsWith("/api/") ? 401 : 307);
  }
});

const POLICY = /script-src 'self' 'nonce-([A-Za-z0-9+/=]{24})' 'strict-dynamic'/;

function nonceOf(response: Response): string | undefined {
  return POLICY.exec(response.headers.get("Content-Security-Policy") ?? "")?.[1];
}

function signedIn(path: string): NextRequest {
  return new NextRequest(`https://helivanta.app${path}`, {
    headers: { cookie: "helivanta_session=s" },
  });
}

it("sets the policy on every exit path", () => {
  const cases: [NextRequest, number][] = [
    [new NextRequest("https://helivanta.app/"), 200],
    [new NextRequest("https://helivanta.app/login?authRequest=V2_x"), 200],
    [new NextRequest("https://helivanta.app/login"), 302],
    [new NextRequest("https://helivanta.app/api/csp-report", { method: "POST" }), 200],
    [signedIn("/dashboard"), 200],
    [new NextRequest("https://helivanta.app/dashboard"), 307],
    [new NextRequest("https://helivanta.app/api/v1/workspace/branding"), 401],
  ];
  for (const [request, status] of cases) {
    const response = middleware(request);
    expect(response.status, request.nextUrl.pathname).toBe(status);
    expect(nonceOf(response), request.nextUrl.pathname).toBeDefined();
  }
});

it("mints a fresh nonce per request", () => {
  expect(nonceOf(middleware(signedIn("/dashboard")))).not.toBe(
    nonceOf(middleware(signedIn("/dashboard"))),
  );
});

// Next.js reads the nonce from the request's policy while rendering, and the
// root layout reads x-nonce; NextResponse.next forwards both as
// x-middleware-request-* headers.
it("forwards the nonce to rendering", () => {
  for (const request of [signedIn("/dashboard"), signedIn("/login")]) {
    const response = middleware(request);
    expect(response.headers.get("x-middleware-request-x-nonce")).toBe(nonceOf(response));
    expect(response.headers.get("x-middleware-request-content-security-policy")).toBe(
      response.headers.get("Content-Security-Policy"),
    );
  }
});

it("keeps only the exact report endpoint public", () => {
  expect(
    middleware(new NextRequest("https://helivanta.app/api/csp-report", { method: "POST" })).status,
  ).toBe(200);
  expect(middleware(new NextRequest("https://helivanta.app/api/csp-report/x")).status).toBe(401);
});

it("allows only the exact public signup and native verification paths without a tenant session", () => {
  for (const path of [
    "/signup/verify",
    "/api/v1/auth/signup",
    "/api/v1/auth/signup/verify-email",
    "/api/v1/auth/signup/password",
    "/api/v1/auth/signup/email-link",
    "/api/v1/auth/signup/password-link",
    "/api/v1/auth/signup/sign-in",
  ]) {
    const response = middleware(new NextRequest(`https://helivanta.app${path}`));
    expect(response.headers.get("x-middleware-next")).toBe("1");
  }
  const refused = middleware(
    new NextRequest("https://helivanta.app/api/v1/auth/signup/tenant-grants"),
  );
  expect(refused.status).toBe(401);
});

it("allows only the exact server-side OIDC handshake endpoints before login", () => {
  for (const path of ["/api/v1/auth/oidc/start", "/api/v1/auth/oidc/callback"]) {
    const response = middleware(new NextRequest(`https://helivanta.app${path}`));
    expect(response.headers.get("x-middleware-next")).toBe("1");
  }
  for (const path of ["/api/v1/auth/oidc", "/api/v1/auth/oidc/start/extra"]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(401);
  }
});

// #915 slice 4: the browser callback and the id_token exchange it fed are
// gone, so neither path is public; the login form's own steps still are.
it("keeps the login form's steps public but not the retired sign-in paths", () => {
  for (const path of ["/api/v1/auth/login/request/V2_x", "/api/v1/auth/login/password"]) {
    const response = middleware(new NextRequest(`https://helivanta.app${path}`));
    expect(response.headers.get("x-middleware-next")).toBe("1");
  }
  for (const path of ["/api/auth/callback?code=c&state=s", "/api/v1/auth/login"]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(401);
  }
});

it("allows only exact password recovery pages and browser endpoints before login", () => {
  for (const path of [
    "/recover-password",
    "/api/v1/auth/password-recovery",
    ...["verify", "prepare", "cancel", "password"].map(
      (action) => `/api/v1/auth/password-recovery/${action}`,
    ),
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(200);
  }
  for (const path of [
    "/recover-password/admin",
    "/api/v1/auth/password-recovery/reset-all",
    "/api/v1/auth/password-recovery/password/extra",
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(
      path.startsWith("/api/") ? 401 : 307,
    );
  }
});

// #915 spec D3: /login answers every start row with a real 302 before
// anything renders (#1289: one step from a protected page to the card).
describe("/login", () => {
  const login = (path: string, cookie?: string) =>
    middleware(
      new NextRequest(`https://helivanta.app${path}`, cookie ? { headers: { cookie } } : undefined),
    );
  const ended = (response: Response) =>
    response.headers.getSetCookie().find((cookie) => cookie.startsWith("helivanta_ended="));

  it("302s a fresh visitor straight to the API's start, with the policy set", () => {
    const response = login("/login");
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toBe(
      "https://helivanta.app/api/v1/auth/oidc/start?purpose=email-login",
    );
    expect(nonceOf(response)).toBeDefined();
    expect(response.headers.get("x-middleware-next")).toBeNull();
  });

  it("is where a protected page sends a visitor with no session", () => {
    expect(
      middleware(new NextRequest("https://helivanta.app/dashboard")).headers.get("location"),
    ).toBe("https://helivanta.app/login");
  });

  it("starts a pinned workspace for the signup hand-off and Sign in again", () => {
    const tenant = "11111111-1111-4111-8111-111111111111";
    const response = login(`/login?workspace=${tenant}&start=1`);
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toBe(
      `https://helivanta.app/api/v1/auth/oidc/start?purpose=workspace-login&tenant=${tenant}`,
    );
  });

  // #1947 D5: a workspace link starts on arrival unless a session just ended.
  it("starts a workspace link at once, but renders its landing right after a sign-out", () => {
    const tenant = "11111111-1111-4111-8111-111111111111";
    const fresh = login(`/login?workspace=${tenant}`);
    expect(fresh.status).toBe(302);
    expect(fresh.headers.get("location")).toBe(
      `https://helivanta.app/api/v1/auth/oidc/start?purpose=workspace-login&tenant=${tenant}`,
    );
    const afterSignOut = login(`/login?workspace=${tenant}`, "helivanta_ended=signed_out");
    expect(afterSignOut.status).toBe(200);
    expect(afterSignOut.headers.get("x-middleware-request-x-helivanta-ended")).toBe("signed_out");
    expect(login("/login?workspace=not-a-tenant").status).toBe(200);
  });

  // #1947 D4: the finder is gone; an old bookmark is decided like plain /login.
  it("starts an old ?find=accounts bookmark like plain /login", () => {
    const response = login("/login?find=accounts");
    expect(response.status).toBe(302);
    expect(response.headers.get("location")).toBe(
      "https://helivanta.app/api/v1/auth/oidc/start?purpose=email-login",
    );
  });

  it("renders, and hands the page the session-end value once, expiring the cookie", () => {
    const response = login("/login", "helivanta_ended=idle; helivanta_session=s");
    expect(response.status).toBe(200);
    expect(response.headers.get("x-middleware-request-x-helivanta-ended")).toBe("idle");
    const cleared = ended(response);
    expect(cleared).toMatch(/^helivanta_ended=;/);
    expect(cleared).toMatch(/Path=\/login(;|$)/);
    expect(cleared).toMatch(/Max-Age=0(;|$)/);
  });

  // #1947 D9: after POST /logout the rail's prefetches of protected pages are
  // 307'd here before the browser navigates. Such a fetch must not consume
  // the one-shot cookie, or the real navigation finds none and starts a
  // sign-in on the shared terminal (#847; seen in signout.spec on CI).
  it.each([
    ["a stripped Next prefetch", { "sec-fetch-dest": "empty", "sec-fetch-mode": "cors" }],
    ["an RSC fetch", { rsc: "1" }],
    ["a router prefetch", { "next-router-prefetch": "1" }],
  ] as [string, Record<string, string>][])(
    "leaves the session-end cookie for the real visit after %s",
    (_name, headers) => {
      const fetched = middleware(
        new NextRequest("https://helivanta.app/login", {
          headers: { ...headers, cookie: "helivanta_ended=signed_out" },
        }),
      );
      expect(ended(fetched)).toBeUndefined();
      // The navigation that follows still renders the signed-out landing.
      const visit = login("/login", "helivanta_ended=signed_out");
      expect(visit.status).toBe(200);
      expect(visit.headers.get("x-middleware-request-x-helivanta-ended")).toBe("signed_out");
      expect(ended(visit)).toMatch(/Max-Age=0(;|$)/);
    },
  );

  it("expires the cookie on a redirect too, so it never outlives one visit", () => {
    const response = login("/login?again=1", "helivanta_ended=signed_out");
    expect(response.status).toBe(302);
    expect(ended(response)).toMatch(/Max-Age=0(;|$)/);
  });

  // #915 I3: a prefetch must never start a sign-in (it would mint a
  // handshake cookie the real navigation then overwrites).
  it.each([
    { "next-router-prefetch": "1" },
    { purpose: "prefetch" },
    { "sec-purpose": "prefetch" },
    { "sec-purpose": "prefetch;prerender" },
  ] as Record<string, string>[])("answers a prefetch of a start row with 204: %j", (headers) => {
    const response = middleware(new NextRequest("https://helivanta.app/login", { headers }));
    expect(response.status).toBe(204);
    expect(response.headers.get("location")).toBeNull();
    expect(nonceOf(response)).toBeDefined();
  });

  // #915: what Next 16 actually lets middleware see of a router prefetch or
  // RSC fetch. It strips rsc, next-router-prefetch, next-router-state-tree
  // and the other flight headers (and _rsc) before middleware runs
  // (next/dist/server/web/adapter.js), so only Fetch Metadata and next-url
  // survive. Such a fetch followed the 302 into the API's start three times
  // after a sign-out (signout.spec #847), each minting a handshake cookie.
  const nextPrefetch = {
    "sec-fetch-dest": "empty",
    "sec-fetch-mode": "cors",
    "sec-fetch-site": "same-origin",
    "next-url": "/dashboard",
  };
  it.each([
    ["a stripped Next prefetch", nextPrefetch],
    ["a fetch", { "sec-fetch-dest": "empty", "sec-fetch-mode": "cors" }],
    ["a no-cors subresource", { "sec-fetch-dest": "image", "sec-fetch-mode": "no-cors" }],
    ["an iframe", { "sec-fetch-dest": "iframe", "sec-fetch-mode": "navigate" }],
    ["an unstripped RSC fetch", { rsc: "1" }],
  ] as [string, Record<string, string>][])(
    "never starts a sign-in for %s, at /login or at the start itself",
    (_name, headers) => {
      for (const path of [
        "/login",
        "/login?again=1",
        "/api/v1/auth/oidc/start?purpose=email-login",
      ]) {
        const response = middleware(new NextRequest(`https://helivanta.app${path}`, { headers }));
        expect(response.status, path).toBe(204);
        expect(response.headers.get("location"), path).toBeNull();
        expect(response.headers.get("x-middleware-next"), path).toBeNull();
      }
    },
  );

  it.each([
    ["a document navigation", { "sec-fetch-dest": "document", "sec-fetch-mode": "navigate" }],
    ["a browser without Fetch Metadata", {}],
  ] as [string, Record<string, string>][])("still starts for %s", (_name, headers) => {
    const login = middleware(new NextRequest("https://helivanta.app/login", { headers }));
    expect(login.status).toBe(302);
    const start = middleware(
      new NextRequest("https://helivanta.app/api/v1/auth/oidc/start?purpose=email-login", {
        headers,
      }),
    );
    expect(start.headers.get("x-middleware-next")).toBe("1");
  });

  it("still renders a prefetched page row", () => {
    const response = middleware(
      new NextRequest("https://helivanta.app/login?authRequest=V2_x", {
        headers: { "next-router-prefetch": "1" },
      }),
    );
    expect(response.status).toBe(200);
  });

  // #915 M2: neither answer is cacheable; both depend on cookies.
  it.each(["/login", "/login?authRequest=V2_x"])("never lets %s be cached", (path) => {
    expect(login(path).headers.get("cache-control")).toBe("no-store");
  });

  // #915 C1: a failed sign-out lands on its own page, never a start.
  it("renders the failed sign-out landing rather than starting", () => {
    expect(login("/login?signout=failed").status).toBe(200);
  });

  it("never passes a session-end value the browser supplied itself", () => {
    const response = middleware(
      new NextRequest("https://helivanta.app/login", {
        headers: { cookie: "helivanta_session=s", "x-helivanta-ended": "signed_out" },
      }),
    );
    expect(response.status).toBe(200);
    expect(response.headers.get("x-middleware-request-x-helivanta-ended")).toBeNull();
    expect(ended(response)).toBeUndefined();
  });
});

// #915: the pending sign-out cookie is never a session, here or at the API.
it("treats a pending sign-out cookie alone as no session", () => {
  const pendingOnly = (path: string) =>
    middleware(
      new NextRequest(`https://helivanta.app${path}`, {
        headers: { cookie: "helivanta_signout_pending=a-token" },
      }),
    );
  expect(pendingOnly("/dashboard").status).toBe(307);
  expect(pendingOnly("/api/v1/iam/me/permissions").status).toBe(401);
  expect(pendingOnly("/login").headers.get("location")).toContain("/api/v1/auth/oidc/start");
});

it("keeps docs and RSC admissions private and refuses anonymous downloads", () => {
  for (const path of ["/docs", "/docs/search", "/docs/pharmacy/tests/PH-COUNT-08"]) {
    for (const headers of [new Headers(), new Headers({ rsc: "1", "next-router-prefetch": "1" })]) {
      const response = middleware(new NextRequest(`https://helivanta.app${path}`, { headers }));
      expect(response.status).toBe(307);
      expect(response.headers.get("cache-control")).toContain("private, no-store");
      expect(response.headers.get("x-robots-tag")).toBe("noindex, nofollow");
    }
  }
  const response = middleware(
    new NextRequest("https://helivanta.app/docs/downloads/pharmacy-guide.pdf"),
  );
  expect(response.status).toBe(401);
  expect(response.headers.get("cache-control")).toContain("no-store");
});

it("allows the exact public onboarding availability and receipt-reset methods before login", () => {
  for (const [path, method] of [
    ["/api/v1/auth/release-capabilities", "GET"],
    ["/api/v1/auth/signup/new", "POST"],
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`, { method })).status).toBe(
      200,
    );
  }
  for (const [path, method] of [
    ["/api/v1/auth/release-capabilities", "POST"],
    ["/api/v1/auth/release-capabilities/private", "GET"],
    ["/api/v1/auth/signup/new", "GET"],
    ["/api/v1/auth/signup/new/private", "POST"],
    ["/api/v1/workspace/release-capabilities", "GET"],
    ["/api/v1/pharmacy/pharmacies", "POST"],
  ]) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`, { method })).status).toBe(
      401,
    );
  }
});
