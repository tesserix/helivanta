import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import { useWorkspaceContext } from "./use-workspace-context";

afterEach(() => {
  cancelTenantTransition();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const initializingIdentity = {
  tenant_id: "33333333-3333-4333-8333-333333333333",
  subject: "TEST-initializing-owner",
  data: [],
};
function initializedContext(kind: "hospital" | "pharmacy" = "pharmacy") {
  return Response.json({
    tenant_id: initializingIdentity.tenant_id,
    subject: initializingIdentity.subject,
    kind,
  });
}
function unavailableWorkspace() {
  return Response.json(
    { error: "workspace_context_unavailable", message: "TEST workspace not yet available" },
    { status: 503 },
  );
}
function initializationHook(handler: (url: string, request?: RequestInit) => Promise<Response>) {
  vi.stubGlobal("fetch", vi.fn(handler));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const hook = renderHook(() => useWorkspaceContext(), { wrapper });
  return { ...hook, client };
}
async function tick(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

it("waits for delayed owner initialization without guessing a kind or changing verified identity", async () => {
  vi.useFakeTimers();
  let reads = 0;
  let identities = 0;
  const hook = initializationHook(async (url, request) => {
    if (url.endsWith("/iam/me/permissions")) {
      identities++;
      return Response.json(initializingIdentity);
    }
    expect(new Headers(request?.headers).get("X-Helivanta-Expected-Tenant")).toBe(
      initializingIdentity.tenant_id,
    );
    reads++;
    return reads === 1 ? unavailableWorkspace() : initializedContext();
  });
  try {
    await tick(1);
    expect(hook.result.current.kind).toBeNull();
    expect(hook.result.current.isLoading).toBe(true);
    expect(hook.result.current.error).toBeNull();
    await tick(1_001);
    expect(hook.result.current.kind).toBe("pharmacy");
    expect(hook.result.current.error).toBeNull();
    expect(reads).toBe(2);
    expect(identities).toBe(1);
  } finally {
    hook.unmount();
    hook.client.clear();
  }
});

it("stops unavailable initialization after a bounded read budget", async () => {
  vi.useFakeTimers();
  let reads = 0;
  const hook = initializationHook(async (url) => {
    if (url.endsWith("/iam/me/permissions")) return Response.json(initializingIdentity);
    reads++;
    return unavailableWorkspace();
  });
  try {
    await tick(100_000);
    expect(reads).toBeGreaterThan(1);
    expect(reads).toBeLessThanOrEqual(7);
    expect(hook.result.current.kind).toBeNull();
    expect(hook.result.current.isLoading).toBe(false);
    expect(hook.result.current.error).toMatchObject({ status: 503 });
    const ended = reads;
    await tick(100_000);
    expect(reads).toBe(ended);
  } finally {
    hook.unmount();
    hook.client.clear();
  }
});

it.each([
  [401, "unauthenticated"],
  [403, "forbidden"],
  [404, "not_found"],
  [503, "authorization_unavailable"],
])("does not retry status%s or an unrelated authority failure (%s)", async (status, code) => {
  vi.useFakeTimers();
  let reads = 0;
  const hook = initializationHook(async (url) => {
    if (url.endsWith("/iam/me/permissions")) return Response.json(initializingIdentity);
    reads++;
    return Response.json({ error: code, message: "TEST refusal" }, { status });
  });
  try {
    await tick(100_000);
    expect(reads).toBe(1);
    expect(hook.result.current.kind).toBeNull();
    expect(hook.result.current.error).toMatchObject({ status });
  } finally {
    hook.unmount();
    hook.client.clear();
  }
});

it("hides a previously verified kind while its background read is unavailable", async () => {
  vi.useFakeTimers();
  let reads = 0;
  const hook = initializationHook(async (url) => {
    if (url.endsWith("/iam/me/permissions")) return Response.json(initializingIdentity);
    reads++;
    return reads === 2 ? unavailableWorkspace() : initializedContext("hospital");
  });
  try {
    await tick(1);
    expect(hook.result.current.kind).toBe("hospital");
    act(() => {
      void hook.client.invalidateQueries({ queryKey: ["workspace-context"] });
    });
    await tick(1);
    expect(hook.result.current.kind).toBeNull();
    expect(hook.result.current.isLoading).toBe(true);
    await tick(1_001);
    expect(hook.result.current.kind).toBe("hospital");
  } finally {
    hook.unmount();
    hook.client.clear();
  }
});

it("does not retry or accept a workspace body belonging to another tenant", async () => {
  vi.useFakeTimers();
  let reads = 0;
  const hook = initializationHook(async (url) => {
    if (url.endsWith("/iam/me/permissions")) return Response.json(initializingIdentity);
    reads++;
    return Response.json({
      tenant_id: "44444444-4444-4444-8444-444444444444",
      subject: initializingIdentity.subject,
      kind: "hospital",
    });
  });
  try {
    await tick(100_000);
    expect(reads).toBe(1);
    expect(hook.result.current.kind).toBeNull();
    expect(hook.result.current.error).toBeTruthy();
  } finally {
    hook.unmount();
    hook.client.clear();
  }
});

it("cancels an old tenant's queued readiness retry when the account changes", async () => {
  vi.useFakeTimers();
  const next = {
    tenant_id: "55555555-5555-4555-8555-555555555555",
    subject: "TEST-next-owner",
    data: [],
  };
  let identity = initializingIdentity;
  let previousReads = 0;
  let nextReads = 0;
  const hook = initializationHook(async (url, request) => {
    if (url.endsWith("/iam/me/permissions")) return Response.json(identity);
    const tenant = new Headers(request?.headers).get("X-Helivanta-Expected-Tenant");
    if (tenant === initializingIdentity.tenant_id) {
      previousReads++;
      return unavailableWorkspace();
    }
    expect(tenant).toBe(next.tenant_id);
    nextReads++;
    return Response.json({ tenant_id: next.tenant_id, subject: next.subject, kind: "pharmacy" });
  });
  try {
    await tick(1);
    act(() => beginTenantTransition());
    act(() => {
      identity = next;
      hook.client.setQueryData(["iam", "me", "permissions"], next);
      cancelTenantTransition();
    });
    await tick(100_000);
    expect(previousReads).toBe(1);
    expect(nextReads).toBe(1);
    expect(hook.result.current.kind).toBe("pharmacy");
    expect(hook.result.current.error).toBeNull();
  } finally {
    hook.unmount();
    hook.client.clear();
  }
});

it("recovers the workspace kind after an unavailable initial account lookup", async () => {
  const identity = {
    tenant_id: "11111111-1111-4111-8111-111111111111",
    subject: "pharmacy-owner",
    data: [],
  };
  let unavailable = true;
  let contextRequests = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url.endsWith("/iam/me/permissions"))
        return unavailable
          ? Response.json(
              { error: "authorization_unavailable", message: "Synthetic account lookup failure" },
              { status: 503 },
            )
          : Response.json(identity);
      contextRequests++;
      return Response.json({
        tenant_id: identity.tenant_id,
        subject: identity.subject,
        kind: "pharmacy",
      });
    }),
  );
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result, unmount } = renderHook(() => useWorkspaceContext(), { wrapper });
  try {
    await waitFor(() => expect(result.current.error).toMatchObject({ status: 503 }));
    expect(result.current.kind).toBeNull();
    expect(result.current.isLoading).toBe(false);
    expect(contextRequests).toBe(0);
    unavailable = false;
    await act(async () => {
      await result.current.refresh();
    });
    await waitFor(() => expect(result.current.kind).toBe("pharmacy"));
    expect(result.current.error).toBeNull();
    expect(contextRequests).toBe(1);
  } finally {
    unmount();
    client.clear();
  }
});

it("retries an unavailable kind lookup without replacing the verified account", async () => {
  const identity = {
    tenant_id: "11111111-1111-4111-8111-111111111111",
    subject: "pharmacy-owner",
    data: [],
  };
  let unavailable = true;
  let identityRequests = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url.endsWith("/iam/me/permissions")) {
        identityRequests++;
        return Response.json(identity);
      }
      return unavailable
        ? Response.json(
            { error: "unavailable", message: "Synthetic workspace lookup failure" },
            { status: 503 },
          )
        : Response.json({
            tenant_id: identity.tenant_id,
            subject: identity.subject,
            kind: "pharmacy",
          });
    }),
  );
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result, unmount } = renderHook(() => useWorkspaceContext(), { wrapper });
  try {
    await waitFor(() => expect(result.current.error).toMatchObject({ status: 503 }));
    expect(result.current.kind).toBeNull();
    expect(result.current.isLoading).toBe(false);
    unavailable = false;
    await act(async () => {
      await result.current.refresh();
    });
    await waitFor(() => expect(result.current.kind).toBe("pharmacy"));
    expect(result.current.error).toBeNull();
    expect(identityRequests).toBe(1);
  } finally {
    unmount();
    client.clear();
  }
});

it("removes the previous onboarding type while switching accounts and waits for the new tenant", async () => {
  const first = {
    tenant_id: "11111111-1111-4111-8111-111111111111",
    subject: "hospital-owner",
    data: [],
  };
  const second = {
    tenant_id: "22222222-2222-4222-8222-222222222222",
    subject: "pharmacy-owner",
    data: [],
  };
  let identity = first;
  let continuePharmacy!: () => void;
  const held = new Promise<void>((resolve) => {
    continuePharmacy = resolve;
  });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, request?: RequestInit) => {
      if (url.endsWith("/iam/me/permissions")) return Response.json(identity);
      const tenant = new Headers(request?.headers).get("X-Helivanta-Expected-Tenant");
      if (tenant === second.tenant_id) await held;
      const current = tenant === first.tenant_id ? first : second;
      return Response.json({
        tenant_id: current.tenant_id,
        subject: current.subject,
        kind: current === first ? "hospital" : "pharmacy",
      });
    }),
  );
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result, unmount } = renderHook(() => useWorkspaceContext(), { wrapper });
  await waitFor(() => expect(result.current.kind).toBe("hospital"));
  act(() => beginTenantTransition());
  expect(result.current.kind).toBeNull();
  act(() => {
    identity = second;
    client.setQueryData(["iam", "me", "permissions"], second);
    cancelTenantTransition();
  });
  expect(result.current.kind).toBeNull();
  await act(async () => continuePharmacy());
  await waitFor(() => expect(result.current.kind).toBe("pharmacy"));
  unmount();
  client.clear();
});
