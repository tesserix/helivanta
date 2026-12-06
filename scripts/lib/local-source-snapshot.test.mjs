import assert from "node:assert/strict";
import { existsSync, mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { snapshotLocalSource, readLocalSourceRevision } from "./local-source-snapshot.mjs";

test("snapshot revision is retained with its source and refuses ambiguous values", () => {
  const root = mkdtempSync(path.join(tmpdir(), "local-source-revision-"));
  try {
    const source = path.join(root, "source");
    const target = path.join(root, "snapshot");
    mkdirSync(source);
    const revision = "a".repeat(40);
    snapshotLocalSource(source, target, [], revision);
    assert.equal(readLocalSourceRevision(target), revision);
    snapshotLocalSource(source, target, [], `${revision}-dirty`);
    assert.equal(readLocalSourceRevision(target), `${revision}-dirty`);
    for (const invalid of [
      "",
      "unknown",
      "a".repeat(39),
      "A".repeat(40),
      `${revision}\n`,
      `${revision}\nextra`,
    ])
      assert.throws(() => snapshotLocalSource(source, target, [], invalid), /source revision/);
    writeFileSync(path.join(target, ".local-qa/source-revision"), "unknown");
    assert.throws(() => readLocalSourceRevision(target), /source revision/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("source refresh preserves private roots recorded by an earlier manifest", () => {
  const root = mkdtempSync(path.join(tmpdir(), "local-private-roots-"));
  try {
    const source = path.join(root, "source");
    const target = path.join(root, "snapshot");
    const privateRoots = [".git", ".local-qa", "output", "dev/zitadel/secrets"];
    for (const directory of privateRoots) {
      mkdirSync(path.join(source, directory), { recursive: true });
      mkdirSync(path.join(target, directory), { recursive: true });
      writeFileSync(path.join(source, directory, "source-private"), "do not copy");
      writeFileSync(path.join(target, directory, "runtime-private"), "retain runtime state");
    }
    writeFileSync(path.join(target, ".local-qa/source-files.json"), JSON.stringify(privateRoots));

    snapshotLocalSource(source, target, privateRoots);
    snapshotLocalSource(source, target, []);

    for (const directory of privateRoots) {
      assert.equal(
        readFileSync(path.join(target, directory, "runtime-private"), "utf8"),
        "retain runtime state",
      );
      assert.equal(existsSync(path.join(target, directory, "source-private")), false);
    }
    assert.deepEqual(
      JSON.parse(readFileSync(path.join(target, ".local-qa/source-files.json"))),
      [],
    );
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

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
