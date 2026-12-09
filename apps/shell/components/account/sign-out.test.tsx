import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { apiFetch, ApiError, notifySessionChanged } from "@helivanta/api";
import { AccountSignOut } from "./sign-out";
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  apiFetch: vi.fn(),
  notifySessionChanged: vi.fn(),
}));
beforeEach(() => vi.clearAllMocks());
function show(onLocalSignOut?: () => void) {
  const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <AccountSignOut logoutOrigin="https://provider.example" onLocalSignOut={onLocalSignOut} />
    </QueryClientProvider>,
  );
}
describe("account sign-out recovery", () => {
  it("keeps retry available on a network failure", async () => {
    vi.mocked(apiFetch).mockRejectedValue(new Error("offline"));
    show();
    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("status")).toHaveTextContent("Please try again");
    await waitFor(() => expect(screen.getByRole("button", { name: "Sign out" })).toBeEnabled());
    expect(notifySessionChanged).not.toHaveBeenCalled();
  });
  it("announces local sign-out and keeps a revocation retry", async () => {
    const local = vi.fn();
    vi.mocked(apiFetch).mockRejectedValue(
      new ApiError("account_signout_incomplete", "Please try again.", 503),
    );
    show(local);
    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("status")).toHaveTextContent("signed out on this device");
    expect(notifySessionChanged).toHaveBeenCalledTimes(1);
    expect(local).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(screen.getByRole("button", { name: "Sign out" })).toBeEnabled());
  });
  it("refuses an unexpected redirect origin", async () => {
    vi.mocked(apiFetch).mockResolvedValue({ redirect: "https://unexpected.example/logout" });
    show();
    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("status")).toHaveTextContent("couldn't finish signing out");
    expect(notifySessionChanged).not.toHaveBeenCalled();
  });
});
