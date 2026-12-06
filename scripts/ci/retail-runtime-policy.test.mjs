import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";

const runtime = new URL("../../e2e/local-qa/support/retail-api-restart.ts", import.meta.url).href;
function snapshot(options = {}) {
  const directory = mkdtempSync(path.join(os.tmpdir(), "retail-runtime-policy-"));
  try {
    mkdirSync(path.join(directory, ".local-qa/compose-workspace"), { recursive: true });
    const bin = path.join(directory, "bin");
    mkdirSync(bin);
    const docker = path.join(bin, "docker");
    writeFileSync(
      docker,
      `#!/usr/bin/env node
const args = process.argv.slice(2);
if (args[0] === "info") console.log(JSON.stringify(process.env.TEST_ROOTLESS === "1" ? ["name=rootless"] : ["name=seccomp,profile=builtin"]));
else if (args[0] === "ps") console.log("a".repeat(12));
else if (args[0] === "inspect" && args[2] === "{{.Image}}") console.log("sha256:" + "b".repeat(64));
else if (args[0] === "inspect" && args[2] === "{{.State.StartedAt}}") console.log("2026-12-05T00:00:00.000000000Z");
else if (args[0] === "inspect") console.log("c".repeat(40));
else process.exit(91);
`,
    );
    chmodSync(docker, 0o700);
    const git = path.join(bin, "git");
    writeFileSync(git, '#!/usr/bin/env node\nconsole.log("d".repeat(40));\n');
    chmodSync(git, 0o700);
    const environment = {
      ...process.env,
      PATH: `${bin}${path.delimiter}${process.env.PATH}`,
      DOCKER_HOST: "unix:///var/run/docker.sock",
      GITHUB_ACTIONS: "",
      RUNNER_ENVIRONMENT: "",
      GITHUB_REPOSITORY: "",
      GITHUB_WORKSPACE: "",
      TEST_ROOTLESS: "0",
      ...(options.hosted
        ? {
            GITHUB_ACTIONS: "true",
            RUNNER_ENVIRONMENT: "github-hosted",
            GITHUB_REPOSITORY: "tesserix/helivanta",
            GITHUB_WORKSPACE: directory,
          }
        : {}),
      ...options.environment,
    };
    const output = execFileSync(
      process.execPath,
      [
        "--experimental-strip-types",
        "--input-type=module",
        "-e",
        `
      import { readRetailRuntime } from ${JSON.stringify(runtime)};
      try { console.log(JSON.stringify({ allowed: true, runtime: readRetailRuntime() })); }
      catch { console.log(JSON.stringify({ allowed: false })); }
    `,
      ],
      {
        cwd: directory,
        env: environment,
        encoding: "utf8",
        stdio: ["ignore", "pipe", "pipe"],
        timeout: 10_000,
      },
    );
    return JSON.parse(output);
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
}

test("ordinary rootless QA remains permitted", () => {
  assert.equal(snapshot({ environment: { TEST_ROOTLESS: "1" } }).runtime.services.length, 4);
});
test("rootful QA requires the exact ephemeral hosted context", () => {
  const result = snapshot({ hosted: true });
  assert.equal(result.allowed, true);
  assert.deepEqual(
    result.runtime.services.map(({ service }) => service),
    ["shell", "identity-owner", "api", "global-api"],
  );
});
test("ordinary rootful or self-hosted contexts remain refused", () => {
  assert.equal(snapshot().allowed, false);
  assert.equal(
    snapshot({ hosted: true, environment: { RUNNER_ENVIRONMENT: "self-hosted" } }).allowed,
    false,
  );
});
test("fork, missing workspace and different checkout do not select hosted mode", () => {
  for (const environment of [
    { GITHUB_REPOSITORY: "another-owner/helivanta" },
    { GITHUB_WORKSPACE: "" },
    { GITHUB_WORKSPACE: os.tmpdir() },
  ])
    assert.equal(snapshot({ hosted: true, environment }).allowed, false);
});
test("hosted mode never selects a remote or alternate daemon", () => {
  for (const DOCKER_HOST of ["tcp://127.0.0.1:2375", "unix:///tmp/other-docker.sock"])
    assert.equal(snapshot({ hosted: true, environment: { DOCKER_HOST } }).allowed, false);
});
