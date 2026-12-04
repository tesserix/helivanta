"use client";

import { useEffect, useRef, useState } from "react";
import {
  ApiError,
  AccountDiscoveryCodeContract,
  AccountDiscoveryRequestContract,
  getAccountChoices,
  requestAccountCode,
  useApiMutation,
  verifyAccountCode,
  type AccountDiscoveryChoice,
} from "@helivanta/api";
import { Button, Field, useZodForm } from "@helivanta/ui";
import { MfaCodeForm } from "./mfa-code-form";

type Props = {
  onSelect: (tenantId: string, email?: string) => Promise<unknown>;
};

// A quiet text action, styled like the auth cards' links (#1947 D8).
const QUIET_ACTION =
  "font-medium underline underline-offset-4 disabled:pointer-events-none disabled:opacity-50";

// The unscoped Forgot-password step (#1939): one emailed code, then the
// account. The code is mailed as the reset message and only such a proof can
// be adopted for a reset. The finder that also used this is no longer a
// sign-in page (#1947 D4), so recovery is its only purpose.
export function AccountDiscovery({ onSelect }: Props) {
  const [phase, setPhase] = useState<"email" | "code" | "choices">("email");
  const [choices, setChoices] = useState<AccountDiscoveryChoice[]>([]);
  const emailForm = useZodForm(AccountDiscoveryRequestContract, { email: "" });
  const [code, setCode] = useState("");
  const [codeError, setCodeError] = useState<string | undefined>();
  const send = useApiMutation((email: string) => requestAccountCode(email, "password_recovery"), {
    suppressErrorToast: true,
    onSuccess: () => {
      setCode("");
      setCodeError(undefined);
      setPhase("code");
    },
  });
  async function choose(tenantId: string) {
    return onSelect(tenantId, emailForm.getValues("email") || undefined);
  }
  async function loadChoices() {
    const result = await getAccountChoices();
    setChoices(result.accounts);
    setPhase("choices");
    if (result.accounts.length === 1) await choose(result.accounts[0].tenantId);
    return result;
  }
  const verify = useApiMutation(
    async (code: string) => {
      await verifyAccountCode(code);
      return loadChoices();
    },
    { suppressErrorToast: true },
  );
  const select = useApiMutation(choose, { suppressErrorToast: true });
  const pending = send.isPending || verify.isPending || select.isPending;
  const error = send.error ?? verify.error ?? select.error;

  // Focus follows the phase (#1854 D2): the pressed button unmounts with its
  // phase. The email and code phases have no heading of their own, so their
  // field takes focus; MfaCodeForm focuses its first digit when it mounts.
  const choicesHeading = useRef<HTMLHeadingElement>(null);
  const focusedFor = useRef(phase);
  useEffect(() => {
    if (focusedFor.current === phase) return;
    focusedFor.current = phase;
    if (phase === "email") emailForm.setFocus("email");
    if (phase === "choices") choicesHeading.current?.focus();
  }, [phase, emailForm]);

  return (
    <div className="space-y-4">
      {phase === "email" ? (
        <form
          noValidate
          onSubmit={emailForm.handleSubmit(({ email }) => send.mutate(email))}
          className="space-y-4"
        >
          <Field
            id="account-email"
            label="Email"
            error={emailForm.formState.errors.email ? "Enter a valid email address." : undefined}
          >
            <input
              id="account-email"
              type="text"
              inputMode="email"
              autoComplete="email"
              disabled={pending}
              className="w-full rounded-md border bg-background px-3 py-2"
              {...emailForm.register("email")}
            />
          </Field>
          <p className="text-sm text-muted-foreground">
            Enter the email for your account. We&apos;ll send a code to check it&apos;s yours.
          </p>
          <Button type="submit" size="lg" className="w-full" disabled={pending}>
            {pending ? "Sending code…" : "Send code"}
          </Button>
        </form>
      ) : phase === "code" ? (
        <>
          <p className="text-sm text-muted-foreground">
            Check your email for an eight-digit code. It expires in ten minutes.
          </p>
          {/* Submits only a complete eight-digit code; the contract check is
              kept so nothing else can reach the request. */}
          <MfaCodeForm
            length={8}
            value={code}
            onValueChange={(next) => {
              setCode(next);
              setCodeError(undefined);
            }}
            onSubmit={(submitted) => {
              if (!AccountDiscoveryCodeContract.safeParse({ code: submitted }).success) {
                setCodeError("Enter the eight-digit code from your email.");
                return;
              }
              verify.mutate(submitted);
            }}
            loading={pending}
            error={codeError}
            label="Email verification code"
            submitLabel={verify.isPending ? "Verifying…" : "Verify"}
          />
          {/* One quiet resend line and one back link (#1947 D2). "Show my
              accounts again" is gone: before a verified code it could only
              be refused. */}
          <p className="text-center text-sm text-muted-foreground">
            Didn&apos;t get it?{" "}
            <button
              type="button"
              className={QUIET_ACTION}
              disabled={pending}
              onClick={() => {
                verify.reset();
                send.mutate(emailForm.getValues("email"));
              }}
            >
              Send a new code
            </button>
          </p>
          <button
            type="button"
            className={`block w-full text-center text-sm text-muted-foreground ${QUIET_ACTION}`}
            disabled={pending}
            onClick={() => {
              send.reset();
              verify.reset();
              setPhase("email");
            }}
          >
            Use another email
          </button>
        </>
      ) : (
        <>
          <h2 ref={choicesHeading} tabIndex={-1} className="text-lg font-semibold">
            Choose an account
          </h2>
          {choices.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No eligible Helivanta accounts are available. Use another email, contact your
              organisation’s administrator, or{" "}
              <a href="/signup" className="underline">
                register your organisation
              </a>
              .
            </p>
          ) : (
            <div className="space-y-2">
              {choices.map((choice) => (
                <Button
                  key={choice.tenantId}
                  variant="outline"
                  className="h-auto w-full justify-start whitespace-normal py-3 text-left"
                  disabled={pending}
                  onClick={() => select.mutate(choice.tenantId)}
                >
                  <span>
                    <span className="block font-medium">{choice.name}</span>
                    <span className="block text-sm text-muted-foreground">{choice.account}</span>
                  </span>
                </Button>
              ))}
            </div>
          )}
          <p className="text-sm text-muted-foreground">
            Each account uses its own password and two-step verification.
          </p>
          <button
            type="button"
            className={`block w-full text-center text-sm text-muted-foreground ${QUIET_ACTION}`}
            disabled={pending}
            onClick={() => {
              select.reset();
              send.reset();
              verify.reset();
              setChoices([]);
              setPhase("email");
            }}
          >
            Use another email
          </button>
        </>
      )}
      {error ? (
        <p role="alert" className="text-sm text-destructive">
          {/* Only the API's own wording; a fetch or redirect failure is not ours. */}
          {error instanceof ApiError ? error.message : "Check your connection and try again."}
        </p>
      ) : null}
    </div>
  );
}
