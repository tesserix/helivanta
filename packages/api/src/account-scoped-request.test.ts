import { afterEach, expect, it, vi } from "vitest";
import { accountScopedRequest } from "./account-scoped-request";
import { apiFetch, ApiError } from "./client";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";

vi.mock("./client", async (original) => ({
  ...(await original<typeof import("./client")>()),
  apiFetch: vi.fn(),
}));
const scope = { tenantId: "0199e000-0000-7000-8000-000000000001", subject: "TEST-upload-editor" };
afterEach(() => {
  vi.resetAllMocks();
  cancelTenantTransition();
});
it("sends immutable private bytes with their exact media type and expected account", async () => {
  const binary = new Blob(["TEST private file"]);
  vi.mocked(apiFetch).mockResolvedValue({ source_status: "scan_pending" });
  await accountScopedRequest(scope, "/pharmacy/test-source", undefined, {
    method: "PUT",
    binary,
    contentType: "text/csv",
  });
  const options = vi.mocked(apiFetch).mock.calls[0]![1]!;
  expect(options.body).toBe(binary);
  expect(options.method).toBe("PUT");
  expect(options.cache).toBe("no-store");
  const headers = new Headers(options.headers);
  expect(headers.get("Content-Type")).toBe("text/csv");
  expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
  expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});
it("discards an upload response after a completed account transition", async () => {
  let resolve!: (value: unknown) => void;
  vi.mocked(apiFetch).mockReturnValue(
    new Promise((done) => {
      resolve = done;
    }),
  );
  const waiting = accountScopedRequest(scope, "/pharmacy/test-source", undefined, {
    method: "PUT",
    binary: new Blob(["TEST"]),
    contentType: "text/csv",
  });
  beginTenantTransition();
  cancelTenantTransition();
  resolve({ source_status: "scan_pending" });
  await expect(waiting).rejects.toThrow();
  expect(vi.mocked(apiFetch).mock.calls[0]![1]!.signal?.aborted).toBe(true);
});
it("preserves an uncertain upload failure without retrying private bytes", async () => {
  const failure = new ApiError("internal", "TEST uncertain upload", 503);
  vi.mocked(apiFetch).mockRejectedValue(failure);
  await expect(
    accountScopedRequest(scope, "/pharmacy/test-source", undefined, {
      method: "PUT",
      binary: new Blob(["TEST"]),
      contentType: "text/csv",
    }),
  ).rejects.toBe(failure);
  expect(apiFetch).toHaveBeenCalledTimes(1);
});
it("retains existing JSON command encoding", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ version: 1 });
  await accountScopedRequest(scope, "/pharmacy/test-command", undefined, {
    method: "PUT",
    body: { expected_version: 0 },
  });
  const options = vi.mocked(apiFetch).mock.calls[0]![1]!;
  expect(options.body).toBe('{"expected_version":0}');
  expect(new Headers(options.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
});
