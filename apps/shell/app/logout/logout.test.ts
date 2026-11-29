import { describe, expect, it, vi, afterEach } from "vitest";
import { NextRequest } from "next/server";
import { POST } from "./route";

function request(
  headers: Record<string, string>,
  sessionCookie?: string,
  path = "/logout",
): NextRequest {
  return new NextRequest(`http://localhost${path}`, {
    method: "POST",
    headers: {
      ...headers,
      ...(sessionCookie ? { cookie: `helivanta_session=${sessionCookie}` } : {}),
    },
  });
}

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

  // The literal regression test for #781: revoking server-side must
  // complete, and be seen to complete, before the transport cookie is
  // cleared. Telling the caller they are signed out while the session is
  // still live server-side is exactly the failure this endpoint exists to
  // prevent.
  it("does not clear the cookie when server-side revocation fails", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 500 }));

    const res = await POST(request({ "sec-fetch-site": "same-origin" }, "a-session-token"));

    expect(res.status).toBe(502);
    expect(res.cookies.get("helivanta_session")?.value).toBeUndefined();
  });

  it("does not clear the cookie when the revoke call itself throws", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("network down")));

    const res = await POST(request({ "sec-fetch-site": "same-origin" }, "a-session-token"));

    expect(res.status).toBe(502);
    expect(res.cookies.get("helivanta_session")?.value).toBeUndefined();
  });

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
      [{ ok: false, status: 401 }, 502],
    ])(
      "marks an idle teardown as idle whether or not the revoke answered",
      async (answer, status) => {
        vi.stubGlobal("fetch", vi.fn().mockResolvedValue(answer));
        const res = await POST(
          request({ "sec-fetch-site": "same-origin" }, "a-session-token", "/logout?ended=idle"),
        );
        expect(res.status).toBe(status);
        expect(ended(res)).toMatch(/^helivanta_ended=idle;/);
      },
    );

    it("sets no wording for a session that ended for another reason", async () => {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 200 }));
      const res = await POST(
        request({ "sec-fetch-site": "same-origin" }, "a-session-token", "/logout?ended=none"),
      );
      expect(res.status).toBe(200);
      expect(ended(res)).toBeUndefined();
      expect(res.cookies.get("helivanta_session")?.value).toBe("");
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
