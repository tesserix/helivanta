"use client";

import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { Button } from "@tesserix/web";
import { Field, RefreshButton, RequestFailure, useZodForm } from "@helivanta/ui";
import {
  ApiError,
  PasswordRecoveryRequestContract,
  PasswordRecoverySubmitContract,
  requestPasswordRecovery,
  adoptPasswordRecovery,
  verifyPasswordRecovery,
  getPasswordRecoveryStatus,
  prepareRecoveryPassword,
  cancelRecoveryPassword,
  submitRecoveryPassword,
  newRecoveryCommandId,
  useApiMutation,
  useApiQuery,
  type PasswordRecoveryStatus,
} from "@helivanta/api";
import type { AuthRequestInfo } from "@/lib/login-client";
import { AccountDiscovery } from "./account-discovery";
import { MfaCodeForm } from "./mfa-code-form";

// The scope prefix that pins an auth request to one Zitadel organisation.
const ORGANIZATION_SCOPE_PREFIX = "urn:zitadel:iam:org:id:";

const emailSchema = PasswordRecoveryRequestContract.pick({ email: true });
const passwordSchema = z
  .object({
    password: PasswordRecoverySubmitContract.shape.password,
    confirm: z.string(),
  })
  .refine((value) => value.password === value.confirm, {
    path: ["confirm"],
    message: "The passwords must match.",
  });

export function PasswordRecovery({ authRequestId }: { authRequestId?: string }) {
  const client = useQueryClient();
  const queryKey = ["password-recovery", authRequestId ?? "retained"];
  // Stays on useQuery: useApiQuery fetches a path without this contract's
  // parse, cannot turn off the provider's read retry, and polls at 3s, not 2s.
  const status = useQuery({
    queryKey,
    queryFn: getPasswordRecoveryStatus,
    retry: false,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchInterval: (query) =>
      ["processing", "applied"].includes(query.state.data?.state ?? "") ? 2000 : false,
  });
  const [delivered, setDelivered] = useState(false);
  const [verified, setVerified] = useState(false);
  const [code, setCode] = useState("");
  const [problem, setProblem] = useState<string>();
  const [uncertain, setUncertain] = useState(false);
  const [freshCommand, setFreshCommand] = useState<string>();
  const command = useRef<string | undefined>(undefined);
  const delivery = useRef<{ request_id: string; email: string } | undefined>(undefined);
  const [deliveryUncertain, setDeliveryUncertain] = useState(false);
  const [hasDelivery, setHasDelivery] = useState(false);
  const password = useRef("");
  const proofCode = useRef("");
  const busy = useRef(false);
  const emailForm = useZodForm(emailSchema, { email: "" });
  // A scoped request names its organisation; an unscoped one proves the mailbox
  // first and then chooses the account (#1939). Same read the sign-in card makes.
  const authRequest = useApiQuery<AuthRequestInfo>(
    ["auth-login-request", authRequestId ?? ""],
    `/auth/login/request/${encodeURIComponent(authRequestId ?? "")}`,
    { enabled: Boolean(authRequestId), retry: false },
  );
  const scoped = authRequest.data?.scope.some((scope) =>
    scope.startsWith(ORGANIZATION_SCOPE_PREFIX),
  );
  // One request ID per chosen tenant, so a retry after a lost response is the
  // same owner command.
  const adoption = useRef<{ tenant: string; request_id: string } | undefined>(undefined);
  const [adoptTried, setAdoptTried] = useState(false);
  // The status receipt the page last prepared for, so one receipt is never
  // prepared twice (Strict Mode's second effect run included, #1947 D1).
  const preparedFor = useRef(0);
  // The state the automatic prepare started from; a ref, so the command's
  // variables stay empty like every other recovery command's.
  const preparedFrom = useRef<PasswordRecoveryStatus["state"] | undefined>(undefined);
  // A prepare that answered without a prepared command: the next one waits
  // for the person's Check again instead of repeating on its own.
  const [prepareStalled, setPrepareStalled] = useState(false);
  // The new form follows a refused password, so it keeps the refusal above it.
  const [afterRefusal, setAfterRefusal] = useState(false);
  const replacementForm = useZodForm(passwordSchema, { password: "", confirm: "" });
  useEffect(
    () => () => {
      password.current = "";
      proofCode.current = "";
    },
    [],
  );

  async function beforeCommand() {
    setProblem(undefined);
    await client.cancelQueries({ queryKey });
  }
  function begin() {
    if (busy.current || status.isFetching) return false;
    busy.current = true;
    return true;
  }
  function receipt(value: PasswordRecoveryStatus) {
    client.setQueryData(queryKey, value);
    setUncertain(false);
  }
  function settled() {
    busy.current = false;
  }
  // Every command renders its own outcome in `problem`, so none also toasts.
  // beforeCommand runs first inside each command, where onMutate ran it before.
  const mail = useApiMutation(
    async () => {
      await beforeCommand();
      if (!authRequestId || !delivery.current) throw new Error("missing recovery intent");
      return requestPasswordRecovery({ auth_request_id: authRequestId, ...delivery.current });
    },
    {
      suppressErrorToast: true,
      onSuccess: () => {
        setDelivered(true);
        setDeliveryUncertain(false);
        settled();
      },
      onError: (error) => {
        setDeliveryUncertain(true);
        setProblem(
          error instanceof ApiError && error.status === 429
            ? "You've asked for too many codes. Wait a while, then try again. You can ask for up to three codes an hour and ten a day."
            : "We couldn't confirm the code was sent. Try sending it again before asking for a new code.",
        );
        settled();
      },
    },
  );
  const proof = useApiMutation(
    async () => {
      await beforeCommand();
      const transientCode = proofCode.current;
      proofCode.current = "";
      const verifiedReceipt = await verifyPasswordRecovery(transientCode);
      // Awaited inside the command, as onSuccess awaited it, so the command
      // stays pending until the verified status has been read.
      await client.invalidateQueries({ queryKey });
      return verifiedReceipt;
    },
    {
      suppressErrorToast: true,
      onSuccess: () => {
        setVerified(true);
        setCode("");
        settled();
      },
      onError: () => {
        setCode("");
        setProblem(
          "The code could not be verified. Check the eight digits or request a new code if it expired.",
        );
        settled();
      },
    },
  );
  // tenant is "" for a scoped request, which names its own organisation.
  const adopt = useApiMutation(
    async (tenant: string) => {
      if (!authRequestId) throw new Error("missing sign-in request");
      if (adoption.current?.tenant !== tenant) {
        adoption.current = { tenant, request_id: newRecoveryCommandId() };
      }
      const adopted = await adoptPasswordRecovery({
        auth_request_id: authRequestId,
        request_id: adoption.current.request_id,
        ...(tenant ? { tenant_id: tenant } : {}),
      });
      await client.invalidateQueries({ queryKey });
      return adopted;
    },
    {
      suppressErrorToast: true,
      onSuccess: () => {
        setVerified(true);
        setAdoptTried(true);
      },
      // A scoped page without a usable proof falls back to its own code.
      onError: () => setAdoptTried(true),
    },
  );
  const noRetainedRecovery = status.error instanceof ApiError && status.error.status === 404;
  // A scoped page first uses a still-valid recovery-purpose proof from this
  // browser; a Find-my-accounts sign-in code never qualifies (owner D4).
  const startAdoption = adopt.mutate;
  const adoptIdle = adopt.isIdle;
  useEffect(() => {
    if (scoped && noRetainedRecovery && !adoptTried && adoptIdle) startAdoption("");
  }, [scoped, noRetainedRecovery, adoptTried, adoptIdle, startAdoption]);
  const prepare = useApiMutation(
    async () => {
      await beforeCommand();
      const from = preparedFrom.current;
      return { value: await prepareRecoveryPassword(command.current!), from };
    },
    {
      suppressErrorToast: true,
      onSuccess: ({ value, from }) => {
        receipt(value);
        // A receipt prepare itself produced is never a reason to prepare again.
        preparedFor.current = client.getQueryState(queryKey)?.dataUpdatedAt ?? 0;
        setPrepareStalled(value.state !== "prepared");
        setAfterRefusal(from === "refused");
        setFreshCommand(value.state === "prepared" ? command.current : undefined);
        settled();
      },
      onError: () => {
        setUncertain(true);
        setProblem(
          "We couldn't confirm whether that worked. Select Check again before you continue.",
        );
        settled();
      },
    },
  );
  const cancel = useApiMutation(
    async () => {
      await beforeCommand();
      return cancelRecoveryPassword(command.current);
    },
    {
      suppressErrorToast: true,
      onSuccess: (value) => {
        receipt(value);
        command.current = undefined;
        setFreshCommand(undefined);
        settled();
      },
      onError: () => {
        setUncertain(true);
        setProblem(
          "We couldn't cancel it. Select Check again: your new password may already be saving.",
        );
        settled();
      },
    },
  );
  const submit = useApiMutation(
    async () => {
      await beforeCommand();
      const transientPassword = password.current;
      password.current = "";
      if (!command.current || !transientPassword) throw new Error("missing prepared password");
      return submitRecoveryPassword({ command_id: command.current, password: transientPassword });
    },
    {
      suppressErrorToast: true,
      onSuccess: (value) => {
        receipt(value);
        password.current = "";
        settled();
      },
      onError: () => {
        setUncertain(true);
        setProblem(
          "We couldn't confirm whether that worked. Select Check again before you continue. Your password won't be sent again automatically.",
        );
        password.current = "";
        settled();
      },
    },
  );
  const pending =
    mail.isPending || proof.isPending || prepare.isPending || cancel.isPending || submit.isPending;
  const state = status.isError ? undefined : status.data?.state;
  const unknownCommand =
    status.error instanceof ApiError && status.error.code === "password_recovery_command_unknown";
  const readUnavailable =
    status.isError && !(status.error instanceof ApiError && status.error.status === 404);
  const knownTerminal = state === "completed" || state === "refused" || state === "cancelled";
  const unresolved = uncertain && !knownTerminal;
  const login = authRequestId
    ? `/login?authRequest=${encodeURIComponent(authRequestId)}`
    : "/login";

  // The new-password form follows the code without a click (#1947 D1):
  // "Choose a new password" decided nothing. One prepare per status receipt,
  // through the same busy guard every command uses, and never while a
  // command's outcome is uncertain: that waits for Check again (#1856).
  const preparable =
    (state === "ready" || state === "refused" || state === "cancelled") &&
    !unresolved &&
    !freshCommand;
  const receiptAt = preparable ? status.dataUpdatedAt : 0;
  const startPrepare = prepare.mutate;
  const fetching = status.isFetching;
  useEffect(() => {
    if (!receiptAt || !state || preparedFor.current === receiptAt || pending) return;
    if (busy.current || fetching) return;
    busy.current = true;
    preparedFor.current = receiptAt;
    command.current = newRecoveryCommandId();
    preparedFrom.current = state;
    startPrepare();
  }, [receiptAt, state, pending, fetching, startPrepare]);

  function send(email: string, resend = false) {
    if (!begin()) return;
    if (!delivery.current || delivery.current.email !== email || (resend && !deliveryUncertain)) {
      delivery.current = { request_id: newRecoveryCommandId(), email };
    }
    setHasDelivery(true);
    mail.mutate();
  }
  const refresh = (
    <RefreshButton
      refresh={() => status.refetch()}
      error={status.error}
      busy={pending || status.isFetching}
    >
      Check again
    </RefreshButton>
  );

  let content;
  if (status.isPending || status.isFetching || pending) {
    content = (
      <p role="status">
        {submit.isPending ? "Submitting your password securely…" : "Checking recovery securely…"}
      </p>
    );
  } else if (readUnavailable && !unknownCommand && !unresolved) {
    content = (
      <p>We can&apos;t see where your recovery is up to. Select Check again before you continue.</p>
    );
  } else if (state === "completed") {
    // One way on (#1947 D1): the heading says "Password updated".
    content = (
      <>
        <p>Sign in with your new password and your usual verification method.</p>
        <Button asChild size="lg" className="w-full">
          <a href={login}>Sign in</a>
        </Button>
      </>
    );
  } else if (freshCommand && state === "prepared" && !unresolved) {
    content = (
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) =>
          void replacementForm.handleSubmit((values) => {
            if (!begin()) return;
            password.current = values.password;
            replacementForm.reset();
            setFreshCommand(undefined);
            setUncertain(true);
            submit.mutate();
          })(event)
        }
      >
        {afterRefusal && (
          <p role="alert">
            That password doesn’t meet your organisation’s password policy. Choose another one.
          </p>
        )}
        {/* PasswordRecoverySubmitContract bounds the password at 200 characters, not maxLength. */}
        <Field
          id="recovery-password"
          label="New password"
          error={
            replacementForm.formState.errors.password
              ? "Enter a new password using up to 200 characters."
              : undefined
          }
        >
          <input
            id="recovery-password"
            className="w-full rounded-md border p-3"
            type="password"
            autoComplete="new-password"
            {...replacementForm.register("password")}
          />
        </Field>
        <Field
          id="recovery-confirm"
          label="Confirm new password"
          error={replacementForm.formState.errors.confirm ? "The passwords must match." : undefined}
        >
          <input
            id="recovery-confirm"
            className="w-full rounded-md border p-3"
            type="password"
            autoComplete="new-password"
            {...replacementForm.register("confirm")}
          />
        </Field>
        <p className="text-sm text-muted-foreground">
          Your organisation’s password policy applies.
        </p>
        <Button type="submit" size="lg" className="w-full">
          Set new password
        </Button>
      </form>
    );
  } else if (
    state === "prepared" ||
    state === "processing" ||
    state === "applied" ||
    state === "unconfirmed" ||
    unresolved ||
    unknownCommand
  ) {
    content = (
      <>
        <p>
          {state === "prepared"
            ? "You started a new password but it wasn't saved. Cancel it to start again."
            : "Your new password is still being saved. Select Check again, or try signing in with it. If this doesn't clear, contact your organisation's administrator."}
        </p>
        {refresh}
        {(state === "prepared" || unknownCommand) && (
          <Button
            variant="outline"
            onClick={() => {
              if (begin()) cancel.mutate();
            }}
          >
            Cancel and start again
          </Button>
        )}
        <a className="text-primary underline" href={login}>
          Return to sign in
        </a>
      </>
    );
  } else if (state === "locked") {
    content = (
      <>
        <p role="alert">
          This account is locked. Contact your organisation&apos;s administrator. If you own the
          workspace, contact Helivanta support.
        </p>
        {refresh}
      </>
    );
  } else if (state === "ready" || state === "refused" || state === "cancelled") {
    // The effect above prepares this receipt; the form replaces this line.
    content = prepareStalled ? (
      <>
        <p>Your email is verified. Select Check again to continue.</p>
        {refresh}
      </>
    ) : (
      <p role="status">Checking recovery securely…</p>
    );
  } else if (verified) {
    content = (
      <>
        <p>Your email is verified. Select Check again to continue.</p>
        {refresh}
      </>
    );
  } else if (delivered) {
    content = (
      <>
        <p>
          Check your email for an eight-digit code. Codes expire after ten minutes and allow five
          verification attempts.
        </p>
        <MfaCodeForm
          length={8}
          value={code}
          onValueChange={setCode}
          onSubmit={(value) => {
            if (!begin()) return;
            proofCode.current = value;
            setCode("");
            proof.mutate();
          }}
          label="Recovery email code"
        />
        {/* The limits are in the 429 refusal, not on every screen (#1947 D2).
            An uncertain send keeps its retry, which reuses the delivery ID. */}
        {hasDelivery && deliveryUncertain ? (
          <Button
            variant="outline"
            className="w-full"
            onClick={() => send(delivery.current!.email, true)}
          >
            Try sending again
          </Button>
        ) : (
          <p className="text-center text-muted-foreground">
            Didn&apos;t get it?{" "}
            <button
              type="button"
              className="font-medium underline underline-offset-4"
              onClick={() =>
                hasDelivery ? send(delivery.current!.email, true) : setDelivered(false)
              }
            >
              Send a new code
            </button>
          </p>
        )}
      </>
    );
  } else if (authRequestId && (authRequest.isPending || (scoped && !adoptTried))) {
    content = <p role="status">Checking recovery securely…</p>;
  } else if (authRequestId && authRequest.isError) {
    content = (
      <p>
        Start sign-in, then select Forgot password?{" "}
        <a className="text-primary underline" href="/login">
          Start sign-in
        </a>
      </p>
    );
  } else if (authRequestId && !scoped) {
    // One emailed code, then the account: chosen for the person when there is
    // only one (#1939). Adoption is not part of `pending`, so a refused choice
    // keeps the chooser and its error in place.
    content = (
      <AccountDiscovery
        purpose="password_recovery"
        onSelect={(tenant) => adopt.mutateAsync(tenant)}
      />
    );
  } else if (authRequestId) {
    content = (
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => void emailForm.handleSubmit((values) => send(values.email))(event)}
      >
        <p>
          Enter the email for your account in this organisation. We&apos;ll send a code to check
          it&apos;s yours.
        </p>
        <Field
          id="recovery-email"
          label="Email"
          error={emailForm.formState.errors.email ? "Enter a valid email address." : undefined}
        >
          {/* Text, not type="email": the contract's zod rule validates, not the browser. */}
          <input
            id="recovery-email"
            className="w-full rounded-md border p-3"
            type="text"
            inputMode="email"
            autoComplete="email"
            {...emailForm.register("email")}
          />
        </Field>
        <Button type="submit" size="lg" className="w-full">
          Send recovery code
        </Button>
        <Button variant="ghost" type="button" onClick={() => setDelivered(true)}>
          I already have a recovery code
        </Button>
      </form>
    );
  } else {
    content = (
      <p>
        Start sign-in, then select Forgot password?{" "}
        <a className="text-primary underline" href="/login">
          Start sign-in
        </a>
      </p>
    );
  }
  return (
    <div className="space-y-5 text-sm">
      {/* The heading names the step (#1947 D8). */}
      <h1 className="text-2xl font-semibold">
        {state === "completed" ? "Password updated" : "Recover your password"}
      </h1>
      {problem && (
        <p role="alert" className="text-destructive">
          {problem}
        </p>
      )}
      {readUnavailable && (
        <RequestFailure
          error={status.error}
          message="We couldn't check your recovery. Your password hasn't been changed."
          retry={() => status.refetch()}
          busy={pending || status.isFetching}
        />
      )}
      {content}
      {!status.data &&
        !status.isPending &&
        !unknownCommand &&
        (delivered && status.error instanceof ApiError && status.error.status === 404 ? (
          <RequestFailure
            error={status.error}
            refused="We can't see your verified code yet. If you've already entered it, select Check again."
            message="Recovery status could not be checked."
            recheck="Check again"
            retry={() => status.refetch()}
            busy={pending || status.isFetching}
          />
        ) : (
          refresh
        ))}
      {state !== "completed" && (
        <a className="block text-muted-foreground underline" href={login}>
          Back to sign in
        </a>
      )}
    </div>
  );
}
