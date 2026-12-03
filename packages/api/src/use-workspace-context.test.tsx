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
