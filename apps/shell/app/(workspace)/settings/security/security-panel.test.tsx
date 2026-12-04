import { afterEach, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderWithProviders } from "@helivanta/api/testing";
import { SecurityPanel } from "./security-panel";

const tenant = "11111111-1111-4111-8111-111111111111";
const view = {
  state: "drifted",
  tenantId: tenant,
  subject: "owner",
  revision: "a".repeat(64),
  requireMfa: false,
  externalMfa: true,
  noGrace: true,
  canReconcile: true,
};
afterEach(() => vi.unstubAllGlobals());
it("shows pending after requesting enforcement and waits for native confirmation", async () => {
  let requested = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (path.endsWith("/permissions"))
        return new Response(
          JSON.stringify({ tenant_id: tenant, subject: "owner", data: ["iam.member.manage"] }),
        );
      if (init?.method === "POST") requested = true;
      return new Response(JSON.stringify({ ...view, state: requested ? "pending" : "drifted" }), {
        status: init?.method === "POST" ? 202 : 200,
      });
    }),
  );
  renderWithProviders(<SecurityPanel />);
  await userEvent
    .setup()
    .click(await screen.findByRole("button", { name: "Reapply required MFA" }));
  expect(await screen.findByText("Waiting for identity confirmation")).toBeVisible();
  expect(screen.queryByText("Required MFA is active")).not.toBeInTheDocument();
});
it("rejects a foreign-tenant response and does not offer a security change", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async (path: string) =>
        new Response(
          JSON.stringify(
            path.endsWith("/permissions")
              ? { tenant_id: tenant, subject: "owner", data: ["iam.member.manage"] }
              : { ...view, tenantId: "22222222-2222-4222-8222-222222222222" },
          ),
        ),
    ),
  );
  renderWithProviders(<SecurityPanel />);
  expect(await screen.findByText("Could not verify workspace security.")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Reapply required MFA" })).not.toBeInTheDocument();
});

function serve(state: string, post?: () => Response) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (path.endsWith("/permissions"))
        return new Response(
          JSON.stringify({ tenant_id: tenant, subject: "owner", data: ["iam.member.manage"] }),
        );
      if (init?.method === "POST" && post) return post();
      return new Response(JSON.stringify({ ...view, state, requireMfa: state === "applied" }));
    }),
  );
}

// #1938: active MFA is status only.
it("shows only the status while required MFA is active", async () => {
  serve("applied");
  renderWithProviders(<SecurityPanel />);
  expect(await screen.findByText("Required MFA is active")).toBeVisible();
  expect(screen.queryByRole("button")).not.toBeInTheDocument();
  expect(screen.queryByText(/retains its existing managed policy/)).not.toBeInTheDocument();
});

it("offers no action while the request waits for confirmation", async () => {
  serve("pending");
  renderWithProviders(<SecurityPanel />);
  expect(await screen.findByText("Waiting for identity confirmation")).toBeVisible();
  expect(screen.queryByRole("button")).not.toBeInTheDocument();
});

it("offers only reapply when the state needs attention, and a failure names no refresh control", async () => {
  serve("drifted", () => new Response(JSON.stringify({ error: "unavailable" }), { status: 503 }));
  renderWithProviders(<SecurityPanel />);
  expect(await screen.findByText("MFA requirements need attention")).toBeVisible();
  expect(screen.getAllByRole("button").map((button) => button.textContent)).toEqual([
    "Reapply required MFA",
  ]);
  await userEvent.setup().click(screen.getByRole("button", { name: "Reapply required MFA" }));
  expect(
    await screen.findByText(
      "Could not request the change. Sign out and sign in again if your authentication is older than five minutes.",
    ),
  ).toBeVisible();
  expect(screen.queryByText(/Refresh security/)).not.toBeInTheDocument();
});
