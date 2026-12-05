import assert from "node:assert/strict";
import { test } from "node:test";
import { waitLocalSignup } from "./local-signup-ready.mjs";

test("signup readiness proves the owner using the browser receipt", async () => {
  let calls = 0;
  await waitLocalSignup({
    attempts: 1,
    fetcher: async (url, request) => {
      assert.equal(url, "http://helivanta.localhost:4301/api/v1/auth/signup");
      assert.equal(request.headers.Origin, "http://helivanta.localhost:4301");
      calls++;
      if (calls === 1)
        return new Response("{}", {
          headers: {
            "set-cookie": "__Host-helivanta-signup=private-proof; Path=/; Secure; HttpOnly",
          },
        });
      assert.equal(request.headers.Cookie, "__Host-helivanta-signup=private-proof");
      return new Response("{}");
    },
  });
  assert.equal(calls, 2);
});

test("signup readiness refuses an absent owner even when the initial page works", async () => {
  let calls = 0;
  await assert.rejects(
    waitLocalSignup({
      attempts: 2,
      delay: async () => {},
      fetcher: async () =>
        ++calls % 2
          ? new Response("{}", {
              headers: { "set-cookie": "__Host-helivanta-signup=private-proof; Secure" },
            })
          : new Response("{}", { status: 503 }),
    }),
    /Local signup owner readiness failed/,
  );
  assert.equal(calls, 4);
});
