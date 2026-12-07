import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { localMasterKey } from "./lib/local-master-key.mjs";

const root = path.resolve(import.meta.dirname, "..");

function configuration(e2e = false) {
  const directory = mkdtempSync(path.join(tmpdir(), "helivanta-compose-test-"));
  const file = path.join(directory, "runtime.env");
  const integrations = path.join(directory, "integrations.env");
  writeFileSync(
    integrations,
    "OPENBAO_ADDR=http://127.0.0.1:18894\nTEMPORAL_ADDRESS=127.0.0.1:18912\n",
    { mode: 0o600 },
  );
  writeFileSync(
    file,
    "ZITADEL_LOGIN_CLIENT_TOKEN=synthetic-local-test\nZITADEL_CLIENT_ID=local-test\n",
    { mode: 0o600 },
  );
  try {
    return JSON.parse(
      execFileSync(
        "docker",
        [
          "compose",
          "-f",
          "docker-compose.dev.yml",
          "-f",
          "compose.local.yml",
          ...(e2e ? ["-f", "compose.local-e2e.yml"] : []),
          "config",
          "--format",
          "json",
        ],
        {
          cwd: root,
          env: {
            ...process.env,
            HELIVANTA_DEV_ZITADEL_MASTERKEY: localMasterKey(root, process.env),
            COMPOSE_PROFILES: e2e ? "e2e" : "",
            LOCAL_RUNTIME_ENV_FILE: file,
            LOCAL_RUNTIME_UID: "1000",
            HELIVANTA_LOCAL_SOURCE_REVISION: "a".repeat(40),
            LOCAL_RUNTIME_GID: "1000",
            LOCAL_PAYMENT_ENV_FILE: integrations,
            LOCAL_EVIDENCE_ENV_FILE: integrations,
            LOCAL_IDLE_ENV_FILE: file,
            LOCAL_RENEWAL_ENV_FILE: file,
            LOCAL_OPENBAO_TOKEN_FILE: file,
          },
          encoding: "utf8",
          stdio: ["ignore", "pipe", "pipe"],
        },
      ),
    );
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
}

test("local Compose runs the production API, gateway and standalone shell artifacts", () => {
  const { services } = configuration();
  const keyIndex = services.zitadel.command.indexOf("--masterkey") + 1;
  assert.ok(
    keyIndex > 0 && services.zitadel.command[keyIndex] === localMasterKey(root, process.env),
  );
  assert.equal(services.api.build.dockerfile, "Dockerfile.api");
  assert.equal(services.api.build.args.COMMIT, "a".repeat(40));
  for (const service of ["api", "shell", "identity-owner"])
    assert.equal(
      services[service].build.labels["app.helivanta.local.source-revision"],
      "a".repeat(40),
    );
  assert.equal(services.shell.build.dockerfile, "Dockerfile.shell");
  assert.equal(services.shell.build.args.NODE_OPTIONS, "--max-old-space-size=4096");
  assert.deepEqual(services["global-api"].entrypoint, ["/app/global-api"]);
  assert.equal(services["global-api"].environment.GLOBAL_API_UPSTREAM_URL, "http://127.0.0.1:8080");
  assert.equal(services["global-api"].network_mode, "service:app-network");
  assert.equal(services.api.depends_on["identity-owner"].condition, "service_healthy");
  assert.equal(services["global-api"].depends_on.api.condition, "service_started");
  assert.ok(services.ingress.healthcheck.test.includes("http://global-api:8081/readyz"));
  assert.equal(services["identity-owner"].depends_on.api, undefined);
  assert.equal(services.shell.environment.API_URL, "http://global-api:8081");
  assert.equal(services.ingress.depends_on.shell.condition, "service_healthy");
});

test("local Compose pins data, identity and browser configuration to local owners", () => {
  const { services } = configuration();
  assert.equal(new URL(services.api.environment.APP_DATABASE_URL).hostname, "postgres");
  assert.equal(new URL(services.api.environment.SYSTEM_DATABASE_URL).hostname, "postgres");
  assert.equal(new URL(services.api.environment.VALKEY_URL).hostname, "redis");
  assert.equal(services.api.environment.ZITADEL_ISSUER_URL, "http://auth.tesserix.localhost:20080");
  assert.equal(services.api.environment.HELIVANTA_WEB_ORIGIN, "http://helivanta.localhost:4301");
  assert.equal(services.api.environment.WEBAUTHN_RP_ID, "helivanta.localhost");
  assert.equal(services.api.environment.HELIVANTA_IDENTITY_FIXTURE, "true");
  assert.ok(
    services["identity-origin"].networks.default.aliases.includes("auth.tesserix.localhost"),
  );
  assert.equal(services.api.depends_on["identity-origin"].condition, "service_healthy");
  assert.ok(
    services["identity-origin"].healthcheck.test.includes("http://zitadel:8080/debug/ready"),
  );
  assert.equal(services["identity-owner"].network_mode, "service:app-network");
  assert.equal(services["identity-owner"].depends_on["app-network"].condition, "service_started");
});

test("local Compose never exposes business APIs or infrastructure off loopback", () => {
  const { services } = configuration();
  for (const name of [
    "app-network",
    "api",
    "global-api",
    "shell",
    "identity-owner",
    "identity-origin",
  ])
    assert.equal(services[name].ports, undefined, name);
  for (const name of ["nats", "redis", "openfga", "zitadel-db"])
    assert.equal(services[name].ports, undefined, name);
  for (const name of ["postgres", "zitadel-proxy", "ingress"])
    for (const port of services[name].ports) assert.equal(port.host_ip, "127.0.0.1", name);
  assert.equal(services.postgres.ports[0].published, "25432");
  assert.equal(services.api.user, "1000:1000");
  assert.equal(services.api.privileged, undefined);
  assert.equal(services.api.read_only, true);
});

test("browser fixture APIs keep short session settings out of the main application", () => {
  const { services } = configuration(true);
  assert.equal(services["api-idle"].environment.IDLE_TIMEOUT, "20s");
  assert.equal(services["api-renewal"].environment.SESSION_TTL, "3m");
  assert.equal(services.api.environment.IDLE_TIMEOUT, undefined);
  assert.equal(services.api.environment.SESSION_TTL, undefined);
  assert.equal(services["api-idle"].network_mode, "service:app-network");
  assert.equal(
    services["global-idle"].environment.GLOBAL_API_UPSTREAM_URL,
    "http://127.0.0.1:8099",
  );
  assert.equal(services["shell-renewal"].environment.API_URL, "http://global-renewal:8198");
  assert.equal(services.api.environment.OPENBAO_TOKEN_PATH, "/provider-token");
  assert.equal(services["identity-owner"].environment.HELIVANTA_E2E, "1");
  for (const name of ["api-idle", "api-renewal"]) {
    for (const key of ["OPENBAO_ADDR", "TEMPORAL_ADDRESS", "OPENBAO_TOKEN_PATH", "HELIVANTA_E2E"])
      assert.equal(
        services[name].environment[key],
        services.api.environment[key],
        `${name} ${key}`,
      );
    assert.ok(
      services[name].volumes.some(
        (volume) => volume.target === "/provider-token" && volume.read_only,
      ),
    );
  }
  assert.deepEqual(services["e2e-ingress"].ports.map((port) => port.published).sort(), [
    "14398",
    "14399",
  ]);
});

test("local signup runs its real provisioner and keeps workload credentials separate", () => {
  const { services } = configuration();
  assert.equal(services.api.environment.HELIVANTA_LOCAL_ONBOARDING, "true");
  assert.equal(services.api.environment.HOSPITAL_PROVISIONING_ENABLED, "true");
  assert.equal(services.api.environment.KUBERNETES_SERVICE_HOST, "local-kube-api");
  assert.equal(services.api.depends_on["identity-provisioner"].condition, "service_healthy");
  assert.equal(services["local-kube-api"].ports, undefined);
  assert.equal(services["local-kube-api"].privileged, undefined);
  assert.equal(services["identity-provisioner"].ports, undefined);
  for (const service of ["identity-provisioner", "local-kube-api"])
    assert.equal(
      services[service].build.labels["app.helivanta.local.source-revision"],
      "a".repeat(40),
    );
  assert.equal(services["identity-provisioner"].network_mode, "service:app-network");
  const nativeCredential = services["identity-provisioner"].volumes.find(
    (volume) => volume.target === "/secrets/helivanta-seed.pat",
  );
  assert.ok(nativeCredential.source.endsWith("/dev/zitadel/secrets/native-staff-setup.pat"));
  assert.equal(nativeCredential.read_only, true);
  assert.equal(services["identity-provisioner"].read_only, true);
  assert.deepEqual(services["identity-provisioner"].tmpfs, [
    "/tmp:rw,nosuid,noexec,size=16m,mode=1777",
  ]);
  const ownerCredential = services["identity-owner"].volumes.find(
    (volume) => volume.target === "/secrets/helivanta-seed.pat",
  );
  assert.equal(ownerCredential.source, nativeCredential.source);
  assert.equal(ownerCredential.read_only, true);
  assert.equal(services.mailpit.ports[0].host_ip, "127.0.0.1");
  assert.equal(services.mailpit.ports[0].published, "4304");
  assert.ok(
    services.api.volumes.every(
      (volume) => volume.target !== "/secrets" && volume.target !== "/local",
    ),
  );
  assert.ok(
    services.api.volumes.some((volume) => volume.target === "/var/run/customer-onboarding"),
  );
  assert.ok(services["identity-owner"].volumes.every((volume) => volume.target !== "/local"));
});
