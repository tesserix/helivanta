#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { parseEnv } from "node:util";
import { loopbackOrigin, oidcUpdate, passwordOnlyQAPolicy } from "./lib/remote-qa.mjs";

const root = resolve(import.meta.dirname, "..");
const envPath = resolve(root, process.env.QA_ENV_FILE || ".env.qa");
const env = {
  ...(existsSync(envPath) ? parseEnv(readFileSync(envPath, "utf8")) : {}),
  ...process.env,
};
const context = env.QA_KUBE_CONTEXT;
if (!context) throw new Error("Set QA_KUBE_CONTEXT explicitly; ambient kubeconfig is not used");
const origin = loopbackOrigin(env.QA_ORIGIN || "https://localhost:14301");
if (!origin.startsWith("https://")) throw new Error("HTTPS is required for real session cookies");
const issuer = "https://auth.tesserix.app";
const clientID = env.QA_ZITADEL_CLIENT_ID || "386782591925092979";
const orgName = env.QA_ZITADEL_ORG_NAME || "Helivanta Local QA";
if (process.argv.includes("--apply") && orgName !== "Helivanta Local QA") {
  throw new Error("Password-only setup is restricted to Helivanta Local QA");
}
const state = resolve(root, ".local-qa");
mkdirSync(state, { recursive: true, mode: 0o700 });

// Capture credentials in process memory only. Neither kubectl output nor the
// Authorization header is printed or persisted in the plan/backup.
function loadPat() {
  try {
    const secret = JSON.parse(
      execFileSync(
        "kubectl",
        ["--context", context, "-n", "zitadel", "get", "secret", "iam-admin-pat", "-o", "json"],
        { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] },
      ),
    );
    const values = Object.values(secret.data || {});
    if (values.length !== 1) throw new Error("Expected a single PAT key in zitadel/iam-admin-pat");
    return Buffer.from(values[0], "base64").toString("utf8").trim();
  } catch {
    throw new Error("Kubernetes credential discovery failed; command output suppressed");
  }
}
let pat;
try {
  pat = loadPat();
} catch (error) {
  console.error(error.message);
  process.exit(1);
}

async function api(path, body, method = "POST", org) {
  const response = await fetch(`${issuer}${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${pat}`,
      "Content-Type": "application/json",
      ...(org ? { "x-zitadel-orgid": org } : {}),
    },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    redirect: "error",
    signal: AbortSignal.timeout(20000),
  });
  if (!response.ok)
    throw new Error(
      `Zitadel ${method} ${path} failed (${response.status}); credentials and response body suppressed`,
    );
  return response.json();
}

try {
  const helivantaOrgs = await api("/admin/v1/orgs/_search", { query: { limit: 100 } });
  if (Number(helivantaOrgs.details?.totalResult || 0) > (helivantaOrgs.result || []).length)
    throw new Error(
      "Organization discovery exceeded 100 entries; select QA_ZITADEL_RESOURCE_OWNER explicitly",
    );
  let selected;
  for (const resourceOwner of env.QA_ZITADEL_RESOURCE_OWNER
    ? [env.QA_ZITADEL_RESOURCE_OWNER]
    : [undefined, ...(helivantaOrgs.result || []).map((org) => org.id)]) {
    const projects = await api(
      "/management/v1/projects/_search",
      { query: { limit: 100 } },
      "POST",
      resourceOwner,
    );
    for (const project of projects.result || []) {
      const apps = await api(
        `/management/v1/projects/${project.id}/apps/_search`,
        { query: { limit: 100 } },
        "POST",
        resourceOwner,
      );
      const app = (apps.result || []).find(
        (candidate) => candidate.oidcConfig?.clientId === clientID,
      );
      if (app) {
        if (selected && selected.app.id !== app.id) throw new Error("Ambiguous OIDC app selection");
        selected = { project, app, resourceOwner };
      }
    }
  }
  if (!selected)
    throw new Error(
      "Existing Helivanta OIDC client was not found in the PAT's organization; no changes made",
    );
  const { project, app, resourceOwner } = selected;
  const updated = oidcUpdate(app.oidcConfig, origin);
  const organizations = await api("/admin/v1/orgs/_search", {
    query: { limit: 100 },
    queries: [{ nameQuery: { name: orgName, method: "TEXT_QUERY_METHOD_EQUALS" } }],
  });
  const matches = (organizations.result || []).filter((org) => org.name === orgName);
  if (matches.length > 1)
    throw new Error("Multiple QA organizations matched; select a unique QA_ZITADEL_ORG_NAME");
  let org = matches[0];
  const observedPolicy = org
    ? await api("/management/v1/policies/login", undefined, "GET", org.id)
    : undefined;
  const plan = {
    issuer,
    clientID,
    projectID: project.id,
    appID: app.id,
    resourceOwner,
    orgName,
    existingOrgID: org?.id,
    origin,
    addedRedirect: `${origin}/api/v1/auth/oidc/callback`,
    addedLogoutRedirect: `${origin}/login`,
    redirectAlreadyPresent: app.oidcConfig.redirectUris?.includes(
      `${origin}/api/v1/auth/oidc/callback`,
    ),
    logoutAlreadyPresent: app.oidcConfig.postLogoutRedirectUris?.includes(`${origin}/login`),
    loginPolicy: observedPolicy?.policy
      ? {
          owner: observedPolicy.policy.details?.resourceOwner,
          isDefault: Boolean(observedPolicy.isDefault || observedPolicy.policy.isDefault),
          allowUsernamePassword: Boolean(observedPolicy.policy.allowUsernamePassword),
          forceMfa: Boolean(observedPolicy.policy.forceMfa),
          forceMfaLocalOnly: Boolean(observedPolicy.policy.forceMfaLocalOnly),
          mfaInitSkipLifetime: observedPolicy.policy.mfaInitSkipLifetime ?? "0s",
        }
      : undefined,
  };
  writeFileSync(resolve(state, "zitadel-plan.json"), JSON.stringify(plan, null, 2), {
    mode: 0o600,
  });
  console.log(JSON.stringify(plan, null, 2));
  writeFileSync(
    resolve(state, "zitadel-redirects.patch.json"),
    JSON.stringify(
      {
        spec: {
          redirectUris: updated.redirectUris,
          postLogoutRedirectUris: updated.postLogoutRedirectUris,
        },
      },
      null,
      2,
    ),
    { mode: 0o600 },
  );
  if (!process.argv.includes("--apply")) {
    console.log(
      "Read-only plan saved. The OIDC app is operator-owned: publish the redirect change through its GitOps claim. make qa-zitadel-apply creates/reuses the QA organization and applies its password-only policy.",
    );
  } else {
    if (org && !env.QA_ZITADEL_ORG_ID) {
      throw new Error(
        "Set the verified QA_ZITADEL_ORG_ID before changing an existing organization",
      );
    }
    const backup = resolve(state, "zitadel-app.before.json");
    if (!existsSync(backup))
      writeFileSync(
        backup,
        JSON.stringify(
          { projectID: project.id, appID: app.id, oidcConfig: app.oidcConfig },
          null,
          2,
        ),
        { mode: 0o600 },
      );
    if (!org) {
      const created = await api("/v2/organizations", { name: orgName });
      org = { id: created.organizationId, name: orgName };
      if (!org.id)
        throw new Error(
          "Zitadel did not return the new QA organization ID; inspect the saved plan before retrying",
        );
    }
    const defaultsBefore = await api("/admin/v1/policies/login", undefined, "GET");
    const before = await api("/management/v1/policies/login", undefined, "GET", org.id);
    if (!before.policy || !defaultsBefore.policy)
      throw new Error("Unrecognized Zitadel login policy; refusing to update");
    const policy = passwordOnlyQAPolicy(
      org,
      env.QA_ZITADEL_ORG_ID || org.id,
      before.policy,
      origin,
    );
    const policyBackup = resolve(state, "zitadel-qa-login-policy.before.json");
    if (!existsSync(policyBackup))
      writeFileSync(policyBackup, JSON.stringify({ orgID: org.id, response: before }, null, 2), {
        mode: 0o600,
      });
    await api(
      "/management/v1/policies/login",
      policy,
      before.isDefault || before.policy.isDefault ? "POST" : "PUT",
      org.id,
    );
    const after = await api("/management/v1/policies/login", undefined, "GET", org.id);
    const defaultsAfter = await api("/admin/v1/policies/login", undefined, "GET");
    if (
      after.policy?.details?.resourceOwner !== org.id ||
      !after.policy.allowUsernamePassword ||
      after.policy.forceMfa ||
      after.policy.forceMfaLocalOnly ||
      (after.policy.mfaInitSkipLifetime ?? "0s") !== "0s"
    )
      throw new Error("QA password-only policy verification failed");
    if (JSON.stringify(defaultsBefore.policy) !== JSON.stringify(defaultsAfter.policy))
      throw new Error("Instance policy changed during QA setup; inspect concurrent changes");
    console.log(
      "Verified password-only QA login: forced MFA and enrollment prompts disabled; instance login policy unchanged.",
    );
    writeFileSync(
      resolve(state, "zitadel.json"),
      JSON.stringify({ ...plan, orgID: org.id }, null, 2),
      { mode: 0o600 },
    );
    console.log(
      `Verified QA organization ${org.id}. OIDC callbacks require the operator-owned GitOps claim. Configuration backup: ${backup}`,
    );
    console.log(`QA_ZITADEL_CLIENT_ID=${clientID}\nQA_ZITADEL_ORG_ID=${org.id}`);
  }
} catch (error) {
  // Avoid dumping execFileSync error objects, which can carry captured output.
  console.error(
    error.message.startsWith("Command failed")
      ? "Kubernetes credential discovery failed (output suppressed)"
      : error.message,
  );
  process.exitCode = 1;
}
