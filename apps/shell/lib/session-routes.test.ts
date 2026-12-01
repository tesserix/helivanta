import { expect, it } from "vitest";
import { NextRequest } from "next/server";
import { middleware } from "../middleware";
import { PUBLIC_PAGES, isPublicPath } from "./session-routes";

// #1944: a signed-out password reset was sent to /login 30 s in, because the
// renewal skipped a different list of pages from the one middleware admits.
it("never renews on a page middleware serves without a session", () => {
  for (const path of PUBLIC_PAGES) {
    expect(middleware(new NextRequest(`https://helivanta.app${path}`)).status).toBe(200);
    expect(isPublicPath(path)).toBe(true);
  }
  expect(isPublicPath("/recover-password")).toBe(true);
  expect(isPublicPath("/roadmap")).toBe(true);
  expect(isPublicPath("/login")).toBe(true);
});

it("renews on workspace pages", () => {
  for (const path of ["/dashboard", "/workforce", "/settings/security", "/recover-password/x"]) {
    expect(isPublicPath(path)).toBe(false);
  }
});
