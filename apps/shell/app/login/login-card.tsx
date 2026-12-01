"use client";

import {
  Suspense,
  useCallback,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
  type Ref,
} from "react";
import Link from "next/link";
import { KeyRound, Loader2 } from "lucide-react";
import { useRouter, useSearchParams } from "next/navigation";
import { z } from "zod";
import {
  AuthCardCentered,
  AuthCredentialForm,
  AuthError,
  AuthLinkButton,
  AuthSetPasswordForm,
  Button,
  type AuthCredentialValues,
  type AuthMethodPolicy,
  type PasswordPolicy,
} from "@tesserix/web";
import {
  ApiError,
  clearPermissionsCache,
  storeExpiresAt,
  storeRenewAt,
  useApiMutation,
  useApiQuery,
} from "@helivanta/api";
import { Field, controlClass, useZodForm } from "@helivanta/ui";
import { QRCodeSVG } from "qrcode.react";

import {
  LoginBrandingProvider,
  TenantLoginLayout,
  TenantLoginHeading,
  retainLoginBrandingTenant,
} from "@/components/login-branding";
import { peekSetupResume, takeSetupResume, type SetupJourney } from "@/lib/setup-resume";
import { SignupProgress } from "@/components/signup-progress";
import { oidcStartHref } from "@/lib/oidc-start";
import type { SessionEnded } from "@/lib/login-decision";
import { AccountDiscovery } from "@/components/account-discovery";
import { MfaCodeForm } from "@/components/mfa-code-form";
import { RenewalFailedError, renewSession, type RenewalResult } from "@/lib/renew";
import {
  changePassword,
  checkFactor,
  checkPassword,
  checkSecurityKey,
  chooseAccount,
  resumeSetupSignin,
  enrollSecurityKey,
  verifyEnrollment,
  type AccountChoice,
  type AuthPoliciesInfo,
  type AuthRequestInfo,
  type FactorCheckResult,
  type PasswordChangeRequired,
  type PasswordChangeResult,
  type PasswordCheckResult,
  type PasswordPolicyInfo,
  type TotpEnrollment,
} from "@/lib/login-client";
import {
  assertionJSON,
  attestationJSON,
  supportsSecurityKeys,
  toCreationOptions,
  toRequestOptions,
} from "@/lib/webauthn";

// Ordinary sign-in proves mailbox control before showing separate tenant accounts.
// Scoped links keep their exact native organisation. Neither discovery nor a
// routing hint grants membership; native credentials/MFA and session exchange
// remain the enforcement boundaries. Credential labels are also the e2e contract.
//
// app/login/page.tsx has already decided on the server (#915 spec D3): every
// row that starts a sign-in was a 302, so this card only renders. `view` says
// whether to run the client session check; `ended` is the session-end
// cookie's wording, which the server alone can read.
type LoginView = "session" | "page" | "signoutFailed";

export function LoginCard({ view, ended }: { view: LoginView; ended?: SessionEnded }) {
  return (
    // Suspense boundary: useSearchParams() opts a page out of Next's
    // static shell unless something above it can suspend for the value.
    // The fallback renders the SAME auth chrome the two real states use
    // (AuthChromeLoading) rather than nothing — an earlier version of
    // this page used `fallback={null}`, which made /login's prerendered
    // HTML empty and left a blank card on screen until JS hydrated; on a
    // slow ward terminal that reads as a broken page, not a loading one.
    <Suspense fallback={<AuthChromeLoading />}>
      <LoginBrandingProvider>
        <LoginPageContent view={view} ended={ended} />
      </LoginBrandingProvider>
    </Suspense>
  );
}

function LoginPageContent({ view, ended }: { view: LoginView; ended?: SessionEnded }) {
  const params = useSearchParams();
  if (view === "signoutFailed") return <SignOutFailedLanding />;
  const authRequestId = params.get("authRequest");
  if (authRequestId) {
    return <ValidatedCredentialForm authRequestId={authRequestId} />;
  }
  if (view === "session") return <SessionLanding />;
  return <RedirectLanding ended={ended} />;
}

// A sign-out the API did not confirm (#915 C1). POST /logout has already
// dropped this browser's session cookie, but the session may still be live
// server-side, so this page never runs the session check and offers only a
// retry. A confirmed retry sets the signed-out cookie, so /login then shows
// the ordinary signed-out landing.
function SignOutFailedLanding() {
  const retry = useApiMutation(
    async () => {
      const res = await fetch("/logout", { method: "POST" });
      // Only the route's own confirmation counts as signed out.
      if (!res.ok || (await res.json()).ok !== true) throw new Error("sign_out_failed");
    },
    {
      suppressErrorToast: true,
      onSuccess: () => window.location.assign("/login"),
    },
  );
  return (
    <TenantLoginLayout entry>
      <AuthCardCentered>
        <div className="space-y-2 text-center">
          <TenantLoginHeading />
          <h2 className="text-lg font-semibold tracking-tight">Sign-out didn&apos;t finish</h2>
          <p className="text-sm text-muted-foreground">
            Sign out again before you leave this computer.
          </p>
        </div>
        <Button
          size="lg"
          className="w-full"
          onClick={() => retry.mutate()}
          disabled={retry.isPending}
        >
          Sign out again
        </Button>
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

function SessionLanding() {
  const router = useRouter();
  const [state, setState] = useState<"checking" | "signIn" | "unavailable">("checking");
  const [attempt, setAttempt] = useState(0);
  const request = useRef<Promise<RenewalResult> | null>(null);
  // A just-ended session never reaches here: the server renders the landing
  // for the session-end cookie instead (#915 spec D3).
  useEffect(() => {
    let active = true;
    request.current ??= renewSession();
    const pending = request.current;
    void pending.then(
      (result) => {
        if (request.current === pending) request.current = null;
        if (!active) return;
        storeRenewAt(result.renewAt);
        storeExpiresAt(result.expiresAt);
        router.replace("/dashboard");
      },
      (error) => {
        if (request.current === pending) request.current = null;
        if (active) setState(error instanceof RenewalFailedError ? "signIn" : "unavailable");
      },
    );
    return () => {
      active = false;
    };
  }, [router, attempt]);
  if (state === "checking") return <AuthChromeLoading />;
  // A refused session is the "None of the above" row arrived at late: start
  // the email sign-in, as the server does for a visitor with no cookie.
  if (state === "signIn") return <RedirectLanding autoStart />;
  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        <TenantLoginHeading />
        <p role="alert" className="text-sm text-muted-foreground">
          Your session could not be checked. Try again to continue.
        </p>
        <Button
          className="w-full"
          onClick={() => {
            request.current = null;
            setState("checking");
            setAttempt((value) => value + 1);
          }}
        >
          Retry session check
        </Button>
        <Button className="w-full" variant="ghost" onClick={() => setState("signIn")}>
          Sign in again
        </Button>
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// The one card every pending step of sign-in shows: reading search
// parameters, checking the current session, starting the Zitadel redirect
// and validating the auth request it returns with. Same heading and line as
// the landing, and a spinner instead of step-by-step wording, so the steps
// read as one card filling in rather than three pages.
//
// Right after a setup page set the password the same card says "Signing you
// in" instead (#1937 D3), so the handoff reads as one message. The note is
// read after hydration: the server has no storage, and this card is the
// prerendered Suspense fallback.
const subscribeNever = () => () => {};
function AuthChromeLoading() {
  const resume = useSyncExternalStore(subscribeNever, peekSetupResume, () => null);
  return <AuthLoadingCard resume={resume} />;
}

function AuthLoadingCard({ resume }: { resume: SetupJourney | null }) {
  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        {resume === "signup" && <SignupProgress current="secure" />}
        <div className="space-y-2 text-center">
          <TenantLoginHeading />
          {resume ? (
            <h2 className="text-lg font-semibold tracking-tight">Signing you in</h2>
          ) : (
            <p className="text-sm text-muted-foreground">Sign in to continue.</p>
          )}
        </div>
        <div role="status" className="flex justify-center py-2">
          <Loader2 aria-hidden className="size-5 animate-spin text-muted-foreground" />
          <span className="sr-only">Loading</span>
        </div>
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// Validates the auth request BEFORE rendering the credential form — see
// LoginPage's header comment on why this call exists at all
// (GET /v1/auth/login/request/:id was previously reachable and tested on
// the backend but never called by the frontend, so a stale auth request
// was only ever caught at submit time, one credential too late).
//
//  - pending → AuthChromeLoading. The read is a real network round trip
//    (unlike useSearchParams' synchronous one above), so this state is
//    reachable by a real browser, not just Next's build tooling.
//  - error → RedirectLanding, with the API's own message (e.g. "this
//    sign-in attempt has expired; start again") as the greeting and its
//    Sign in button doing double duty as "start again": clicking it
//    starts the exact same API sign-in a fresh visit to /login does,
//    which is genuinely what starting again means here.
//  - success → CredentialForm, unchanged.
// The scope prefix that pins an auth request to one Zitadel organisation.
const ORGANIZATION_SCOPE_PREFIX = "urn:zitadel:iam:org:id:";

// The emailed-code account finder, kept as the fallback to the single card
// (#1751 spec D7): no remembered account, no password to hand, or recovery.
const FIND_ACCOUNTS_HREF = "/login?find=accounts";

function ValidatedCredentialForm({ authRequestId }: { authRequestId: string }) {
  // Whoever signs in now owns this browser's permission cache. The browser
  // callback that cleared it is gone (#915 spec D6), and a session that
  // lapsed without a sign-out leaves the previous person's entry behind.
  useEffect(() => clearPermissionsCache(), []);
  const authRequest = useApiQuery<AuthRequestInfo>(
    ["auth-login-request", authRequestId],
    `/auth/login/request/${encodeURIComponent(authRequestId)}`,
  );

  if (authRequest.isPending) {
    return <AuthChromeLoading />;
  }

  if (authRequest.isError) {
    return (
      <RedirectLanding
        message={
          authRequest.error instanceof ApiError
            ? authRequest.error.message
            : "This sign-in attempt could not be verified. Start again to continue."
        }
      />
    );
  }

  return (
    <LoginFlow
      authRequestId={authRequestId}
      policies={authRequest.data.policies}
      loginHint={authRequest.data.login_hint}
      organization={authRequest.data.scope
        .find((scope) => scope.startsWith(ORGANIZATION_SCOPE_PREFIX))
        ?.slice(ORGANIZATION_SCOPE_PREFIX.length)}
    />
  );
}

// Maps login-client.ts's wire-shaped `AuthPoliciesInfo` (snake_case,
// unmodified from the backend — see that file's header comment on why it
// carries no translation logic of its own) onto `@tesserix/web`'s
// camelCase `AuthMethodPolicy`. The values are Helivanta's own sign-in
// capabilities, not an org's policy: no MFA requirement is mapped, because
// none is known before the user identifies (#917) — it only decides what
// this page RENDERS, never what it allows;
// loginclient.CompleteIfSufficient / CompleteAfterFactor on the backend
// remain the sole enforcers, unchanged by this page either way.
function toMethodPolicy(policies: AuthPoliciesInfo): AuthMethodPolicy {
  return {
    allowPassword: policies.allow_password,
    secondFactors: policies.second_factors as AuthMethodPolicy["secondFactors"],
    ignoreUnknownUsernames: policies.ignore_unknown_usernames,
  };
}

// "enroll" (#948) is reachable only after an `enrollmentRequired` outcome:
// the org forces MFA and the account has nothing enrolled, so the page
// renders the TOTP secret the password step minted and collects its first
// code. It is a sibling of "otp", not a sub-state of it: the two submit to
// different routes and the API refuses each other's attempt.
//
// The OTP, enrol and password-change steps carry the password typed at the
// credential step (#856): a password that must change is changed by proving
// the current one (the API's POST /v1/auth/login/password-change sends it to
// Zitadel as `currentPassword`), and the change can come AFTER the OTP or
// enrol step. It lives only here, in this component's memory, for as long as
// the flow needs it — never in storage, never in the URL — and is dropped the
// moment the flow ends. The enrol step's TOTP secret (#948, spec D5) lives
// the same way, in the step itself.
type LoginStep =
  | { kind: "credential" }
  | { kind: "accountChoice"; currentPassword: string; choices: AccountChoice[] }
  | { kind: "securityKey"; url: string }
  | { kind: "otp"; currentPassword: string }
  // #1898: a Helivanta-registered key is enrolled; `totp` when TOTP is too.
  | { kind: "keyFactor"; currentPassword: string; requestOptions: unknown; totp: boolean }
  | {
      kind: "enroll";
      currentPassword: string;
      totp: TotpEnrollment;
      securityKey?: { creationOptions: unknown };
    }
  | { kind: "passwordChange"; currentPassword: string; change: PasswordChangeRequired };

// Owns the steps a validated auth request can be in: the credential step
// (rendered via `@tesserix/web`'s AuthCredentialForm), the OTP step
// (#867, spec D1/D8) after a `factorRequired` outcome, the enrol step
// (#948) after `enrollmentRequired`, and the password-change step (#856)
// after `passwordChangeRequired` from any of the other three.
// `endedMessage` is a further
// state this component can reach — not a step of the flow itself, but
// the SAME "start again" landing ValidatedCredentialForm's own
// mount-time check renders above: a pending `login_attempt` row (the
// server-side record of an in-progress MFA check) can go stale between
// the password step and the factor step exactly as the auth request
// itself can go stale before either step, and both must reach the
// identical RedirectLanding affordance rather than two different-looking
// dead ends for what is, from a clinician's point of view, the same
// situation: start again.
function LoginFlow({
  authRequestId,
  policies,
  loginHint,
  organization,
}: {
  authRequestId: string;
  policies: AuthPoliciesInfo;
  loginHint?: string;
  // The organisation the auth request is pinned to, if any.
  organization?: string;
}) {
  const [step, setStep] = useState<LoginStep>({ kind: "credential" });
  // Set by either step when the sign-in cannot continue: the attempt
  // expired, or (#947) Helivanta refused a correct password because it
  // cannot complete this sign-in. Both end on the SAME start-again
  // landing, carrying the API's own wording — never a navigation to
  // Zitadel's hosted login.
  const [endedMessage, setEndedMessage] = useState<string | null>(null);
  // The name typed on the credential card, shown under the factor steps'
  // headings (#1937 D5). A resumed setup sign-in typed none, so it shows none.
  const [loginName, setLoginName] = useState<string | undefined>();
  // #1778: right after a setup page set the password, ask the server to
  // continue with the session it parked. Until it answers, show progress;
  // any refusal shows the ordinary card. The marker is consumed either way;
  // its journey is kept for the page's life (#1937 D2, D4).
  const [setupJourney] = useState(peekSetupResume);
  const [resumeSettled, setResumeSettled] = useState(false);
  const resumeAsked = useRef(false);
  useEffect(() => {
    if (resumeAsked.current) return;
    resumeAsked.current = true;
    if (!takeSetupResume()) return;
    resumeSetupSignin(authRequestId)
      .then((result) => advance(result, ""))
      .catch(() => undefined)
      .finally(() => setResumeSettled(true));
    // advance only calls state setters and navigates.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [authRequestId]);
  const resuming = setupJourney !== null && !resumeSettled;

  // Focus follows the step (#1854 D2): the pressed control unmounts with its
  // step, so the new step's heading takes focus. Keyed on what is shown, not
  // on a first-render flag, so Strict Mode's re-run cannot move focus off the
  // credential step's own autofocus on arrival.
  const heading = useRef<HTMLHeadingElement>(null);
  // The enrol step with a key offered opens on a choice, which has no code.
  const shown =
    endedMessage !== null
      ? "ended"
      : step.kind === "enroll" && step.securityKey
        ? "enrollChoice"
        : step.kind;
  const focusedFor = useRef(shown);
  useEffect(() => {
    if (focusedFor.current === shown) return;
    focusedFor.current = shown;
    // A code step's one job is its code: MfaCodeForm already focused the
    // first digit, which is announced with its group label, so typing can
    // start at once. Every other step, the key steps included, lands on its
    // heading.
    if (shown === "otp" || shown === "enroll") return;
    heading.current?.focus();
  }, [shown]);

  // Ending the flow also drops the password and any TOTP secret the later
  // steps were holding.
  function end(message: string) {
    setStep({ kind: "credential" });
    setEndedMessage(message);
  }

  // Every outcome of a verified password, whether it came from the
  // credential card or from picking an account, leads to the same next step.
  // `complete` is the ONLY outcome that navigates — window.location.assign
  // (not router.push), because the OIDC callback is a full-page API
  // callback. No outcome sends the browser to Zitadel's hosted login.
  function advance(result: PasswordCheckResult, currentPassword: string, name?: string) {
    if (name !== undefined) setLoginName(name);
    switch (result.outcome) {
      case "complete":
        window.location.assign(result.callbackUrl);
        break;
      case "accountChoice":
        setStep({ kind: "accountChoice", currentPassword, choices: result.choices });
        break;
      case "securityKeyRequired":
        setStep({ kind: "securityKey", url: result.url });
        break;
      case "factorRequired":
        setStep(
          result.securityKey
            ? {
                kind: "keyFactor",
                currentPassword,
                requestOptions: result.securityKey.requestOptions,
                totp: result.factors.includes("totp"),
              }
            : { kind: "otp", currentPassword },
        );
        break;
      case "enrollmentRequired":
        // Neither success nor failure, like factorRequired: the password
        // was right and the next step is to set up the authenticator the
        // org requires (#948).
        setStep({
          kind: "enroll",
          currentPassword,
          totp: result.totp,
          securityKey: result.securityKey,
        });
        break;
      case "passwordChangeRequired":
        setStep({ kind: "passwordChange", currentPassword, change: result });
        break;
      case "blocked":
        end(result.message);
        break;
    }
  }

  if (resuming) return <AuthLoadingCard resume={setupJourney} />;

  if (endedMessage) {
    return <RedirectLanding message={endedMessage} headingRef={heading} />;
  }

  if (step.kind === "accountChoice") {
    return (
      <AccountChoiceStep
        authRequestId={authRequestId}
        choices={step.choices}
        headingRef={heading}
        onEnded={end}
        onResult={(result) => advance(result, step.currentPassword)}
      />
    );
  }

  if (step.kind === "securityKey") {
    return (
      <TenantLoginLayout>
        <AuthCardCentered>
          <div className="space-y-2 text-center">
            <TenantLoginHeading ref={heading} />
            <p className="text-sm text-muted-foreground">
              Complete sign-in with your security key.
            </p>
          </div>
          <p className="text-sm text-muted-foreground">
            Continue securely on {new URL(step.url).hostname}, where your key is registered. You may
            be asked to enter your password again and touch your key. You will return to Helivanta
            after verification.
          </p>
          <Button className="w-full" onClick={() => window.location.assign(step.url)}>
            Continue with security key
          </Button>
          <StartAgainButton onEnded={end} />
        </AuthCardCentered>
      </TenantLoginLayout>
    );
  }

  if (step.kind === "otp" || step.kind === "enroll" || step.kind === "keyFactor") {
    const { currentPassword } = step;
    const toPasswordChange = (change: PasswordChangeRequired) =>
      setStep({ kind: "passwordChange", currentPassword, change });
    if (step.kind === "keyFactor") {
      return (
        <SecurityKeyStep
          authRequestId={authRequestId}
          requestOptions={step.requestOptions}
          loginName={loginName}
          headingRef={heading}
          onEnded={end}
          onPasswordChangeRequired={toPasswordChange}
          onUseAuthenticator={
            step.totp ? () => setStep({ kind: "otp", currentPassword }) : undefined
          }
        />
      );
    }
    return step.kind === "otp" ? (
      <OtpStep
        authRequestId={authRequestId}
        loginName={loginName}
        headingRef={heading}
        onEnded={end}
        onPasswordChangeRequired={toPasswordChange}
      />
    ) : (
      <EnrollStep
        authRequestId={authRequestId}
        totp={step.totp}
        securityKey={step.securityKey}
        setupJourney={setupJourney}
        headingRef={heading}
        onEnded={end}
        onPasswordChangeRequired={toPasswordChange}
      />
    );
  }

  if (step.kind === "passwordChange") {
    return (
      <PasswordChangeStep
        authRequestId={authRequestId}
        currentPassword={step.currentPassword}
        change={step.change}
        headingRef={heading}
        onEnded={end}
      />
    );
  }

  return (
    <CredentialForm
      authRequestId={authRequestId}
      policies={policies}
      loginHint={loginHint}
      organization={organization}
      onResult={advance}
    />
  );
}

// The login-name field carries a ZITADEL LOGIN NAME, not an email address.
// Zitadel derives login names from a user's `userName` (suffixed with an org
// domain only when the org's domain policy sets `userLoginMustBeDomain`,
// which this instance does not), so a perfectly valid account can have the
// login name `dr.patel` and never be reachable by any email at all.
//
// This previously carried `.email()`. That rejected such accounts in the
// BROWSER, before any request was made, so the operator saw "Enter a valid
// email address" from Helivanta while holding correct credentials that
// Zitadel would have accepted — a client-side rule the identity provider
// does not have (#899). `@tesserix/web`'s AuthCredentialForm agrees: its
// login-name input is `autoComplete="username"` with no `type="email"`.
//
// `.min(1)` stays and is doing real work — an empty submit must still be
// caught here rather than spending a round trip to be refused. Only the
// FORMAT assertion was wrong.
//
// Deliberately no format validation replaces it. Anything that decides
// which login names are plausible re-creates, in the client, the
// enumeration oracle the backend closes on purpose (see this file's header
// comment on the shared refusal message): a rule that rejects `dr.patel`
// but accepts `a@b.c` tells an attacker which shapes exist. Format is
// Zitadel's to judge, and its answer is deliberately unreadable to us.
const credentialsSchema = z.object({
  loginName: z.string().min(1, "Enter your email or username"),
  password: z.string().min(1, "Enter your password"),
});

const rememberedUsernameKey = "helivanta.login.remembered-username";
const rememberedUsernameSchema = z.object({
  enabled: z.boolean(),
  username: z.string().max(320),
  organization: z.string().max(64).optional(),
});

function readRememberedUsername(): z.infer<typeof rememberedUsernameSchema> {
  try {
    const raw = window.localStorage.getItem(rememberedUsernameKey);
    const saved = raw ? rememberedUsernameSchema.safeParse(JSON.parse(raw)) : null;
    if (saved?.success) return saved.data;
  } catch {
    // Sign-in stays available when browser storage is blocked.
  }
  return { enabled: true, username: "" };
}

function saveRememberedUsername(enabled: boolean, username: string, organization?: string) {
  try {
    window.localStorage.setItem(
      rememberedUsernameKey,
      JSON.stringify({ enabled, username: enabled ? username : "", organization }),
    );
  } catch {
    // Sign-in stays available when browser storage is blocked.
  }
}

// The credential step itself (spec D2/D6/D7). Renders only once
// ValidatedCredentialForm's mount-time check confirms the auth request is
// still good — see LoginPage's header comment for the full outcome
// contract (`callback_url` / `factor_required` / `blocked` / shared
// refusal / expired request) this drives against.
//
// Built on `@tesserix/web`'s AuthCredentialForm (#867, on top of #866)
// rather than hand-rolled `Field`/`Input` elements. AuthCredentialForm is
// a fully CONTROLLED component (`values` / `onValuesChange` / `onSubmit`,
// not react-hook-form's `register`/`handleSubmit`), so validation here
// runs as a plain `credentialsSchema.safeParse` on submit rather than
// through `useZodForm` — `useZodForm` is built around the uncontrolled
// register pattern this component does not use. AuthCredentialForm sets
// its own `noValidate` and renders its own `role="alert"` error surfaces
// (a per-field paragraph from its internal `AuthField`, and a form-level
// one from its internal `AuthError`) — this component supplies the text
// for those, not the markup.
function CredentialForm({
  authRequestId,
  policies,
  loginHint,
  organization,
  onResult,
}: {
  authRequestId: string;
  policies: AuthPoliciesInfo;
  loginHint?: string;
  // The organisation the auth request names (a workspace link or a chosen
  // account), if any. Unscoped, the API resolves the account from
  // the email after the password (#1751 spec D1).
  organization?: string;
  onResult: (result: PasswordCheckResult, currentPassword: string, loginName: string) => void;
}) {
  // Lazy reads are hydration-safe: this form only mounts after a client-side request check.
  const scoped = organization !== undefined;
  const [remembered] = useState(readRememberedUsername);
  // Each workspace has its own login (ADR-0070): a pinned card offers only a
  // name remembered for that same workspace (#1780). A name saved on the
  // unscoped card, or before names carried a workspace, belongs to no known
  // workspace, so a pinned card leaves the field empty rather than guess.
  const rememberedName =
    remembered.enabled && (!scoped || remembered.organization === organization)
      ? remembered.username
      : "";
  // The email discovery just proved beats a name remembered from an earlier visit.
  // Bounded like the remembered name: the hint is whatever the authorize URL carried.
  const [values, setValues] = useState<AuthCredentialValues>(() => ({
    loginName: loginHint?.slice(0, 320) || rememberedName,
    password: "",
  }));
  const [loginNameError, setLoginNameError] = useState<string | undefined>();
  const [passwordError, setPasswordError] = useState<string | undefined>();
  const [rememberUsername, setRememberUsername] = useState(remembered.enabled);
  const formRef = useRef<HTMLFormElement>(null);

  // The result carries the password that was SUBMITTED, not whatever the
  // field holds by the time the answer arrives: the later steps (#856) must
  // prove exactly the password Zitadel just accepted.
  const submit = useApiMutation<
    { result: PasswordCheckResult; password: string; loginName: string },
    AuthCredentialValues
  >(
    (submitted) =>
      checkPassword({
        authRequestId,
        loginName: submitted.loginName,
        password: submitted.password,
      }).then((result) => ({
        result,
        password: submitted.password,
        loginName: submitted.loginName,
      })),
    {
      // LoginFlow's advance decides the next step; this form only records
      // the name it was given.
      onSuccess: ({ result, password, loginName }) => {
        if (result.outcome !== "blocked")
          saveRememberedUsername(rememberUsername, loginName, organization);
        onResult(result, password, loginName);
      },
      // AuthCredentialForm's own `error` prop is this mutation's error
      // surface (spec D5/D6) — it sits next to the fields and is what a
      // screen reader user focused on the form expects. useApiMutation's
      // automatic toast.error(error.message) would show the EXACT SAME
      // text a second time through a second channel, which review
      // flagged as confusing rather than helpful. See
      // packages/api/src/hooks.ts's suppressErrorToast doc comment.
      suppressErrorToast: true,
    },
  );

  function handleSubmit(submitted: AuthCredentialValues) {
    // Password managers may fill inputs without firing React change events.
    const form = formRef.current;
    const parsed = credentialsSchema.safeParse({
      loginName:
        form?.querySelector<HTMLInputElement>('input[autocomplete="username"]')?.value ??
        submitted.loginName,
      password:
        form?.querySelector<HTMLInputElement>('input[autocomplete="current-password"]')?.value ??
        submitted.password,
    });
    if (!parsed.success) {
      const fieldErrors = parsed.error.flatten().fieldErrors;
      setLoginNameError(fieldErrors.loginName?.[0]);
      setPasswordError(fieldErrors.password?.[0]);
      return;
    }
    setLoginNameError(undefined);
    setPasswordError(undefined);
    submit.mutate(parsed.data);
  }

  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        <div className="space-y-2 text-center">
          <TenantLoginHeading />
          <p className="text-sm text-muted-foreground">
            {scoped ? "Enter your password to continue." : "Sign in with your email and password."}
          </p>
        </div>

        <AuthCredentialForm
          ref={formRef}
          autoComplete="on"
          methodPolicy={toMethodPolicy(policies)}
          values={values}
          onValuesChange={setValues}
          onSubmit={handleSubmit}
          loading={submit.isPending}
          error={
            // ONE message, deliberately not attached to either field —
            // see the header comment on spec D5. submit.error is
            // whatever ApiError.message the API answered with: the
            // shared refusal text for a wrong password or unknown user
            // alike, or (for the auth-request-expired / Zitadel-
            // unavailable cases) the API's own distinct, non-enumerating
            // wording for those.
            submit.error instanceof ApiError
              ? submit.error.message
              : submit.error
                ? "Sign-in failed. Please try again."
                : undefined
          }
          loginNameError={loginNameError}
          passwordError={passwordError}
          // These three accessible names are a CONTRACT, not styling
          // (spec D6/D7) — see LoginPage's header comment. Passed
          // explicitly because AuthCredentialForm's DEFAULT login-name
          // label is `describeLoginName(methodPolicy)`, which is derived
          // from policy rather than fixed; relying on that default is the
          // concrete way this contract breaks. Do not "improve" this text
          // without updating that contract deliberately.
          //
          // Changed from "Email" in #899, together with
          // e2e/tests/support/login.ts, because the field accepts any
          // Zitadel login name and a label reading "Email" told the
          // operator the opposite — of the two ways to reconcile label
          // and behaviour, widening the label is the one that does not
          // lock out valid accounts.
          loginNameLabel="Email or username"
          passwordLabel="Password"
          submitLabel="Sign in"
        />
        {/* One recovery page for both cards (#1939): an unscoped request proves
            the mailbox once and then chooses the account there. */}
        <a
          className="mt-4 block text-sm font-medium text-primary underline"
          href={`/recover-password?authRequest=${encodeURIComponent(authRequestId)}`}
        >
          Forgot password?
        </a>
        {/* The whole row is the target, at least 24px (WCAG 2.5.8, #1854 D4). */}
        <label className="mt-4 flex min-h-6 cursor-pointer items-center gap-2 text-sm text-muted-foreground">
          <input
            type="checkbox"
            className="size-4 accent-primary"
            checked={rememberUsername}
            disabled={submit.isPending}
            onChange={(event) => {
              const enabled = event.target.checked;
              setRememberUsername(enabled);
              saveRememberedUsername(enabled, values.loginName, organization);
            }}
          />
          Remember my username
        </label>

        {/* A pinned card can be left (#1820 spec D3): plain /login is unscoped.
            Never prefetched: plain /login starts a sign-in (#915 I3). */}
        <Link
          href={scoped ? "/login" : FIND_ACCOUNTS_HREF}
          prefetch={false}
          className="mt-2 block text-sm text-muted-foreground underline underline-offset-4"
        >
          {scoped ? "Not your workspace? Sign in with your email" : "Find my accounts by email"}
        </Link>

        <p className="mt-6 text-center text-xs text-muted-foreground">
          Need access? Contact your organisation&apos;s administrator.
        </p>
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// The account chooser (#1751 spec D3). Reachable only after a password matched
// two or more accounts behind one email, so it discloses names only to
// someone who just proved that password. Picking an account continues that
// account exactly as a single match would.
function AccountChoiceStep({
  authRequestId,
  choices,
  headingRef,
  onEnded,
  onResult,
}: {
  authRequestId: string;
  choices: AccountChoice[];
  headingRef: Ref<HTMLHeadingElement>;
  onEnded: (message: string) => void;
  onResult: (result: PasswordCheckResult) => void;
}) {
  const choose = useApiMutation((tenantId: string) => chooseAccount({ authRequestId, tenantId }), {
    onSuccess: onResult,
    // The error renders beside the list, like the credential card's.
    suppressErrorToast: true,
  });
  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        <div className="space-y-2 text-center">
          <TenantLoginHeading ref={headingRef} />
          <p className="text-sm text-muted-foreground">Choose the account to sign in to.</p>
        </div>
        <ul className="space-y-2" aria-label="Your accounts">
          {choices.map((choice) => (
            <li key={choice.tenant_id}>
              <Button
                variant="outline"
                className="h-auto w-full flex-col items-start py-3 text-left"
                disabled={choose.isPending}
                onClick={() => choose.mutate(choice.tenant_id)}
              >
                <span className="font-medium">{choice.name}</span>
                <span className="text-xs text-muted-foreground">{choice.account}</span>
              </Button>
            </li>
          ))}
        </ul>
        {choose.error ? (
          <p role="alert" className="text-sm text-destructive">
            {choose.error instanceof ApiError
              ? choose.error.message
              : "Sign-in failed. Please try again."}
          </p>
        ) : null}
        <StartAgainButton onEnded={onEnded} disabled={choose.isPending} />
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// The native second-factor step (#867, spec D1/D7). Reachable only after
// CredentialForm's `factorRequired` outcome — never rendered up front —
// so the OTP prompt itself never becomes an enumeration oracle for "this
// account has TOTP" (spec D5): nothing on this page reveals it before a
// correct password.
//
// checkFactor's four outcomes (see its own doc comment in login-client.ts
// for why there are four, not the three the design spec's D8 table
// lists) map to visibly different behaviour here:
//
//  - `complete` navigates away, exactly like CredentialForm's own.
//  - `blocked` (#947) — a CORRECT code, but the user's enrolment changed
//    between the password step and this one, so Helivanta cannot complete
//    the sign-in. Ends on the start-again landing via `onEnded`, never as
//    a wrong-code message and never a navigation to Zitadel.
//  - `refused` (a wrong TOTP code, spec D5/D6) keeps THIS step visible
//    with the shared refusal wording and clears the code so the
//    clinician can retry — spec D6 allows five wrong codes before
//    exhaustion, so staying here is the normal case, not a dead end.
//  - `expired` (the `login_attempt` row missing, expired, or exhausted)
//    hands control back to `onEnded`, which renders the SAME
//    "start again" landing an expired auth request renders elsewhere on
//    this page — the clinician must re-enter their password either way,
//    and two different-looking dead ends for the same underlying
//    situation would be confusing, not helpful.
//
// Anything else `checkFactor` does not model (e.g. Zitadel unreachable)
// surfaces as a thrown `ApiError` — shown the same way, via `submit.
// error`, without a state transition, exactly like CredentialForm's own
// unmodeled-error fallback.
function OtpStep({
  authRequestId,
  loginName,
  headingRef,
  onEnded,
  onPasswordChangeRequired,
}: {
  authRequestId: string;
  loginName?: string;
  headingRef: Ref<HTMLHeadingElement>;
  onEnded: (message: string) => void;
  onPasswordChangeRequired: (change: PasswordChangeRequired) => void;
}) {
  const [code, setCode] = useState("");
  // Set only on a `refused` outcome — a resolved mutation RESULT, not a
  // thrown error (see checkFactor's doc comment on why refusal is
  // modeled as data here, unlike checkPassword's). Cleared whenever the
  // clinician edits the code again, so a stale refusal message never
  // survives into a fresh attempt.
  const [refusedMessage, setRefusedMessage] = useState<string | undefined>();

  const submit = useApiMutation<FactorCheckResult, string>(
    (submittedCode) => checkFactor({ authRequestId, factor: "totp", code: submittedCode }),
    {
      onSuccess: (result) => {
        switch (result.outcome) {
          case "complete":
            window.location.assign(result.callbackUrl);
            break;
          case "passwordChangeRequired":
            // The code is proven and the password must now change (#856):
            // the API asks only now, after the factor, never before it.
            onPasswordChangeRequired(result);
            break;
          case "blocked":
            onEnded(result.message);
            break;
          case "refused":
            setRefusedMessage(result.message);
            setCode("");
            break;
          case "expired":
            onEnded(result.message);
            break;
        }
      },
      // Same reasoning as CredentialForm's suppressErrorToast above:
      // MfaCodeForm's own `error` prop is this mutation's dedicated error
      // surface.
      suppressErrorToast: true,
    },
  );

  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        <FactorHeading headingRef={headingRef} loginName={loginName}>
          Enter your authenticator code
        </FactorHeading>
        <p className="text-sm text-muted-foreground">
          Enter the 6-digit code from your authenticator app.
        </p>

        <MfaCodeForm
          value={code}
          onValueChange={(next) => {
            setCode(next);
            setRefusedMessage(undefined);
          }}
          onSubmit={(submittedCode) => submit.mutate(submittedCode)}
          loading={submit.isPending}
          error={
            refusedMessage ??
            (submit.error instanceof ApiError
              ? submit.error.message
              : submit.error
                ? "Sign-in failed. Please try again."
                : undefined)
          }
        />
        <AuthenticatorHelp />
        <StartAgainButton onEnded={onEnded} disabled={submit.isPending} quiet />
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// The sign-in factor steps' heading (#1937 D5): the step's own h1 under the
// layout's brand mark, with the account's name under it when the credential
// card supplied one. It takes the step's focus (#1854 D2).
function FactorHeading({
  headingRef,
  loginName,
  icon,
  children,
}: {
  headingRef: Ref<HTMLHeadingElement>;
  loginName?: string;
  icon?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="space-y-2">
      {icon}
      <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-semibold tracking-tight">
        {children}
      </h1>
      {loginName ? (
        <p className="text-sm text-muted-foreground [overflow-wrap:anywhere]">{loginName}</p>
      ) : null}
    </div>
  );
}

// EnrollStep (#948, spec D5) is the "enroll" step: the org forces MFA and
// the account had nothing enrolled, so the password step registered a TOTP
// and handed this page its secret. The step shows the otpauth URI as a QR
// code (rendered here, in the browser — the API ships no image), the
// secret as text for manual entry, and the SAME OTP input the factor step
// uses, submitting to POST /v1/auth/login/enroll. Its outcomes are
// OtpStep's outcomes, handled identically: `complete` navigates, `refused`
// shows the API's message and clears the input, `expired` and `blocked`
// end on the start-again landing. A refresh loses the secret with the rest
// of the page state; the clinician signs in again and receives a new one
// (spec D2) — there is deliberately no way to re-fetch it.
//
// When the API also offers a security key (#1898), the step opens on a choice
// between the two. The authenticator app leads to the TOTP view below; the key
// is registered and then confirmed in place (SecurityKeyChoice).
function EnrollStep({
  authRequestId,
  totp,
  securityKey,
  setupJourney,
  headingRef,
  onEnded,
  onPasswordChangeRequired,
}: {
  authRequestId: string;
  totp: TotpEnrollment;
  securityKey?: { creationOptions: unknown };
  setupJourney: SetupJourney | null;
  headingRef: Ref<HTMLHeadingElement>;
  onEnded: (message: string) => void;
  onPasswordChangeRequired: (change: PasswordChangeRequired) => void;
}) {
  const [method, setMethod] = useState<"choice" | "totp">(securityKey ? "choice" : "totp");
  if (securityKey && method === "choice") {
    return (
      <SecurityKeyChoice
        authRequestId={authRequestId}
        creationOptions={securityKey.creationOptions}
        setupJourney={setupJourney}
        headingRef={headingRef}
        onEnded={onEnded}
        onPasswordChangeRequired={onPasswordChangeRequired}
        onUseAuthenticator={() => setMethod("totp")}
      />
    );
  }
  return (
    <TotpEnrollStep
      authRequestId={authRequestId}
      totp={totp}
      setupJourney={setupJourney}
      headingRef={headingRef}
      onEnded={onEnded}
      onPasswordChangeRequired={onPasswordChangeRequired}
    />
  );
}

// The first security setup after a setup journey (signup or a staff
// invitation) says the account now exists (#1937 D4); signup also shows its
// progress. An existing user whose organisation newly requires a factor has
// no journey and keeps the plain wording. With a journey the ready heading
// takes the step's focus, so it is announced first.
function EnrollHeader({
  setupJourney,
  headingRef,
  children,
}: {
  setupJourney: SetupJourney | null;
  headingRef: Ref<HTMLHeadingElement>;
  children?: ReactNode;
}) {
  return (
    <>
      {setupJourney === "signup" && <SignupProgress current="secure" />}
      <div className="space-y-2 text-center">
        <TenantLoginHeading />
        {setupJourney && (
          <>
            <h2 ref={headingRef} tabIndex={-1} className="text-lg font-semibold tracking-tight">
              Your account is ready
            </h2>
            <p className="text-sm text-muted-foreground">
              Now secure it. Add a passkey or an authenticator app. You&apos;ll use it each time you
              sign in.
            </p>
          </>
        )}
        <h2
          ref={setupJourney ? undefined : headingRef}
          tabIndex={setupJourney ? undefined : -1}
          className="text-lg font-semibold tracking-tight"
        >
          Set up two-step verification
        </h2>
        {children}
      </div>
    </>
  );
}

function TotpEnrollStep({
  authRequestId,
  totp,
  setupJourney,
  headingRef,
  onEnded,
  onPasswordChangeRequired,
}: {
  authRequestId: string;
  totp: TotpEnrollment;
  setupJourney: SetupJourney | null;
  headingRef: Ref<HTMLHeadingElement>;
  onEnded: (message: string) => void;
  onPasswordChangeRequired: (change: PasswordChangeRequired) => void;
}) {
  const [code, setCode] = useState("");
  const [refusedMessage, setRefusedMessage] = useState<string | undefined>();

  const submit = useApiMutation<FactorCheckResult, string>(
    (submittedCode) => verifyEnrollment({ authRequestId, factor: "totp", code: submittedCode }),
    {
      onSuccess: (result) => {
        switch (result.outcome) {
          case "complete":
            window.location.assign(result.callbackUrl);
            break;
          case "passwordChangeRequired":
            // The code is proven and the password must now change (#856):
            // the API asks only now, after the factor, never before it.
            onPasswordChangeRequired(result);
            break;
          case "blocked":
            onEnded(result.message);
            break;
          case "refused":
            setRefusedMessage(result.message);
            setCode("");
            break;
          case "expired":
            onEnded(result.message);
            break;
        }
      },
      suppressErrorToast: true,
    },
  );

  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        <EnrollHeader setupJourney={setupJourney} headingRef={headingRef}>
          <p className="text-sm text-muted-foreground">
            Scan with your authenticator app, then enter the code.
          </p>
        </EnrollHeader>

        <div className="flex flex-col items-center gap-3">
          {/* role="img" + aria-label give the QR an accessible name; the
              secret below is the equivalent for anyone who cannot scan. */}
          <div
            className="rounded-md bg-background p-3"
            role="img"
            aria-label="Authenticator setup QR code"
          >
            <QRCodeSVG value={totp.uri} size={176} aria-hidden="true" />
          </div>
          <details className="text-center text-xs text-muted-foreground">
            <summary className="cursor-pointer">Can&apos;t scan?</summary>
            <p className="mt-2">Enter this key in your authenticator app:</p>
            <code
              className="mt-1 inline-block select-all rounded-md border px-2 py-1 font-mono text-sm tracking-wider text-foreground"
              aria-label="Authenticator setup key"
            >
              {totp.secret}
            </code>
          </details>
        </div>

        <MfaCodeForm
          value={code}
          onValueChange={(next) => {
            setCode(next);
            setRefusedMessage(undefined);
          }}
          onSubmit={(submittedCode) => submit.mutate(submittedCode)}
          loading={submit.isPending}
          label="Confirmation code"
          submitLabel="Confirm and sign in"
          error={
            refusedMessage ??
            (submit.error instanceof ApiError
              ? submit.error.message
              : submit.error
                ? "Sign-in failed. Please try again."
                : undefined)
          }
        />
        <AuthenticatorHelp />
        <StartAgainButton onEnded={onEnded} disabled={submit.isPending} />
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// #1898 copy, approved by the product owner on 2026-11-27.
const KEY_PROMPT = "Insert or touch your security key.";
const KEY_NOT_REGISTERED =
  "The security key wasn't registered. Try again, or use the authenticator app.";
const KEY_UNSUPPORTED = "This browser can't use security keys. Use the authenticator app instead.";
// Sign-in copy (spec D2).
const KEY_UNSUPPORTED_SIGN_IN =
  "This browser can't use security keys. Use another browser, or your authenticator app if you have one.";
const KEY_NOT_ACCEPTED = "The security key wasn't accepted. Try again.";

// One press of the key: the API's answer to its assertion, or the browser
// refusing the ceremony (cancelled, timed out, no matching key), with the
// copy to show when it is not the caller's default.
type KeyAttempt = FactorCheckResult | { outcome: "keyFailed"; message?: string };

// assertKey asks the browser for an assertion over the API's request options
// and posts it to /factor. A refused ceremony posts nothing: there is no
// assertion to send, and the challenge stays valid for a retry. Options that
// are not the server's shape throw (fail closed), outside the try, so they
// are never mistaken for a cancelled key.
async function assertKey(authRequestId: string, requestOptions: unknown): Promise<KeyAttempt> {
  const options = toRequestOptions(requestOptions);
  let assertion: Credential | null;
  try {
    assertion = await navigator.credentials.get(options);
  } catch {
    return { outcome: "keyFailed" };
  }
  if (!assertion) return { outcome: "keyFailed" };
  return checkSecurityKey({
    authRequestId,
    assertion: assertionJSON(assertion as PublicKeyCredential),
  });
}

// The factor check's outcomes, handled exactly as OtpStep handles a code's.
function finishFactor(
  result: FactorCheckResult,
  on: {
    ended: (message: string) => void;
    passwordChange: (change: PasswordChangeRequired) => void;
    refused: (message: string) => void;
  },
) {
  switch (result.outcome) {
    case "complete":
      window.location.assign(result.callbackUrl);
      break;
    case "passwordChangeRequired":
      on.passwordChange(result);
      break;
    case "blocked":
    case "expired":
      on.ended(result.message);
      break;
    case "refused":
      on.refused(result.message);
      break;
  }
}

function errorMessage(error: Error | null): string | undefined {
  if (!error) return undefined;
  return error instanceof ApiError ? error.message : "Sign-in failed. Please try again.";
}

// The key name Zitadel stores (#1898): the API trims it and allows 64
// characters, so the form refuses the same before the key is touched.
const keyNameSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Enter a name for the key.")
    .max(64, "Use 64 characters or fewer."),
});

// SecurityKeyChoice is the enrol step's choice (#1898 spec D3). Choosing the
// key runs navigator.credentials.create over the API's creation options,
// posts the credential to /enroll, and then confirms the new key with an
// assertion on /factor: the person touches the key twice, and the key prompt
// covers both. Once /enroll accepts, a retry repeats only the confirmation:
// the key is registered, and registering it again would be refused.
function SecurityKeyChoice({
  authRequestId,
  creationOptions,
  setupJourney,
  headingRef,
  onEnded,
  onPasswordChangeRequired,
  onUseAuthenticator,
}: {
  authRequestId: string;
  creationOptions: unknown;
  setupJourney: SetupJourney | null;
  headingRef: Ref<HTMLHeadingElement>;
  onEnded: (message: string) => void;
  onPasswordChangeRequired: (change: PasswordChangeRequired) => void;
  onUseAuthenticator: () => void;
}) {
  const supported = supportsSecurityKeys();
  const form = useZodForm(keyNameSchema, { name: "Security key" });
  const [failure, setFailure] = useState<string | undefined>();
  const [requestOptions, setRequestOptions] = useState<unknown>();

  const register = useApiMutation<KeyAttempt, string>(
    async (name) => {
      let options = requestOptions;
      if (options === undefined) {
        const creation = toCreationOptions(creationOptions);
        let credential: Credential | null;
        try {
          credential = await navigator.credentials.create(creation);
        } catch {
          return { outcome: "keyFailed" };
        }
        if (!credential) return { outcome: "keyFailed" };
        const enrolled = await enrollSecurityKey({
          authRequestId,
          credential: attestationJSON(credential as PublicKeyCredential),
          name,
        });
        if (enrolled.outcome !== "challenged") return enrolled;
        options = enrolled.requestOptions;
        setRequestOptions(options);
      }
      const asserted = await assertKey(authRequestId, options);
      // /enroll has recorded the key by now: a refused confirmation is not a
      // failed registration, so it must not say the key wasn't registered.
      return asserted.outcome === "keyFailed"
        ? { outcome: "keyFailed", message: KEY_NOT_ACCEPTED }
        : asserted;
    },
    {
      onSuccess: (result) =>
        result.outcome === "keyFailed"
          ? setFailure(result.message ?? KEY_NOT_REGISTERED)
          : finishFactor(result, {
              ended: onEnded,
              passwordChange: onPasswordChangeRequired,
              refused: setFailure,
            }),
      suppressErrorToast: true,
    },
  );
  const busy = register.isPending;
  const nameError = form.formState.errors.name?.message;

  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        <EnrollHeader setupJourney={setupJourney} headingRef={headingRef} />
        <Button variant="outline" className="w-full" disabled={busy} onClick={onUseAuthenticator}>
          Authenticator app
        </Button>
        <form
          noValidate
          aria-label="Security key"
          className="flex flex-col gap-4"
          onSubmit={form.handleSubmit(({ name }) => {
            setFailure(undefined);
            register.mutate(name);
          })}
        >
          <fieldset disabled={!supported || busy} className="flex flex-col gap-4">
            <Field id="security-key-name" label="Key name" error={nameError}>
              <input
                id="security-key-name"
                autoComplete="off"
                className={controlClass}
                aria-invalid={!!nameError}
                {...form.register("name")}
              />
            </Field>
            <Button type="submit" className="w-full">
              Security key
            </Button>
          </fieldset>
          {busy ? (
            <p role="status" className="text-sm text-muted-foreground">
              {KEY_PROMPT}
            </p>
          ) : null}
          <AuthError message={failure ?? errorMessage(register.error)} />
        </form>
        {supported ? null : <p className="text-sm text-muted-foreground">{KEY_UNSUPPORTED}</p>}
        <StartAgainButton onEnded={onEnded} disabled={busy} />
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// SecurityKeyStep is the factor step for a Helivanta-registered key (#1898
// spec D2): it asks the browser for the key as soon as it renders. A refused
// ceremony stays here with a retry, and the authenticator app is offered
// when TOTP is enrolled too.
function SecurityKeyStep({
  authRequestId,
  requestOptions,
  loginName,
  headingRef,
  onEnded,
  onPasswordChangeRequired,
  onUseAuthenticator,
}: {
  authRequestId: string;
  requestOptions: unknown;
  loginName?: string;
  headingRef: Ref<HTMLHeadingElement>;
  onEnded: (message: string) => void;
  onPasswordChangeRequired: (change: PasswordChangeRequired) => void;
  onUseAuthenticator?: () => void;
}) {
  const supported = supportsSecurityKeys();
  const [failure, setFailure] = useState<string | undefined>();
  const assert = useApiMutation<KeyAttempt>(() => assertKey(authRequestId, requestOptions), {
    onSuccess: (result) =>
      result.outcome === "keyFailed"
        ? setFailure(KEY_NOT_ACCEPTED)
        : finishFactor(result, {
            ended: onEnded,
            passwordChange: onPasswordChangeRequired,
            refused: setFailure,
          }),
    suppressErrorToast: true,
  });
  // Once per step, Strict Mode's second effect run included: two concurrent
  // ceremonies would cancel each other.
  const started = useRef(false);
  useEffect(() => {
    if (!supported || started.current) return;
    started.current = true;
    assert.mutate();
  }, [supported, assert]);
  const error = failure ?? errorMessage(assert.error);

  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        <FactorHeading
          headingRef={headingRef}
          loginName={loginName}
          icon={<KeyRound aria-hidden className="size-6 text-muted-foreground" />}
        >
          Use your security key
        </FactorHeading>
        <p className="text-sm text-muted-foreground">
          {supported ? KEY_PROMPT : KEY_UNSUPPORTED_SIGN_IN}
        </p>
        <AuthError message={error} />
        {/* #1937 D5: the retry is the primary action whenever no ceremony is
            running; the pending state hides it, so two never overlap. */}
        {supported && !assert.isPending ? (
          <Button
            className="w-full"
            onClick={() => {
              setFailure(undefined);
              assert.mutate();
            }}
          >
            Try again
          </Button>
        ) : null}
        {onUseAuthenticator ? (
          <AuthLinkButton disabled={assert.isPending} onClick={onUseAuthenticator}>
            Use your authenticator app instead
          </AuthLinkButton>
        ) : null}
        <StartAgainButton onEnded={onEnded} disabled={assert.isPending} quiet />
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// Every step after the password has a way back (#1854 D1): the same end()
// as an attempt ending, which drops the password and any TOTP secret and
// lands on the start-again card, never on Zitadel's hosted login.
function StartAgainButton({
  onEnded,
  disabled = false,
  quiet = false,
}: {
  onEnded: (message: string) => void;
  disabled?: boolean;
  // The factor steps demote it to a small link at the bottom (#1937 D5).
  quiet?: boolean;
}) {
  const start = () => onEnded("Start a new sign-in attempt to use another account.");
  return quiet ? (
    <AuthLinkButton disabled={disabled} onClick={start}>
      Start again
    </AuthLinkButton>
  ) : (
    <Button variant="outline" className="w-full" disabled={disabled} onClick={start}>
      Start again
    </Button>
  );
}

// The workforce zone holds the reset ("Reason for authenticator reset").
function AuthenticatorHelp() {
  return (
    <p className="text-sm text-muted-foreground">
      Can&apos;t use your authenticator? Ask your organisation&apos;s administrator to reset it.
    </p>
  );
}

// toPasswordPolicy maps the API's snake_case policy onto @tesserix/web's
// PasswordPolicy, right where the component that consumes it lives (the
// same split toMethodPolicy makes above). A min_length of 0 means the API
// reported none; leaving it undefined keeps the component's own default.
function toPasswordPolicy(policy: PasswordPolicyInfo): PasswordPolicy {
  return {
    minLength: policy.min_length > 0 ? policy.min_length : undefined,
    requireUppercase: policy.requires_uppercase,
    requireLowercase: policy.requires_lowercase,
    requireNumber: policy.requires_number,
    requireSymbol: policy.requires_symbol,
  };
}

const PASSWORD_CHANGE_DESCRIPTION: Record<PasswordChangeRequired["reason"], string> = {
  required: "Your administrator requires a new password before you continue.",
  expired: "Your password has expired. Choose a new one to continue.",
};

// The password-change step (#856). Reachable only from a
// `passwordChangeRequired` outcome — after the password and, when enrolled,
// the TOTP code — so it never appears for a sign-in that has not proven every
// factor. Built from `@tesserix/web`'s AuthSetPasswordForm: it shows the
// policy as a live checklist and keeps its submit disabled until the new
// password meets it and the confirmation matches.
//
// The one rule the component cannot know is "different from the current
// password", so it is checked here before any request — the API refuses it
// too, but sending it would cost a round trip for an answer known locally.
//
// changePassword's outcomes:
//  - `complete` navigates, like every other step.
//  - `rejected` stays here with the API's message (which rule failed, or
//    that the password is unchanged); the attempt is still open.
//  - `expired` and `blocked` end on LoginFlow's start-again landing with the
//    API's message — including `password_changed_sign_in_again`, which tells
//    the user the change took effect.
// Anything else (an outage) is shown inline without a transition; the
// attempt is kept, so trying again is meaningful.
function PasswordChangeStep({
  authRequestId,
  currentPassword,
  change,
  headingRef,
  onEnded,
}: {
  authRequestId: string;
  currentPassword: string;
  change: PasswordChangeRequired;
  headingRef: Ref<HTMLHeadingElement>;
  onEnded: (message: string) => void;
}) {
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [inlineError, setInlineError] = useState<string | undefined>();

  const newPasswordSchema = z.string().refine((next) => next !== currentPassword, {
    message: "Choose a password different from your current one.",
  });

  const submit = useApiMutation<PasswordChangeResult, string>(
    (newPassword) => changePassword({ authRequestId, currentPassword, newPassword }),
    {
      onSuccess: (result) => {
        switch (result.outcome) {
          case "complete":
            window.location.assign(result.callbackUrl);
            break;
          case "rejected":
            setInlineError(result.message);
            break;
          case "expired":
          case "blocked":
            onEnded(result.message);
            break;
        }
      },
      // AuthSetPasswordForm's `error` prop is this mutation's error surface,
      // as on the other two steps.
      suppressErrorToast: true,
    },
  );

  function handleSubmit(newPassword: string) {
    const parsed = newPasswordSchema.safeParse(newPassword);
    if (!parsed.success) {
      setInlineError(parsed.error.issues[0]?.message);
      return;
    }
    setInlineError(undefined);
    submit.mutate(newPassword);
  }

  return (
    <TenantLoginLayout>
      <AuthCardCentered>
        <div className="space-y-2 text-center">
          <TenantLoginHeading ref={headingRef} />
          <p className="text-sm text-muted-foreground">
            {PASSWORD_CHANGE_DESCRIPTION[change.reason]}
          </p>
        </div>

        <AuthSetPasswordForm
          password={password}
          onPasswordChange={(next) => {
            setPassword(next);
            setInlineError(undefined);
          }}
          confirmPassword={confirmPassword}
          onConfirmPasswordChange={setConfirmPassword}
          onSubmit={handleSubmit}
          passwordPolicy={toPasswordPolicy(change.policy)}
          loading={submit.isPending}
          error={
            inlineError ??
            (submit.error instanceof ApiError
              ? submit.error.message
              : submit.error
                ? "Your password could not be changed. Please try again."
                : undefined)
          }
          title="Choose a new password"
          submitLabel="Change password"
          passwordLabel="New password"
          confirmLabel="Confirm new password"
        />
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}

// The landing page, also reused as the "start again" affordance for an
// expired/unknown/already-used auth request (see ValidatedCredentialForm) and
// for a flow LoginFlow ended. Its button starts a sign-in at the API
// (GET /v1/auth/oidc/start), which redirects through Zitadel's
// /oauth/v2/authorize and back here WITH a fresh ?authRequest=, landing in
// LoginPageContent's other branch, ValidatedCredentialForm.
//
// `message` overrides the default greeting with the caller's own wording
// (e.g. "this sign-in attempt has expired; start again"), and the session-end
// wording is then not shown: mixing the two would confuse which outcome
// actually happened.
//
// This page distinguishes THREE states (#848 D6, on top of #850's
// sign-out/neither distinction): ended through inactivity, deliberately
// signed out, and neither. They must never be collapsed into each other —
// claiming a sign-out that did not happen is untrue, and telling an
// idle-ended session "you are signed out" implies the previous clinician's
// session was ended deliberately. `ended` comes from the helivanta_ended
// cookie (#915 spec D5), which the server reads and clears once, so a reload
// shows the neutral wording; one cookie holds one value, so the two can no
// longer both be present.
//
// **Sign-in after a session ends is a button, never a start on arrival**
// (#847): signing in became something that happened to you on page load
// rather than an act you performed, which is the wrong default on a terminal
// several people use, and arriving after a sign-out should look like "you
// are signed out", not like a spinner that throws you at a login form. The
// server shows this landing for the session-end cookie and never starts.
// What this does NOT fix: a clinician who walks away without signing out —
// that is #848 (idle timeout).
//
// `autoStart` is set only by SessionLanding when the server refused the
// session: the "None of the above" row of D3, reached after the check.
function RedirectLanding({
  message,
  ended,
  autoStart = false,
  headingRef,
}: {
  message?: string;
  ended?: SessionEnded;
  autoStart?: boolean;
  // Set only by LoginFlow, which focuses it when an attempt ends (#1854 D2).
  headingRef?: Ref<HTMLHeadingElement>;
}) {
  const params = useSearchParams();
  const workspace = params.get("workspace") ?? "";
  // The emailed-code finder, asked for explicitly (FIND_ACCOUNTS_HREF).
  const findAccounts = !workspace && params.get("find") === "accounts";
  const shouldStart = autoStart && !workspace && !findAccounts && !message;
  const [error, setError] = useState<string | null>(null);
  const [starting, setStarting] = useState(shouldStart);
  // React's development double-mount must not start two navigations.
  const autoStarted = useRef(false);

  const signIn = useCallback(() => {
    setError(null);
    // Only a workspace link pins the request. Anything else is unscoped and
    // the API finds the account from the email after the password (#1751
    // spec D1): a workspace remembered by this browser sent the next person
    // to the previous person's workspace (#1820 spec D1). The API forces a
    // fresh authentication on every start (prompt=login and its auth_time
    // check), so a live Zitadel session cannot answer for whoever is now at
    // the keyboard.
    const tenant = workspace.trim();
    let href: string;
    try {
      href = oidcStartHref(
        tenant ? { purpose: "workspace-login", tenantId: tenant } : { purpose: "email-login" },
      );
    } catch {
      // A workspace the API would refuse is never guessed (#915 spec D3).
      setStarting(false);
      setError("Enter a valid workspace ID from your workspace link.");
      return;
    }
    setStarting(true);
    window.location.assign(href);
  }, [workspace]);

  useEffect(() => {
    if (!shouldStart || autoStarted.current) return;
    autoStarted.current = true;
    signIn();
  }, [shouldStart, signIn]);

  // While the navigation is starting, stay on the pending card rather than
  // swapping the button's wording.
  if (starting && !error) return <AuthChromeLoading />;

  return (
    <TenantLoginLayout entry>
      <AuthCardCentered>
        <div className="space-y-2 text-center">
          {/* One heading for every state of this page (#1431 D3). */}
          <TenantLoginHeading ref={headingRef} />
          <p className="text-sm text-muted-foreground">
            {message ??
              (ended === "idle"
                ? "Your session ended after a period of inactivity."
                : ended === "signed_out"
                  ? "You are signed out."
                  : "Sign in to continue.")}
          </p>
        </div>

        {!findAccounts ? (
          <>
            <Button size="lg" className="w-full" onClick={signIn} disabled={starting}>
              Sign in
            </Button>
            {workspace ? null : (
              <Link
                href={FIND_ACCOUNTS_HREF}
                className="block text-center text-sm text-muted-foreground underline underline-offset-4"
              >
                Find my accounts by email
              </Link>
            )}
          </>
        ) : (
          <AccountDiscovery
            onSelect={async (tenantId, email) => {
              retainLoginBrandingTenant(tenantId);
              // The credential card prefills the email discovery proved.
              window.location.assign(
                oidcStartHref({ purpose: "workspace-login", tenantId }, email),
              );
            }}
          />
        )}

        {error ? (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        ) : null}

        <p className="text-center text-xs text-muted-foreground">
          Need access? Contact your organisation&apos;s administrator.
        </p>
      </AuthCardCentered>
    </TenantLoginLayout>
  );
}
