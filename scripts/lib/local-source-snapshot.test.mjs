import assert from "node:assert/strict";
import { existsSync, mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { snapshotLocalSource } from "./local-source-snapshot.mjs";

test("local source snapshot includes working files without copying private runtime state", () => {
  const root = mkdtempSync(path.join(tmpdir(), "local-source-"));
  try {
    const source = path.join(root, "source"),
      target = path.join(root, "snapshot");
    mkdirSync(path.join(source, "scripts"), { recursive: true });
    mkdirSync(path.join(source, "dev/zitadel/secrets"), { recursive: true });
    writeFileSync(path.join(source, "scripts/example.mjs"), "current working copy");
    writeFileSync(path.join(source, "dev/zitadel/secrets/credential"), "must stay private");
    snapshotLocalSource(source, target, [
      "scripts/example.mjs",
      "dev/zitadel/secrets/credential",
      "output/private.png",
    ]);
    assert.equal(
      readFileSync(path.join(target, "scripts/example.mjs"), "utf8"),
      "current working copy",
    );
    assert.equal(existsSync(path.join(target, "dev/zitadel/secrets/credential")), false);
    assert.equal(existsSync(path.join(target, "output")), false);
    assert.throws(() => snapshotLocalSource(source, target, ["../escape"]), /source path/);
    writeFileSync(path.join(target, "dev-state"), "preserve");
    snapshotLocalSource(source, target, ["scripts/example.mjs"]);
    assert.equal(readFileSync(path.join(target, "dev-state"), "utf8"), "preserve");
    snapshotLocalSource(source, target, []);
    assert.equal(existsSync(path.join(target, "scripts/example.mjs")), false);
    assert.equal(readFileSync(path.join(target, "dev-state"), "utf8"), "preserve");
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
