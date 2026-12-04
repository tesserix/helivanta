"use client";

import { useEffect, useRef, useState } from "react";
import { Loader2 } from "lucide-react";
import { z } from "zod";
import type { FormEvent } from "react";

import {
  ApiError,
  CustomerSignupInputContract,
  CustomerSignupReceiptContract,
  usePublicReleaseCapabilities,
  useCustomerSignup,
  type CustomerSignupReceipt,
} from "@helivanta/api";
import { Button, Field, FormSelectField, RequestFailure, useZodForm } from "@helivanta/ui";
import { TenantLoginCard } from "@/components/login-branding";
import { SignupProgress, type SignupStage } from "@/components/signup-progress";
import { signinForCustomerSignup } from "@/lib/signup-signin";

// The wire contract leaves these fields bare strings; the form checks them, as
// native validation did before #1855. Signup sends no profile: the
// organisation's contact and addresses are entered after sign-in (#1767 D3).
const signupFormSchema = CustomerSignupInputContract.omit({ profile: true }).extend({
  name: z.string().trim().min(1, "Enter your organisation's name."),
  owner: CustomerSignupInputContract.shape.owner.extend({
    givenName: z.string().trim().min(1, "Enter your given name."),
    familyName: z.string().trim().min(1, "Enter your family name."),
    email: z.email("Enter a valid email address."),
  }),
});
const organisationFields = ["name", "kind", "stateCode"] as const;
const inputClass = "h-10 rounded-md border bg-background px-3";

export function SignupForm() {
  const { progress, create, resend, begin } = useCustomerSignup();
  const parsed = CustomerSignupReceiptContract.safeParse(progress.data);
  const [step, setStep] = useState<1 | 2>(1);
  const notStarted = parsed.success && parsed.data.state === "not_started";
  // Read here so the progress indicator only shows over a form that is open.
  const release = usePublicReleaseCapabilities(notStarted);
  // Only the first step is an entry page with the branding story beside it (#1767 D1).
  const entry = notStarted && step === 1;
  const formOpen = notStarted && release.available && !release.isPending && !release.isError;
  // #1937 D2: the form's two steps, then "Check your email". Other states are
  // not signup steps on this page and show no indicator.
  const stage: SignupStage | null = formOpen
    ? step === 1
      ? "organisation"
      : "you"
    : parsed.success && parsed.data.state === "email_action_required"
      ? "verify"
      : null;
  return (
    <TenantLoginCard entry={entry} label="Workspace registration">
      {stage && <SignupProgress current={stage} />}
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">
          Bring your organisation into Helivanta.
        </h1>
        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
          Start with your hospital or independent pharmacy. You can add your team after you sign in.
        </p>
      </div>
      <SignupSteps
        progress={progress}
        parsed={parsed}
        create={create}
        resend={resend}
        begin={begin}
        release={release}
        step={step}
        setStep={setStep}
      />
    </TenantLoginCard>
  );
}

type Signup = ReturnType<typeof useCustomerSignup>;

function SignupSteps({
  progress,
  parsed,
  create,
  resend,
  begin,
  release,
  step,
  setStep,
}: Signup & {
  parsed: ReturnType<typeof CustomerSignupReceiptContract.safeParse>;
  release: ReturnType<typeof usePublicReleaseCapabilities>;
  step: 1 | 2;
  setStep: (step: 1 | 2) => void;
}) {
  const formHeading = useRef<HTMLHeadingElement>(null);
  // A step change moves focus to the new step's heading; the first paint does not.
  const stepChanged = useRef(false);
  // One form across both steps: leaving a step unmounts its inputs but keeps
  // their values, so Back shows every entry again.
  const form = useZodForm(signupFormSchema, {
    name: "",
    kind: "hospital",
    countryCode: "IN",
    stateCode: "MH",
    owner: { givenName: "", familyName: "", email: "" },
  });
  const notStarted = parsed.success && parsed.data.state === "not_started";
  useEffect(() => {
    if (
      begin.isSuccess &&
      release.available &&
      !release.isPending &&
      !release.isError &&
      notStarted
    ) {
      formHeading.current?.focus({ preventScroll: true });
      formHeading.current?.scrollIntoView({ block: "start", behavior: "instant" });
    }
  }, [begin.isSuccess, notStarted, release.available, release.isPending, release.isError]);
  useEffect(() => {
    if (!stepChanged.current) return;
    formHeading.current?.focus({ preventScroll: true });
    formHeading.current?.scrollIntoView({ block: "start", behavior: "instant" });
  }, [step]);
  function goTo(next: 1 | 2) {
    stepChanged.current = true;
    setStep(next);
  }
  function beginAnother() {
    begin.mutate(undefined, {
      onSuccess: () => {
        form.reset();
        stepChanged.current = false;
        setStep(1);
        create.reset();
        resend.reset();
      },
    });
  }
  // One quiet pending state until the first answer, so the card never paints
  // half its controls and then grows (#1767).
  if (progress.isPending) return <PendingCard />;
  if (progress.isError || !parsed.success)
    return (
      <RequestFailure
        message="Workspace setup is unavailable. Try again."
        error={progress.error ?? (!parsed.success ? parsed.error : null)}
        retry={progress.refetch}
      />
    );
  const receipt = parsed.data;
  if (receipt.state !== "not_started")
    return (
      <SignupStatus receipt={receipt} resend={resend} begin={begin} beginAnother={beginAnother} />
    );
  const errors = form.formState.errors;
  if (release.isPending) return <PendingCard />;
  if (release.isError)
    return (
      <RequestFailure
        message="Registration availability could not be verified."
        error={release.error}
        retry={release.refetch}
      />
    );
  if (!release.available) {
    return (
      <p role="status">
        New workspace registration is not available. Existing accounts can still sign in.
      </p>
    );
  }
  async function next(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (await form.trigger([...organisationFields], { shouldFocus: true })) goTo(2);
  }
  const heading = (title: string) => (
    <div className="space-y-1">
      <p id="signup-progress" className="text-sm text-muted-foreground">
        Step {step} of 2
      </p>
      <h2
        ref={formHeading}
        tabIndex={-1}
        aria-describedby="signup-progress"
        className="text-2xl font-medium outline-none"
      >
        {title}
      </h2>
    </div>
  );
  if (step === 1)
    return (
      // Distinct keys: without them React would reuse one step's uncontrolled
      // inputs for the other's and show the wrong entries after Back.
      <form
        key="organisation"
        noValidate
        onSubmit={(event) => void next(event)}
        className="space-y-5"
      >
        {heading("Your organisation")}
        <Field id="signup-name" label="Organisation name" error={errors.name?.message}>
          <input
            className={inputClass}
            id="signup-name"
            autoComplete="organization"
            {...form.register("name")}
          />
        </Field>
        <FormSelectField
          control={form.control}
          name="kind"
          id="signup-kind"
          label="Workspace type"
          options={[
            { value: "hospital", label: "Hospital" },
            { value: "pharmacy", label: "Independent pharmacy" },
          ]}
        />
        <FormSelectField
          control={form.control}
          name="stateCode"
          id="signup-state"
          label="State"
          options={[
            { value: "MH", label: "Maharashtra" },
            { value: "OD", label: "Odisha" },
          ]}
        />
        <Button type="submit" className="w-full">
          Continue
        </Button>
        <a href="/login?start=1" className="block text-center text-sm underline underline-offset-4">
          Sign in to an existing workspace
        </a>
      </form>
    );
  return (
    <form
      key="owner"
      noValidate
      onSubmit={(event) => void form.handleSubmit((values) => create.mutate(values))(event)}
      className="space-y-5"
    >
      {heading("You")}
      <Field id="signup-given" label="Given name" error={errors.owner?.givenName?.message}>
        <input
          className={inputClass}
          id="signup-given"
          autoComplete="given-name"
          {...form.register("owner.givenName")}
        />
      </Field>
      <Field id="signup-family" label="Family name" error={errors.owner?.familyName?.message}>
        <input
          className={inputClass}
          id="signup-family"
          autoComplete="family-name"
          {...form.register("owner.familyName")}
        />
      </Field>
      <Field id="signup-email" label="Owner email" error={errors.owner?.email?.message}>
        <input
          className={inputClass}
          id="signup-email"
          type="text"
          inputMode="email"
          autoComplete="email"
          {...form.register("owner.email")}
        />
      </Field>
      <p className="text-sm text-muted-foreground">
        After email verification, you will own this workspace. Staff, professional credentials and
        operating permissions are set up separately.
      </p>
      {create.error && <p role="alert">We could not submit your workspace. Please try again.</p>}
      {create.isError && (
        <Button type="button" variant="outline" disabled={begin.isPending} onClick={beginAnother}>
          Start a fresh signup
        </Button>
      )}
      <Button type="submit" disabled={create.isPending} className="w-full">
        {create.isPending ? "Submitting…" : "Create workspace"}
      </Button>
      <Button
        type="button"
        variant="outline"
        className="w-full"
        disabled={create.isPending}
        onClick={() => goTo(1)}
      >
        Back
      </Button>
    </form>
  );
}

function SignupStatus({
  receipt,
  resend,
  begin,
  beginAnother,
}: {
  begin: ReturnType<typeof useCustomerSignup>["begin"];
  beginAnother: () => void;
  receipt: CustomerSignupReceipt;
  resend: ReturnType<typeof useCustomerSignup>["resend"];
}) {
  const [signingIn, setSigningIn] = useState(false);
  const [signinFailed, setSigninFailed] = useState(false);
  async function signin() {
    setSigningIn(true);
    setSigninFailed(false);
    try {
      await signinForCustomerSignup(receipt.state === "ready" ? receipt.tenantId : undefined);
    } catch {
      setSigningIn(false);
      setSigninFailed(true);
    }
  }
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus({ preventScroll: true });
    heading.current?.scrollIntoView({ block: "center", behavior: "instant" });
  }, [receipt.state]);

  return (
    <div aria-live="polite" className="space-y-6">
      <div className="space-y-3">
        <h2
          ref={heading}
          tabIndex={-1}
          className="text-2xl font-medium tracking-tight outline-none"
        >
          {receipt.state === "ready"
            ? `${receipt.name} is ready`
            : receipt.state === "needs_support"
              ? "Setup needs a hand"
              : receipt.state === "password_action_required"
                ? "Your email is verified"
                : receipt.state === "email_action_required"
                  ? "Check your email"
                  : "Setting up your workspace"}
        </h2>
        <p className="text-sm leading-relaxed text-muted-foreground">
          {receipt.state === "ready"
            ? "Sign in to finish setting up security and your team."
            : receipt.state === "needs_support"
              ? "Contact support. We've saved everything you entered."
              : receipt.state === "password_action_required"
                ? "Next, set your password. We'll email you a link."
                : receipt.state === "email_action_required"
                  ? "We sent a verification link to your email. Open it to continue."
                  : null}
        </p>
        {receipt.state === "provisioning" && (
          <div className="flex items-start gap-3 text-sm text-muted-foreground">
            <Loader2 aria-hidden className="mt-0.5 size-4 shrink-0 animate-spin" />
            {/* No sign-in promise here: since one-email signup (#1763) the tab
                that opens the email link signs in, not this one (#1767). */}
            <p>This can take up to 2 minutes.</p>
          </div>
        )}
      </div>
      {receipt.state === "ready" && (
        <Button type="button" className="w-full" disabled={signingIn} onClick={() => void signin()}>
          {signingIn ? "Opening sign-in…" : "Open workspace"}
        </Button>
      )}
      {receipt.state === "ready" && (
        <a
          className="block text-sm underline underline-offset-4"
          href={`/login?workspace=${receipt.tenantId}`}
        >
          Save your workspace sign-in link
        </a>
      )}
      {(receipt.state === "email_action_required" ||
        receipt.state === "password_action_required") && (
        <div className="space-y-3">
          {/* Opening the inbox is the next step, so resending is secondary;
              a legacy receipt's password link is still the only way on. */}
          <Button
            type="button"
            variant={receipt.state === "password_action_required" ? undefined : "outline"}
            className="w-full"
            disabled={resend.isPending}
            onClick={() => resend.mutate()}
          >
            {resend.isPending
              ? "Sending…"
              : receipt.state === "password_action_required"
                ? "Send password link"
                : "Resend email"}
          </Button>
          <p className="text-sm text-muted-foreground">Check spam if it hasn&apos;t arrived.</p>
          {resend.isSuccess && (
            <p role="status" className="text-sm text-muted-foreground">
              If this address can receive email, a new link is on its way.
            </p>
          )}
          {resend.error && (
            <p role="alert" className="text-sm text-destructive">
              {emailRequestRefusal(resend.error)}
            </p>
          )}
        </div>
      )}
      {signinFailed && (
        <p role="alert" className="text-sm text-destructive">
          We could not start sign-in. Please try again.
        </p>
      )}
      <div className="space-y-3 border-t border-border pt-5">
        <Button
          type="button"
          variant="outline"
          className="w-full"
          disabled={begin.isPending || signingIn}
          onClick={beginAnother}
        >
          {begin.isPending ? "Opening blank signup…" : "Create another workspace"}
        </Button>
        {begin.isError && (
          <p role="alert">Could not confirm a new signup. Refresh to check your current setup.</p>
        )}

        <a href="/login?start=1" className="block text-center text-sm underline underline-offset-4">
          Sign in to an existing workspace
        </a>
      </div>
    </div>
  );
}

// The email limits are told only when a request is refused (#1762): up front
// they are noise on every screen. Any other failure is a plain retry.
export function emailRequestRefusal(error: unknown): string {
  return error instanceof ApiError && error.status === 429
    ? "You've requested several emails. Try again in about an hour."
    : "We couldn't send the email. Try again.";
}

function PendingCard() {
  return (
    <div role="status" className="flex justify-center py-10">
      <Loader2 aria-hidden className="size-5 animate-spin text-muted-foreground" />
      <span className="sr-only">Loading</span>
    </div>
  );
}
