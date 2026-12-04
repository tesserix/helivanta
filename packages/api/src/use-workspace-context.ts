"use client";

import { useQuery } from "@tanstack/react-query";
import { useApiQuery } from "./hooks";
import { type PermissionsResponse } from "./permissions";
import { useTenantTransition } from "./tenant-transition";
import { readWorkspaceContext } from "./workspace-context";

export function useWorkspaceContext() {
  const transition = useTenantTransition();
  const identity = useApiQuery<PermissionsResponse>(
    ["iam", "me", "permissions"],
    "/iam/me/permissions",
    { enabled: !transition },
  );
  const current = identity.data;
  const scope =
    current?.tenant_id && current.subject
      ? { tenantId: current.tenant_id, subject: current.subject }
      : null;
  const ready = !transition && !!scope && !identity.isPlaceholderData && !identity.isError;
  const query = useQuery({
    queryKey: ["workspace-context", scope?.tenantId, scope?.subject],
    queryFn: ({ signal }) => {
      if (!scope) throw new Error("Wait for the current account.");
      return readWorkspaceContext(scope, signal);
    },
    enabled: ready,
    staleTime: 30_000,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: "always",
  });
  return {
    kind: ready && !query.isError ? (query.data?.kind ?? null) : null,
    isLoading:
      !transition &&
      !identity.isError &&
      (identity.isPending || identity.isFetching || query.isPending),
    error: ready ? query.error : identity.error,
    refresh: identity.isError ? identity.refetch : query.refetch,
  };
}
