"use client";

import { useId, useState } from "react";
import {
  Badge,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
} from "@tesserix/web";
import { Field, RequestFailure, useZodForm } from "@helivanta/ui";
import {
  ApiError,
  Can,
  StaffMFAResetInputContract,
  capabilityForPanel,
  newStaffMFARecoveryCommandId,
  readStaffAccountLockState,
  readStaffMFAReviewContext,
  unlockStaffAccount,
  useApiMutation,
  useApiQuery,
  useReleaseCapabilities,
  type StaffMFARecoveryScope,
  type StaffMFAResetInput,
} from "@helivanta/api";

type Link = { id: string; version: number; subject: string };
type Props = {
  scope: StaffMFARecoveryScope;
  link?: Link;
  /** Queries that show this Staff record, refreshed after every unlock answer. */
  refresh: unknown[][];
};
// The reason follows the authenticator reset's rules (#855 D2).
const reasonSchema = StaffMFAResetInputContract.pick({ reason: true });
const refused = "You can't unlock this account";

/**
 * Locked badge and Unlock account (#855 D5) on an active reviewed account
 * link, for a tenant administrator. The badge shows only when the identity
 * owner reports the account locked; the action also needs the server's
 * ordinary-member rule, so a locked owner shows the badge alone. A lock-state
 * read that fails shows neither: never offer an unlock that cannot be
 * confirmed as needed. The server enforces unlock authority regardless.
 */
export function StaffAccountUnlock(props: Props) {
  const release = useReleaseCapabilities();
  const { link, scope } = props;
  if (!release.available(capabilityForPanel("staff.accounts.unlock"))) return null;
  if (!link || link.subject === scope.subject) return null;
  return (
    <Can permission="iam.member.manage">
      <LockState {...props} link={link} />
    </Can>
  );
}

export const staffAccountLockStateKey = (scope: StaffMFARecoveryScope) => [
  "staff-account-lock-state",
  scope.tenantId,
  scope.subject,
  scope.employerKind,
  scope.employerId,
  scope.staffId,
];

function LockState(props: Props & { link: Link }) {
  const [open, setOpen] = useState(false);
  const state = useApiQuery(
    [...staffAccountLockStateKey(props.scope), props.link.id, props.link.version],
    "",
    {
      fetcher: (signal) => readStaffAccountLockState(props.scope, signal),
      retry: false,
      refetchOnWindowFocus: false,
    },
  );
  // A failed refetch keeps the old data but not success: show nothing then.
  const locked = state.isSuccess && state.data.locked;
  return (
    <>
      {locked && (
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="secondary">Locked</Badge>
          {state.data.unlockable && (
            <Button variant="outline" onClick={() => setOpen(true)}>
              Unlock account
            </Button>
          )}
        </div>
      )}
      {/* Mounted outside the gate, so a refreshed lock state cannot drop a
          dialog that still holds an unconfirmed command (#855 M2). */}
      {open && (
        <UnlockDialog
          {...props}
          refresh={[...props.refresh, staffAccountLockStateKey(props.scope)]}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function UnlockDialog({
  scope,
  link,
  refresh,
  onClose,
}: Props & { link: Link; onClose: () => void }) {
  const id = useId();
  const form = useZodForm(reasonSchema, { reason: "" });
  // A retry after an unconfirmed answer must resend the same command (D3).
  const [retained, setRetained] = useState<StaffMFAResetInput | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const context = useApiQuery(
    [
      "staff-mfa-review",
      scope.tenantId,
      scope.subject,
      scope.employerKind,
      scope.employerId,
      scope.staffId,
    ],
    "",
    {
      fetcher: (signal) => readStaffMFAReviewContext(scope, signal),
      staleTime: 0,
      gcTime: 0,
      retry: false,
      refetchOnWindowFocus: false,
    },
  );
  const unlock = useApiMutation((input: StaffMFAResetInput) => unlockStaffAccount(scope, input), {
    suppressErrorToast: true,
    invalidate: refresh,
    invalidateOnError: true,
    successToast: (receipt) =>
      receipt.result === "completed"
        ? "Account unlocked"
        : receipt.result === "not_locked"
          ? "This account is not locked"
          : undefined,
    onSuccess: (receipt) => {
      setRetained(null);
      if (receipt.result === "completed" || receipt.result === "not_locked") onClose();
      else setMessage(refused);
    },
    onError: (error) => {
      const retry = !(error instanceof ApiError) || error.status >= 500;
      if (!retry) setRetained(null);
      setMessage(
        error instanceof ApiError && error.status < 500
          ? error.message
          : "The unlock could not be confirmed. Try again; retrying is safe.",
      );
    },
  });
  const pending = retained !== null;
  return (
    <Dialog open onOpenChange={(next) => !next && !unlock.isPending && onClose()}>
      <DialogContent>
        <form
          noValidate
          aria-label="Unlock account"
          className="space-y-4"
          onSubmit={form.handleSubmit(({ reason }) => {
            if (!context.data?.active) return;
            const input =
              retained ??
              StaffMFAResetInputContract.parse({
                commandId: newStaffMFARecoveryCommandId(),
                expectedLinkId: link.id,
                expectedLinkVersion: link.version,
                expectedStaffVersion: context.data.staffVersion,
                reason,
              });
            setMessage(null);
            setRetained(input);
            unlock.mutate(input);
          })}
        >
          <DialogHeader>
            <DialogTitle>Unlock account</DialogTitle>
            <DialogDescription>
              {context.data
                ? `${context.data.name} can sign in again straight away. Their password and authenticator stay the same.`
                : "Checking the current Staff record…"}
            </DialogDescription>
          </DialogHeader>
          {context.isError && (
            <RequestFailure
              message="Could not verify the current Staff record."
              retry={context.refetch}
              error={context.error}
            />
          )}
          {context.data && !context.data.active && (
            <p role="alert">Only active Staff accounts can be unlocked.</p>
          )}
          <Field id={`${id}-reason`} label="Reason" error={form.formState.errors.reason?.message}>
            <Input
              id={`${id}-reason`}
              disabled={pending || unlock.isPending}
              aria-invalid={!!form.formState.errors.reason}
              {...form.register("reason")}
            />
          </Field>
          {message && <p role="alert">{message}</p>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={unlock.isPending}>
              Cancel
            </Button>
            <Button type="submit" disabled={unlock.isPending || !context.data?.active}>
              Unlock account
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
