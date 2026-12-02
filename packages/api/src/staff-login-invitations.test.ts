import { afterEach, expect, it, vi } from "vitest";
import {
  inviteStaffToSignIn,
  listStaffLoginInvitations,
  resendStaffLoginInvitation,
  type StaffLoginInvitation,
} from "./staff-login-invitations";

afterEach(() => vi.unstubAllGlobals());

const scope = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  subject: "user-admin",
  employerKind: "pharmacy" as const,
  employerId: "22222222-2222-4222-8222-222222222222",
  staffId: "33333333-3333-4333-8333-333333333333",
};
const id = "019a7777-7777-7777-8777-777777777777";
const invitation: StaffLoginInvitation = {
  id,
  employer_kind: "pharmacy",
  employer_id: scope.employerId,
  staff_id: scope.staffId,
  email: "invitee@example.invalid",
  given_name: "Synthetic",
  family_name: "Invitee",
  inviter_subject: "user-admin",
  staff_version: 4,
  state: "sent",
  version: 3,
  valid_until: "2026-12-09T00:00:00Z",
  created_at: "2026-12-02T00:00:00Z",
  updated_at: "2026-12-02T00:00:00Z",
};

it("invites under the Staff record's family route with the account preconditions", async () => {
  const fetcher = vi.fn(async () => new Response(JSON.stringify(invitation), { status: 202 }));
  vi.stubGlobal("fetch", fetcher);
  await expect(
    inviteStaffToSignIn(scope, id, {
      email: "invitee@example.invalid",
      given_name: "Synthetic",
      family_name: "Invitee",
      expected_staff_version: 4,
    }),
  ).resolves.toEqual(invitation);
  const [path, request] = fetcher.mock.calls[0] as unknown as [string, RequestInit];
  expect(path).toBe(
    `/api/v1/workforce/pharmacies/${scope.employerId}/staff/${scope.staffId}/login-invitations/${id}`,
  );
  expect(request.method).toBe("PUT");
  expect(JSON.parse(request.body as string)).toEqual({
    email: "invitee@example.invalid",
    given_name: "Synthetic",
    family_name: "Invitee",
    expected_staff_version: 4,
  });
  expect(new Headers(request.headers).get("X-Helivanta-Expected-Subject")).toBe("user-admin");
});

it("resends with the invitation's version and a fresh delivery", async () => {
  const fetcher = vi.fn(async () => new Response(JSON.stringify(invitation), { status: 200 }));
  vi.stubGlobal("fetch", fetcher);
  const delivery = "019a8888-8888-7888-8888-888888888888";
  await resendStaffLoginInvitation(scope, invitation, delivery);
  const [path, request] = fetcher.mock.calls[0] as unknown as [string, RequestInit];
  expect(path).toContain(`/login-invitations/${id}/deliveries/${delivery}`);
  expect(JSON.parse(request.body as string)).toEqual({ expected_version: 3 });
});

it.each([
  { ...invitation, staff_id: "44444444-4444-4444-8444-444444444444" },
  { ...invitation, employer_kind: "hospital" },
  { ...invitation, state: "cancelled" },
  { ...invitation, owner_command_id: id },
])("refuses an invitation for another Staff record or an unknown shape", async (row) => {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({ data: [row], page: { has_more: false, next_cursor: null } }),
          { status: 200 },
        ),
    ),
  );
  await expect(listStaffLoginInvitations(scope)).rejects.toThrow();
});
