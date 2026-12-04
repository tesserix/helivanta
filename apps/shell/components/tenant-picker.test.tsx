import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import { renderWithProviders } from "@helivanta/api/testing";
import { cancelTenantTransition, PERMISSIONS_CACHE_KEY } from "@helivanta/api";
import { NavigationGuardProvider } from "@helivanta/ui";
import { TenantPicker } from "./tenant-picker";
// POST /logout ends both sessions server-side (#915 spec D4); the picker
// then only navigates to /login.
// A confirmed switch starts a fresh sign-in on the card (#1947 D6, #1830 D1).
const navigatedToLogin = () => window.location.href === "/login?again=1";
beforeEach(() => {
  vi.stubGlobal("location", { ...window.location, href: "" });
  window.localStorage.clear();
});
afterEach(() => {
  cancelTenantTransition();
  vi.unstubAllGlobals();
});
function renderPicker() {
  return renderWithProviders(
    <NavigationGuardProvider>
      <TenantPicker />
    </NavigationGuardProvider>,
  );
}
describe("Separate account switching", () => {
  it("shows the verified current tenant name even for a single account", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        Response.json({
          subject: "synthetic-owner",
          tenant_id: "11111111-1111-4111-8111-111111111111",
          display_name: "Synthetic Owner",
          email: "owner@example.test",
          roles: [],
          tenant_name: "Yes Hospital",
        }),
      ),
    );
    renderPicker();
    await waitFor(() =>
      expect(screen.getByLabelText("Current tenant")).toHaveTextContent("Yes Hospital"),
    );
    expect(screen.getByRole("button", { name: "Switch account" })).toBeEnabled();
  });
  it.each([
    [
      200,
      {
        subject: "synthetic-owner",
        tenant_id: "private-tenant-id",
        display_name: "Owner",
        email: "owner@example.test",
        roles: [],
      },
    ],
    [
      200,
      {
        subject: "synthetic-owner",
        tenant_id: "private-tenant-id",
        display_name: "Owner",
        email: "owner@example.test",
        roles: [],
        tenant_name: " invalid name ",
      },
    ],
    [503, { error: "profile_unavailable" }],
  ])(
    "keeps switching available without inventing a name for an unavailable profile (%s)",
    async (status, body) => {
      vi.stubGlobal(
        "fetch",
        vi.fn(async () => Response.json(body, { status })),
      );
      const { user } = renderPicker();
      await waitFor(() =>
        expect(screen.getByLabelText("Current tenant")).toHaveTextContent(
          "Account name unavailable",
        ),
      );
      expect(screen.queryByText("private-tenant-id")).toBeNull();
      await user.click(screen.getByRole("button", { name: "Switch account" }));
      await user.click(screen.getByRole("button", { name: "Cancel" }));
      expect(navigatedToLogin()).toBe(false);
    },
  );
  it("requires confirmation and signs out before switching", async () => {
    let finishSignOut: (response: Response) => void = () => {};
    const fetch = vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          finishSignOut = resolve;
        }),
    );
    vi.stubGlobal("fetch", fetch);
    window.localStorage.setItem(PERMISSIONS_CACHE_KEY, "old permissions");
    const { user } = renderPicker();
    await user.click(screen.getByRole("button", { name: "Switch account" }));
    expect(fetch).not.toHaveBeenCalledWith("/logout", { method: "POST" });
    await user.click(screen.getByRole("button", { name: "Sign out and switch" }));
    // The shared-terminal guarantee: no sign-in starts until this browser's
    // session is confirmed ended.
    await waitFor(() => expect(fetch).toHaveBeenCalledWith("/logout", { method: "POST" }));
    expect(window.location.href).toBe("");
    finishSignOut(Response.json({ ok: true }));
    await waitFor(() => expect(navigatedToLogin()).toBe(true));
    expect(fetch).toHaveBeenCalledWith("/logout", { method: "POST" });
    expect(window.localStorage.getItem(PERMISSIONS_CACHE_KEY)).toBeNull();
  });
  // #915 C1: /logout drops the session cookie even when the revoke fails,
  // so the current account is NOT kept; the picker lands on the failed
  // sign-out landing, which never resumes a session.
  it.each([
    [
      "a refused sign-out",
      () => vi.fn(async () => Response.json({ error: "sign_out_failed" }, { status: 502 })),
    ],
    ["an unreachable /logout", () => vi.fn().mockRejectedValue(new TypeError("Failed to fetch"))],
  ])("lands on the failed sign-out landing after %s", async (_name, fetcher) => {
    vi.stubGlobal("fetch", fetcher());
    window.localStorage.setItem(PERMISSIONS_CACHE_KEY, "old permissions");
    const { user } = renderPicker();
    await user.click(screen.getByRole("button", { name: "Switch account" }));
    await user.click(screen.getByRole("button", { name: "Sign out and switch" }));
    await waitFor(() => expect(window.location.href).toBe("/login?signout=failed"));
    expect(window.localStorage.getItem(PERMISSIONS_CACHE_KEY)).toBeNull();
  });
  it("cancels without changing the session", async () => {
    const fetch = vi.fn();
    vi.stubGlobal("fetch", fetch);
    const { user } = renderPicker();
    await user.click(screen.getByRole("button", { name: "Switch account" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(fetch).not.toHaveBeenCalledWith("/logout", { method: "POST" });
    expect(navigatedToLogin()).toBe(false);
  });
});
