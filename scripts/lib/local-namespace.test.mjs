import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { detachLocalAppContainers } from "./local-namespace.mjs";

test("namespace cleanup is confined to this workspace's disposable adapters", () => {
  const root = mkdtempSync(path.join(tmpdir(), "local-namespace-"));
  const log = path.join(root, "calls.jsonl");
  try {
    writeFileSync(
      path.join(root, "docker"),
      `#!/usr/bin/env node
import { appendFileSync } from 'node:fs';
const args = process.argv.slice(2);
appendFileSync(process.env.CAPTURE, JSON.stringify(args)+'\\n');
if (args[0] === 'ps') {
  if (!args.includes('label=com.docker.compose.project=helivanta-local') || !args.includes('label=com.docker.compose.project.working_dir='+process.env.WORKSPACE)) process.exit(9);
  if (process.env.BAD_ID) console.log('--all');
  else if (args.includes('label=com.docker.compose.service=ingress')) console.log('bbbbbbbbbbbb');
  else if (args.includes('label=com.docker.compose.service=identity-provisioner')) console.log('aaaaaaaaaaaa');
  else if (args.includes('label=com.docker.compose.service=identity-owner')) console.log('abcdef012345');
  else if (args.includes('label=com.docker.compose.service=api')) console.log('fedcba543210');
} else if (args[0] !== 'rm' || args[1] !== '--force' || !['bbbbbbbbbbbb','aaaaaaaaaaaa','abcdef012345','fedcba543210'].includes(args[2])) process.exit(10);
`,
      { mode: 0o700 },
    );
    const env = {
      ...process.env,
      PATH: root + path.delimiter + process.env.PATH,
      WORKSPACE: root,
      CAPTURE: log,
    };
    detachLocalAppContainers(root, env);
    const calls = readFileSync(log, "utf8").trim().split("\n").map(JSON.parse);
    assert.deepEqual(
      calls.filter((args) => args[0] === "rm"),
      [
        ["rm", "--force", "bbbbbbbbbbbb"],
        ["rm", "--force", "aaaaaaaaaaaa"],
        ["rm", "--force", "abcdef012345"],
        ["rm", "--force", "fedcba543210"],
      ],
    );
    assert.ok(calls.every((args) => !args.includes("--volumes")));
    writeFileSync(log, "");
    assert.throws(
      () => detachLocalAppContainers(root, { ...env, BAD_ID: "true" }),
      /container identity/,
    );
    assert.equal(readFileSync(log, "utf8").includes('"rm"'), false);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
