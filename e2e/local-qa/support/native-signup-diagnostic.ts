import { execFileSync } from "node:child_process";
import { test, type Page, type Response } from "@playwright/test";

import { nativeSignupResponseCode } from "./native-signup-response.ts";
import { nativeSignupCase } from "./native-signup-case.ts";
import { nativeSignupAlertCode } from "./native-signup-alert.ts";
type Phase =
  | "started"
  | "signup_commit_lost"
  | "signup_recovered"
  | "email_proved"
  | "mfa_setup"
  | "mfa_added"
  | "dashboard"
  | "scope_check_started"
  | "session_permissions_received"
  | "session_tenant_verified"
  | "session_subject_verified"
  | "workspace_context_received"
  | "workspace_kind_verified"
  | "workspace_tenant_verified"
  | "workspace_subject_verified"
  | "scope_verified"
  | "profile_saved"
  | "outlet_opened"
  | "outlet_submitted"
  | "outlet_saved"
  | "completed"
  | "email_proof_lost"
  | "password_proof_lost"
  | "provisioner_paused"
  | "provisioning_observed"
  | "provisioner_restored"
  | "ordinary_signin_started"
  | "ordinary_credentials_submitted"
  | "owner_continuation_verified"
  | "spent_proof_response_refused"
  | "spent_proof_alert_verified"
  | "failed";
const origin = "http://helivanta.localhost:4301";
const observedSince = new WeakMap<Page, string>();
function currentCase() {
  return nativeSignupCase(test.info().title);
}
function emit(value: object) {
  process.stdout.write(`HELIVANTA_SIGNUP_RECOVERY ${JSON.stringify(value)}\n`);
}
function sourceMatches() {
  const paths = [
    "e2e/local-qa/retail-signup-recovery.spec.ts",
    "e2e/local-qa/support/retail-owner.ts",
    "e2e/local-qa/support/native-signup-diagnostic.ts",
    "e2e/local-qa/support/native-signup-case.ts",
    "e2e/local-qa/support/native-signup-response.ts",
    "e2e/local-qa/support/native-signup-alert.ts",
    "e2e/local-qa/support/native-signup-link.ts",
    "e2e/local-qa/support/retail-provisioner.ts",
    "e2e/local-qa/support/retail-api-restart.ts",
    "scripts/ci/retail-native-diagnostics.mjs",
    "scripts/ci/retail-bootstrap-diagnostics.mjs",
  ];
  try {
    const root = execFileSync("git", ["rev-parse", "--show-toplevel"], {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
    }).trim();
    const git = (args: string[]) =>
      execFileSync("git", args, {
        cwd: root,
        encoding: "utf8",
        stdio: ["ignore", "pipe", "pipe"],
      }).trim();
    return paths.every((path) => {
      const expected = git(["rev-parse", `HEAD:${path}`]);
      return /^[a-f0-9]{40}$/.test(expected) && expected === git(["hash-object", "--", path]);
    });
  } catch {
    return false;
  }
}
function responseStage(response: Response) {
  const method = response.request().method();
  const url = new URL(response.url());
  if (url.hostname === "auth.tesserix.localhost" && method === "POST") return "native_form";
  if (url.origin !== origin) return null;
  const path = url.pathname;
  if (path === "/api/v1/auth/signup")
    return method === "POST" ? "signup" : method === "GET" ? "signup_status" : null;
  if (path === "/api/v1/auth/signup/verify-email" && method === "POST") return "email_proof";
  if (path === "/api/v1/auth/signup/password" && method === "POST") return "password_proof";
  if (path === "/api/v1/auth/login/password" && method === "POST") return "login_password";
  if (/^\/api\/v1\/auth\/login\/request\/[^/]+$/.test(path) && method === "GET")
    return "login_request";
  if (path === "/api/v1/iam/me/permissions" && method === "GET") return "session_permissions";
  if (path === "/api/v1/workforce/workspace-context" && method === "GET")
    return "workspace_context";
  if (path === "/api/v1/pharmacy/pharmacies/current" && method === "GET")
    return "workspace_current";
  if (/^\/api\/v1\/pharmacy\/pharmacies\/[^/]+\/business-profile$/.test(path) && method === "PUT")
    return "business_profile";
  if (/^\/api\/v1\/pharmacy\/pharmacies\/[^/]+\/outlets\/[^/]+$/.test(path) && method === "PUT")
    return "outlet_write";
  if (
    /^\/api\/v1\/pharmacy\/pharmacies\/[^/]+\/outlets\/[^/]+\/operating-readiness$/.test(path) &&
    method === "GET"
  )
    return "outlet_readiness";
  return null;
}
export async function nativeSignupCheck(
  response: Pick<Response, "status" | "text">,
  stage: "login_password" | "continuation_request" | "session_permissions" | "workspace_context",
) {
  const caseName = currentCase();
  if (!caseName) return;
  const status = response.status();
  let errorCode;
  if (status >= 400) {
    try {
      errorCode = nativeSignupResponseCode(await response.text());
    } catch {
      errorCode = "unclassified";
    }
  }
  emit({
    case: caseName,
    kind: "response",
    stage,
    method: stage === "login_password" ? "POST" : "GET",
    status,
    ...(errorCode ? { errorCode } : {}),
  });
}
export function observeNativeSignup(page: Page) {
  observedSince.set(page, new Date().toISOString());
  const caseName = currentCase();
  const sourceMatch = sourceMatches();
  if (caseName) emit({ case: caseName, kind: "source", sourceMatch });
  const listener = (response: Response) => {
    if (!caseName) return;
    try {
      const stage = responseStage(response);
      if (stage)
        emit({
          case: caseName,
          kind: "response",
          stage,
          method: response.request().method(),
          status: response.status(),
        });
    } catch {
      /* Diagnostics must not replace the original browser outcome. */
    }
  };
  page.on("response", listener);
  return { sourceMatch, stop: () => page.off("response", listener) };
}
async function visibleStates(page: Page): Promise<string[]> {
  if (page.isClosed()) return ["closed"];
  const checks: [string, () => Promise<boolean>][] = [
    [
      "mfa_setup",
      () => page.getByRole("button", { name: "Authenticator app", exact: true }).isVisible(),
    ],
    [
      "mfa_code",
      async () =>
        (await page
          .getByLabel("Code", { exact: true })
          .isVisible()
          .catch(() => false)) ||
        (await page
          .getByLabel("Confirmation code", { exact: true })
          .isVisible()
          .catch(() => false)),
    ],
    ["credentials", () => page.getByLabel("Email or username", { exact: true }).isVisible()],
    [
      "check_email",
      () => page.getByRole("heading", { name: "Check your email", exact: true }).isVisible(),
    ],
    [
      "set_password",
      () => page.getByRole("heading", { name: "Set your password", exact: true }).isVisible(),
    ],
    ["outlet_form", () => page.getByLabel("Outlet code", { exact: true }).isVisible()],
    ["signed_out", () => page.getByText("You are signed out.", { exact: true }).isVisible()],
  ];
  const states = (
    await Promise.all(
      checks.map(async ([name, visible]) => ((await visible().catch(() => false)) ? name : null)),
    )
  ).filter((value): value is string => value !== null);
  const path = new URL(page.url()).pathname;
  if (path === "/dashboard" || path.startsWith("/dashboard/")) states.push("dashboard");
  return states.length ? states : ["other"];
}
export async function nativeSignupPhase(page: Page, phase: Phase) {
  const caseName = currentCase();
  if (!caseName) return;
  if (phase === "failed") {
    try {
      if (page.isClosed()) throw new Error("Closed diagnostic page");
      const snapshot = await page.getByRole("alert").evaluateAll((elements) => ({
        truncated: elements.length > 8,
        alerts: elements.slice(0, 8).map((element) => {
          const root = element.getRootNode();
          const area = element.closest("form")
            ? "form"
            : element.closest("[data-sonner-toast]")
              ? "toast"
              : root instanceof ShadowRoot && root.host.tagName.toLowerCase() === "nextjs-portal"
                ? "dev_overlay"
                : "other";
          return { area, text: (element.textContent ?? "").slice(0, 8193) };
        }),
      }));
      emit({
        case: caseName,
        kind: "alerts",
        available: true,
        truncated: snapshot.truncated,
        alerts: snapshot.alerts.map(({ area, text }) => ({
          area,
          code: nativeSignupAlertCode(text),
        })),
      });
    } catch {
      emit({ case: caseName, kind: "alerts", available: false, truncated: false, alerts: [] });
    }
  }
  const views = phase === "failed" ? await visibleStates(page).catch(() => ["other"]) : undefined;
  emit({ case: caseName, kind: "phase", phase, ...(views ? { views } : {}) });
  if (
    phase === "failed" &&
    process.env.GITHUB_ACTIONS === "true" &&
    process.env.RUNNER_ENVIRONMENT === "github-hosted"
  ) {
    try {
      const since = observedSince.get(page);
      execFileSync(
        process.execPath,
        ["scripts/ci/retail-native-diagnostics.mjs", caseName, ...(since ? [since] : [])],
        {
          timeout: 30000,
          stdio: ["ignore", "ignore", "pipe"],
        },
      );
    } catch {
      // Diagnostic capture must preserve the original browser failure.
    }
  }
}
