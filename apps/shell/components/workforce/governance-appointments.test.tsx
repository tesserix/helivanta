import { useReducer } from "react";
import { screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { NavigationGuardProvider } from "@helivanta/ui";
import { GovernanceAppointments } from "./governance-appointments";

const scope = { tenantId: "11111111-1111-4111-8111-111111111111", subject: "synthetic-owner" };
const hospital = "22222222-2222-4222-8222-222222222222";
const member = {
  id: "019aaaaa-aaaa-7aaa-8aaa-aaaaaaaaaaaa",
  subject: "synthetic-reviewer",
  role_key: "staff_member",
  membership_epoch: 7,
  created_at: "2026-11-17T00:00:00Z",
};
const state = vi.hoisted(() => ({
  disabled: new Set<string>(),
  kind: "hospital" as "hospital" | "pharmacy" | null,
  contextLoading: false,
  contextError: null as Error | null,
}));
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  useWorkspaceContext: () => ({
    kind: state.kind,
    isLoading: state.contextLoading,
    error: state.contextError,
    refresh: vi.fn(),
  }),
  useReleaseCapabilities: () => ({
    available: (key: string) => !state.disabled.has(key) && key !== "supplier_collaboration",
  }),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => "/workforce/access",
  useSearchParams: () => new URLSearchParams(),
}));
const page = (data: unknown[]) => ({ data, page: { has_more: false, next_cursor: null } });
afterEach(() => {
  vi.unstubAllGlobals();
  state.disabled.clear();
  state.kind = "hospital";
  state.contextLoading = false;
  state.contextError = null;
});

function setup(
  options: {
    failFirst?: boolean;
    membersRefused?: boolean;
    recover?: boolean;
    emptyPharmacies?: boolean;
    pharmaciesUnavailable?: boolean;
    pharmacyContinuation?: boolean;
    contextSwitch?: boolean;
  } = {},
) {
  const commands: { url: string; body: Record<string, unknown> }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const headers = new Headers(init?.headers);
      expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
      expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
      if (url.includes("membership-candidates"))
        return options.membersRefused
          ? Response.json({ error: "forbidden" }, { status: 403 })
          : Response.json(page([member]));
      if (url.endsWith("member-presentations"))
        return Response.json({
          tenant_id: scope.tenantId,
          actor_subject: scope.subject,
          data: [
            {
              subject: member.subject,
              available: true,
              name: "QA Reviewer",
              email: "reviewer@example.test",
              roles: [{ key: "staff_member", label: "Staff member" }],
            },
          ],
        });
      if (url.includes("/workforce/pharmacies?"))
        return options.pharmaciesUnavailable
          ? Response.json({ error: "unavailable" }, { status: 503 })
          : Response.json(
              options.pharmacyContinuation && !url.includes("cursor=")
                ? { data: [], page: { has_more: true, next_cursor: "next-pharmacy-page" } }
                : page(
                    options.emptyPharmacies
                      ? []
                      : [
                          {
                            pharmacy_id: hospital,
                            name: "QA Retail Pharmacy",
                            access_level: "manager",
                            created_at: "2026-11-17T00:00:00Z",
                          },
                        ],
                  ),
            );
      if (url.includes("/workforce/hospitals?"))
        return Response.json(
          page([{ id: hospital, name: "Main branch", access_level: "manager" }]),
        );
      if (url.includes("governance-grants")) {
        const body = JSON.parse(init?.body as string);
        commands.push({ url, body });
        if (options.failFirst && commands.length === 1)
          return Response.json({ error: "unavailable" }, { status: 503 });
        return Response.json({
          id: url.split("/").at(-1),
          tenant_id: scope.tenantId,
          input: body,
          status: "provisional_active",
          version: 1,
          issued_by: scope.subject,
          owner_count: 1,
          authorization_mode: "single_owner_provisional",
          created_at: "2026-11-17T00:00:00Z",
          updated_at: "2026-11-17T00:00:00Z",
        });
      }
      throw new Error("Unexpected request: " + url);
    }),
  );
  return {
    ...renderWithProviders(
      <NavigationGuardProvider>
        {options.contextSwitch ? (
          <SwitchingAppointments />
        ) : (
          <GovernanceAppointments scope={scope} />
        )}
      </NavigationGuardProvider>,
    ),
    commands,
  };
}

async function prepare(user: ReturnType<typeof setup>["user"]) {
  await user.click(await screen.findByRole("combobox", { name: "Reviewer account" }));
  await user.click(
    await screen.findByRole("option", { name: /QA Reviewer.*reviewer@example.test.*Staff member/ }),
  );
  await user.click(screen.getByRole("combobox", { name: "Appointment scope" }));
  await user.click(screen.getByRole("option", { name: "Hospital" }));
  await user.click(screen.getByRole("combobox", { name: "Hospital" }));
  await user.click(await screen.findByRole("option", { name: "Main branch" }));
  await user.type(screen.getByLabelText("Starts at (UTC)"), "2026-11-17T15:00");
  await user.type(screen.getByLabelText("Expires at (UTC)"), "2026-11-17T16:00");
  await user.type(
    screen.getByLabelText("Appointment reason"),
    "Review synthetic Staff account links",
  );
  await user.click(screen.getByLabelText(/I have reviewed the account/));
}

it("appoints a named member with the selected scope and original membership epoch", async () => {
  const { user, commands } = setup();
  await prepare(user);
  await user.click(screen.getByRole("button", { name: "Submit appointment" }));
  await waitFor(() => expect(commands).toHaveLength(1));
  expect(commands[0].body).toEqual({
    subject: member.subject,
    expected_membership_epoch: 7,
    template_key: "workforce.account_link_reviewer.v1",
    scope_kind: "hospital",
    scope_id: hospital,
    reason: "Review synthetic Staff account links",
    valid_from: "2026-11-17T15:00:00.000Z",
    expires_at: "2026-11-17T16:00:00.000Z",
  });
  expect(await screen.findByText(/Provisional authority/)).toBeInTheDocument();
  expect(screen.queryByText(member.subject)).not.toBeInTheDocument();
});

it("retries an uncertain response with the same command, payload, epoch and validity", async () => {
  const { user, commands } = setup({ failFirst: true });
  await prepare(user);
  await user.click(screen.getByRole("button", { name: "Submit appointment" }));
  await user.click(await screen.findByRole("button", { name: "Retry original appointment" }));
  await screen.findByText(/Provisional authority/);
  expect(commands).toHaveLength(2);
  expect(commands[1]).toEqual(commands[0]);
});

it("keeps unreleased operating roles and supplier scopes out of the form", async () => {
  const { user, commands } = setup();
  await user.click(await screen.findByRole("combobox", { name: "Review role" }));
  expect(
    screen.queryByRole("option", { name: "Independent employer operating-access reviewer" }),
  ).not.toBeInTheDocument();
  await user.click(screen.getByRole("option", { name: "Staff account-link reviewer" }));
  await user.click(screen.getByRole("combobox", { name: "Appointment scope" }));
  expect(screen.queryByRole("option", { name: "Supplier" })).not.toBeInTheDocument();
  expect(commands).toHaveLength(0);
});

it("withholds private account choices on authority refusal", async () => {
  const { commands } = setup({ membersRefused: true });
  expect((await screen.findAllByRole("alert")).length).toBeGreaterThan(0);
  expect(screen.queryByRole("combobox", { name: "Reviewer account" })).not.toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Submit appointment" })).toBeDisabled();
  expect(commands).toHaveLength(0);
});

it("does not offer pharmacy scope when Pharmacy Staff is disabled", async () => {
  state.disabled.add("pharmacy_staff");
  const { user } = setup();
  await user.click(await screen.findByRole("combobox", { name: "Appointment scope" }));
  expect(screen.queryByRole("option", { name: "Pharmacy" })).not.toBeInTheDocument();
  expect(screen.getByRole("option", { name: "Hospital" })).toBeInTheDocument();
});

it("refuses an expiry before the start without creating a command", async () => {
  const { user, commands } = setup();
  await prepare(user);
  await user.clear(screen.getByLabelText("Expires at (UTC)"));
  await user.type(screen.getByLabelText("Expires at (UTC)"), "2026-11-17T14:00");
  await user.click(screen.getByRole("button", { name: "Submit appointment" }));
  expect(await screen.findByText(/Expiry must be after/)).toBeInTheDocument();
  expect(commands).toHaveLength(0);
});

it("shows an inline error for an overlong appointment reason without creating a command", async () => {
  const { user, commands } = setup();
  await prepare(user);
  const reason = screen.getByLabelText("Appointment reason");
  await user.clear(reason);
  await user.click(reason);
  await user.paste("x".repeat(501));
  await user.click(screen.getByRole("button", { name: "Submit appointment" }));
  expect(await screen.findByText("Use at most 500 characters.")).toBeInTheDocument();
  expect(commands).toHaveLength(0);
});

it("defaults an independent pharmacy appointment to Pharmacy without hospital choices or calls", async () => {
  state.kind = "pharmacy";
  const { user, commands } = setup();
  expect(await screen.findByRole("combobox", { name: "Appointment scope" })).toHaveTextContent(
    "Pharmacy",
  );
  expect(await screen.findByRole("combobox", { name: "Pharmacy" })).toBeInTheDocument();
  expect(screen.queryByRole("combobox", { name: "Hospital" })).not.toBeInTheDocument();
  await user.click(screen.getByRole("combobox", { name: "Appointment scope" }));
  expect(screen.queryByRole("option", { name: "Hospital" })).not.toBeInTheDocument();
  expect(
    vi.mocked(fetch).mock.calls.some(([url]) => String(url).includes("/workforce/hospitals")),
  ).toBe(false);
  expect(commands).toHaveLength(0);
});

it("submits the named pharmacy scope and original membership epoch", async () => {
  state.kind = "pharmacy";
  const { user, commands } = setup();
  await user.click(await screen.findByRole("combobox", { name: "Reviewer account" }));
  await user.click(
    await screen.findByRole("option", { name: /QA Reviewer.*reviewer@example.test/ }),
  );
  await user.click(await screen.findByRole("combobox", { name: "Pharmacy" }));
  await user.click(await screen.findByRole("option", { name: "QA Retail Pharmacy" }));
  await user.type(screen.getByLabelText("Starts at (UTC)"), "2026-11-17T15:00");
  await user.type(screen.getByLabelText("Expires at (UTC)"), "2026-11-17T16:00");
  await user.type(
    screen.getByLabelText("Appointment reason"),
    "Review retail pharmacy Staff links",
  );
  await user.click(screen.getByLabelText(/I have reviewed the account/));
  await user.click(screen.getByRole("button", { name: "Submit appointment" }));
  await waitFor(() => expect(commands).toHaveLength(1));
  expect(commands[0].body).toMatchObject({
    subject: member.subject,
    expected_membership_epoch: 7,
    scope_kind: "pharmacy",
    scope_id: hospital,
    template_key: "workforce.account_link_reviewer.v1",
  });
});

it("explains an empty pharmacy directory and prevents submission", async () => {
  state.kind = "pharmacy";
  const { commands } = setup({ emptyPharmacies: true });
  expect(
    await screen.findByText(/No pharmacies are available for reviewer appointments/),
  ).toBeInTheDocument();
  expect(screen.getByRole("combobox", { name: "Pharmacy" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Submit appointment" })).toBeDisabled();
  expect(commands).toHaveLength(0);
});

it("keeps an empty pharmacy page pageable without claiming the directory is empty", async () => {
  state.kind = "pharmacy";
  const { user } = setup({ pharmacyContinuation: true });
  expect(
    await screen.findByText("No pharmacies on this page. Continue to the next page."),
  ).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Next pharmacy page" }));
  await user.click(await screen.findByRole("combobox", { name: "Pharmacy" }));
  expect(await screen.findByRole("option", { name: "QA Retail Pharmacy" })).toBeInTheDocument();
});

it("keeps pharmacy source failure distinct from an empty directory", async () => {
  state.kind = "pharmacy";
  setup({ pharmaciesUnavailable: true });
  expect(await screen.findByText("Could not verify pharmacy choices.")).toBeInTheDocument();
  expect(screen.queryByText(/No pharmacies are available/)).not.toBeInTheDocument();
  expect(screen.queryByRole("combobox", { name: "Hospital" })).not.toBeInTheDocument();
});

it.each(["loading", "unavailable"])(
  "withholds private choices while workspace context is %s",
  async (mode) => {
    state.kind = null;
    state.contextLoading = mode === "loading";
    state.contextError = mode === "unavailable" ? new Error("Unavailable context") : null;
    setup();
    expect(
      await screen.findByText(
        mode === "loading"
          ? "Checking reviewer workspace…"
          : "Could not verify reviewer workspace.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "Reviewer account" })).not.toBeInTheDocument();
    expect(fetch).not.toHaveBeenCalled();
  },
);

it("never falls back to Hospital when Pharmacy Staff availability is disabled", async () => {
  state.kind = "pharmacy";
  state.disabled.add("pharmacy_staff");
  setup();
  expect(await screen.findByRole("combobox", { name: "Review role" })).toBeInTheDocument();
  expect(screen.queryByRole("combobox", { name: "Hospital" })).not.toBeInTheDocument();
  expect(screen.queryByRole("combobox", { name: "Pharmacy" })).not.toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Submit appointment" })).toBeDisabled();
});

function SwitchingAppointments() {
  const [, refresh] = useReducer((value: number) => value + 1, 0);
  return (
    <>
      <button
        onClick={() => {
          state.kind = "hospital";
          refresh();
        }}
      >
        Switch verified test workspace
      </button>
      <GovernanceAppointments scope={scope} />
    </>
  );
}

it("clears a pharmacy draft when verified workspace context changes", async () => {
  state.kind = "pharmacy";
  const result = setup({ contextSwitch: true });
  await result.user.type(await screen.findByLabelText("Appointment reason"), "Old pharmacy draft");
  await result.user.click(screen.getByRole("button", { name: "Switch verified test workspace" }));
  expect(await screen.findByRole("combobox", { name: "Pharmacy" })).toBeInTheDocument();
  expect(screen.getByLabelText("Appointment reason")).toHaveValue("");
  expect(screen.queryByRole("combobox", { name: "Hospital" })).not.toBeInTheDocument();
  expect(result.commands).toHaveLength(0);
});

it("prefers Pharmacy on the shared Staff page even for the legacy hospital fixture", async () => {
  const { commands } = setup();
  expect(await screen.findByRole("combobox", { name: "Appointment scope" })).toHaveTextContent(
    "Pharmacy",
  );
  expect(await screen.findByRole("combobox", { name: "Pharmacy" })).toBeInTheDocument();
  expect(screen.queryByRole("combobox", { name: "Hospital" })).not.toBeInTheDocument();
  expect(commands).toHaveLength(0);
});
