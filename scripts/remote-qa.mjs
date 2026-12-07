#!/usr/bin/env node
import { spawn, execFileSync } from "node:child_process";
import { createServer as httpServer, request } from "node:http";
import { createServer as httpsServer } from "node:https";
import { createConnection, createServer as netServer } from "node:net";
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync } from "node:fs";
import { resolve } from "node:path";
import { once } from "node:events";
import { parseEnv } from "node:util";
import {
  qaConfig,
  qaDependencyScope,
  createApiGuard,
  createHmrUpgrade,
  createAuthorizationHandoff,
  proxy,
  fail,
} from "./lib/remote-qa.mjs";

import { verifyUiAssets } from "./lib/ui-assets.mjs";

const root = resolve(import.meta.dirname, "..");
const state = resolve(root, ".local-qa");
const envFile = resolve(root, process.env.QA_ENV_FILE || ".env.qa");
const env = {
  ...(existsSync(envFile) ? parseEnv(readFileSync(envFile, "utf8")) : {}),
  ...process.env,
};
const children = [];
const servers = [];
const artifacts = [];
let composeCleanup;
let stopped = false;

function child(command, args, extra = {}, cwd = root) {
  const proc = spawn(command, args, {
    cwd,
    env: { ...env, ...extra },
    stdio: "inherit",
    detached: true,
  });
  proc.qaProcessGroup = true;
  children.push(proc);
  proc.on("error", () => stop(1, `Unable to start ${command}`));
  proc.on("exit", (code, signal) => {
    if (!stopped) stop(1, `${command} exited (${signal || code})`);
  });
  return proc;
}

function stop(code, message) {
  if (stopped) return;
  stopped = true;
  if (message) console.error(message);
  for (const server of servers) server.close();
  const terminate = (proc, signal) => {
    try {
      if (proc.qaProcessGroup) process.kill(-proc.pid, signal);
      else proc.kill(signal);
    } catch (error) {
      if (error.code !== "ESRCH") console.error("Unable to stop a QA child process");
    }
  };
  for (const proc of children) terminate(proc, "SIGTERM");
  for (const file of artifacts) rmSync(file, { force: true, recursive: true });
  if (composeCleanup) {
    const cleanup = spawn(
      composeCleanup.command,
      [...composeCleanup.args, "down", "--timeout", "5"],
      {
        cwd: root,
        env: { ...env, QA_ZITADEL_CLIENT_ID: env.QA_ZITADEL_CLIENT_ID },
        stdio: "inherit",
      },
    );
    cleanup.on("error", () =>
      console.error(
        "Compose cleanup failed; run docker-compose -p helivanta-local-qa -f compose.remote-qa.yml down",
      ),
    );
  }
  process.exitCode = code;
  // Give Go, Next and kubectl a bounded chance to stop; then terminate stragglers.
  setTimeout(() => {
    for (const proc of children) terminate(proc, "SIGKILL");
    process.exit(code);
  }, 3000).unref();
}
process.on("SIGINT", () => stop(0));
process.on("SIGTERM", () => stop(0));

async function listen(server, address) {
  servers.push(server);
  server.listen(address);
  await once(server, "listening");
}

async function ready(port, path = "/healthz", proc) {
  for (let attempt = 0; attempt < 120; attempt++) {
    if (stopped || (proc && proc.exitCode !== null))
      throw new Error(`Process stopped before port ${port} was ready`);
    const ok = await new Promise((done) => {
      const req = request({ hostname: "127.0.0.1", port, path, timeout: 1000 }, (res) => {
        res.resume();
        done(res.statusCode < 500);
      });
      req.on("timeout", () => req.destroy());
      req.on("error", () => done(false));
      req.end();
    });
    if (ok) return;
    await new Promise((done) => setTimeout(done, 500));
  }
  throw new Error(`Timed out waiting for localhost:${port}`);
}

async function tcpReady(port, proc) {
  for (let attempt = 0; attempt < 60; attempt++) {
    if (stopped || proc.exitCode !== null)
      throw new Error(`Tunnel stopped before port ${port} was ready`);
    const ok = await new Promise((done) => {
      const socket = createConnection({ host: "127.0.0.1", port });
      socket.setTimeout(500);
      socket.on("connect", () => {
        socket.destroy();
        done(true);
      });
      socket.on("timeout", () => {
        socket.destroy();
        done(false);
      });
      socket.on("error", () => done(false));
    });
    if (ok) return;
    await new Promise((done) => setTimeout(done, 250));
  }
  throw new Error(`Tunnel unavailable on port ${port}`);
}

async function forward(cfg, namespace, service, local, remote) {
  const proc = child("kubectl", [
    "--context",
    cfg.context,
    "--namespace",
    namespace,
    "port-forward",
    "--address=127.0.0.1",
    `service/${service}`,
    `${local}:${remote}`,
  ]);
  await tcpReady(local, proc);
}

async function runBuild(command, args, extra = {}, cwd = root) {
  await new Promise((done, reject) => {
    const build = spawn(command, args, {
      cwd,
      env: { ...env, ...extra },
      stdio: "inherit",
      detached: true,
    });
    build.qaProcessGroup = true;
    children.push(build);
    build.on("error", reject);
    build.on("exit", (code) =>
      code === 0 ? done() : reject(new Error(`${command} build failed`)),
    );
  });
}

function fullEnvironment() {
  const path = resolve(state, "api.env");
  if (!existsSync(path))
    throw new Error(
      "Full mode needs .local-qa/api.env; see the QA dependency provisioning checklist",
    );
  return qaDependencyScope(parseEnv(readFileSync(path, "utf8")));
}

async function run() {
  const cfg = qaConfig(env);
  const runtime = env.QA_RUNTIME || "host";
  if (!["host", "compose"].includes(runtime)) throw new Error("QA_RUNTIME must be host or compose");
  if (cfg.mode === "full" && runtime !== "compose")
    throw new Error("Full mode requires QA_RUNTIME=compose");
  if (cfg.mode === "full") fullEnvironment();
  if (cfg.mode === "hybrid" && cfg.upstreams.platform !== "http://127.0.0.1:14311")
    throw new Error(
      "Hybrid platform/session issuance must remain remote; independently signed local sessions cannot authenticate to remote products",
    );
  // Parse TLS before starting any processes or tunnels.
  const tls = {
    cert: readFileSync(resolve(root, cfg.cert)),
    key: readFileSync(resolve(root, cfg.key)),
  };
  if (process.argv.includes("--check")) {
    console.log(
      JSON.stringify(
        {
          mode: cfg.mode,
          access: cfg.access,
          runtime,
          origin: cfg.origin,
          context: cfg.context,
          namespace: "helivanta",
          upstreams: cfg.upstreams,
        },
        null,
        2,
      ),
    );
    return;
  }
  for (const port of [
    new URL(cfg.origin).port,
    14302,
    14303,
    14311,
    14312,
    ...(cfg.mode === "full" ? [14321, 15432, 14222, 18090, 16379] : []),
  ]) {
    const probe = netServer();
    probe.listen({ host: "127.0.0.1", port: Number(port) });
    await once(probe, "listening");
    await new Promise((done) => probe.close(done));
  }
  mkdirSync(state, { recursive: true, mode: 0o700 });
  console.log(
    `Local QA: ${cfg.origin} | ${cfg.mode} | ${cfg.access} | context=${cfg.context} | namespace=helivanta`,
  );
  console.log(
    "Read-only permits login/session/audit effects. Write mode acts on real GKE data; use QA identities and QA tenants only.",
  );
  await forward(cfg, "helivanta", "helivanta-global-api", 14311, 8081);
  if (cfg.mode === "full") {
    for (const [, namespace, service, local, remote] of [
      ["postgres", "helivanta", "helivanta-postgres-rw", 15432, 5432],
      ["nats", "helivanta", "helivanta-nats", 14222, 4222],
      ["openfga", "helivanta", "helivanta-openfga", 18090, 8080],
      ["valkey", "global", "global-valkey-cache", 16379, 6379],
    ]) {
      await forward(cfg, namespace, service, local, remote);
    }
  }
  // The existing Global API remains the owner-routing authority in every mode.
  const gatewayBinary = resolve(state, "global-api");
  artifacts.push(gatewayBinary);
  await new Promise((done, reject) => {
    const build = spawn("go", ["build", "-o", gatewayBinary, "./cmd/global-api"], {
      cwd: resolve(root, "backend"),
      env,
      stdio: "inherit",
    });
    children.push(build);
    build.on("error", reject);
    build.on("exit", (code) =>
      code === 0 ? done() : reject(new Error("Local Global API build failed")),
    );
  });
  const gateway = child(gatewayBinary, [], {
    HELIVANTA_ENV: "dev",
    GLOBAL_API_UPSTREAMS: JSON.stringify(cfg.upstreams),
    GLOBAL_API_HOST: "127.0.0.1",
    GLOBAL_API_PORT: "14312",
    GLOBAL_API_TRANSPORT_SECURITY: "",
  });
  await ready(14312, "/healthz", gateway);
  await listen(
    httpServer(
      createApiGuard({
        ...cfg,
        upstream: "http://127.0.0.1:14312",
        remoteOrigin: cfg.mode === "full" ? cfg.origin : cfg.remoteOrigin,
      }),
    ),
    { host: "127.0.0.1", port: 14302 },
  );
  if (runtime === "compose") {
    const uiBuild = resolve(root, "apps/shell/.next-qa");
    const uiContext = resolve(state, "ui-build");
    artifacts.push(uiBuild, uiContext);
    await runBuild("pnpm", ["--filter", "@helivanta/shell", "build"], {
      HELIVANTA_LOCAL_QA: "true",
      NEXT_PUBLIC_ZITADEL_ISSUER_URL: cfg.issuer,
      API_URL: "http://bridge:14302",
    });
    rmSync(uiContext, { force: true, recursive: true });
    cpSync(uiBuild, uiContext, {
      recursive: true,
      filter: (source) => source !== resolve(uiBuild, "cache"),
    });
    if (cfg.mode === "full") {
      const arch = execFileSync("docker", ["info", "--format", "{{.Architecture}}"], {
        encoding: "utf8",
      }).trim();
      const goarch = { aarch64: "arm64", arm64: "arm64", x86_64: "amd64", amd64: "amd64" }[arch];
      if (!goarch) throw new Error("QA API image supports Docker arm64/amd64 only");
      const apiContext = resolve(state, "api-image");
      mkdirSync(apiContext, { recursive: true });
      artifacts.push(apiContext);
      await runBuild(
        "go",
        ["build", "-trimpath", "-o", resolve(apiContext, "api"), "./cmd/api"],
        { GOOS: "linux", GOARCH: goarch, CGO_ENABLED: "0" },
        resolve(root, "backend"),
      );
    }
    let command = "docker";
    let prefix = ["compose"];
    try {
      execFileSync("docker", ["compose", "version"], { stdio: "ignore" });
    } catch {
      command = "docker-compose";
      prefix = [];
    }
    const args = [...prefix, "--project-name", "helivanta-local-qa", "-f", "compose.remote-qa.yml"];
    composeCleanup = { command, args };
    if (cfg.mode === "full") args.push("--profile", "full");
    const composeEnv = {
      QA_ZITADEL_CLIENT_ID: cfg.clientId,
      QA_ORIGIN: cfg.origin,
      QA_ZITADEL_ORG_ID: env.QA_ZITADEL_ORG_ID || "",
    };
    await runBuild(command, [...args, "build"], composeEnv);
    child(command, [...args, "up", "--no-build", "--abort-on-container-exit"], composeEnv);
  } else {
    child(
      "pnpm",
      [
        "--filter",
        "@helivanta/shell",
        "exec",
        "next",
        "dev",
        "--hostname",
        "127.0.0.1",
        "--port",
        "14303",
      ],
      {
        HELIVANTA_LOCAL_QA: "true",
        API_URL: "http://127.0.0.1:14302",
        NEXT_PUBLIC_ZITADEL_ISSUER_URL: cfg.issuer,
      },
    );
  }
  await ready(14303, "/login");
  await verifyUiAssets("http://127.0.0.1:14303");
  const authorize = createAuthorizationHandoff(cfg);
  const makeEdgeServer = (handler) => {
    const server = httpsServer(tls, handler);
    if (runtime === "host")
      server.on("upgrade", createHmrUpgrade({ origin: cfg.origin, port: 14303 }));
    return server;
  };
  await listen(
    makeEdgeServer(async (req, res) => {
      if (req.headers.host !== new URL(cfg.origin).host)
        return fail(res, 403, "forbidden", "Unexpected local QA host");
      const path = req.url.split("?")[0];
      if (path === "/__qa/authorize") return authorize(req, res);
      if (path.startsWith("/api/v1/"))
        return proxy(req, res, "http://127.0.0.1:14302", { path: req.url.slice(4) });
      proxy(req, res, "http://127.0.0.1:14303", { publicOrigin: cfg.origin });
    }),
    { host: "127.0.0.1", port: Number(new URL(cfg.origin).port) || 443 },
  );
  console.log(`Ready: ${cfg.origin}/login`);
}

run().catch((error) => stop(1, error.message));
