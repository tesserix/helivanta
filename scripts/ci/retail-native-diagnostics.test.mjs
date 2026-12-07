import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
  copyFileSync,
  mkdtempSync,
  mkdirSync,
  realpathSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
const collector = fileURLToPath(new URL("./retail-native-diagnostics.mjs", import.meta.url));

test("case-time diagnostics use only the selected isolated daemon and retain sanitized failure categories", () => {
  const root = mkdtempSync(path.join(tmpdir(), "native-diagnostic-test-"));
  try {
    for (const name of [".local-qa/compose-workspace", "bin", "scripts/ci"])
      mkdirSync(path.join(root, name), { recursive: true });
    copyFileSync(
      fileURLToPath(new URL("./recovery-owner-diagnostics.mjs", import.meta.url)),
      path.join(root, "scripts/ci/recovery-owner-diagnostics.mjs"),
    );
    writeFileSync(
      path.join(root, "bin/docker"),
      `#!/usr/bin/env node
const fs=require('node:fs');
const args=process.argv.slice(2);
if(process.env.DOCKER_CONTEXT!=="")process.exit(88);
fs.appendFileSync(process.env.TEST_NATIVE_CALLS,JSON.stringify(args)+"|");
if(args[0]==="ps") {if(args.includes("label=com.docker.compose.service=api"))console.log("a".repeat(12)); else if(args.includes("label=com.docker.compose.service=global-api"))console.log("b".repeat(12));}
else if(args[0]==="inspect")console.log(JSON.stringify({Status:"running",Running:true,ExitCode:0}));
else if(args[0]==="logs" && args.at(-1)==="b".repeat(12))console.error(JSON.stringify({msg:"global API upstream response failed",product:"platform",status:503,request_id:"PRIVATE id"}));
else if(args[0]==="logs") { console.error(JSON.stringify({msg:"login: zitadel unavailable",stage:"password",err:"POST /v2/sessions: status 503 id=PRIVATE: PRIVATE token"})); console.error(JSON.stringify({msg:"identity owner read unavailable",purpose:"status",stage:"projection",subject:"PRIVATE subject"})); console.error(JSON.stringify({msg:"account lookup denied",phase:"scope_enrolments",subject:"PRIVATE subject"})); }
else process.exit(89);
`,
      { mode: 0o700 },
    );
    const calls = path.join(root, "calls.jsonl");
    const environment = {
      ...process.env,
      PATH: path.join(root, "bin") + path.delimiter + process.env.PATH,
      GITHUB_ACTIONS: "true",
      RUNNER_ENVIRONMENT: "github-hosted",
      GITHUB_REPOSITORY: "tesserix/helivanta",
      DOCKER_HOST: "unix:///var/run/docker.sock",
      DOCKER_CONTEXT: "PRIVATE-other-context",
      GITHUB_WORKSPACE: root,
      TEST_NATIVE_CALLS: calls,
    };
    const since = new Date(Date.now() - 10000).toISOString();
    execFileSync(process.execPath, [collector, "email_proof_loss", since], {
      cwd: root,
      env: environment,
      stdio: ["ignore", "pipe", "pipe"],
    });
    const raw = readFileSync(
      path.join(root, ".local-qa/hosted-native-evidence/bootstrap-state.email_proof_loss.json"),
      "utf8",
    );
    const report = JSON.parse(raw);
    assert.deepEqual(
      report.containers.find((c) => c.service === "api").process.nativeLoginFailures,
      [{ stage: "password", operation: "native_password_session", failures: ["http_503"] }],
    );
    assert.deepEqual(
      report.containers.find((c) => c.service === "api").process.identityProjectionFailures,
      [{ purpose: "status", stage: "projection", failures: ["contract"] }],
    );
    assert.deepEqual(
      report.containers.find((c) => c.service === "global-api").process?.upstreamFailures,
      [{ operation: "owner_response", failures: ["http_503"] }],
    );
    assert.deepEqual(
      report.containers.find((c) => c.service === "api").process.identityScopeDenials,
      ["scope_enrolments"],
    );
    assert.equal(raw.includes("PRIVATE"), false);
    const operations = readFileSync(calls, "utf8")
      .trim()
      .split("|")
      .filter(Boolean)
      .map((line) => JSON.parse(line));
    assert.ok(operations.every((args) => ["ps", "inspect", "logs"].includes(args[0])));
    assert.ok(
      operations
        .filter((args) => args[0] === "logs")
        .every((args) => args[args.indexOf("--since") + 1] === since),
    );
    assert.ok(
      operations
        .filter((args) => args[0] === "ps")
        .every((args) =>
          args.includes(
            "label=com.docker.compose.project.working_dir=" +
              realpathSync(path.join(root, ".local-qa/compose-workspace")),
          ),
        ),
    );
    const count = operations.length;
    assert.throws(() =>
      execFileSync(process.execPath, [collector, "../PRIVATE"], {
        cwd: root,
        env: environment,
        stdio: ["ignore", "pipe", "pipe"],
      }),
    );
    assert.equal(readFileSync(calls, "utf8").trim().split("|").filter(Boolean).length, count);
    assert.throws(() =>
      execFileSync(process.execPath, [collector, "email_proof_loss"], {
        cwd: root,
        env: { ...environment, RUNNER_ENVIRONMENT: "self-hosted" },
        stdio: ["ignore", "pipe", "pipe"],
      }),
    );
    assert.equal(readFileSync(calls, "utf8").trim().split("|").filter(Boolean).length, count);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
