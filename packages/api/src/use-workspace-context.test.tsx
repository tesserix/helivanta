import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { beginTenantTransition, cancelTenantTransition } from "./tenant-transition";
import { useWorkspaceContext } from "./use-workspace-context";

afterEach(() => {
  cancelTenantTransition();
  vi.unstubAllGlobals();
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
