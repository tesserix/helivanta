import { beforeEach, describe, expect, it, vi } from "vitest";
import { apiFetch, ApiError } from "@helivanta/api";
import { loadAccount } from "./account-api";
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  apiFetch: vi.fn(),
}));
beforeEach(() => {
  vi.mocked(apiFetch).mockReset();
});
describe("account identity boundary", () => {
  it("uses the shared client with cancellation and no caching", async () => {
    vi.mocked(apiFetch).mockResolvedValue({ email: "account@example.test", name: "Dev Account" });
    const signal = new AbortController().signal;
    expect(await loadAccount(signal)).toEqual({
      email: "account@example.test",
      name: "Dev Account",
    });
    expect(apiFetch).toHaveBeenCalledWith("/auth/account", {
      signal,
      cache: "no-store",
      redirect: "manual",
    });
  });
  it("rejects authority fields without leaking their values into an error", async () => {
    vi.mocked(apiFetch).mockResolvedValue({
      email: "account@example.test",
      name: "Dev Account",
      tenant_id: "foreign",
      roles: ["admin"],
    });
    await expect(loadAccount()).rejects.toMatchObject({ code: "invalid_response", status: 502 });
  });
  it.each([401, 503, 429])(
    "preserves status %s for the shared refusal/retry surface",
    async (status) => {
      const error = new ApiError("unavailable", "Please try again.", status);
      vi.mocked(apiFetch).mockRejectedValue(error);
      await expect(loadAccount()).rejects.toMatchObject({ code: "unavailable", status });
    },
  );
});
