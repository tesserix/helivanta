import { beforeEach, expect, it, vi } from "vitest";

const request = vi.hoisted(() => ({
  cookies: new Map<string, string>(),
  ended: null as string | null,
}));
const redirect = vi.hoisted(() =>
  vi.fn((location: string) => {
    throw new Error(`NEXT_REDIRECT ${location}`);
  }),
);
vi.mock("next/headers", () => ({
  cookies: async () => ({
    get: (name: string) => {
      const value = request.cookies.get(name);
      return value === undefined ? undefined : { name, value };
    },
  }),
  headers: async () =>
    new Headers(request.ended === null ? {} : { "x-helivanta-ended": request.ended }),
}));
vi.mock("next/navigation", () => ({ redirect }));
vi.mock("./login-card", () => ({ LoginCard: () => null }));

import LoginPage from "./page";
import { LoginCard } from "./login-card";

beforeEach(() => {
  request.cookies.clear();
  request.ended = null;
  redirect.mockClear();
});

const page = (query: Record<string, string> = {}) =>
  LoginPage({ searchParams: Promise.resolve(query) });

// #915 spec D3: the server component renders only what middleware did not
// answer with a 302, from the same decision.
it("hands the card the session-end wording middleware passed on, and no session check", async () => {
  request.cookies.set("helivanta_session", "s");
  request.ended = "signed_out";
  const element = await page();
  expect(element.type).toBe(LoginCard);
  expect(element.props).toEqual({ view: "page", ended: "signed_out" });
  expect(redirect).not.toHaveBeenCalled();
});

it("runs the client session check for a session cookie", async () => {
  request.cookies.set("helivanta_session", "s");
  expect((await page()).props).toEqual({ view: "session", ended: undefined });
});

it("still starts a fresh visitor if middleware did not", async () => {
  await expect(page()).rejects.toThrow("NEXT_REDIRECT /api/v1/auth/oidc/start?purpose=email-login");
});

it("ignores a session-end cookie it was not handed by middleware", async () => {
  // The cookie itself is never read here: middleware expires it on this
  // response, and Next can show the page such a cookie as already gone.
  request.cookies.set("helivanta_ended", "idle");
  await expect(page()).rejects.toThrow("NEXT_REDIRECT");
});

// #915 C1: the failed sign-out landing, never the session check.
it("renders the failed sign-out landing even with a session cookie", async () => {
  request.cookies.set("helivanta_session", "s");
  expect((await page({ signout: "failed" })).props).toEqual({
    view: "signoutFailed",
    ended: undefined,
  });
});
