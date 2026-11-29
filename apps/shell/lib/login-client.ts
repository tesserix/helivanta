import { ApiError, apiFetch } from "@helivanta/api";

// The wire shape GET /v1/auth/login/request/:id answers with —
// authRequestResponse in loginui.go. Fetched directly via useApiQuery in
// apps/shell/app/login/login-card.tsx's ValidatedCredentialForm (no wrapper
// function here, unlike checkPassword below — a plain GET with no body
// to build and no discriminated outcome to narrow needs nothing this
// file would add over calling useApiQuery with this type directly, the
// same pattern every other read in this codebase follows, e.g.
// apps/shell/components/medicore/visit-panel.tsx's `useApiQuery<Visit[]>(...)`).
//
// Helivanta's login form reads this on mount, before rendering the credential
// fields, so that an auth request that is already unknown, expired, or
// already used (a browser left on the login page overnight — spec D3's
// "errors and failure handling" section calls this reachable in normal
// use) is caught and shown as "start again" BEFORE a clinician types a
// credential into a form that can only ever fail. That submit-time
// handling (checkPassword below) stays in place as the backstop for an
// auth request that goes stale in the gap between this read succeeding
// and the credential being submitted.
// authPoliciesInfo is the wire shape of authRequestResponse's `policies`
// field (backend/internal/modules/iam/loginui.go's authPoliciesResponse,
// #867 spec D5/D8): Helivanta's own sign-in capabilities, constants rather
// than any org's policy. Kept snake_case here, matching the wire, exactly like
// AuthRequestInfo's other fields; the mapping to @tesserix/web's
// camelCase AuthMethodPolicy happens once, in page.tsx, right where the
// component that consumes it lives — this file stays a plain read with
// no shape-translating logic, per its header comment above.
//
// There is no `require_mfa` (#917). It carried an MFA hint read before any
// user was known — so from no particular org — and nothing rendered it. What
// follows the password (a code, an enrolment, a password change) is decided
// by the API on the user's real org, so the form never needs to know ahead.
export interface AuthPoliciesInfo {
  allow_password: boolean;
  second_factors: string[];
  ignore_unknown_usernames: boolean;
}

export interface AuthRequestInfo {
  id: string;
  client_id: string;
  redirect_uri: string;
  scope: string[];
  // The OIDC login_hint the browser sent: the email discovery proved. Prefill only.
  login_hint?: string;
  policies: AuthPoliciesInfo;
}

// Typed wrapper around POST /v1/auth/login/password
// (backend/internal/modules/iam/loginui.go), the credential check that
// drives Zitadel's login-client API on Helivanta's behalf (spec D2, #854). This
// is NOT the raw-fetch exception documented in
// docs/standards/frontend.md §3 (that one is exchangeIdToken in
// lib/auth-exchange.ts, which posts to POST /v1/auth/login and installs
// the session cookie): this endpoint never touches a cookie, it only
// answers with a URL to go to next, so it is an ordinary `/api/v1` call
// through `apiFetch` like any other mutation in this codebase.
//
// checkPassword deliberately returns a DISCRIMINATED union rather than an
// object with optional fields. The backend answers with exactly one of
// `callback_url` (login is complete) or (#867, spec D8) `factor_required`
// (a native second-factor step this page can collect itself), or refuses
// with one of SIGN_IN_BLOCKED_CODES (#947: the password was right but
// Helivanta cannot complete this sign-in — see the outcome comment below).
// The union makes "read the wrong field" a compile error at every call
// site instead of an `undefined` that only surfaces at runtime.
//
// `factorRequired` and `blocked` are union members rather than thrown
// errors or boolean flags: neither is a credential failure (spec D8,
// #947), and a caller that pattern-matches an exhaustive switch over this
// type cannot forget to handle them the way a caller checking `if (result.
// callback_url)` and falling through to an implicit "else, it must be a
// wrong password" could.
//
// There is no `handoff` outcome. There used to be: the API answered
// `handoff_url` and this page navigated to Zitadel's hosted login, which
// stranded clinicians on Zitadel's "You are signed in" page. #947 removed
// it. ADR-0069 adds a separately validated, explicit securityKeyRequired action
// on the original relying-party origin; it never completes this session.
export type PasswordCheckResult =
  | { outcome: "complete"; callbackUrl: string }
  | { outcome: "accountChoice"; choices: AccountChoice[] }
  | { outcome: "factorRequired"; factors: string[]; securityKey?: { requestOptions: unknown } }
  | { outcome: "securityKeyRequired"; url: string }
  | {
      outcome: "enrollmentRequired";
      factors: string[];
      totp: TotpEnrollment;
      securityKey?: { creationOptions: unknown };
    }
  | PasswordChangeRequired
  | SignInBlocked;

// One account whose password matched an email-and-password submission
// (#1751 spec D3). Display data only: the API holds the session and the name
// comes from the identity owner, never from this page.
export interface AccountChoice {
  tenant_id: string;
  name: string;
  account: string;
}

// The wire shape of the password policy a new password must meet (#856) —
// `passwordPolicyResponse` in backend/internal/modules/iam/
// loginui_passwordchange.go. Snake_case like every other field in this file;
// page.tsx maps it onto @tesserix/web's camelCase PasswordPolicy where the
// form consumes it. Advisory: the API (Zitadel) enforces it.
export interface PasswordPolicyInfo {
  min_length: number;
  requires_uppercase: boolean;
  requires_lowercase: boolean;
  requires_number: boolean;
  requires_symbol: boolean;
}

// Why the password must change: an administrator required it, or it outlived
// the org's expiry policy.
export type PasswordChangeReason = "required" | "expired";

// `passwordChangeRequired` (#856) means every factor was CORRECT and the
// password must change before the sign-in completes — the same "neither
// success nor failure" trap `factorRequired` documents below: it is never an
// error, and never a navigation. The caller collects a new password and calls
// changePassword. Reachable from checkPassword AND, after a TOTP code, from
// checkFactor and verifyEnrollment: the API never offers the change before
// every factor is proven.
export interface PasswordChangeRequired {
  outcome: "passwordChangeRequired";
  reason: PasswordChangeReason;
  policy: PasswordPolicyInfo;
}

// TotpEnrollment is what the API hands the page ONCE when the org forces
// MFA and the account has nothing enrolled (#948, spec D2): the otpauth://
// URI the page renders as a QR code and the base32 secret for manual entry.
// It lives in component state only — never storage, never the URL, never a
// log — and a refresh loses it along with the attempt, exactly as the
// factor step loses its attempt; the user signs in again for a new one.
export interface TotpEnrollment {
  uri: string;
  secret: string;
}

// The API's refusal codes for a sign-in whose password was ACCEPTED but
// which Helivanta cannot complete (#947 spec D2; `refusalCode*` in
// backend/internal/modules/iam/loginui.go). Answered as 403. The message
// carried alongside is the API's own wording — this file never re-hosts
// backend-owned text (see checkFactor's doc comment).
// `mfa_enrollment_required` was a member until #948: the API no longer
// emits it, because the password step answers `enrollment_required` with
// a TOTP secret instead. A code the API cannot send must not be modelled
// here as if it could.
export const SIGN_IN_BLOCKED_CODES = [
  "sign_in_method_unsupported",
  "sign_in_incomplete",
  // #856: the new password WAS set, but the sign-in could not be completed
  // afterwards. Ends the attempt like the others; the API's message tells
  // the user to sign in again with the new password.
  "password_changed_sign_in_again",
] as const;

export type SignInBlockedReason = (typeof SIGN_IN_BLOCKED_CODES)[number];

export interface SignInBlocked {
  outcome: "blocked";
  reason: SignInBlockedReason;
  message: string;
}

// asSignInBlocked turns a thrown ApiError carrying one of the refusal codes
// above into the `blocked` outcome, and answers undefined for anything else
// so the caller rethrows it unchanged.
function asSignInBlocked(err: unknown): SignInBlocked | undefined {
  if (!(err instanceof ApiError)) return undefined;
  const reason = SIGN_IN_BLOCKED_CODES.find((code) => code === err.code);
  if (!reason) return undefined;
  return { outcome: "blocked", reason, message: err.message };
}

interface PasswordCheckParams {
  authRequestId: string;
  loginName: string;
  password: string;
}

// The raw 2xx wire shape POST /v1/auth/login/password answers with —
// `passwordSuccessResponse` or (#867) `factorRequiredResponse` in
// loginui.go, whichever the backend chose. Never both; see checkPassword's
// doc comment on why the return type does not mirror this directly.
// Reused by checkFactor below, whose success shape is the same
// `passwordSuccessResponse`.
interface PasswordCheckResponse {
  account_choice_required?: AccountChoice[];
  security_key_required?: { url: string };
  callback_url?: string;
  factor_required?: string[];
  enrollment_required?: string[];
  totp?: TotpEnrollment;
  // #1898: Zitadel's WebAuthn options, relayed verbatim (opaque here;
  // lib/webauthn.ts converts them for navigator.credentials). Creation
  // options come with `enrollment_required`, request options with
  // `factor_required` and with /enroll's security-key answer.
  security_key?: { creation_options?: unknown; request_options?: unknown };
  password_change_required?: { reason: string; policy: PasswordPolicyInfo };
}

// asPasswordChangeRequired narrows the wire's `password_change_required` to
// the outcome, refusing a reason this file does not know: a new reason is a
// contract change, not something to render as one of the two it knows.
function asPasswordChangeRequired(
  body: NonNullable<PasswordCheckResponse["password_change_required"]>,
): PasswordChangeRequired {
  if (body.reason !== "required" && body.reason !== "expired") {
    throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
  }
  return { outcome: "passwordChangeRequired", reason: body.reason, policy: body.policy };
}

// checkPassword is the ONLY thing Helivanta's login form does with a
// credential: hand it to the API and act on the answer. A `blocked`
// outcome is NOT a wrong password — spec D4 is explicit that Zitadel does
// not enforce MFA for a login client, so the API decides sufficiency
// itself, and when a correct password alone is not enough and Helivanta
// cannot collect what else is required (MFA required by org policy with
// nothing enrolled, or a voluntarily enrolled factor Helivanta does not
// support yet — passkey, U2F, email/SMS code; a linked IdP is not one since
// #950) it REFUSES in
// its own words (#947). The caller renders that message with a way to
// start again; it never navigates anywhere for it. A policy the API could
// not read is NOT `blocked` — it is a retryable 503 thrown as an ApiError,
// like any other outage. A password that must change is NOT `blocked`
// either: it is `passwordChangeRequired` (#856), and the caller collects a
// new one.
//
// A refused credential (wrong password or unknown user, answered
// identically per spec D5) surfaces as an `ApiError` thrown by
// `apiFetch` — its `.message` is the ONE shared refusal text
// ("email or password is incorrect"), never anything that names which
// field was wrong, so the caller can render it verbatim without
// reconstructing the enumeration oracle the backend already closed.
//
// `factorRequired` (#867, spec D1/D8) means the credential was CORRECT
// and the org's policy requires a second factor Helivanta can now collect
// natively: `["totp"]`, or (#1898) `["security_key"]` or
// `["security_key","totp"]` with the key's WebAuthn request options in
// `securityKey`. This is the SAME
// "neither success nor failure" trap `blocked` documents above: rendering
// it as a failed sign-in would send a clinician to reset a password that
// was correct. The caller must transition to a factor-collection step
// (checkFactor or checkSecurityKey below), never show an error.
//
// page.tsx reads `factors` only to offer the authenticator app beside a key;
// a factor list without "security_key" is the TOTP step.
export async function checkPassword(params: PasswordCheckParams): Promise<PasswordCheckResult> {
  return toPasswordCheckResult(
    params.authRequestId,
    postLoginStep("/auth/login/password", {
      auth_request_id: params.authRequestId,
      login_name: params.loginName,
      password: params.password,
    }),
  );
}

// chooseAccount picks one of checkPassword's `accountChoice` accounts (#1751
// spec D3): POST /v1/auth/login/account. The chosen account continues
// exactly as a single match would, so it answers every outcome checkPassword
// does except another choice, which the API cannot send and this page
// refuses. An unknown or already-used pick is an ApiError with the API's
// attempt-expired wording.
export async function chooseAccount(params: {
  authRequestId: string;
  tenantId: string;
}): Promise<Exclude<PasswordCheckResult, { outcome: "accountChoice" }>> {
  const result = await toPasswordCheckResult(
    params.authRequestId,
    postLoginStep("/auth/login/account", {
      auth_request_id: params.authRequestId,
      tenant_id: params.tenantId,
    }),
  );
  if (result.outcome === "accountChoice") {
    throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
  }
  return result;
}

// resumeSetupSignin continues a sign-in with the session a password-setup
// page parked server-side (#1778): POST /v1/auth/login/resume, bound to an
// HttpOnly cookie this page cannot read. It answers like checkPassword
// except an account choice, which a parked session for one account cannot
// produce. Any refusal (nothing parked, expired, used) is an ApiError, and
// the caller shows the ordinary credential card.
export async function resumeSetupSignin(
  authRequestId: string,
): Promise<Exclude<PasswordCheckResult, { outcome: "accountChoice" }>> {
  const result = await toPasswordCheckResult(
    authRequestId,
    postLoginStep("/auth/login/resume", { auth_request_id: authRequestId }),
  );
  if (result.outcome === "accountChoice") {
    throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
  }
  return result;
}

async function postLoginStep(
  path: string,
  payload: object,
): Promise<PasswordCheckResponse | SignInBlocked> {
  try {
    return await apiFetch<PasswordCheckResponse>(path, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  } catch (err) {
    const blocked = asSignInBlocked(err);
    if (blocked) return blocked;
    throw err;
  }
}

async function toPasswordCheckResult(
  authRequestId: string,
  pending: Promise<PasswordCheckResponse | SignInBlocked>,
): Promise<PasswordCheckResult> {
  const answer = await pending;
  if ("outcome" in answer) return answer;
  const body = answer;
  const params = { authRequestId };

  if (body.security_key_required) {
    let target: URL;
    try {
      target = new URL(body.security_key_required.url);
      const issuer = new URL(process.env.NEXT_PUBLIC_ZITADEL_ISSUER_URL ?? "");
      const loginName = target.searchParams.get("loginName");
      if (
        target.protocol !== "https:" ||
        target.origin !== issuer.origin ||
        target.username ||
        target.password ||
        target.hash ||
        target.pathname !== "/ui/v2/login/password" ||
        target.searchParams.size !== 2 ||
        target.searchParams.get("requestId") !== `oidc_${params.authRequestId}` ||
        !loginName ||
        loginName.length > 200 ||
        body.callback_url ||
        body.account_choice_required ||
        body.factor_required ||
        body.enrollment_required ||
        body.password_change_required
      )
        throw new Error();
    } catch {
      throw new Error("Sign-in could not be completed: the security-key continuation is invalid.");
    }
    return { outcome: "securityKeyRequired", url: target.href };
  }
  if (body.account_choice_required) {
    // A choice is only ever between two or more accounts, and comes alone.
    const choices = body.account_choice_required;
    if (
      choices.length < 2 ||
      body.callback_url ||
      choices.some((c) => !c.tenant_id || !c.name || !c.account)
    ) {
      throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
    }
    return { outcome: "accountChoice", choices };
  }
  if (body.callback_url) {
    return { outcome: "complete", callbackUrl: body.callback_url };
  }
  if (body.factor_required) {
    const requestOptions = keyOffer(body.factor_required, body.security_key?.request_options);
    return {
      outcome: "factorRequired",
      factors: body.factor_required,
      ...(requestOptions ? { securityKey: { requestOptions } } : {}),
    };
  }
  if (body.enrollment_required) {
    // enrollment_required without a secret is a server contract violation,
    // not a step the page can render: there would be nothing to scan.
    // Thrown rather than returned as a blank enrolment screen (fail closed).
    if (!body.totp?.uri || !body.totp?.secret) {
      throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
    }
    const creationOptions = keyOffer(body.enrollment_required, body.security_key?.creation_options);
    return {
      outcome: "enrollmentRequired",
      factors: body.enrollment_required,
      totp: body.totp,
      ...(creationOptions ? { securityKey: { creationOptions } } : {}),
    };
  }
  if (body.password_change_required) {
    return asPasswordChangeRequired(body.password_change_required);
  }
  // No known key present is a contract violation by the API,
  // not a user error — there is no credential-shaped explanation for it,
  // so it must not be folded into the shared refusal message above.
  throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
}

// keyOffer pairs a listed "security_key" with its WebAuthn options (#1898).
// The two come together or not at all: a listed key without options could
// not run the ceremony, and options for an unlisted key were not offered, so
// either mismatch is a contract violation and fails closed.
function keyOffer(factors: string[], options: unknown): unknown {
  const listed = factors.includes("security_key");
  const present = options !== undefined && options !== null;
  if (listed !== present) {
    throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
  }
  return present ? options : undefined;
}

interface FactorCheckParams {
  authRequestId: string;
  factor: string;
  code: string;
}

// checkFactor is checkPassword's counterpart for the second step (#867,
// spec D8): POST /v1/auth/login/factor, which verifies a TOTP code
// against the Zitadel session `factorRequired` above started and either
// finalizes the login or refuses the code.
//
// Its return type discriminates FOUR outcomes rather than the three the
// design spec's D8 table lists (`callback_url` | shared refusal |
// attempt-expired), because loginui.go's Factor handler documents a
// fourth branch the table omits: `CompleteAfterFactor` re-runs the same
// uncollectible/enrolled checks `CompleteIfSufficient` did and CAN still
// refuse even after a CORRECT code — e.g. the user's enrolment changed
// between the password step and this one. That is checkPassword's own
// `blocked` outcome (#947), not a wrong code: treating it as `refused`
// would tell a clinician their correct code was rejected.
//
// `refused` and `expired` carry the API's own `message` rather than
// nothing, deliberately diverging from a bare discriminant tag: this file
// never re-hosts backend-owned wording (see `passwordFailureMessage` /
// `authRequestExpiredMessage` in loginui.go, which the caller here never
// reconstructs), the same reason `checkPassword`'s refusal is surfaced as
// an `ApiError.message` rather than a fixed string. `refused` and
// `expired` are resolved OUTCOMES here — not thrown, unlike checkPassword's
// refusal — because, unlike the credential form, the OTP step's caller
// must take a STRUCTURAL action on `expired` (return to the credential
// step; the pending login_attempt row is gone) that is different from
// `refused` (stay on the OTP step, let the clinician retry). A thrown
// `ApiError` only tells `useApiMutation` to populate `.error`; it cannot
// drive that branch without the caller re-inspecting `ApiError.code`
// itself, duplicating the classification this function already owns.
export type FactorCheckResult =
  | { outcome: "complete"; callbackUrl: string }
  | PasswordChangeRequired
  | SignInBlocked
  | { outcome: "refused"; message: string }
  | { outcome: "expired"; message: string };

// A wrong TOTP code and an unknown/expired/exhausted auth_request_id
// answer with different HTTP statuses and error codes (spec D5/D6):
//   - wrong code → 401 `invalid_credentials`, `respondEqualisedFailure`
//     (the SAME literal wording a wrong password answers with — spec D5
//     deliberately reuses it rather than inventing "wrong code" text,
//     which would itself be a signal).
//   - missing/expired/exhausted attempt → 400 `auth_request_invalid`,
//     `respondAttemptExpired` (the SAME code and wording an expired auth
//     request answers with at the mount-time GET — ValidatedCredentialForm
//     above already renders this as "start again", so the OTP step routes
//     back to that exact state rather than inventing a second one).
// Anything else (e.g. `zitadel_unavailable`) is NOT one of checkFactor's
// modeled outcomes — it is rethrown, the same "not a credential-shaped
// answer" treatment checkPassword gives its own unmodeled case, so the
// caller's generic error surface handles it rather than this function
// mis-filing an outage as a wrong code.
export async function checkFactor(params: FactorCheckParams): Promise<FactorCheckResult> {
  return toFactorCheckResult(
    await postFactorStep("/auth/login/factor", {
      auth_request_id: params.authRequestId,
      factor: params.factor,
      code: params.code,
    }),
  );
}

type FactorStepRefusal = Exclude<
  FactorCheckResult,
  { outcome: "complete" } | { outcome: "passwordChangeRequired" }
>;

// postFactorStep posts to /factor or /enroll and classifies the refusals
// both answer identically (see checkFactor's comments above): an expired
// attempt, a refused factor and a post-factor block. Anything else is
// rethrown for the caller's generic error surface.
async function postFactorStep(
  path: string,
  payload: object,
): Promise<PasswordCheckResponse | FactorStepRefusal> {
  try {
    return await apiFetch<PasswordCheckResponse>(path, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  } catch (err) {
    if (err instanceof ApiError && err.code === "auth_request_invalid") {
      return { outcome: "expired", message: err.message };
    }
    if (err instanceof ApiError && err.code === "invalid_credentials") {
      return { outcome: "refused", message: err.message };
    }
    const blocked = asSignInBlocked(err);
    if (blocked) return blocked;
    throw err;
  }
}

function toFactorCheckResult(answer: PasswordCheckResponse | FactorStepRefusal): FactorCheckResult {
  if ("outcome" in answer) return answer;
  if (answer.callback_url) {
    return { outcome: "complete", callbackUrl: answer.callback_url };
  }
  // A proven factor can still leave a password to change (#856): the gate
  // runs after every factor, never before it.
  if (answer.password_change_required) {
    return asPasswordChangeRequired(answer.password_change_required);
  }
  // Same contract-violation treatment as checkPassword's fallback: not a
  // shape these endpoints' documented outcomes can produce.
  throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
}

// checkSecurityKey is checkFactor for a security key (#1898): the browser's
// assertion, relayed verbatim to Zitadel by POST /v1/auth/login/factor. Its
// outcomes are checkFactor's; a refused assertion spends a guess like a
// wrong code.
export async function checkSecurityKey(params: {
  authRequestId: string;
  assertion: unknown;
}): Promise<FactorCheckResult> {
  return toFactorCheckResult(
    await postFactorStep("/auth/login/factor", {
      auth_request_id: params.authRequestId,
      factor: "security_key",
      assertion: params.assertion,
    }),
  );
}

// enrollSecurityKey confirms the key the password step registered (#1898):
// POST /v1/auth/login/enroll with the browser's credential and the key's
// name. A success never completes the sign-in: it answers `challenged` with
// the request options the page asserts next through checkSecurityKey.
// Refusals are verifyEnrollment's.
export type SecurityKeyEnrollResult =
  { outcome: "challenged"; requestOptions: unknown } | FactorStepRefusal;

export async function enrollSecurityKey(params: {
  authRequestId: string;
  credential: unknown;
  name: string;
}): Promise<SecurityKeyEnrollResult> {
  const answer = await postFactorStep("/auth/login/enroll", {
    auth_request_id: params.authRequestId,
    factor: "security_key",
    credential: params.credential,
    name: params.name,
  });
  if ("outcome" in answer) return answer;
  const requestOptions = answer.security_key?.request_options;
  if (requestOptions === undefined || requestOptions === null || answer.callback_url) {
    throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
  }
  return { outcome: "challenged", requestOptions };
}

// verifyEnrollment confirms the TOTP the password step registered (#948,
// spec D3): POST /v1/auth/login/enroll with the authenticator's first code.
// Its outcomes are exactly checkFactor's — the API answers a wrong code,
// an expired attempt and a post-code refusal in the same shapes — so the
// enrolment step renders them with the same code the factor step uses.
export async function verifyEnrollment(params: FactorCheckParams): Promise<FactorCheckResult> {
  return toFactorCheckResult(
    await postFactorStep("/auth/login/enroll", {
      auth_request_id: params.authRequestId,
      factor: params.factor,
      code: params.code,
    }),
  );
}

interface PasswordChangeParams {
  authRequestId: string;
  currentPassword: string;
  newPassword: string;
}

// changePassword is the password-change step's call (#856): POST
// /v1/auth/login/password-change, which changes the password in Zitadel —
// proving `currentPassword`, the password typed at the credential step — and
// then completes the sign-in.
//
// Outcomes, each a structural action for the caller:
//   - `complete`: navigate to the callback.
//   - `rejected`: the NEW password was not accepted (`password_rejected`,
//     naming the rule, or `password_unchanged`). Stay on the step with the
//     API's message; the attempt is still open.
//   - `expired`: the attempt is gone (unknown, expired, or not waiting for a
//     password change) — the same `auth_request_invalid` checkFactor maps.
//     Start again.
//   - `blocked`: refused, or the password was changed but the sign-in could
//     not complete (`password_changed_sign_in_again`). Start again, showing
//     the API's message.
// Anything else (an outage) is rethrown for the caller's generic error
// surface; the attempt is kept, so a retry is meaningful.
export type PasswordChangeResult =
  | { outcome: "complete"; callbackUrl: string }
  | SignInBlocked
  | { outcome: "rejected"; message: string }
  | { outcome: "expired"; message: string };

const PASSWORD_REJECTED_CODES = ["password_rejected", "password_unchanged"];

export async function changePassword(params: PasswordChangeParams): Promise<PasswordChangeResult> {
  let body: PasswordCheckResponse;
  try {
    body = await apiFetch<PasswordCheckResponse>("/auth/login/password-change", {
      method: "POST",
      body: JSON.stringify({
        auth_request_id: params.authRequestId,
        current_password: params.currentPassword,
        new_password: params.newPassword,
      }),
    });
  } catch (err) {
    if (err instanceof ApiError && err.code === "auth_request_invalid") {
      return { outcome: "expired", message: err.message };
    }
    if (err instanceof ApiError && PASSWORD_REJECTED_CODES.includes(err.code)) {
      return { outcome: "rejected", message: err.message };
    }
    const blocked = asSignInBlocked(err);
    if (blocked) return blocked;
    throw err;
  }

  if (body.callback_url) {
    return { outcome: "complete", callbackUrl: body.callback_url };
  }
  throw new Error("Sign-in could not be completed: the server sent an unexpected response.");
}
