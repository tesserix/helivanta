"use client";

import {
  useMutation,
  useQuery,
  useQueryClient,
  type UseMutationResult,
  type UseQueryOptions,
  type UseQueryResult,
} from "@tanstack/react-query";
import { toast } from "sonner";
import { POLL_INTERVAL_MS, apiFetch, type ApiQueryRequest } from "./client";

// Borrowed from React Query rather than restated: it guards `placeholderData`
// with a conditional type it does not export, so a hand-written `T` is
// rejected at the call site. Reading the option's type off `UseQueryOptions`
// keeps this in step with the library. For every response shape this package
// deals in (JSON objects and arrays) it resolves to plain `T`.
type PlaceholderValue<T> = NonNullable<UseQueryOptions<T, Error, T, unknown[]>["placeholderData"]>;

export function useApiQuery<T>(
  key: unknown[],
  path: string,
  opts: {
    poll?: boolean | ((data: T | undefined) => boolean);
    placeholderData?: PlaceholderValue<T>;
    enabled?: boolean;
    gcTime?: number;
    staleTime?: number;
    refetchOnWindowFocus?: boolean;
    request?: ApiQueryRequest;
    // retry false is for a read whose failure must show at once (fail closed).
    retry?: boolean;
    // fetcher replaces apiFetch for a read that needs a typed client, such as
    // an account-scoped request that checks its tenant and parses its schema.
    fetcher?: (signal: AbortSignal) => Promise<T>;
  } = {},
): UseQueryResult<T, Error> {
  const poll = opts.poll;
  return useQuery({
    queryKey: key,
    queryFn: ({ signal }) =>
      opts.fetcher ? opts.fetcher(signal) : apiFetch<T>(path, { ...opts.request, signal }),
    refetchInterval:
      typeof poll === "function"
        ? (query) => (poll(query.state.data) ? POLL_INTERVAL_MS : false)
        : poll
          ? POLL_INTERVAL_MS
          : undefined,
    // placeholderData, not initialData: it is shown while the request is
    // in flight but never written to the query cache, so a locally cached
    // value can never be mistaken for a server response or served to a
    // later consumer of the same key.
    placeholderData: opts.placeholderData,
    // enabled defaults to true (react-query's own default) so every
    // existing call site is unaffected. Added for callers that can only
    // decide whether a session exists to query against after render —
    // components/session-renewal.tsx on /login, specifically — where the
    // alternative (calling the hook conditionally) would break the Rules
    // of Hooks.
    enabled: opts.enabled,
    gcTime: opts.gcTime,
    staleTime: opts.staleTime,
    refetchOnWindowFocus: opts.refetchOnWindowFocus,
    // Only when set: an explicit undefined would replace the client default.
    ...(opts.retry === undefined ? {} : { retry: opts.retry }),
  });
}

export function useApiMutation<TData, TVars = void>(
  fn: (vars: TVars) => Promise<TData>,
  opts: {
    gcTime?: number;
    // A function picks the toast from the result, for a command whose
    // success has more than one outcome (an unlock that was not needed).
    successToast?: string | ((data: TData) => string | undefined);
    invalidate?: unknown[][];
    onSuccess?: (data: TData) => void;
    // onError runs after the hook's own error handling, for a caller that must
    // react to a settled refusal (a new command id, for example).
    onError?: (error: Error) => void;
    // suppressErrorToast opts a caller OUT of the automatic
    // toast.error(error.message) below. Default false, because that
    // toast is the right behaviour for almost every mutation in this
    // codebase: it needs no per-component error UI to work.
    //
    // The one class of exception is a mutation that ALREADY renders its
    // own dedicated, more specific error surface next to the fields it
    // concerns — apps/shell/app/login/login-card.tsx's credential check is the
    // motivating case: it shows the API's shared refusal message in a
    // `role="alert"` paragraph next to the email/password fields (spec
    // D5/D6), which is what a screen reader user focused on the form
    // actually expects. Leaving the toast on top of that is not wrong,
    // exactly, but it is the same message shown twice through two
    // different channels for no reason, and review flagged it as
    // confusing rather than helpful. This flag exists so that caller can
    // suppress the toast WITHOUT losing every other useApiMutation
    // behaviour (success toast, cache invalidation, onSuccess) or
    // falling back to a hand-rolled useMutation that would drift from
    // this hook's shared contract.
    suppressErrorToast?: boolean;
    // invalidateOnError also refreshes the invalidate keys when the write
    // fails: a 409 usually means someone else changed the record, and the
    // screen must show what it is now, not what it was.
    invalidateOnError?: boolean;
    networkMode?: "online" | "always";
  } = {},
): UseMutationResult<TData, Error, TVars> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: fn,
    gcTime: opts.gcTime,
    networkMode: opts.networkMode,
    onSuccess: (data) => {
      const message =
        typeof opts.successToast === "function" ? opts.successToast(data) : opts.successToast;
      if (message) toast.success(message);
      for (const key of opts.invalidate ?? []) {
        void queryClient.invalidateQueries({ queryKey: key });
      }
      opts.onSuccess?.(data);
    },
    onError: (error) => {
      if (!opts.suppressErrorToast) toast.error(error.message);
      if (opts.invalidateOnError) {
        for (const key of opts.invalidate ?? []) {
          void queryClient.invalidateQueries({ queryKey: key });
        }
      }
      opts.onError?.(error);
    },
  });
}

/**
 * useApiRefresh refreshes cached queries after a change the screen learned
 * of by polling rather than by its own mutation: a UPI payment confirmed by
 * the provider (#211), which wrote a receipt the screen did not post.
 */
export function useApiRefresh(): (keys: unknown[][]) => void {
  const queryClient = useQueryClient();
  return (keys) => {
    for (const key of keys) void queryClient.invalidateQueries({ queryKey: key });
  };
}
