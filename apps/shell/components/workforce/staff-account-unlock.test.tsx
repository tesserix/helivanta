import { afterEach, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import { StaffMFAResetInputContract, useApiQuery } from "@helivanta/api";
import { releaseSnapshotForTest, renderWithProviders } from "@helivanta/api/testing";
import { StaffAccountUnlock } from "./staff-account-unlock";

const scope = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  subject: "acting-admin",
  employerKind: "hospital" as const,
  employerId: "11111111-1111-4111-8111-111111111112",
  staffId: "11111111-1111-4111-8111-111111111113",
};
const link = { id: "019f39c2-1738-7998-b5de-6d4214f614e1", version: 3, subject: "staff-user" };
const record = {
  id: scope.staffId,
  hospital_id: scope.employerId,
  employee_code: "SYN-UNLOCK",
  display_name: "QA Staff",
  job_category: "other",
  employment_status: "active",
  version: 8,
  directory_context_version: "v1",
  created_at: "2026-11-29T00:00:00Z",
  updated_at: "2026-11-29T00:00:00Z",
};
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

type Answer = { status: number; body: (command: string) => unknown };
const answers = {
  completed: { status: 200, body: (commandId: string) => ({ commandId, result: "completed" }) },
  notLocked: { status: 200, body: (commandId: string) => ({ commandId, result: "not_locked" }) },
  rejected: { status: 200, body: (commandId: string) => ({ commandId, result: "rejected" }) },
  reauth: {
    status: 401,
    body: () => ({ error: "fresh_auth_required", message: "Sign in again to unlock accounts" }),
  },
  forbidden: {
    status: 403,
    body: () => ({ error: "forbidden", message: "You can't unlock this account" }),
  },
  missing: {
    status: 404,
    body: () => ({ error: "not_found", message: "You can't unlock this account" }),
  },
  unavailable: {
    status: 503,
    body: () => ({ error: "unlock_unavailable", message: "Owner unavailable" }),
  },
} satisfies Record<string, Answer>;

function RecordProbe() {
  const query = useApiQuery<{ n: number }>(["staff-record-probe"], "/probe");
  return query.data ? <span>Record read {query.data.n}</span> : null;
}

type Lock = { locked: boolean; unlockable: boolean } | number;
function setup(
  opts: {
    admin?: boolean;
    enabled?: boolean;
    answer?: Answer[];
    lock?: Lock[];
    linkSubject?: string;
  } = {},
) {
  const { admin = true, enabled = true } = opts;
  // Successive lock-state reads; the last answer repeats.
  const locks = [...(opts.lock ?? [{ locked: true, unlockable: true }])];
  let lockReads = 0;
  const queue = [...(opts.answer ?? [answers.completed])];
  const writes: Array<{ url: string; body: Record<string, unknown> }> = [];
  let probes = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/iam/me/permissions"))
        return Response.json({
          tenant_id: scope.tenantId,
          subject: scope.subject,
          data: ["workforce.login_links.manage", ...(admin ? ["iam.member.manage"] : [])],
        });
      if (url.endsWith("/workspace/release-capabilities"))
        return Response.json(
          releaseSnapshotForTest(scope, [
            "team_accounts",
            "staff_core",
            ...(enabled ? ["staff_mfa_recovery"] : []),
          ]),
        );
      if (url.endsWith("/probe")) return Response.json({ n: ++probes });
      if (url.endsWith("?directory_context=v1")) return Response.json(record);
      if (url.endsWith(`/staff/${scope.staffId}/account-lock-state`)) {
        lockReads++;
        const lock = locks.length > 1 ? locks.shift()! : locks[0];
        return typeof lock === "number"
          ? Response.json({ error: "unavailable", message: "Unavailable" }, { status: lock })
          : Response.json(lock);
      }
      if (url.includes("/account-unlocks/") && init?.method === "PUT") {
        const body = JSON.parse(String(init.body));
        writes.push({ url, body });
        const answer = queue.length > 1 ? queue.shift()! : queue[0];
        return Response.json(answer.body(body.commandId), { status: answer.status });
      }
      throw new Error("Unexpected request: " + url);
    }),
  );
  const view = renderWithProviders(
    <>
      <StaffAccountUnlock
        scope={scope}
        link={{ ...link, subject: opts.linkSubject ?? link.subject }}
        refresh={[["staff-record-probe"]]}
      />
      <RecordProbe />
    </>,
  );
  return { ...view, writes, lockReads: () => lockReads };
}

async function submit(
  user: ReturnType<typeof setup>["user"],
  reason = "Locked out after handover",
) {
  await user.click(await screen.findByRole("button", { name: "Unlock account" }));
  await screen.findByText(
    "QA Staff can sign in again straight away. Their password and authenticator stay the same.",
  );
  if (reason) await user.type(screen.getByLabelText("Reason"), reason);
  await user.click(confirm());
}
function confirm() {
  return within(screen.getByRole("dialog")).getByRole("button", { name: "Unlock account" });
}

// Each gate must withhold the lock-state read itself, not only the button:
// wait until both gating answers have arrived, then a little longer.
async function settledGates(f: ReturnType<typeof setup>) {
  await screen.findByText("Record read 1");
  await waitFor(() => {
    const urls = vi.mocked(fetch).mock.calls.map(([url]) => String(url));
    expect(urls.some((url) => url.endsWith("/iam/me/permissions"))).toBe(true);
    expect(urls.some((url) => url.endsWith("/workspace/release-capabilities"))).toBe(true);
  });
  await new Promise((resolve) => setTimeout(resolve, 50));
  expect(f.lockReads()).toBe(0);
  expect(screen.queryByText("Locked")).toBeNull();
  expect(screen.queryByRole("button", { name: "Unlock account" })).toBeNull();
}

it("reads no lock state without tenant administration", async () => {
  await settledGates(setup({ admin: false }));
});

it("reads no lock state when the release capability is off", async () => {
  await settledGates(setup({ enabled: false }));
});

it("reads no lock state on the administrator's own account", async () => {
  await settledGates(setup({ linkSubject: scope.subject }));
});

it("requires a reason before any request, with the contract's inline message", async () => {
  const f = setup();
  await submit(f.user, "");
  const expected = StaffMFAResetInputContract.pick({ reason: true }).safeParse({ reason: "" });
  if (expected.success) throw new Error("an empty reason must be refused");
  expect(
    await within(screen.getByRole("dialog")).findByText(expected.error.issues[0].message),
  ).toBeInTheDocument();
  expect(screen.getByLabelText("Reason")).toHaveAttribute("aria-invalid", "true");
  expect(f.writes).toHaveLength(0);
});

it("unlocks with the reviewed link and Staff version, toasts and refreshes the record", async () => {
  const f = setup();
  await screen.findByText("Record read 1");
  await submit(f.user);
  expect(await screen.findByText("Account unlocked")).toBeInTheDocument();
  expect(await screen.findByText("Record read 2")).toBeInTheDocument();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(f.writes).toHaveLength(1);
  expect(f.writes[0].url).toContain(
    `/workforce/hospitals/${scope.employerId}/staff/${scope.staffId}/account-unlocks/${f.writes[0].body.commandId}`,
  );
  expect(f.writes[0].body).toMatchObject({
    expectedLinkId: link.id,
    expectedLinkVersion: 3,
    expectedStaffVersion: 8,
    reason: "Locked out after handover",
  });
});

it("says when the account is not locked and refreshes the record", async () => {
  const f = setup({ answer: [answers.notLocked] });
  await screen.findByText("Record read 1");
  await submit(f.user);
  expect(await screen.findByText("This account is not locked")).toBeInTheDocument();
  expect(await screen.findByText("Record read 2")).toBeInTheDocument();
  expect(screen.queryByText("Account unlocked")).toBeNull();
});

it.each([
  ["reauthentication", answers.reauth, "Sign in again to unlock accounts"],
  ["403", answers.forbidden, "You can't unlock this account"],
  ["404", answers.missing, "You can't unlock this account"],
  ["owner rejection", answers.rejected, "You can't unlock this account"],
])("shows the %s refusal inline in the dialog", async (_name, answer, message) => {
  const f = setup({ answer: [answer] });
  await submit(f.user);
  expect(await screen.findByRole("alert")).toHaveTextContent(message);
  expect(screen.getByRole("dialog")).toBeInTheDocument();
  expect(screen.queryByText("Account unlocked")).toBeNull();
});

it("retries an unconfirmed unlock under the same command", async () => {
  const f = setup({ answer: [answers.unavailable, answers.completed] });
  await submit(f.user);
  expect(await screen.findByRole("alert")).toHaveTextContent(/could not be confirmed/i);
  expect(screen.getByLabelText("Reason")).toBeDisabled();
  await f.user.click(confirm());
  expect(await screen.findByText("Account unlocked")).toBeInTheDocument();
  expect(f.writes).toHaveLength(2);
  expect(f.writes[1].body).toEqual(f.writes[0].body);
});

it("shows the Locked badge and the action for a locked ordinary member", async () => {
  setup();
  expect(await screen.findByText("Locked")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Unlock account" })).toBeInTheDocument();
});

it("shows the badge without the action for a locked owner or privileged account", async () => {
  const f = setup({ lock: [{ locked: true, unlockable: false }] });
  expect(await screen.findByText("Locked")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Unlock account" })).toBeNull();
  expect(f.lockReads()).toBe(1);
});

it("shows neither badge nor action when the account is not locked", async () => {
  const f = setup({ lock: [{ locked: false, unlockable: true }] });
  await waitFor(() => expect(f.lockReads()).toBe(1));
  await screen.findByText("Record read 1");
  expect(screen.queryByText("Locked")).toBeNull();
  expect(screen.queryByRole("button", { name: "Unlock account" })).toBeNull();
});

it.each([503, 404])(
  "fails closed when the lock state read answers %i, leaving the record intact",
  async (status) => {
    const f = setup({ lock: [status] });
    await waitFor(() => expect(f.lockReads()).toBe(1));
    expect(await screen.findByText("Record read 1")).toBeInTheDocument();
    expect(screen.queryByText("Locked")).toBeNull();
    expect(screen.queryByRole("button", { name: "Unlock account" })).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  },
);

it("drops the badge after a confirmed unlock", async () => {
  const f = setup({
    lock: [
      { locked: true, unlockable: true },
      { locked: false, unlockable: true },
    ],
  });
  await screen.findByText("Locked");
  await submit(f.user);
  await screen.findByText("Account unlocked");
  await waitFor(() => expect(screen.queryByText("Locked")).toBeNull());
  expect(f.lockReads()).toBe(2);
});

it("hides the badge and action when a refetch of the lock state fails, keeping the open dialog", async () => {
  const f = setup({ answer: [answers.forbidden], lock: [{ locked: true, unlockable: true }, 503] });
  await submit(f.user);
  // The refusal refreshes the lock state, which now fails.
  await waitFor(() => expect(f.lockReads()).toBe(2));
  expect(await screen.findByRole("alert")).toHaveTextContent("You can't unlock this account");
  expect(screen.getByRole("dialog")).toBeInTheDocument();
  expect(screen.queryByText("Locked")).toBeNull();
  await f.user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }));
  expect(screen.queryByRole("button", { name: "Unlock account" })).toBeNull();
});

it("keeps the dialog holding an unconfirmed command when the lock state changes", async () => {
  const f = setup({
    answer: [answers.unavailable, answers.completed],
    lock: [
      { locked: true, unlockable: true },
      { locked: false, unlockable: true },
    ],
  });
  await submit(f.user);
  expect(await screen.findByRole("alert")).toHaveTextContent(/could not be confirmed/i);
  await waitFor(() => expect(f.lockReads()).toBe(2));
  expect(screen.getByRole("dialog")).toBeInTheDocument();
  await f.user.click(confirm());
  expect(await screen.findByText("Account unlocked")).toBeInTheDocument();
  expect(f.writes[1].body).toEqual(f.writes[0].body);
});
