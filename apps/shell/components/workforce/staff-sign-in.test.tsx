import { afterEach, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import { NavigationGuardProvider } from "@helivanta/ui";
import { releaseSnapshotForTest, renderWithProviders } from "@helivanta/api/testing";
import type { StaffLoginInvitation } from "@helivanta/api";
import { StaffSignIn } from "./staff-sign-in";

const scope = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  subject: "acting-admin",
  employerKind: "hospital" as const,
  employerId: "11111111-1111-4111-8111-111111111112",
  staffId: "11111111-1111-4111-8111-111111111113",
};
const record = {
  id: scope.staffId,
  hospital_id: scope.employerId,
  employee_code: "SYN-INVITE",
  display_name: "QA Invitee",
  job_category: "other",
  employment_status: "active",
  version: 8,
  directory_context_version: "v1",
  created_at: "2026-12-01T00:00:00Z",
  updated_at: "2026-12-01T00:00:00Z",
};
const invitationID = "019f39c2-1738-7998-b5de-6d4214f614e0";
function invitation(overrides: Partial<StaffLoginInvitation> = {}): StaffLoginInvitation {
  return {
    id: invitationID,
    employer_kind: "hospital",
    employer_id: scope.employerId,
    staff_id: scope.staffId,
    email: "qa.invitee@example.invalid",
    given_name: "QA",
    family_name: "Invitee",
    inviter_subject: scope.subject,
    staff_version: 8,
    state: "sent",
    version: 3,
    revoked: false,
    valid_until: "2026-12-09T00:00:00Z",
    created_at: "2026-12-02T00:00:00Z",
    updated_at: "2026-12-02T00:00:00Z",
    ...overrides,
  };
}
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

type Answer = { status: number; body: unknown };
function setup(
  opts: {
    admin?: boolean;
    enabled?: boolean;
    rows?: StaffLoginInvitation[];
    invite?: Answer[];
    resend?: Answer[];
    cancel?: Answer[];
    admission?: Answer[];
    linkHeld?: boolean;
    staffActive?: boolean;
    activeSubject?: string;
    onConfirmLink?: (subject: string, at: string) => void;
    prefill?: boolean;
  } = {},
) {
  const { admin = true, enabled = true } = opts;
  const rows = [...(opts.rows ?? [])];
  const invites = [...(opts.invite ?? [])];
  const resends = [...(opts.resend ?? [])];
  const cancels = [...(opts.cancel ?? [])];
  const admissions = [...(opts.admission ?? [])];
  const writes: Array<{ url: string; body: Record<string, unknown> }> = [];
  let lists = 0;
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
      if (url.endsWith("/iam/me/profile"))
        return Response.json({
          subject: scope.subject,
          tenant_id: scope.tenantId,
          tenant_name: "Synthetic Clinic",
          display_name: "Acting Admin",
          email: "admin@example.invalid",
          roles: [],
        });
      if (url.endsWith("/workspace/release-capabilities"))
        return Response.json(
          releaseSnapshotForTest(scope, [
            "team_accounts",
            "staff_core",
            ...(enabled ? ["staff_login_invitations"] : []),
          ]),
        );
      if (url.endsWith("?directory_context=v1")) return Response.json(record);
      if (url.includes("/enrollment?"))
        return opts.prefill
          ? Response.json({
              profile: {
                given_name: "QA",
                family_name: "Invitee",
                work_email: "qa@example.invalid",
              },
            })
          : Response.json({ error: "forbidden", message: "x" }, { status: 403 });
      if (url.includes("/login-invitations?")) {
        lists++;
        return Response.json({ data: rows, page: { has_more: false, next_cursor: null } });
      }
      for (const [suffix, answers] of [
        ["/cancellation", cancels],
        ["/admission", admissions],
      ] as const) {
        if (url.endsWith(suffix) && init?.method === "POST") {
          writes.push({ url, body: JSON.parse(String(init.body)) });
          const answer = answers.length > 1 ? answers.shift()! : answers[0];
          if (answer.status < 300) rows[0] = answer.body as StaffLoginInvitation;
          return Response.json(answer.body, { status: answer.status });
        }
      }
      if (url.includes("/deliveries/") && init?.method === "PUT") {
        writes.push({ url, body: JSON.parse(String(init.body)) });
        const answer = resends.length > 1 ? resends.shift()! : resends[0];
        return Response.json(answer.body, { status: answer.status });
      }
      if (url.includes("/login-invitations/") && init?.method === "PUT") {
        writes.push({ url, body: JSON.parse(String(init.body)) });
        const answer = invites.length > 1 ? invites.shift()! : invites[0];
        if (answer.status >= 300) return Response.json(answer.body, { status: answer.status });
        // The server answers for the invitation ID the client froze.
        const created = { ...(answer.body as StaffLoginInvitation), id: url.split("/").pop()! };
        rows.unshift(created);
        return Response.json(created, { status: answer.status });
      }
      throw new Error("Unexpected request: " + url);
    }),
  );
  const view = renderWithProviders(
    <NavigationGuardProvider>
      <StaffSignIn
        scope={scope}
        activeSubject={opts.activeSubject}
        linkHeld={opts.linkHeld ?? false}
        staffActive={opts.staffActive ?? true}
        canManage
        onConfirmLink={opts.onConfirmLink}
      />
    </NavigationGuardProvider>,
  );
  return { ...view, writes, lists: () => lists };
}

async function gatesSettled(f: ReturnType<typeof setup>) {
  await waitFor(() => {
    const urls = vi.mocked(fetch).mock.calls.map(([url]) => String(url));
    expect(urls.some((url) => url.endsWith("/iam/me/permissions"))).toBe(true);
    expect(urls.some((url) => url.endsWith("/workspace/release-capabilities"))).toBe(true);
  });
  await new Promise((resolve) => setTimeout(resolve, 50));
  expect(f.lists()).toBe(0);
  expect(screen.queryByRole("heading", { name: "Sign-in" })).toBeNull();
}

it("reads no invitations when the capability is off", async () => {
  await gatesSettled(setup({ enabled: false }));
});

it("reads no invitations without tenant administration", async () => {
  await gatesSettled(setup({ admin: false }));
});

it("invites with the frozen ID, the Staff version and the contact, then toasts", async () => {
  const f = setup({ invite: [{ status: 202, body: invitation() }], prefill: true });
  await f.user.click(await screen.findByRole("button", { name: "Invite to sign in" }));
  const dialog = await screen.findByRole("dialog");
  expect(
    within(dialog).getByText(
      "QA Invitee gets an email to set a password and an authenticator, then joins Synthetic Clinic. They get no access to patients or records until you assign it.",
    ),
  ).toBeVisible();
  expect(
    within(dialog).getByRole("heading", { name: "Invite QA Invitee to sign in" }),
  ).toBeVisible();
  expect(within(dialog).getByRole("form")).toHaveAttribute("novalidate");
  expect(within(dialog).getByLabelText("Work email")).toHaveValue("qa@example.invalid");
  expect(within(dialog).getByLabelText("First name")).toHaveValue("QA");
  expect(within(dialog).getByLabelText("Last name")).toHaveValue("Invitee");
  await f.user.click(within(dialog).getByRole("button", { name: "Send invitation" }));
  expect(await screen.findByText("Invitation sent")).toBeInTheDocument();
  expect(f.writes).toHaveLength(1);
  expect(f.writes[0].url).toMatch(
    new RegExp(
      `/workforce/hospitals/${scope.employerId}/staff/${scope.staffId}/login-invitations/[0-9a-f-]{36}$`,
    ),
  );
  expect(f.writes[0].body).toEqual({
    email: "qa@example.invalid",
    given_name: "QA",
    family_name: "Invitee",
    expected_staff_version: 8,
  });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(
    await screen.findByText(/Invitation sent to qa\.invitee@example\.invalid ·/),
  ).toBeInTheDocument();
});

it("shows inline zod errors and sends nothing for an empty contact", async () => {
  const f = setup({ invite: [{ status: 202, body: invitation() }] });
  await f.user.click(await screen.findByRole("button", { name: "Invite to sign in" }));
  const dialog = await screen.findByRole("dialog");
  await f.user.click(within(dialog).getByRole("button", { name: "Send invitation" }));
  expect((await within(dialog).findAllByText("Complete this field.")).length).toBe(3);
  expect(f.writes).toHaveLength(0);
});

it("retries an unconfirmed invitation with the same ID and input", async () => {
  const f = setup({
    invite: [
      { status: 503, body: { error: "invitation_unconfirmed", message: "x" } },
      { status: 202, body: invitation() },
    ],
    prefill: true,
  });
  await f.user.click(await screen.findByRole("button", { name: "Invite to sign in" }));
  const dialog = await screen.findByRole("dialog");
  await f.user.click(within(dialog).getByRole("button", { name: "Send invitation" }));
  expect(
    await within(dialog).findByText(
      "We couldn't confirm the invitation was sent. We'll keep checking. Don't invite them again.",
    ),
  ).toBeVisible();
  expect(within(dialog).getByLabelText("Work email")).toBeDisabled();
  await f.user.click(within(dialog).getByRole("button", { name: "Send invitation" }));
  await screen.findByText("Invitation sent");
  expect(f.writes).toHaveLength(2);
  expect(f.writes[1].url).toBe(f.writes[0].url);
  expect(f.writes[1].body).toEqual(f.writes[0].body);
});

it.each([
  [401, "fresh_auth_required", "Sign in again to invite staff"],
  [409, "contact_in_use", "This email already has an account or invitation in this workspace"],
  [409, "invitation_exists", "This staff member already has an invitation or account link"],
  [409, "staff_changed", "Staff changed since you opened this form. Reload before saving."],
  [403, "forbidden", "You can't invite this staff member"],
  [404, "not_found", "You can't invite this staff member"],
  [429, "rate_limited", "Too many invitations. Try again later"],
])("shows the approved refusal for %s %s", async (status, code, copy) => {
  const f = setup({
    invite: [{ status, body: { error: code, message: "server copy" } }],
    prefill: true,
  });
  await f.user.click(await screen.findByRole("button", { name: "Invite to sign in" }));
  const dialog = await screen.findByRole("dialog");
  await f.user.click(within(dialog).getByRole("button", { name: "Send invitation" }));
  expect(await within(dialog).findByRole("alert")).toHaveTextContent(copy);
});

it.each([
  ["sending", "Sending invitation…", ["Check again"], ["Cancel invitation"]],
  [
    "unresolved",
    "We couldn't confirm the invitation was sent.",
    ["Check again"],
    ["Cancel invitation"],
  ],
  [
    "sent",
    "Invitation sent to qa.invitee@example.invalid",
    ["Resend invitation", "Cancel invitation"],
    ["Give access", "Invite again"],
  ],
  [
    "expired",
    "Invitation expired",
    ["Resend invitation", "Cancel invitation"],
    ["Give access", "Invite again"],
  ],
  [
    "needs_admin",
    "Accepted, but the inviting admin can no longer give access.",
    ["Give access", "Cancel invitation"],
    ["Resend invitation", "Invite again"],
  ],
  [
    "cancelled",
    "We couldn't confirm the invitation link was cancelled.",
    ["Try cancelling again"],
    ["Cancel invitation", "Resend invitation", "Invite qa.invitee@example.invalid again"],
  ],
  [
    "unconfirmed",
    "We couldn't confirm this invitation. Contact Helivanta support.",
    [],
    ["Cancel invitation", "Give access", "Invite again"],
  ],
] as const)("shows the %s status line and its actions", async (state, line, actions, absent) => {
  setup({ rows: [invitation({ state })] });
  expect(await screen.findByText(new RegExp(line.replace(/[.…]/g, ".")))).toBeInTheDocument();
  for (const action of actions) expect(screen.getByRole("button", { name: action })).toBeVisible();
  for (const action of absent) expect(screen.queryByRole("button", { name: action })).toBeNull();
  // A cancelled invitation alone also offers a new one, for a corrected email.
  if (state !== "cancelled")
    expect(screen.queryByRole("button", { name: "Invite to sign in" })).toBeNull();
});

// H2: an email that may not have gone out is sent only by the inviter's own
// request: Check again retries the same invitation with its frozen input.
it("checks again as the inviter by retrying the same invitation", async () => {
  const f = setup({
    rows: [invitation({ state: "unresolved" })],
    invite: [{ status: 202, body: invitation() }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Check again" }));
  expect(await screen.findByText("Invitation sent")).toBeInTheDocument();
  expect(f.writes).toHaveLength(1);
  expect(f.writes[0].url).toMatch(new RegExp(`/login-invitations/${invitationID}$`));
  expect(f.writes[0].body).toEqual({
    email: "qa.invitee@example.invalid",
    given_name: "QA",
    family_name: "Invitee",
    expected_staff_version: 8,
  });
});

// O2: any current administrator's own request retries the same invitation.
it("checks again as another administrator with the same invitation and input", async () => {
  const f = setup({
    rows: [invitation({ state: "unresolved", inviter_subject: "other-admin" })],
    invite: [{ status: 202, body: invitation({ inviter_subject: "other-admin" }) }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Check again" }));
  expect(await screen.findByText("Invitation sent")).toBeInTheDocument();
  expect(f.writes).toHaveLength(1);
  expect(f.writes[0].url).toMatch(new RegExp(`/login-invitations/${invitationID}$`));
  expect(f.writes[0].body).toEqual({
    email: "qa.invitee@example.invalid",
    given_name: "QA",
    family_name: "Invitee",
    expected_staff_version: 8,
  });
});

it("says the email may still be on hold when another administrator's check cannot send it", async () => {
  const f = setup({
    rows: [invitation({ state: "unresolved", inviter_subject: "other-admin" })],
    invite: [
      { status: 202, body: invitation({ state: "unresolved", inviter_subject: "other-admin" }) },
    ],
  });
  await f.user.click(await screen.findByRole("button", { name: "Check again" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "We couldn't confirm the invitation was sent. We'll keep checking. Don't invite them again.",
  );
});

// L2: a 503 before anything was stored is not the uncertain message.
it("does not say the invitation may be on its way when nothing was stored", async () => {
  const f = setup({
    invite: [
      {
        status: 503,
        body: { error: "invitation_unavailable", message: "Something went wrong. Try again." },
      },
    ],
    prefill: true,
  });
  await f.user.click(await screen.findByRole("button", { name: "Invite to sign in" }));
  const dialog = await screen.findByRole("dialog");
  await f.user.click(within(dialog).getByRole("button", { name: "Send invitation" }));
  expect(await within(dialog).findByRole("alert")).toHaveTextContent(
    "Something went wrong. Try again.",
  );
  expect(within(dialog).queryByText(/Don't invite them again/)).toBeNull();
  expect(within(dialog).getByLabelText("Work email")).toBeEnabled();
});

it("offers a new invitation after a refused one", async () => {
  setup({ rows: [invitation({ state: "rejected" })] });
  expect(await screen.findByRole("button", { name: "Invite to sign in" })).toBeVisible();
});

it("offers no invitation for inactive staff or a held link", async () => {
  const f = setup({ staffActive: false });
  await screen.findByRole("heading", { name: "Sign-in" });
  await waitFor(() => expect(f.lists()).toBe(1));
  expect(screen.queryByRole("button", { name: "Invite to sign in" })).toBeNull();
});

it("shows the active account instead of an invitation", async () => {
  setup({ activeSubject: "staff-user", linkHeld: true });
  expect(await screen.findByText(/Signed in as/)).toBeInTheDocument();
});

it("resends as the inviter with the invitation's version and toasts", async () => {
  const f = setup({
    rows: [invitation()],
    resend: [{ status: 200, body: invitation({ version: 5 }) }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Resend invitation" }));
  expect(await screen.findByText("Invitation resent")).toBeInTheDocument();
  expect(f.writes[0].url).toContain(`/login-invitations/${invitationID}/deliveries/`);
  expect(f.writes[0].body).toEqual({ expected_version: 3 });
});

it("shows the owner's resend limit", async () => {
  const f = setup({
    rows: [invitation()],
    resend: [
      {
        status: 429,
        body: { error: "resend_limited", message: "Wait before sending another invitation" },
      },
    ],
  });
  await f.user.click(await screen.findByRole("button", { name: "Resend invitation" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Wait before sending another invitation",
  );
});

it("resends as another administrator", async () => {
  const f = setup({
    rows: [invitation({ inviter_subject: "other-admin" })],
    resend: [{ status: 200, body: invitation({ inviter_subject: "other-admin", version: 5 }) }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Resend invitation" }));
  expect(await screen.findByText("Invitation resent")).toBeInTheDocument();
  expect(screen.queryByText(/can resend this invitation/)).toBeNull();
  expect(f.writes[0].body).toEqual({ expected_version: 3 });
});

it("cancels only after the confirmation, then toasts", async () => {
  const f = setup({
    rows: [invitation()],
    cancel: [{ status: 200, body: invitation({ state: "cancelled", revoked: true, version: 4 }) }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Cancel invitation" }));
  const dialog = await screen.findByRole("dialog");
  expect(within(dialog).getByRole("heading", { name: "Cancel invitation?" })).toBeVisible();
  expect(
    within(dialog).getByText(
      "QA Invitee won't be able to use their invitation to join. You can invite them again later.",
    ),
  ).toBeVisible();
  expect(f.writes).toHaveLength(0);
  await f.user.click(within(dialog).getByRole("button", { name: "Keep invitation" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(f.writes).toHaveLength(0);
  await f.user.click(screen.getByRole("button", { name: "Cancel invitation" }));
  await f.user.click(
    within(await screen.findByRole("dialog")).getByRole("button", { name: "Cancel invitation" }),
  );
  expect(await screen.findByText("Invitation cancelled")).toBeInTheDocument();
  expect(f.writes).toHaveLength(1);
  expect(f.writes[0].url).toMatch(new RegExp(`/login-invitations/${invitationID}/cancellation$`));
  expect(f.writes[0].body).toEqual({ expected_version: 3 });
  // The panel then offers to invite again, and no longer to cancel.
  expect(
    await screen.findByRole("button", { name: "Invite qa.invitee@example.invalid again" }),
  ).toBeVisible();
  expect(screen.queryByRole("button", { name: "Cancel invitation" })).toBeNull();
});

it.each([
  [403, "forbidden", "You can't invite this staff member", "You can't invite this staff member"],
  [401, "fresh_auth_required", "Sign in again to invite staff", "Sign in again to invite staff"],
  [503, "invitation_unavailable", "x", "Something went wrong. Try again."],
])("shows a refused cancel (%s)", async (status, code, message, copy) => {
  const f = setup({ rows: [invitation()], cancel: [{ status, body: { error: code, message } }] });
  await f.user.click(await screen.findByRole("button", { name: "Cancel invitation" }));
  await f.user.click(
    within(await screen.findByRole("dialog")).getByRole("button", { name: "Cancel invitation" }),
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(copy);
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("shows the refreshed status, not an error, when the invitation changed under a cancel", async () => {
  const f = setup({
    rows: [invitation()],
    cancel: [{ status: 409, body: { error: "invitation_exists", message: "server copy" } }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Cancel invitation" }));
  await f.user.click(
    within(await screen.findByRole("dialog")).getByRole("button", { name: "Cancel invitation" }),
  );
  await waitFor(() => expect(f.writes).toHaveLength(1));
  await waitFor(() => expect(f.lists()).toBe(2));
  expect(screen.queryByRole("alert")).toBeNull();
});

it("offers a new invitation beside invite again, for a corrected email", async () => {
  const f = setup({
    rows: [invitation(confirmedCancel)],
    invite: [{ status: 202, body: invitation({ id: "019f39c2-1738-7998-b5de-6d4214f614e1" }) }],
    prefill: true,
  });
  await f.user.click(await screen.findByRole("button", { name: "Invite to sign in" }));
  const dialog = await screen.findByRole("dialog");
  await f.user.click(within(dialog).getByRole("button", { name: "Send invitation" }));
  expect(await screen.findByText("Invitation sent")).toBeInTheDocument();
  // A new invitation ID, not the cancelled one.
  expect(f.writes[0].url).not.toContain(invitationID);
});

it("offers no new invitation beside invite again for inactive staff or a held link", async () => {
  setup({ rows: [invitation(confirmedCancel)], staffActive: false });
  await screen.findByRole("button", { name: "Invite qa.invitee@example.invalid again" });
  expect(screen.queryByRole("button", { name: "Invite to sign in" })).toBeNull();
});

const confirmedCancel = { state: "cancelled", revoked: true, version: 4 } as const;

it("shows a confirmed cancel with its email and the ways to invite", async () => {
  setup({ rows: [invitation(confirmedCancel)] });
  expect(
    await screen.findByText(/Invitation to qa\.invitee@example\.invalid cancelled /),
  ).toBeInTheDocument();
  expect(
    screen.getByRole("button", { name: "Invite qa.invitee@example.invalid again" }),
  ).toBeVisible();
  expect(screen.getByRole("button", { name: "Invite to sign in" })).toBeVisible();
  expect(screen.queryByText("We couldn't confirm the invitation link was cancelled.")).toBeNull();
  expect(screen.queryByRole("button", { name: "Try cancelling again" })).toBeNull();
});

it("asks which email before it invites again, and sends nothing until confirmed", async () => {
  const f = setup({
    rows: [invitation(confirmedCancel)],
    resend: [{ status: 200, body: invitation({ version: 6 }) }],
  });
  await f.user.click(
    await screen.findByRole("button", { name: "Invite qa.invitee@example.invalid again" }),
  );
  const dialog = await screen.findByRole("dialog");
  expect(
    within(dialog).getByRole("heading", {
      name: "Send a new invitation to qa.invitee@example.invalid?",
    }),
  ).toBeVisible();
  await f.user.click(within(dialog).getByRole("button", { name: "Keep cancelled" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(f.writes).toHaveLength(0);
  await f.user.click(
    screen.getByRole("button", { name: "Invite qa.invitee@example.invalid again" }),
  );
  await f.user.click(
    within(await screen.findByRole("dialog")).getByRole("button", { name: "Send invitation" }),
  );
  expect(await screen.findByText("Invitation sent")).toBeInTheDocument();
  expect(f.writes[0].url).toContain(`/login-invitations/${invitationID}/deliveries/`);
  expect(f.writes[0].body).toEqual({ expected_version: 4 });
});

it("offers to try cancelling again when the owner never confirmed the revoke", async () => {
  const f = setup({
    rows: [invitation({ state: "cancelled", revoked: false, version: 4 })],
    cancel: [{ status: 200, body: invitation({ ...confirmedCancel, version: 4 }) }],
  });
  expect(
    await screen.findByText("We couldn't confirm the invitation link was cancelled."),
  ).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /^Invite .* again$/ })).toBeNull();
  await f.user.click(screen.getByRole("button", { name: "Try cancelling again" }));
  expect(await screen.findByText("Invitation cancelled")).toBeInTheDocument();
  expect(f.writes[0].url).toMatch(new RegExp(`/login-invitations/${invitationID}/cancellation$`));
  expect(f.writes[0].body).toEqual({ expected_version: 4 });
  expect(
    await screen.findByRole("button", { name: "Invite qa.invitee@example.invalid again" }),
  ).toBeVisible();
});

it("does not toast a cancel whose revoke the owner has not confirmed", async () => {
  const f = setup({
    rows: [invitation()],
    cancel: [{ status: 200, body: invitation({ state: "cancelled", revoked: false, version: 4 }) }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Cancel invitation" }));
  await f.user.click(
    within(await screen.findByRole("dialog")).getByRole("button", { name: "Cancel invitation" }),
  );
  expect(
    await screen.findByText("We couldn't confirm the invitation link was cancelled."),
  ).toBeInTheDocument();
  await waitFor(() => expect(f.lists()).toBe(2));
  expect(screen.queryByText("Invitation cancelled")).toBeNull();
});

it("keeps the unconfirmed line, without a toast, when trying again is still unconfirmed", async () => {
  const f = setup({
    rows: [invitation({ state: "cancelled", revoked: false, version: 4 })],
    cancel: [{ status: 200, body: invitation({ state: "cancelled", revoked: false, version: 4 }) }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Try cancelling again" }));
  await waitFor(() => expect(f.writes).toHaveLength(1));
  await waitFor(() => expect(f.lists()).toBe(2));
  expect(screen.getByText("We couldn't confirm the invitation link was cancelled.")).toBeVisible();
  expect(screen.getByRole("button", { name: "Try cancelling again" })).toBeVisible();
  expect(screen.queryByText("Invitation cancelled")).toBeNull();
});

it("says the Staff record changed when invite again is refused for it", async () => {
  const f = setup({
    rows: [invitation(confirmedCancel)],
    resend: [{ status: 409, body: { error: "staff_changed", message: "server copy" } }],
  });
  await f.user.click(
    await screen.findByRole("button", { name: "Invite qa.invitee@example.invalid again" }),
  );
  await f.user.click(
    within(await screen.findByRole("dialog")).getByRole("button", { name: "Send invitation" }),
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Staff changed since you opened this form. Reload before saving.",
  );
  expect(screen.queryByText("Invitation sent")).toBeNull();
});

it("toasts a cancel only when the invitation is cancelled", async () => {
  const f = setup({
    rows: [invitation()],
    cancel: [{ status: 200, body: invitation({ state: "joined", version: 4 }) }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Cancel invitation" }));
  await f.user.click(
    within(await screen.findByRole("dialog")).getByRole("button", { name: "Cancel invitation" }),
  );
  await waitFor(() => expect(f.writes).toHaveLength(1));
  await screen.findByText(/^Joined /);
  expect(screen.queryByText("Invitation cancelled")).toBeNull();
});

it("gives access to a recipient waiting for an administrator, then toasts", async () => {
  const f = setup({
    rows: [invitation({ state: "needs_admin", account_subject: "invitee-account" })],
    admission: [
      {
        status: 200,
        body: invitation({ state: "joined", account_subject: "invitee-account", version: 4 }),
      },
    ],
  });
  await f.user.click(await screen.findByRole("button", { name: "Give access" }));
  expect(await screen.findByText("Access given")).toBeInTheDocument();
  expect(f.writes).toHaveLength(1);
  expect(f.writes[0].url).toMatch(new RegExp(`/login-invitations/${invitationID}/admission$`));
  expect(f.writes[0].body).toEqual({ expected_version: 3 });
  expect(await screen.findByText(/^Joined /)).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Give access" })).toBeNull();
});

it.each([
  [400, "invalid_request"],
  [403, "forbidden"],
  [404, "not_found"],
])("shows a refused give access (%s) with the give access copy", async (status, code) => {
  const f = setup({
    rows: [invitation({ state: "needs_admin" })],
    admission: [{ status, body: { error: code, message: "You can't invite this staff member" } }],
  });
  await f.user.click(await screen.findByRole("button", { name: "Give access" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("You can't give this person access");
  expect(screen.queryByText("Access given")).toBeNull();
});

it("confirms the account link for a joined invitation", async () => {
  const onConfirmLink = vi.fn();
  const f = setup({
    rows: [invitation({ state: "joined", account_subject: "invitee-account" })],
    onConfirmLink,
  });
  await f.user.click(await screen.findByRole("button", { name: "Confirm account link" }));
  expect(onConfirmLink).toHaveBeenCalledWith("invitee-account", "2026-12-02T00:00:00Z");
});
