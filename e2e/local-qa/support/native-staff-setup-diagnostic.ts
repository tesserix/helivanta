import type { Page, Response } from "@playwright/test";

const states = new Set([
  "email_action_required",
  "password_action_required",
  "email_verified",
  "complete",
  "expired",
  "superseded",
  "cancelled",
  "delivery_unresolved",
  "unavailable",
  "processing",
  "applying",
  "pending",
  "unknown",
]);
type Shape = {
  phase: string;
  fields: boolean;
  invitation: boolean;
  ticket: boolean;
  code: boolean;
};

export function nativeStaffLinkShape(link: string): Shape {
  try {
    const fields = new URLSearchParams(new URL(link).hash.slice(1));
    const phase = fields.get("phase");
    const code = fields.get("code") ?? "";
    return {
      phase: phase === "email" || phase === "password" ? phase : "unknown",
      fields:
        fields.size === 4 &&
        ["invitation", "ticket", "phase", "code"].every((key) => fields.getAll(key).length === 1),
      invitation: /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(
        fields.get("invitation") ?? "",
      ),
      ticket: /^[A-Za-z0-9_-]{43}$/.test(fields.get("ticket") ?? ""),
      code: code.length > 0 && new TextEncoder().encode(code).length <= 20 && !/\p{Cc}/u.test(code),
    };
  } catch {
    return { phase: "unknown", fields: false, invitation: false, ticket: false, code: false };
  }
}

export function nativeStaffStatus(status: unknown, body: unknown) {
  const state = body && typeof body === "object" ? (body as { state?: unknown }).state : undefined;
  return {
    status:
      typeof status === "number" && Number.isInteger(status) && status >= 100 && status <= 599
        ? status
        : null,
    state: typeof state === "string" && states.has(state) ? state : "unknown",
  };
}

export function sanitizeNativeStaffDiagnostic(value: unknown) {
  const data =
    value && typeof value === "object"
      ? (value as { link?: Partial<Shape>; response?: { status?: unknown; state?: unknown } })
      : {};
  const link = data.link;
  return {
    link: {
      phase: link?.phase === "email" || link?.phase === "password" ? link.phase : "unknown",
      fields: link?.fields === true,
      invitation: link?.invitation === true,
      ticket: link?.ticket === true,
      code: link?.code === true,
    },
    response: nativeStaffStatus(data.response?.status, data.response),
  };
}

export function observeNativeStaffSetup(page: Page, link: string) {
  let response = nativeStaffStatus(null, undefined);
  const listener = (value: Response) => {
    if (
      value.request().method() !== "POST" ||
      new URL(value.url()).pathname !== "/api/v1/auth/staff-setup/status"
    )
      return;
    void value
      .json()
      .then((body) => {
        response = nativeStaffStatus(value.status(), body);
      })
      .catch(() => {
        response = nativeStaffStatus(value.status(), undefined);
      });
  };
  page.on("response", listener);
  return (failed: boolean) => {
    page.off("response", listener);
    if (failed)
      console.error(
        "HELIVANTA_STAFF_SETUP_DIAGNOSTIC " +
          JSON.stringify(
            sanitizeNativeStaffDiagnostic({ link: nativeStaffLinkShape(link), response }),
          ),
      );
  };
}
