import assert from "node:assert/strict";
import {
  mkdtempSync,
  mkdirSync,
  readFileSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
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
  writeFileSync(path.join(directory, "helivanta-seed.pat"), "provider-managed-fixture", {
    mode: 0o644,
  });
  writeFileSync(path.join(directory, "native-staff-setup.pat"), "local-fixture", { mode: 0o600 });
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
    assert.equal(statSync(path.join(directory, "helivanta-seed.pat")).mode & 0o777, 0o644);
    assert.equal(statSync(path.join(directory, "native-staff-setup.pat")).mode & 0o777, 0o600);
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

test("onboarding consumes the retained private setup credential without modifying the provider file", async () => {
  const root = mkdtempSync(path.join(tmpdir(), "local-onboarding-retained-"));
  const directory = path.join(root, "dev/zitadel/secrets");
  mkdirSync(directory, { recursive: true });
  const manifest = path.join(directory, "identity-fixture.json");
  const original = path.join(directory, "helivanta-seed.pat");
  writeFileSync(manifest, JSON.stringify({ adminOrgId: "native-platform" }), { mode: 0o600 });
  writeFileSync(original, "TEST-provider-managed-token", { mode: 0o444 });
  writeFileSync(path.join(directory, "native-staff-setup.pat"), "TEST-retained-setup-token", {
    mode: 0o600,
  });
  try {
    await prepareLocalOnboardingState(root, async (_url, request) => {
      assert.equal(request.headers.Authorization, "Bearer TEST-retained-setup-token");
      return Response.json({
        org: { id: "native-platform", name: "TEST platform", state: "ORG_STATE_ACTIVE" },
      });
    });
    assert.equal(statSync(original).mode & 0o777, 0o444);
    assert.equal(readFileSync(original, "utf8"), "TEST-provider-managed-token");
    assert.equal(JSON.parse(readFileSync(manifest)).adminOrgName, "TEST platform");
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("missing or unsafe retained credentials fail before disclosure without falling back to the provider file", async () => {
  for (const mode of ["missing", "readable", "symlink", "oversized"]) {
    const root = mkdtempSync(path.join(tmpdir(), "local-onboarding-unsafe-"));
    const directory = path.join(root, "dev/zitadel/secrets");
    mkdirSync(directory, { recursive: true });
    const manifest = path.join(directory, "identity-fixture.json");
    const provider = path.join(directory, "helivanta-seed.pat");
    const retained = path.join(directory, "native-staff-setup.pat");
    const original = JSON.stringify({ adminOrgId: "native-platform" });
    writeFileSync(manifest, original, { mode: 0o600 });
    writeFileSync(provider, "TEST-provider-secret", { mode: 0o600 });
    if (mode === "readable") writeFileSync(retained, "TEST-private-copy", { mode: 0o644 });
    if (mode === "symlink") symlinkSync(provider, retained);
    if (mode === "oversized") writeFileSync(retained, "x".repeat(8193), { mode: 0o600 });
    let requests = 0;
    try {
      await assert.rejects(
        prepareLocalOnboardingState(root, async () => {
          requests++;
          return Response.json({});
        }),
      );
      assert.equal(requests, 0);
      assert.equal(readFileSync(manifest, "utf8"), original);
      assert.equal(readFileSync(provider, "utf8"), "TEST-provider-secret");
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  }
});
