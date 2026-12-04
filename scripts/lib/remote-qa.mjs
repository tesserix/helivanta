import http from "node:http";
import https from "node:https";
import { createConnection } from "node:net";

export const owners = [
  "platform",
  "medicore",
  "pharmacy",
  "lab",
  "workforce",
  "supply",
  "emergency",
  "mediconnect",
];
const sessionCommands = new Set([
  "/v1/auth/accounts",
  "/v1/auth/accounts/verify",
  "/v1/auth/login",
  "/v1/auth/login/password",
  "/v1/auth/login/account",
  "/v1/auth/login/resume",
  "/v1/auth/login/factor",
  "/v1/auth/renew",
  "/v1/auth/session/activity",
  "/v1/iam/me/sign-out",
  "/v1/iam/me/tenant",
]);

export function loopbackOrigin(raw) {
  const url = new URL(raw);
  if (
    !["http:", "https:"].includes(url.protocol) ||
    !["localhost", "127.0.0.1", "[::1]"].includes(url.hostname) ||
    url.username ||
    url.password ||
    url.search ||
    url.hash ||
    url.pathname !== "/"
  ) {
    throw new Error("Expected a localhost origin without credentials, path or query");
  }
  return url.origin;
}

export function qaConfig(env) {
  for (const key of ["QA_KUBE_CONTEXT", "QA_ZITADEL_CLIENT_ID", "QA_TLS_CERT", "QA_TLS_KEY"]) {
    if (!env[key]) throw new Error(`${key} is required (see docs/development/remote-qa.md)`);
  }
  const mode = env.QA_MODE || "ui";
  const access = env.QA_ACCESS || "readonly";
  if (!["ui", "hybrid", "full"].includes(mode))
    throw new Error("QA_MODE must be ui, hybrid or full");
  if (!["readonly", "write"].includes(access))
    throw new Error("QA_ACCESS must be readonly or write");
  const tenant = env.QA_TENANT_ID;
  if (
    access === "write" &&
    mode !== "full" &&
    !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(tenant || "")
  )
    throw new Error(
      "Remote write mode requires an explicit QA_TENANT_ID UUID; never use a customer tenant",
    );
  const origin = loopbackOrigin(env.QA_ORIGIN || "https://localhost:14301");
  if (!origin.startsWith("https://"))
    throw new Error("QA_ORIGIN requires HTTPS for Secure cookies");
  const upstreams = Object.fromEntries(owners.map((owner) => [owner, "http://127.0.0.1:14311"]));
  if (mode === "hybrid") {
    const local = JSON.parse(env.QA_LOCAL_OWNERS || "{}");
    if (!local || Array.isArray(local) || typeof local !== "object" || !Object.keys(local).length)
      throw new Error("QA_LOCAL_OWNERS must map selected owners to local Global API origins");
    for (const [owner, target] of Object.entries(local)) {
      if (!owners.includes(owner)) throw new Error(`Unknown QA_LOCAL_OWNERS owner: ${owner}`);
      upstreams[owner] = loopbackOrigin(target);
    }
  }
  if (mode === "full") {
    if (access !== "write")
      throw new Error(
        "Full local API startup writes during reconciliation; use QA_ACCESS=write with isolated GKE QA dependencies",
      );
    for (const owner of owners) upstreams[owner] = "http://127.0.0.1:14321";
  }
  return {
    mode,
    access,
    tenant,
    origin,
    upstreams,
    context: env.QA_KUBE_CONTEXT,
    clientId: env.QA_ZITADEL_CLIENT_ID,
    issuer: "https://auth.tesserix.app",
    remoteOrigin: "https://helivanta.app",
    cert: env.QA_TLS_CERT,
    key: env.QA_TLS_KEY,
  };
}

export function requestAllowed(access, method, path) {
  if (
    !path.startsWith("/v1/") ||
    path.includes("%") ||
    path.includes("\\") ||
    path.includes("\0") ||
    path.split("/").some((part) => part === "." || part === "..")
  )
    return false;
  if (["GET", "HEAD", "OPTIONS"].includes(method)) return true;
  if (!["POST", "PUT", "PATCH", "DELETE"].includes(method)) return false;
  return access === "write" || (method === "POST" && sessionCommands.has(path));
}

export function fail(res, status, error, message) {
  res.writeHead(status, { "Content-Type": "application/json", "Cache-Control": "no-store" });
  res.end(JSON.stringify({ error, message }));
}

// No retries: an interrupted command may already have committed upstream.
export function proxy(
  req,
  res,
  target,
  { path = req.url, remoteOrigin, origin, publicOrigin, body, auth } = {},
) {
  const headers = {};
  for (const key of [
    "authorization",
    "cookie",
    "content-type",
    "content-length",
    "accept",
    "accept-language",
    "if-match",
    "if-none-match",
    "idempotency-key",
    "x-helivanta-expected-tenant",
    "x-helivanta-expected-subject",
    "range",
    "if-range",
    "origin",
    "sec-fetch-site",
    "rsc",
    "next-router-state-tree",
    "next-router-prefetch",
    "next-url",
    "next-action",
  ]) {
    if (req.headers[key] !== undefined) headers[key] = req.headers[key];
  }
  if (publicOrigin) {
    const publicURL = new URL(publicOrigin);
    headers.host = publicURL.host;
    headers["x-forwarded-host"] = publicURL.host;
    headers["x-forwarded-proto"] = publicURL.protocol.slice(0, -1);
  }
  if (remoteOrigin && headers.origin === origin) headers.origin = remoteOrigin;
  const url = new URL(target);
  const upstream = (url.protocol === "https:" ? https : http).request(
    {
      hostname: url.hostname,
      port: url.port || (url.protocol === "https:" ? 443 : 80),
      protocol: url.protocol,
      method: req.method,
      path,
      headers,
      timeout: 30000,
    },
    (response) => {
      const responseHeaders = { ...response.headers, "cache-control": "no-store" };
      delete responseHeaders["connection"];
      delete responseHeaders["transfer-encoding"];
      if (auth && responseHeaders.location)
        responseHeaders.location = localAuthLocation(
          responseHeaders.location,
          auth,
          path.split("?")[0],
        );
      if (
        auth &&
        path.startsWith("/v1/auth/login/") &&
        responseHeaders["content-type"]?.includes("application/json")
      ) {
        const chunks = [];
        let size = 0;
        response.on("data", (chunk) => {
          size += chunk.length;
          if (size > 65536) response.destroy(new Error("auth response exceeds bound"));
          else chunks.push(chunk);
        });
        response.on("error", () => {
          if (!res.headersSent)
            fail(
              res,
              502,
              "qa_auth_response_invalid",
              "Authentication response unavailable; restart sign-in.",
            );
        });
        response.on("end", () => {
          try {
            if (size > 65536 || responseHeaders["content-encoding"])
              throw new Error("invalid auth response");
            const result = JSON.parse(Buffer.concat(chunks));
            if (typeof result.callback_url === "string") {
              const callback = new URL(result.callback_url);
              if (
                callback.origin === auth.remoteOrigin &&
                callback.pathname === "/api/v1/auth/oidc/callback"
              )
                result.callback_url = `${auth.origin}${callback.pathname}${callback.search}`;
            }
            const payload = JSON.stringify(result);
            delete responseHeaders["etag"];
            responseHeaders["content-length"] = Buffer.byteLength(payload);
            res.writeHead(response.statusCode, responseHeaders);
            res.end(payload);
          } catch {
            if (!res.headersSent)
              fail(
                res,
                502,
                "qa_auth_response_invalid",
                "Authentication response unavailable; restart sign-in.",
              );
          }
        });
        return;
      }
      res.writeHead(response.statusCode, responseHeaders);
      response.on("error", () => res.destroy());
      response.pipe(res);
    },
  );
  upstream.on("timeout", () => upstream.destroy(new Error("upstream timeout")));
  upstream.on("error", () => {
    if (!res.headersSent)
      fail(
        res,
        502,
        "qa_upstream_unavailable",
        "Upstream unavailable; reconcile a submitted command before retrying.",
      );
    else res.destroy();
  });
  req.on("aborted", () => upstream.destroy());
  res.on("close", () => {
    if (!res.writableEnded) upstream.destroy();
  });
  if (body) upstream.end(body);
  else req.pipe(upstream);
}

export function createApiGuard(cfg) {
  return async (req, res) => {
    const path = req.url.split("?")[0];
    if (!requestAllowed(cfg.access, req.method, path))
      return fail(
        res,
        403,
        "qa_readonly",
        "This command is disabled by the local QA request policy.",
      );
    if (
      (req.headers.origin && req.headers.origin !== cfg.origin) ||
      ["cross-site", "same-site"].includes(req.headers["sec-fetch-site"])
    )
      return fail(res, 403, "forbidden", "Local QA requires same-origin requests.");
    let body;
    if (cfg.access === "write" && cfg.tenant && !["GET", "HEAD", "OPTIONS"].includes(req.method)) {
      if (path === "/v1/iam/me/tenant") {
        const chunks = [];
        let size = 0;
        try {
          for await (const chunk of req) {
            size += chunk.length;
            if (size > 65536)
              return fail(res, 413, "too_large", "QA tenant switch body exceeds 64 KiB");
            chunks.push(chunk);
          }
          body = Buffer.concat(chunks);
          if (JSON.parse(body).tenant_id !== cfg.tenant)
            return fail(
              res,
              403,
              "qa_tenant_required",
              "Only the configured QA tenant can be selected in write mode.",
            );
        } catch {
          return fail(res, 400, "invalid_request", "Invalid QA tenant switch body");
        }
      } else if (!path.startsWith("/v1/auth/") && !sessionCommands.has(path)) {
        const cookies = (req.headers.cookie || "")
          .split(";")
          .map((part) => part.trim())
          .filter((part) => part.startsWith("helivanta_session="));
        const bearer = req.headers.authorization?.startsWith("Bearer ")
          ? req.headers.authorization.slice(7)
          : undefined;
        const token =
          bearer || (cookies.length === 1 ? cookies[0].slice("helivanta_session=".length) : "");
        try {
          // Additional deny-only filter, never an authentication decision: the
          // owner API must still verify the token's signature and permissions.
          if (JSON.parse(Buffer.from(token.split(".")[1], "base64url")).tenant_id !== cfg.tenant)
            throw new Error("wrong tenant");
        } catch {
          return fail(
            res,
            403,
            "qa_tenant_required",
            "Business writes require a session for the configured QA tenant.",
          );
        }
      }
    }
    proxy(req, res, cfg.upstream, { ...cfg, body, auth: cfg });
  };
}

function localAuthLocation(location, cfg, path) {
  if (!path.startsWith("/v1/auth/")) return location;
  const target = new URL(location, cfg.remoteOrigin);
  if (
    path === "/v1/auth/oidc/start" &&
    target.origin === cfg.issuer &&
    target.pathname === "/oauth/v2/authorize"
  )
    return `${cfg.origin}/__qa/authorize${target.search}`;
  if (target.origin === cfg.remoteOrigin)
    return `${cfg.origin}${target.pathname}${target.search}${target.hash}`;
  return location;
}

export function createAuthorizationHandoff(cfg) {
  return async (req, res) => {
    if (req.method !== "GET") return fail(res, 405, "method_not_allowed", "GET required");
    const params = new URL(req.url, cfg.origin).searchParams;
    const unique = [
      "client_id",
      "redirect_uri",
      "response_type",
      "code_challenge_method",
      "code_challenge",
      "state",
      "nonce",
    ];
    let callback;
    try {
      callback = new URL(params.get("redirect_uri"));
    } catch {
      /* refused below */
    }
    if (
      unique.some((key) => params.getAll(key).length > 1) ||
      params.get("client_id") !== cfg.clientId ||
      params.get("response_type") !== "code" ||
      params.get("code_challenge_method") !== "S256" ||
      !/^[A-Za-z0-9_-]{43}$/.test(params.get("code_challenge") || "") ||
      !params.get("state") ||
      (params.has("nonce") && !params.get("nonce"))
    )
      return fail(res, 400, "invalid_request", "Restart sign-in from the local login page.");
    // Browser-owned OIDC was removed from main. Never finish a stale request at
    // its deleted callback; start a fresh server-owned, sealed-cookie handshake.
    if (
      callback?.origin === cfg.origin &&
      callback.pathname === "/api/auth/callback" &&
      !callback.search &&
      !callback.hash
    ) {
      res.writeHead(303, { Location: `${cfg.origin}/login?again=1`, "Cache-Control": "no-store" });
      res.end();
      return;
    }
    if (
      !callback ||
      ![cfg.origin, cfg.remoteOrigin].includes(callback.origin) ||
      callback.pathname !== "/api/v1/auth/oidc/callback" ||
      callback.search ||
      callback.hash ||
      callback.username ||
      callback.password
    )
      return fail(res, 400, "invalid_request", "Restart sign-in from the local login page.");
    try {
      const upstream = await fetch(`${cfg.issuer}/oauth/v2/authorize?${params}`, {
        redirect: "manual",
        signal: AbortSignal.timeout(15000),
      });
      const location = upstream.headers.get("location");
      const target = location && new URL(location, cfg.issuer);
      if (!target || target.origin !== cfg.remoteOrigin || target.pathname !== "/login")
        return fail(
          res,
          502,
          "qa_authorization_unavailable",
          "Zitadel did not return the registered Helivanta login UI",
        );
      res.writeHead(302, {
        Location: `${cfg.origin}/login${target.search}`,
        "Cache-Control": "no-store",
      });
      res.end();
    } catch {
      fail(res, 502, "qa_authorization_unavailable", "Zitadel authorization unavailable");
    }
  };
}

export function oidcUpdate(config, origin) {
  loopbackOrigin(origin);
  // GET-only identifiers are not accepted by UpdateOIDCAppRequest.
  const update = { ...config };
  for (const field of ["clientId", "clientSecret", "complianceProblems", "isNoneCompliant"])
    delete update[field];
  return {
    ...update,
    redirectUris: [
      ...new Set([...(config.redirectUris || []), `${origin}/api/v1/auth/oidc/callback`]),
    ],
    postLogoutRedirectUris: [
      ...new Set([...(config.postLogoutRedirectUris || []), `${origin}/login`]),
    ],
  };
}

export function qaDependencyScope(api) {
  const scope = api.QA_SCOPE;
  if (!/^qa_[a-z0-9_]{3,40}$/.test(scope || ""))
    throw new Error("api.env QA_SCOPE must be qa_<unique_name>");
  for (const [key, role] of [
    ["ADMIN_DATABASE_URL", "owner"],
    ["APP_DATABASE_URL", "app"],
    ["SYSTEM_DATABASE_URL", "system"],
  ]) {
    const url = new URL(api[key] || "invalid:");
    if (
      !["postgres:", "postgresql:"].includes(url.protocol) ||
      url.hostname !== "bridge" ||
      url.port !== "15432" ||
      url.pathname !== `/${scope}` ||
      url.username !== `${scope}_${role}` ||
      url.hash ||
      [...url.searchParams.keys()].some(
        (key) => !["sslmode", "connect_timeout", "application_name"].includes(key),
      )
    )
      throw new Error(
        `${key} must target the isolated QA database and QA-specific role through bridge`,
      );
  }
  const nats = new URL(api.NATS_URL || "invalid:");
  if (
    nats.protocol !== "nats:" ||
    nats.hostname !== "bridge" ||
    nats.port !== "14222" ||
    nats.search ||
    nats.hash ||
    nats.username !== scope ||
    !nats.password
  )
    throw new Error(
      "NATS_URL requires credentials for the isolated QA NATS account (not the production account)",
    );
  if (api.OPENFGA_STORE !== scope || api.OPENFGA_URL !== "http://bridge:18090")
    throw new Error("OpenFGA must use the QA store through bridge");
  const valkey = new URL(api.VALKEY_URL || "invalid:");
  if (
    valkey.protocol !== "redis:" ||
    valkey.hostname !== "bridge" ||
    valkey.port !== "16379" ||
    valkey.search ||
    valkey.hash ||
    valkey.username !== scope ||
    !valkey.password ||
    !/^\/(?:[1-9]|1[0-5])$/.test(valkey.pathname)
  )
    throw new Error(
      "VALKEY_URL requires a QA ACL user and reserved nonzero database through bridge",
    );
  for (const key of ["SESSION_SIGNING_KEY", "ZITADEL_LOGIN_CLIENT_TOKEN"])
    if (!api[key])
      throw new Error(
        `${key} must be provisioned in api.env; production private keys are not copied`,
      );
  return scope;
}

export function passwordOnlyQAPolicy(org, expectedOrgID, current, origin) {
  if (org.name !== "Helivanta Local QA" || !expectedOrgID || org.id !== expectedOrgID) {
    throw new Error("Password-only login is restricted to the dedicated QA organization");
  }
  loopbackOrigin(origin);
  const fields = [
    "allowUsernamePassword",
    "allowRegister",
    "allowExternalIdp",
    "forceMfa",
    "passwordlessType",
    "hidePasswordReset",
    "ignoreUnknownUsernames",
    "defaultRedirectUri",
    "passwordCheckLifetime",
    "externalLoginCheckLifetime",
    "mfaInitSkipLifetime",
    "secondFactorCheckLifetime",
    "multiFactorCheckLifetime",
    "allowDomainDiscovery",
    "disableLoginWithEmail",
    "disableLoginWithPhone",
    "forceMfaLocalOnly",
  ];
  const policy = Object.fromEntries(
    fields.filter((key) => current[key] !== undefined).map((key) => [key, current[key]]),
  );
  return {
    ...policy,
    allowUsernamePassword: true,
    forceMfa: false,
    forceMfaLocalOnly: false,
    mfaInitSkipLifetime: "0s",
    defaultRedirectUri: `${origin}/login`,
  };
}

export function createHmrUpgrade({ origin, port }) {
  return (req, client, head) => {
    const path = req.url.split("?")[0];
    if (
      !["/_next/hmr", "/_next/webpack-hmr", "/_next/turbopack-hmr"].includes(path) ||
      req.headers.origin !== origin ||
      req.headers.upgrade?.toLowerCase() !== "websocket"
    ) {
      client.end("HTTP/1.1 403 Forbidden\r\nConnection: close\r\nContent-Length: 0\r\n\r\n");
      return;
    }
    const upstream = createConnection({ host: "127.0.0.1", port });
    upstream.on("connect", () => {
      const headers = {
        host: new URL(origin).host,
        origin,
        connection: "Upgrade",
        upgrade: "websocket",
      };
      for (const key of [
        "sec-websocket-key",
        "sec-websocket-version",
        "sec-websocket-extensions",
        "sec-websocket-protocol",
      ])
        if (req.headers[key]) headers[key] = req.headers[key];
      upstream.write(
        `GET ${req.url} HTTP/1.1\r\n${Object.entries(headers)
          .map(([key, value]) => `${key}: ${value}`)
          .join("\r\n")}\r\n\r\n`,
      );
      if (head.length) upstream.write(head);
      client.pipe(upstream).pipe(client);
    });
    upstream.on("error", () => client.destroy());
    client.on("error", () => upstream.destroy());
    upstream.on("close", () => client.destroy());
    client.on("close", () => upstream.destroy());
  };
}
