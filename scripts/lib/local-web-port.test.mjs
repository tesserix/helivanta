import assert from "node:assert/strict";
import { test } from "node:test";
import { localWebPort } from "./local-web-port.mjs";

test("local browser fixture ports preserve defaults and accept an explicit free port", () => {
  assert.equal(localWebPort(undefined, 4399), 4399);
  assert.equal(localWebPort("14399", 4399), 14399);
  for (const value of ["", "0", "80", "65536", "14399/evil", "1e4"])
    assert.throws(() => localWebPort(value, 4399), /fixture port/);
});
