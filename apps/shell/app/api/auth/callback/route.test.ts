import { NextRequest } from "next/server";
import { expect, it } from "vitest";

import { GET } from "./route";

it("sends a callback the browser can no longer complete to a fresh sign-in", () => {
  const res = GET(new NextRequest("http://localhost:4301/api/auth/callback?code=abc&state=xyz"));
  expect(res.status).toBe(302);
  // Nothing of the old request is carried forward.
  expect(res.headers.get("location")).toBe("http://localhost:4301/login?again=1");
});
