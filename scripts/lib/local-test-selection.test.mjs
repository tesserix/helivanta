import assert from "node:assert/strict";
import { test } from "node:test";
import { localTestSelection } from "./local-test-selection.mjs";

test("the default local command runs every browser phase", () => {
  assert.deepEqual(localTestSelection({}), {
    phases: ["native", "main", "bulk", "idle", "renewal", "retail-admission"],
    files: [],
  });
});
test("focused acceptance is explicit and still keeps main tests before the bulk fixture", () => {
  assert.deepEqual(
    localTestSelection({
      HELIVANTA_LOCAL_TEST_PHASES: "renewal,main",
      HELIVANTA_LOCAL_TEST_FILES: "oidc-callback-registered.spec.ts",
    }),
    { phases: ["main", "renewal"], files: ["oidc-callback-registered.spec.ts"] },
  );
  assert.deepEqual(
    localTestSelection({ HELIVANTA_LOCAL_TEST_FILES: "pharmacy-interstate.spec.ts" }).phases,
    ["main"],
  );
});
test("bad or misleading test selections fail before starting local helpers", () => {
  for (const env of [
    { HELIVANTA_LOCAL_TEST_PHASES: "session-renewal" },
    { HELIVANTA_LOCAL_TEST_PHASES: "main,main" },
    {
      HELIVANTA_LOCAL_TEST_PHASES: "renewal",
      HELIVANTA_LOCAL_TEST_FILES: "pharmacy-interstate.spec.ts",
    },
    { HELIVANTA_LOCAL_TEST_FILES: "../production.spec.ts" },
  ])
    assert.throws(() => localTestSelection(env));
});
