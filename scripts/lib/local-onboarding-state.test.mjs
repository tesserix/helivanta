import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { prepareLocalOnboardingState } from "./local-onboarding-state.mjs";

test("local provisioning uses the native platform name without trusting a supplied replacement", async () => {
  const root = mkdtempSync(path.join(tmpdir(), "local-owner-state-"));
  const directory = path.join(root, "dev/zitadel/secrets");
  mkdirSync(directory, { recursive: true });
  const file = path.join(directory, "identity-fixture.json");
  writeFileSync(
    file,
    JSON.stringify({ adminOrgId: "native-platform", projectId: "native-project" }),
    { mode: 0o600 },
  );
  writeFileSync(path.join(directory, "helivanta-seed.pat"), "local-fixture", { mode: 0o644 });
  try {
    await prepareLocalOnboardingState(root, async (url, request) => {
      assert.equal(url, "http://auth.tesserix.localhost:20080/admin/v1/orgs/native-platform");
      assert.equal(request.headers.Authorization, "Bearer local-fixture");
      assert.equal(request.redirect, "error");
      return new Response(
        JSON.stringify({
          org: { id: "native-platform", name: "Local platform", state: "ORG_STATE_ACTIVE" },
        }),
      );
    });
    assert.equal(JSON.parse(readFileSync(file)).adminOrgName, "Local platform");
    assert.equal(statSync(file).mode & 0o777, 0o600);
    assert.equal(statSync(path.join(directory, "helivanta-seed.pat")).mode & 0o777, 0o600);
    const original = readFileSync(file, "utf8");
    for (const response of [
      new Response("{}", { status: 503 }),
      new Response(
        JSON.stringify({
          org: { id: "foreign-platform", name: "Other", state: "ORG_STATE_ACTIVE" },
        }),
      ),
    ]) {
      await assert.rejects(prepareLocalOnboardingState(root, async () => response));
      assert.equal(readFileSync(file, "utf8"), original);
    }
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
