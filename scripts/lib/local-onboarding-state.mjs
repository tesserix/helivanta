import { randomUUID } from "node:crypto";
import { chmodSync, lstatSync, renameSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { readPrivateFixtureSecret } from "./identity-machine-fixture.mjs";

export async function prepareLocalOnboardingState(root, fetcher = fetch) {
  const directory = path.join(root, "dev/zitadel/secrets");
  const file = path.join(directory, "identity-fixture.json");
  const raw = readPrivateFixtureSecret(file);
  const patFile = path.join(directory, "helivanta-seed.pat");
  const patInfo = lstatSync(patFile);
  if (!patInfo.isFile() || patInfo.isSymbolicLink() || patInfo.uid !== process.getuid())
    throw new Error("local native credential ownership mismatch");
  chmodSync(patFile, 0o600);
  const pat = readPrivateFixtureSecret(patFile);
  if (!raw || !pat) throw new Error("local onboarding identity state unavailable");
  const manifest = JSON.parse(raw);
  if (!/^[A-Za-z0-9_-]{1,200}$/.test(manifest.adminOrgId ?? ""))
    throw new Error("local platform identity is invalid");
  const response = await fetcher(
    `http://auth.tesserix.localhost:20080/admin/v1/orgs/${manifest.adminOrgId}`,
    {
      headers: { Authorization: `Bearer ${pat}` },
      redirect: "error",
      signal: AbortSignal.timeout(10000),
    },
  );
  if (!response.ok) throw new Error("local native platform proof unavailable");
  const text = await response.text();
  if (text.length > 8192) throw new Error("local native platform proof oversized");
  const { org } = JSON.parse(text);
  if (
    org?.id !== manifest.adminOrgId ||
    org?.state !== "ORG_STATE_ACTIVE" ||
    typeof org?.name !== "string" ||
    !org.name.trim() ||
    org.name.length > 200
  )
    throw new Error("local native platform proof mismatch");
  const temporary = `${file}.pending-${randomUUID()}`;
  try {
    writeFileSync(temporary, JSON.stringify({ ...manifest, adminOrgName: org.name }), {
      mode: 0o600,
    });
    renameSync(temporary, file);
  } finally {
    rmSync(temporary, { force: true });
  }
}
