import { describe, expect, it, vi, afterEach } from "vitest";
import { NextRequest } from "next/server";
import { POST } from "./route";

function request(
  headers: Record<string, string>,
  sessionCookie?: string,
  path = "/logout",
  cookie = sessionCookie ? `helivanta_session=${sessionCookie}` : "",
): NextRequest {
  return new NextRequest(`http://localhost${path}`, {
    method: "POST",
    headers: { ...headers, ...(cookie ? { cookie } : {}) },
  });
}

// A session-shaped token: only its exp is read here, never trusted.
function token(expiresInSeconds: number): string {
  const payload = Buffer.from(
    JSON.stringify({ sub: "s", exp: Math.floor(Date.now() / 1000) + expiresInSeconds }),
  ).toString("base64url");
  return `eyJhbGciOiJFZERTQSJ9.${payload}.sig`;
}

const setCookie = (res: Response, name: string) =>
  res.headers.getSetCookie().find((cookie) => cookie.startsWith(`${name}=`));

describe("POST /logout", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
    vi.resetModules();
  });

  it("refuses a cross-site POST", async () => {
    const res = await POST(request({ "sec-fetch-site": "cross-site" }));
    expect(res.status).toBe(403);
  });

  it("allows a request with no sec-fetch-site header (older browsers)", async () => {
    const res = await POST(request({}));
    expect(res.status).toBe(200);
  });

  it("clears the cookie without calling the API when there is no session to revoke", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);

    const res = await POST(request({ "sec-fetch-site": "same-origin" }));

    expect(fetchMock).not.toHaveBeenCalled();
    expect(res.status).toBe(200);
    expect(res.cookies.get("helivanta_session")?.value).toBe("");
    expect(res.cookies.get("__Host-helivanta-accounts")?.value).toBe("");
  });

  // #781 and #915 C1: a revoke the API did not confirm is reported as a
  // failure (502, never a sign-out), and the terminal still stops holding
  // the credential: the next person must not resume the previous session.
  it.each([
    ["answers an error", () => vi.fn().mockResolvedValue({ ok: false, status: 500 })],
    ["throws", () => vi.fn().mockRejectedValue(new Error("network down"))],
  ])(
    "reports a failure and drops the session cookie when the revoke %s",
    async (_name, fetcher) => {
      vi.stubGlobal("fetch", fetcher());

      const res = await POST(request({ "sec-fetch-site": "same-origin" }, "a-session-token"));

      expect(res.status).toBe(502);
      expect(await res.json()).not.toHaveProperty("ok");
      const cleared = res.headers.getSetCookie().find((c) => c.startsWith("helivanta_session="));
      expect(cleared).toMatch(/^helivanta_session=;/);
      expect(cleared).toMatch(/Max-Age=0(;|$)/);
    },
  );

  it("revokes server-side with the session bearer token, then clears the cookie", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 200 });
    vi.stubGlobal("fetch", fetchMock);

    const res = await POST(request({ "sec-fetch-site": "same-origin" }, "a-session-token"));

    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining("/v1/iam/me/sign-out"),
      expect.objectContaining({
        method: "POST",
        headers: { Authorization: "Bearer a-session-token" },
      }),
    );
    expect(res.status).toBe(200);
    expect(res.cookies.get("helivanta_session")?.value).toBe("");
    expect(res.cookies.get("__Host-helivanta-accounts")?.value).toBe("");
  });

  // #915 spec D5: /login shows the landing, once, for a session that ended here.
  describe("the session-end cookie", () => {
    const ended = (res: Response) =>
      res.headers.getSetCookie().find((cookie) => cookie.startsWith("helivanta_ended="));

    it("marks a completed sign-out, scoped to /login and unreadable by script", async () => {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 200 }));
      const res = await POST(request({ "sec-fetch-site": "same-origin" }, "a-session-token"));
      expect(res.status).toBe(200);
      const cookie = ended(res);
      expect(cookie).toMatch(/^helivanta_ended=signed_out;/);
      expect(cookie).toMatch(/Path=\/login(;|$)/);
      expect(cookie).toMatch(/Max-Age=300(;|$)/);
      expect(cookie).toMatch(/HttpOnly/);
      expect(cookie).toMatch(/Secure/);
      expect(cookie).toMatch(/SameSite=lax/i);
    });

    it("never claims a sign-out the API did not confirm", async () => {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 500 }));
      const res = await POST(request({ "sec-fetch-site": "same-origin" }, "a-session-token"));
      expect(res.status).toBe(502);
      expect(ended(res)).toBeUndefined();
    });

    it.each([
      [{ ok: true, status: 200 }, 200],
      [{ ok: false, status: 503 }, 502],
    ])("marks an idle teardown as idle whether or not the API answered", async (answer, status) => {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue(answer));
      const res = await POST(
        request({ "sec-fetch-site": "same-origin" }, "a-session-token", "/logout?ended=idle"),
      );
      expect(res.status).toBe(status);
      expect(ended(res)).toMatch(/^helivanta_ended=idle;/);
    });

    it("sets no wording for a session that ended for another reason", async () => {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 200 }));
      const res = await POST(
        request({ "sec-fetch-site": "same-origin" }, "a-session-token", "/logout?ended=none"),
      );
      expect(res.status).toBe(200);
      expect(ended(res)).toBeUndefined();
      expect(res.cookies.get("helivanta_session")?.value).toBe("");
    });

    // #848 D6: idle teardown ends only this session, never everywhere.
    it("ends an idle session alone, through the API's session scope", async () => {
      const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 200 });
      vi.stubGlobal("fetch", fetchMock);
      await POST(
        request({ "sec-fetch-site": "same-origin" }, "a-session-token", "/logout?ended=idle"),
      );
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringMatching(/\/v1\/iam\/me\/sign-out\?scope=session$/),
        expect.objectContaining({ method: "POST" }),
      );
    });

    it("refuses an unknown ending without revoking", async () => {
      const fetchMock = vi.fn();
      vi.stubGlobal("fetch", fetchMock);
      const res = await POST(
        request({ "sec-fetch-site": "same-origin" }, "a-session-token", "/logout?ended=other"),
      );
      expect(res.status).toBe(400);
      expect(fetchMock).not.toHaveBeenCalled();
    });
  });
});

it("sends logout through the configured Global API", async () => {
  vi.resetModules();
  vi.stubEnv("API_URL", "https://global.example");
  const { POST: globalLogout } = await import("./route");
  const fetchMock = vi.fn().mockResolvedValue({ ok: true });
  vi.stubGlobal("fetch", fetchMock);
  try {
    const response = await globalLogout(
      request({ "sec-fetch-site": "same-origin" }, "synthetic-session"),
    );
    expect(response.status).toBe(200);
    expect(fetchMock).toHaveBeenCalledWith(
      "https://global.example/v1/iam/me/sign-out",
      expect.objectContaining({ method: "POST" }),
    );
  } finally {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetModules();
  }
});

describe("POST /logout, pending", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  // #915: a sign-out that failed keeps the token where only a retry of this
  // route can use it, so "Sign out again" can still revoke it.
  describe("the pending sign-out", () => {
    const pending = (res: Response) => setCookie(res, "helivanta_signout_pending");
    const ended = (res: Response) => setCookie(res, "helivanta_ended");

    it("moves a token whose revoke failed into the pending cookie, scoped to /logout", async () => {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 503 }));
      const live = token(600);
      const res = await POST(request({ "sec-fetch-site": "same-origin" }, live));
      expect(res.status).toBe(502);
      expect(setCookie(res, "helivanta_session")).toMatch(/^helivanta_session=;/);
      const cookie = pending(res);
      expect(cookie).toContain(`helivanta_signout_pending=${live};`);
      expect(cookie).toMatch(/Path=\/logout(;|$)/);
      expect(cookie).toMatch(/HttpOnly/);
      expect(cookie).toMatch(/Secure/);
      expect(cookie).toMatch(/SameSite=strict/i);
      const maxAge = Number(/Max-Age=(\d+)/.exec(cookie!)?.[1]);
      expect(maxAge).toBeGreaterThan(590);
      expect(maxAge).toBeLessThanOrEqual(600);
    });

    it("holds it for at most fifteen minutes", async () => {
      vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("network down")));
      const res = await POST(request({ "sec-fetch-site": "same-origin" }, token(3600)));
      expect(pending(res)).toMatch(/Max-Age=900(;|$)/);
    });

    it.each([
      ["has expired", token(-5)],
      ["has no readable expiry", "a-session-token"],
    ])("holds nothing when the token %s", async (_name, value) => {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 503 }));
      const res = await POST(request({ "sec-fetch-site": "same-origin" }, value));
      expect(res.status).toBe(502);
      expect(pending(res)).toMatch(/^helivanta_signout_pending=;.*Max-Age=0/);
    });

    it("never holds an idle token: idle teardown never revokes everywhere", async () => {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 503 }));
      const res = await POST(
        request({ "sec-fetch-site": "same-origin" }, token(600), "/logout?ended=idle"),
      );
      expect(pending(res)).toMatch(/^helivanta_signout_pending=;.*Max-Age=0/);
    });

    it("revokes the pending token on a retry, then clears it and says signed out", async () => {
      const held = token(600);
      const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 200 });
      vi.stubGlobal("fetch", fetchMock);
      const res = await POST(
        request(
          { "sec-fetch-site": "same-origin" },
          undefined,
          "/logout",
          `helivanta_signout_pending=${held}`,
        ),
      );
      expect(res.status).toBe(200);
      expect(await res.json()).toEqual({ ok: true });
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringMatching(/\/v1\/iam\/me\/sign-out$/),
        expect.objectContaining({ headers: { Authorization: `Bearer ${held}` } }),
      );
      expect(pending(res)).toMatch(/^helivanta_signout_pending=;.*Max-Age=0/);
      expect(ended(res)).toMatch(/^helivanta_ended=signed_out;/);
    });

    it("keeps the pending token and claims nothing when the retry fails too", async () => {
      const held = token(600);
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 503 }));
      const res = await POST(
        request(
          { "sec-fetch-site": "same-origin" },
          undefined,
          "/logout",
          `helivanta_signout_pending=${held}`,
        ),
      );
      expect(res.status).toBe(502);
      expect(await res.json()).not.toHaveProperty("ok");
      expect(pending(res)).toContain(`helivanta_signout_pending=${held};`);
      expect(ended(res)).toBeUndefined();
    });

    // A 401 counts as nothing left to revoke ONLY when its code says the
    // token is dead everywhere (the codes pkg/authn and the identity guard
    // emit); any other 401 is a failure, and the token stays pending.
    const refusal = (body: unknown) => vi.fn(async () => Response.json(body, { status: 401 }));
    const retry = (path = "/logout") =>
      POST(
        request(
          { "sec-fetch-site": "same-origin" },
          undefined,
          path,
          `helivanta_signout_pending=${token(600)}`,
        ),
      );

    it.each([
      ["revoked by the watermark", { error: "unauthenticated", message: "credential revoked" }],
      ["past its exp", { error: "session_expired", message: "your session has expired" }],
    ])("treats a token %s as nothing left to revoke", async (_name, body) => {
      vi.stubGlobal("fetch", refusal(body));
      const res = await retry();
      expect(res.status).toBe(200);
      expect(await res.json()).toEqual({ ok: true });
      expect(pending(res)).toMatch(/Max-Age=0/);
      expect(ended(res)).toMatch(/^helivanta_ended=signed_out;/);
    });

    it("treats an idle refusal as dead only when idle teardown asked", async () => {
      vi.stubGlobal("fetch", refusal({ error: "session_idle", message: "idle" }));
      const idle = await POST(
        request({ "sec-fetch-site": "same-origin" }, token(600), "/logout?ended=idle"),
      );
      expect(idle.status).toBe(200);
      expect(ended(idle)).toMatch(/^helivanta_ended=idle;/);

      vi.stubGlobal("fetch", refusal({ error: "session_idle", message: "idle" }));
      const explicit = await retry();
      expect(explicit.status).toBe(502);
      expect(pending(explicit)).toMatch(/^helivanta_signout_pending=ey/);
    });

    it.each([
      [
        "a bad signature or unknown key",
        { error: "unauthenticated", message: "invalid credentials" },
      ],
      ["no credential", { error: "unauthenticated", message: "missing credentials" }],
      ["a changed identity", { error: "unauthenticated", message: "credential identity changed" }],
      ["an unknown code", { error: "something_new", message: "credential revoked" }],
      ["no body", null],
    ])("keeps the token pending and claims nothing for a 401 with %s", async (_name, body) => {
      vi.stubGlobal(
        "fetch",
        body === null ? vi.fn(async () => new Response("nope", { status: 401 })) : refusal(body),
      );
      const res = await retry();
      expect(res.status).toBe(502);
      expect(await res.json()).not.toHaveProperty("ok");
      expect(pending(res)).toMatch(/^helivanta_signout_pending=ey/);
      expect(ended(res)).toBeUndefined();
    });
  });
});
