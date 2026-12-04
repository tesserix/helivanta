import { afterEach, expect, it, vi } from "vitest";
import { readWorkspaceContext } from "./workspace-context";

const scope = { tenantId: "11111111-1111-4111-8111-111111111111", subject: "synthetic-owner" };
afterEach(() => vi.unstubAllGlobals());

it.each(["hospital", "pharmacy"])(
  "reads the authoritative %s onboarding type through Global API",
  async (kind) => {
    const body = { tenant_id: scope.tenantId, subject: scope.subject, kind };
    const fetcher = vi.fn().mockResolvedValue(Response.json(body));
    vi.stubGlobal("fetch", fetcher);
    expect(await readWorkspaceContext(scope)).toEqual(body);
    const [url, request] = fetcher.mock.calls[0];
    expect(url).toBe("/api/v1/workforce/workspace-context");
    expect(new Headers(request.headers).get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
    expect(new Headers(request.headers).get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
    expect(request.cache).toBe("no-store");
  },
);

it.each([
  { tenant_id: "22222222-2222-4222-8222-222222222222", subject: scope.subject, kind: "hospital" },
  { tenant_id: scope.tenantId, subject: "another-owner", kind: "hospital" },
  { tenant_id: scope.tenantId, subject: scope.subject, kind: "supplier" },
  { tenant_id: scope.tenantId, subject: scope.subject },
  { kind: "pharmacy" },
])("rejects malformed or switched-account context: %j", async (body) => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json(body)));
  await expect(readWorkspaceContext(scope)).rejects.toThrow();
});

it("does not default unavailable onboarding metadata to hospital", async () => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValue(
        Response.json({ error: "workspace_context_unavailable" }, { status: 503 }),
      ),
  );
  await expect(readWorkspaceContext(scope)).rejects.toThrow();
});
