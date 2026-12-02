import { oidcStartContract, oidcStartHref } from "./oidc-start";

// helivanta_ended (#915 spec D5): set by sign-out and idle teardown, scoped to
// /login, read and cleared by the decision below. It replaces the two
// sessionStorage marks, which the server could not see.
export const SESSION_ENDED_COOKIE = "helivanta_ended";
export type SessionEnded = "signed_out" | "idle";
// The request header middleware.ts hands the cookie's value to the page in.
export const LOGIN_ENDED_HEADER = "x-helivanta-ended";

export type LoginQuery = Record<string, string | string[] | undefined>;

export type LoginDecision =
  | { kind: "redirect"; location: string }
  // "session": the client session check (POST /v1/auth/renew), which can
  // resume or rotate the session. "page": everything else the client card
  // renders from the URL: the credential card or the landing.
  | { kind: "render"; view: "session" | "page"; ended?: SessionEnded }
  // A sign-out the API did not confirm (#915 C1): its own landing, never
  // the session check, which could resume the previous person's session.
  | { kind: "render"; view: "signoutFailed" };

// The first value, as useSearchParams().get reads it on the client.
function first(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value;
}

function endedValue(raw: string | undefined): SessionEnded | undefined {
  return raw === "signed_out" || raw === "idle" ? raw : undefined;
}

const EMAIL_LOGIN = {
  kind: "redirect",
  location: oidcStartHref({ purpose: "email-login" }),
} as const;

// decideLogin is spec D3's table, row by row and in its order; the first row
// that matches answers. Only the URL pins a workspace (#1828 D1).
export function decideLogin(
  query: LoginQuery,
  cookies: { ended?: string; session: boolean },
): LoginDecision {
  // Fail closed toward the button: a session-end cookie of any value means a
  // session just ended here, so it is never read as "nothing ended" (#847).
  // Only the two known values choose wording.
  const endedPresent = cookies.ended !== undefined;
  const ended = endedValue(cookies.ended);
  const page = { kind: "render", view: "page", ended } as const;

  if (first(query.signout) === "failed") return { kind: "render", view: "signoutFailed" };
  if (first(query.authRequest)) return page;
  // ?find=accounts has no row of its own any more (#1947 D4): the finder is
  // not a sign-in page, so an old bookmark is decided like plain /login.
  const workspace = first(query.workspace);
  if (workspace !== undefined) {
    // A workspace start refuses can never be guessed into one; it renders the
    // landing, whose button says the link is not valid.
    const valid = oidcStartContract.safeParse({
      purpose: "workspace-login",
      tenantId: workspace,
    }).success;
    // A workspace link starts on arrival like plain /login (#1947 D5), except
    // right after a session ended here, where the landing's button stays
    // (#847). start=1 is a link just clicked, so it starts even then.
    if (valid && (first(query.start) === "1" || !endedPresent)) {
      return {
        kind: "redirect",
        location: oidcStartHref({ purpose: "workspace-login", tenantId: workspace }),
      };
    }
    return page;
  }
  // "Sign in again" never consults the live session (#1830 D1).
  if (first(query.again) === "1") return EMAIL_LOGIN;
  if (endedPresent) return page;
  // A cookie is not proof of a session; the client check can rotate it.
  if (cookies.session) return { kind: "render", view: "session" };
  return EMAIL_LOGIN;
}
