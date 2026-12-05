import assert from "node:assert/strict";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { localMasterKey } from "./local-master-key.mjs";

function fixture(t) {
  const root = mkdtempSync(path.join(tmpdir(), "helivanta-local-key-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  writeFileSync(
    path.join(root, "Makefile"),
    "-include .env\nHELIVANTA_DEV_ZITADEL_MASTERKEY ?= 12345678901234567890123456789012\nexport HELIVANTA_DEV_ZITADEL_MASTERKEY\n",
  );
  return root;
}

test("local Compose inherits Make's effective key without copying its default", (t) => {
  const root = fixture(t);
  assert.equal(
    localMasterKey(root, { PATH: process.env.PATH }),
    "12345678901234567890123456789012",
  );
  writeFileSync(
    path.join(root, ".env"),
    "HELIVANTA_DEV_ZITADEL_MASTERKEY=abcdefghijabcdefghijabcdefghijkl\n",
  );
  assert.equal(
    localMasterKey(root, { PATH: process.env.PATH }),
    "abcdefghijabcdefghijabcdefghijkl",
  );
});

test("local Compose preserves significant key spaces through Make's environment", (t) => {
  const value = " 123456789012345678901234567890 ";
  assert.equal(Buffer.byteLength(value), 32);
  assert.equal(
    localMasterKey(fixture(t), { PATH: process.env.PATH, HELIVANTA_DEV_ZITADEL_MASTERKEY: value }),
    value,
  );
});

test("invalid or failed key resolution reveals no configuration values", (t) => {
  const root = fixture(t);
  assert.throws(
    () =>
      localMasterKey(root, {
        PATH: process.env.PATH,
        HELIVANTA_DEV_ZITADEL_MASTERKEY: "private-test-value",
      }),
    /^Error: Local identity key configuration is unavailable\.$/,
  );
  writeFileSync(path.join(root, "Makefile"), "$(error private-test-value)\n");
  assert.throws(
    () => localMasterKey(root, { PATH: process.env.PATH }),
    /^Error: Local identity key configuration is unavailable\.$/,
  );
});
