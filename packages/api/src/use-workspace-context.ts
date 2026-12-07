"use client";

import { useQuery } from "@tanstack/react-query";
import { useApiQuery } from "./hooks";
import { type PermissionsResponse } from "./permissions";
import { useTenantTransition } from "./tenant-transition";
import { readWorkspaceContext } from "./workspace-context";
import { ApiError } from "./client";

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
      return readWorkspaceContext(scope, AbortSignal.any([signal, AbortSignal.timeout(5_000)]));
    },
    enabled: ready,
    staleTime: 30_000,
    gcTime: 0,
    retry: (failures, error) =>
      failures < 6 &&
      error instanceof ApiError &&
      error.status === 503 &&
      error.code === "workspace_context_unavailable",
    retryDelay: (attempt) => Math.min(1_000 * 2 ** attempt, 8_000),
    refetchOnWindowFocus: "always",
  });
  return {
    kind: ready && !query.isError && query.failureCount === 0 ? (query.data?.kind ?? null) : null,
    isLoading:
      !transition &&
      !identity.isError &&
      (identity.isPending ||
        identity.isFetching ||
        query.isPending ||
        (query.isFetching && query.failureCount > 0)),
    error: ready ? query.error : identity.error,
    refresh: identity.isError ? identity.refetch : query.refetch,
  };
}
