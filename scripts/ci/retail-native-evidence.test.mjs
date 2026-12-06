import assert from "node:assert/strict";
import test from "node:test";
import { publicRetailEvidence } from "./retail-native-evidence.mjs";

function completed() {
  const api = {
    service: "api",
    id: "a".repeat(12),
    image: `sha256:${"b".repeat(64)}`,
    startedAt: "2026-12-05T00:00:00Z",
    revision: "d".repeat(40),
  };
  const gateway = { ...api, service: "global-api", id: "c".repeat(12) };
  return {
    candidate: "d".repeat(40),
    exitCode: 0,
    reviewerExitCode: 0,
    screenshotCount: 3,
    run: {
      finished: true,
      responses: [
        { subject: "private-subject", status: 409 },
        { subject: "private-other", status: 200 },
      ],
      receipt: {
        decision: "approved",
        decision_reason: "PRIVATE-REASON",
        reviewed_at: "2026-12-05T00:00:01Z",
        reviewed_evidence_file_id: "11111111-1111-4111-8111-111111111111",
      },
      runtimeAttempts: [
        {
          candidateRevision: "d".repeat(40),
          services: [
            { ...api, service: "shell" },
            { ...api, service: "identity-owner" },
            api,
            gateway,
          ],
          environment: "PRIVATE-ENVIRONMENT",
        },
      ],
      restart: [api, gateway].map((service) => ({ ...service, after: "2026-12-05T00:00:02Z" })),
      password: "PRIVATE-PASSWORD",
      mfa: "PRIVATE-MFA",
    },
  };
}
test("publish only complete native evidence and selected runtime facts", () => {
  const report = publicRetailEvidence(completed());
  assert.equal(report.result, "passed");
  assert.deepEqual(report.reviewStatuses, [200, 409]);
  assert.equal(report.cleanup, "verified");
  assert.equal(report.runtime.services.length, 4);
  assert.equal(report.restart.length, 2);
  assert.equal(JSON.stringify(report).includes("PRIVATE-"), false);
  assert.equal(JSON.stringify(report).includes("private-subject"), false);
});
test("exit zero alone never establishes completed acceptance", () => {
  for (const mutate of [
    (data) => {
      data.run.finished = false;
    },
    (data) => {
      data.run.responses.pop();
    },
    (data) => {
      data.run.restart = [];
    },
    (data) => {
      data.screenshotCount = 2;
    },
    (data) => {
      data.run.runtimeAttempts[0].candidateRevision = "e".repeat(40);
    },
  ]) {
    const data = completed();
    mutate(data);
    assert.notEqual(publicRetailEvidence(data).result, "passed");
  }
});
test("record an unexecuted or failed native run without copying private payloads", () => {
  assert.equal(publicRetailEvidence({ candidate: "d".repeat(40) }).result, "not_run");
  const data = completed();
  data.exitCode = 1;
  assert.equal(publicRetailEvidence(data).result, "failed");
  assert.notEqual(publicRetailEvidence(data).cleanup, "verified");
});

test("track signup recovery separately from licence recovery completeness", () => {
  const data = completed();
  assert.equal(publicRetailEvidence(data).signupRecovery, "not_run");
  data.signupExitCode = 0;
  assert.equal(publicRetailEvidence(data).signupRecovery, "passed");
  data.signupExitCode = 1;
  const report = publicRetailEvidence(data);
  assert.equal(report.signupRecovery, "failed");
  assert.equal(report.result, "failed");
});

test("native acceptance requires every runtime image to name the candidate source", () => {
  for (const service of ["api", "global-api", "shell", "identity-owner"]) {
    for (const revision of [null, "f".repeat(40)]) {
      const data = completed();
      data.run.runtimeAttempts[0].services.find((entry) => entry.service === service).revision =
        revision;
      assert.equal(publicRetailEvidence(data).result, "incomplete");
    }
  }
});
