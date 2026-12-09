import { afterEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { middleware } from "../middleware";
import { accountOnlyMode } from "./account-mode";

afterEach(() => vi.unstubAllEnvs());
describe("identity-only development surface", () => {
  it("requires an explicit valid mode", () => {
    vi.stubEnv("HELIVANTA_ACCOUNT_ONLY", "true");
    expect(accountOnlyMode()).toBe(true);
    vi.stubEnv("HELIVANTA_ACCOUNT_ONLY", "false");
    expect(accountOnlyMode()).toBe(false);
    vi.stubEnv("HELIVANTA_ACCOUNT_ONLY", "clinical");
    expect(() => accountOnlyMode()).toThrow();
  });
  it.each(["/patients", "/signup", "/login/credentials", "/workspace", "/staff/accept"])(
    "keeps %s outside the sign-in-first deployment even with an old session cookie",
    (path) => {
      vi.stubEnv("HELIVANTA_ACCOUNT_ONLY", "true");
      const req = new NextRequest(`https://dev.helivanta.app${path}`, {
        headers: { cookie: "helivanta_session=untrusted-legacy-session" },
      });
      expect(middleware(req).headers.get("location")).toBe("https://dev.helivanta.app/account");
    },
  );
  it.each(["/login", "/account"])("preserves CSP nonce on %s", (path) => {
    vi.stubEnv("HELIVANTA_ACCOUNT_ONLY", "true");
    const res = middleware(new NextRequest(`https://dev.helivanta.app${path}`));
    expect(res.headers.get("location")).toBeNull();
    expect(res.headers.get("content-security-policy")).toContain("'nonce-");
  });
  it("does not proxy API calls through the frontend origin", () => {
    vi.stubEnv("HELIVANTA_ACCOUNT_ONLY", "true");
    const res = middleware(new NextRequest("https://dev.helivanta.app/api/v1/patients"));
    expect(res.status).toBe(404);
  });
});
