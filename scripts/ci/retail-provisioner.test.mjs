import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import assert from "node:assert/strict";
import {
  withPausedRetailProvisioner,
  restoreRetailProvisioner,
} from "../../e2e/local-qa/support/retail-provisioner.ts";

function fixture() {
  const revision = "a".repeat(40);
  const state = {
    id: "b".repeat(12),
    image: "sha256:" + "c".repeat(64),
    revision,
    startedAt: "2026-12-07T00:00:00Z",
    running: true,
    paused: false,
  };
  let receipt;
  let rejectUnpause = false;
  let rejectPauseAfterApply = false;
  const calls = [];
  const deps = {
    candidateRevision: revision,
    inspect: () => ({ ...state }),
    load: () => receipt,
    save: (value) => {
      assert.equal(receipt, undefined);
      calls.push("save");
      receipt = { ...value };
    },
    clear: () => {
      calls.push("clear");
      receipt = undefined;
    },
    command: (operation, id) => {
      assert.equal(id, "b".repeat(12));
      calls.push(operation);
      if (operation === "pause") {
        assert.ok(receipt);
        state.paused = true;
        if (rejectPauseAfterApply) throw new Error("TEST pause command failed");
      } else if (operation === "unpause") {
        if (rejectUnpause) throw new Error("TEST restore unavailable");
        state.paused = false;
      } else if (operation === "start") {
        state.running = true;
        state.startedAt = "2026-12-07T00:01:00Z";
      } else assert.fail("Unexpected controller command");
    },
  };
  return {
    state,
    deps,
    calls,
    receipt: () => receipt,
    rejectUnpause: (value) => {
      rejectUnpause = value;
    },
    rejectPauseAfterApply: () => {
      rejectPauseAfterApply = true;
    },
  };
}

test("capture precedes pause; recovery resumes the same controller once", async () => {
  const f = fixture();
  const result = await withPausedRetailProvisioner(async (resume) => {
    assert.equal(f.state.paused, true);
    assert.ok(f.receipt());
    resume();
    resume();
    assert.equal(f.state.paused, false);
    return "TEST original outcome";
  }, f.deps);
  assert.equal(result, "TEST original outcome");
  assert.deepEqual(f.calls, ["save", "pause", "unpause", "clear"]);
  assert.equal(f.receipt(), undefined);
});

test("assertion failure resumes the original process without erasing history", async () => {
  const f = fixture();
  await assert.rejects(
    withPausedRetailProvisioner(async () => {
      throw new Error("TEST assertion");
    }, f.deps),
    /TEST assertion/,
  );
  assert.equal(f.state.paused, false);
  assert.equal(f.receipt(), undefined);
  assert.deepEqual(f.calls, ["save", "pause", "unpause", "clear"]);
});

test("a command that paused before failing is still restored", async () => {
  const f = fixture();
  f.rejectPauseAfterApply();
  let entered = false;
  await assert.rejects(
    withPausedRetailProvisioner(async () => {
      entered = true;
    }, f.deps),
  );
  assert.equal(entered, false);
  assert.equal(f.state.paused, false);
  assert.equal(f.receipt(), undefined);
});

test("refuse stale source, invalid identity and already-paused processes before capture", async () => {
  for (const change of [
    { revision: "d".repeat(40) },
    { id: "foreign" },
    { image: "unknown" },
    { paused: true },
    { running: false },
  ]) {
    const f = fixture();
    Object.assign(f.state, change);
    await assert.rejects(
      withPausedRetailProvisioner(async () => assert.fail("Unsafe controller admitted"), f.deps),
    );
    assert.deepEqual(f.calls, []);
    assert.equal(f.receipt(), undefined);
  }
});

test("failed restoration retains the capture for workflow cleanup", async () => {
  const f = fixture();
  f.rejectUnpause(true);
  await assert.rejects(withPausedRetailProvisioner(async () => undefined, f.deps));
  assert.ok(f.receipt());
  assert.equal(f.state.paused, true);
  f.rejectUnpause(false);
  assert.equal(restoreRetailProvisioner(f.deps), true);
  assert.equal(f.state.paused, false);
  assert.equal(f.receipt(), undefined);
  assert.equal(restoreRetailProvisioner(f.deps), false);
});

test("cleanup refuses replacement containers and images instead of mutating them", async () => {
  for (const change of [{ id: "d".repeat(12) }, { image: "sha256:" + "d".repeat(64) }]) {
    const f = fixture();
    await assert.rejects(
      withPausedRetailProvisioner(async () => {
        Object.assign(f.state, change);
      }, f.deps),
    );
    assert.deepEqual(f.calls, ["save", "pause"]);
    assert.ok(f.receipt());
  }
});

test("cleanup can restart the exact captured controller on its original image", async () => {
  const f = fixture();
  f.deps.save({ ...f.state });
  f.state.running = false;
  assert.equal(restoreRetailProvisioner(f.deps), true);
  assert.equal(f.state.running, true);
  assert.equal(f.receipt(), undefined);
  assert.deepEqual(f.calls, ["save", "start", "clear"]);
});

test("explicit local Unix socket cannot be overridden by an inherited Docker context", () => {
  const directory = mkdtempSync(path.join(tmpdir(), "retail-provisioner-context-"));
  try {
    writeFileSync(
      path.join(directory, "docker"),
      `#!${process.execPath}
if (process.env.DOCKER_CONTEXT) process.exit(9);
process.stdout.write(process.argv[2] === "info" ? JSON.stringify(["name=rootless"]) : process.env.DOCKER_HOST);
`,
      { mode: 0o700 },
    );
    const helper = new URL("../../e2e/local-qa/support/retail-api-restart.ts", import.meta.url)
      .href;
    const output = execFileSync(
      process.execPath,
      [
        "--input-type=module",
        "-e",
        `import { localDocker } from ${JSON.stringify(helper)}; process.stdout.write(localDocker()(["TEST-probe"]));`,
      ],
      {
        env: {
          ...process.env,
          PATH: directory + path.delimiter + process.env.PATH,
          DOCKER_HOST: "unix:///TEST-owned.sock",
          DOCKER_CONTEXT: "TEST-foreign-context",
        },
        encoding: "utf8",
        stdio: ["ignore", "pipe", "pipe"],
        timeout: 5000,
      },
    );
    assert.equal(output, "unix:///TEST-owned.sock");
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
});
