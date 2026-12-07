import { spawn } from "node:child_process";
import { createConnection, createServer } from "node:net";

if (
  process.env.HELIVANTA_IDENTITY_FIXTURE !== "true" ||
  process.env.ZITADEL_ISSUER_URL !== "http://auth.tesserix.localhost:20080"
)
  throw new Error("local identity sidecar requires the isolated development issuer");

function forward(port, host, targetPort = port) {
  return createServer((client) => {
    const target = createConnection({ host, port: targetPort });
    target.on("error", () => client.destroy());
    client.on("error", () => target.destroy());
    target.on("close", () => client.destroy());
    client.on("close", () => target.destroy());
    client.pipe(target).pipe(client);
  }).listen(port, "127.0.0.1");
}
const bridge = forward(5432, "postgres");
if (process.env.HELIVANTA_E2E === "1") {
  for (const port of [18892, 18893, 18894, 18910, 18911, 18912, 18913])
    forward(port, "host.docker.internal");
}
bridge.once("listening", () => {
  const owner = spawn(
    "/identity-owner",
    [
      "-manifest",
      "/secrets/identity-fixture.json",
      "-pat-file",
      "/secrets/helivanta-seed.pat",
      "-dsn",
      "postgres://helivanta:helivanta@127.0.0.1:5432/onboarding_fixture?sslmode=disable",
      ...(process.env.HELIVANTA_LOCAL_ONBOARDING === "true" ? ["-customer-onboarding"] : []),
      "-staff-mfa-recovery",
      "-password-recovery-outbox",
      "/secrets/password-recovery-mailbox",
    ],
    { stdio: "inherit" },
  );
  for (const signal of ["SIGINT", "SIGTERM"]) process.once(signal, () => owner.kill(signal));
  owner.once("error", () => {
    console.error("Local identity owner could not start");
    process.exit(1);
  });
  owner.once("exit", (code) => process.exit(code ?? 1));
});
