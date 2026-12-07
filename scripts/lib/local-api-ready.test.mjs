import assert from "node:assert/strict";
import { test } from "node:test";
import { waitLocalAPI } from "./local-api-ready.mjs";

test("local API readiness waits through startup but fails within its bound", async () => {
  let calls = 0;
  await waitLocalAPI({
    attempts: 3,
    delay: async () => {},
    fetcher: async () => ({ ok: ++calls === 3 }),
  });
  assert.equal(calls, 3);
  calls = 0;
  await assert.rejects(
    waitLocalAPI({
      attempts: 2,
      delay: async () => {},
      fetcher: async () => {
        calls++;
        throw new Error("starting");
      },
    }),
    /readiness failed/,
  );
  assert.equal(calls, 2);
});
