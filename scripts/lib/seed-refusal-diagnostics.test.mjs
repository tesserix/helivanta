import assert from "node:assert/strict";
import test from "node:test";
import {
  ensureTenantIdentityFixtures,
  verifyLocalIdentityUser,
} from "./tenant-identity-fixture.mjs";
import { ensureLocalIdentityMachine } from "./identity-machine-fixture.mjs";

test("native fixture HTTP refusals preserve numeric status without exporting response bodies", async () => {
  const fetcher = async () => new Response("PRIVATE-RESPONSE", { status: 403 });
  for (const work of [
    () =>
      ensureTenantIdentityFixtures({
        issuer: "http://auth.tesserix.localhost:20080",
        pat: "PRIVATE-PAT",
        fetcher,
      }),
    () =>
      ensureLocalIdentityMachine({
        issuer: "http://auth.tesserix.localhost:20080",
        pat: "PRIVATE-PAT",
        org: "TEST-org",
        fetcher,
      }),
    () =>
      verifyLocalIdentityUser({
        issuer: "http://auth.tesserix.localhost:20080",
        pat: "PRIVATE-PAT",
        subject: "TEST-person",
        tenantId: "11111111-1111-1111-1111-111111111111",
        fetcher,
      }),
  ])
    await assert.rejects(work, (error) => {
      assert.equal(error.status, 403);
      assert.equal(error.message.includes("PRIVATE"), false);
      return true;
    });
});
