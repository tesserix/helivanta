"use client";

import { Controller } from "@helivanta/ui";
import { useId, useState } from "react";
import { Button, Input } from "@tesserix/web";
import {
  IndependentLinkInputContract,
  IndependentLinkDecisionInputContract,
  proposeIndependentStaffLink,
  recoverIndependentStaffProposal,
  decideIndependentStaffLink,
  recoverIndependentStaffCommand,
  newIndependentStaffLinkId,
  independentStaffLinksKey,
  useIndependentStaffLinksPage,
  useApiMutation,
  type IndependentStaffScope,
  type IndependentLinkInput,
  type IndependentLinkDecisionInput,
  type IndependentLinkView,
} from "@helivanta/api";
import {
  AccountName,
  MemberAccountSelect,
  Field,
  Panel,
  RequestFailure,
  formatDateTime,
  useZodForm,
} from "@helivanta/ui";

import { StaffMFARecoveryPanel } from "./staff-mfa-recovery";
import { StaffAccountUnlock } from "./staff-account-unlock";

import { StaffAccountInitiation } from "./staff-account-initiation";
import { StaffSignIn } from "./staff-sign-in";

type Props = {
  scope: IndependentStaffScope;
  staffVersion: number;
  canManage: boolean;
  canReview: boolean;
  canInitiate?: boolean;
};
export function IndependentStaffLinks(props: Props) {
  const { scope } = props;
  return (
    <Links
      key={`${scope.tenantId}:${scope.subject}:${scope.employerKind}:${scope.employerId}:${scope.staffId}:${props.staffVersion}`}
      {...props}
    />
  );
}
function Links({ scope, staffVersion, canManage, canReview, canInitiate }: Props) {
  const [cursor, setCursor] = useState<string | null>(null);
  const query = useIndependentStaffLinksPage(scope, cursor);
  const active = query.data?.data.filter((row) => row.link.status === "active") ?? [];
  return (
    <>
      <StaffMFARecoveryPanel
        scope={scope}
        link={active.length === 1 ? active[0].link : undefined}
      />
      <StaffAccountUnlock
        scope={scope}
        link={active.length === 1 ? active[0].link : undefined}
        refresh={[independentStaffLinksKey(scope)]}
      />
      {query.isPending ? (
        <p role="status">Loading reviewed accounts…</p>
      ) : query.isError ? (
        <RequestFailure
          message="Could not verify current Staff account-link access."
          retry={query.refetch}
          error={query.error}
        />
      ) : (
        <LinkPage
          {...{ scope, staffVersion, canManage, canReview, canInitiate, cursor, setCursor }}
          result={query.data}
        />
      )}
    </>
  );
}
function LinkPage({
  scope,
  staffVersion,
  canManage,
  canReview,
  canInitiate,
  cursor,
  setCursor,
  result,
}: Props & {
  cursor: string | null;
  setCursor: (value: string | null) => void;
  result: NonNullable<ReturnType<typeof useIndependentStaffLinksPage>["data"]>;
}) {
  const [busy, setBusy] = useState(false);
  const [initiating, setInitiating] = useState(false);
  const [newSubject, setNewSubject] = useState("");
  const [joinedReason, setJoinedReason] = useState("");
  const live = result.data.some((row) => ["pending", "active"].includes(row.link.status));
  const active = result.data.filter((row) => row.link.status === "active");
  return (
    <Panel className="mt-6 space-y-5">
      {!cursor && (
        <StaffSignIn
          scope={scope}
          activeSubject={active.length === 1 ? active[0].link.subject : undefined}
          linkHeld={live}
          staffActive={canManage}
          canManage={canManage && !!canInitiate}
          onConfirmLink={(subject, joinedAt) => {
            setNewSubject(subject);
            setJoinedReason(`Joined from invitation on ${formatDateTime(joinedAt)}`);
          }}
        />
      )}
      <div>
        <h3 className="font-semibold">Reviewed accounts</h3>
        <p className="text-sm text-muted-foreground">
          Link a verified account to this Staff member. Operating duties are assigned separately.
        </p>
      </div>
      {result.data.length === 0 ? (
        <p>No account links on this page.</p>
      ) : (
        <ul className="space-y-5">
          {result.data.map((row) => (
            <li key={row.link.id}>
              <AccountLink
                {...{ scope, staffVersion, canManage, canReview, row, busy }}
                onPending={setBusy}
              />
            </li>
          ))}
        </ul>
      )}
      {canManage &&
        canInitiate &&
        !cursor &&
        !result.data.some((row) => ["pending", "active"].includes(row.link.status)) &&
        !newSubject &&
        (initiating ? (
          <StaffAccountInitiation
            scope={scope}
            onEnrolled={(subject) => {
              setNewSubject(subject);
              setInitiating(false);
            }}
          />
        ) : (
          <Button variant="outline" disabled={busy} onClick={() => setInitiating(true)}>
            Set up new staff login
          </Button>
        ))}
      {canManage && !cursor && !initiating && (
        <Propose
          key={newSubject || "existing"}
          initialSubject={newSubject}
          initialReason={joinedReason}
          {...{ scope, staffVersion, busy }}
          onPending={setBusy}
          hasLiveLink={result.data.some((row) => ["pending", "active"].includes(row.link.status))}
        />
      )}
      <nav aria-label="Staff account link pages" className="flex gap-3">
        {cursor && (
          <Button variant="outline" disabled={busy} onClick={() => setCursor(null)}>
            First accounts page
          </Button>
        )}
        {result.page.has_more && result.page.next_cursor && (
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => setCursor(result.page.next_cursor)}
          >
            Next accounts page
          </Button>
        )}
      </nav>
    </Panel>
  );
}
type PendingControl = { busy: boolean; onPending: (pending: boolean) => void };
function Propose({
  scope,
  staffVersion,
  busy,
  onPending,
  hasLiveLink,
  initialSubject = "",
  initialReason = "",
}: Pick<Props, "scope" | "staffVersion"> &
  PendingControl & { hasLiveLink: boolean; initialSubject?: string; initialReason?: string }) {
  const id = useId();
  const [pending, setPending] = useState<{ id: string; input: IndependentLinkInput } | null>(null);
  const [notice, setNotice] = useState("");
  const form = useZodForm(IndependentLinkInputContract, {
    expected_staff_version: staffVersion,
    subject: initialSubject,
    reason: initialReason,
  });
  const success = () => {
    setPending(null);
    onPending(false);
    setNotice("Account proposal recorded. Independent review is required.");
    form.reset();
  };
  const write = useApiMutation(
    (value: NonNullable<typeof pending>) =>
      proposeIndependentStaffLink(scope, value.id, value.input),
    { onSuccess: success, invalidate: [independentStaffLinksKey(scope)], suppressErrorToast: true },
  );
  const recover = useApiMutation(
    async () => {
      if (!pending) throw new Error("No retained account proposal.");
      return recoverIndependentStaffProposal(scope, pending.id, pending.input);
    },
    { onSuccess: success, invalidate: [independentStaffLinksKey(scope)], suppressErrorToast: true },
  );
  if (hasLiveLink && !pending && !notice) return null;
  return (
    <div className="space-y-3">
      {notice && <p role="status">{notice}</p>}
      {(!hasLiveLink || pending) && (
        <form
          noValidate
          onSubmit={form.handleSubmit((input) => {
            const value = { id: newIndependentStaffLinkId(), input };
            setPending(value);
            onPending(true);
            setNotice("");
            write.mutate(value);
          })}
        >
          <fieldset disabled={pending !== null || busy} className="grid gap-4 sm:grid-cols-2">
            <Field
              id={`${id}-account`}
              label="Staff account"
              error={form.formState.errors.subject?.message}
            >
              <Controller
                control={form.control}
                name="subject"
                render={({ field, fieldState }) => (
                  <MemberAccountSelect
                    id={`${id}-account`}
                    value={field.value}
                    onValueChange={field.onChange}
                    aria-invalid={fieldState.invalid}
                    disabled={pending !== null || busy || !!initialSubject}
                  />
                )}
              />
            </Field>
            <Field
              id={`${id}-reason`}
              label="Account link reason"
              error={form.formState.errors.reason?.message}
            >
              <Input id={`${id}-reason`} {...form.register("reason")} />
            </Field>
            <Button type="submit">Propose account link</Button>
          </fieldset>
        </form>
      )}
      {pending && (write.isError || recover.isError) && (
        <p role="alert">
          The proposal outcome is unconfirmed. Recover the retained proposal before continuing.
        </p>
      )}
      {pending && !write.isPending && (
        <Button variant="outline" disabled={recover.isPending} onClick={() => recover.mutate()}>
          Recover account proposal
        </Button>
      )}
    </div>
  );
}
function AccountLink({
  scope,
  staffVersion,
  canManage,
  canReview,
  row,
  busy,
  onPending,
}: Props & { row: IndependentLinkView } & PendingControl) {
  const id = useId();
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState<{
    id: string;
    input: IndependentLinkDecisionInput;
  } | null>(null);
  const [notice, setNotice] = useState("");
  const success = () => {
    setPending(null);
    onPending(false);
    setNotice("Account decision recorded.");
    setReason("");
  };
  const write = useApiMutation(
    (value: NonNullable<typeof pending>) =>
      decideIndependentStaffLink(scope, row.link.id, value.id, value.input),
    { onSuccess: success, invalidate: [independentStaffLinksKey(scope)], suppressErrorToast: true },
  );
  const recover = useApiMutation(
    async () => {
      if (!pending) throw new Error("No retained account decision.");
      return recoverIndependentStaffCommand(scope, row.link.id, pending.id, pending.input);
    },
    { onSuccess: success, invalidate: [independentStaffLinksKey(scope)], suppressErrorToast: true },
  );
  const independent =
    scope.subject !== row.link.subject && scope.subject !== row.link.proposed_by_subject;
  const decisions: Array<{ decision: IndependentLinkDecisionInput["decision"]; label: string }> =
    [];
  if (row.link.status === "pending") {
    if (canReview && independent) {
      if (row.staff_version === staffVersion)
        decisions.push({ decision: "approve", label: "Approve account link" });
      decisions.push({ decision: "reject", label: "Reject account link" });
    }
    if (canManage && scope.subject === row.link.proposed_by_subject)
      decisions.push({ decision: "withdraw", label: "Withdraw account proposal" });
  }
  if (canManage && ["pending", "active"].includes(row.link.status))
    decisions.push({ decision: "revoke", label: "Revoke account link" });
  function decide(decision: IndependentLinkDecisionInput["decision"]) {
    const parsed = IndependentLinkDecisionInputContract.safeParse({
      expected_version: row.link.version,
      decision,
      reason,
    });
    if (!parsed.success) return;
    const value = { id: newIndependentStaffLinkId(), input: parsed.data };
    setPending(value);
    onPending(true);
    setNotice("");
    write.mutate(value);
  }
  return (
    <Panel as="div" className="space-y-3">
      <p>
        <span className="font-medium">
          <AccountName subject={row.link.subject} />
        </span>{" "}
        · {row.link.status}
      </p>
      {row.staff_version !== staffVersion && (
        <p>Staff details changed. A new identity review is required before assigning duties.</p>
      )}
      {notice && <p role="status">{notice}</p>}
      {decisions.length > 0 && (
        <fieldset disabled={pending !== null || busy} className="space-y-3">
          <Field id={id} label="Account link decision reason">
            <Input id={id} value={reason} onChange={(event) => setReason(event.target.value)} />
          </Field>
          <div className="flex flex-wrap gap-2">
            {decisions.map((action) => (
              <Button
                key={action.decision}
                variant="outline"
                disabled={!reason.trim()}
                onClick={() => decide(action.decision)}
              >
                {action.label}
              </Button>
            ))}
          </div>
        </fieldset>
      )}
      {pending && (write.isError || recover.isError) && (
        <p role="alert">
          The decision outcome is unconfirmed. Recover the retained decision before continuing.
        </p>
      )}
      {pending && !write.isPending && (
        <Button variant="outline" disabled={recover.isPending} onClick={() => recover.mutate()}>
          Recover account decision
        </Button>
      )}
    </Panel>
  );
}
