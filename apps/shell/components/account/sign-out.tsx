"use client";

import { apiFetch, ApiError, notifySessionChanged, useApiMutation } from "@helivanta/api";
import { Button } from "@tesserix/web";

export function AccountSignOut({
  logoutOrigin,
  onLocalSignOut,
}: {
  logoutOrigin: string;
  onLocalSignOut?: () => void;
}) {
  const command = useApiMutation(
    async () => {
      const result = await apiFetch<unknown>("/auth/account/sign-out", { method: "POST" });
      if (
        !result ||
        typeof result !== "object" ||
        !("redirect" in result) ||
        typeof result.redirect !== "string"
      )
        throw new ApiError(
          "invalid_response",
          "We couldn't finish signing out. Please try again.",
          502,
        );
      const target = new URL(result.redirect);
      if (
        target.origin !== logoutOrigin ||
        target.pathname !== "/logout" ||
        target.searchParams.get("logout_uri") !== `${window.location.origin}/login`
      )
        throw new ApiError(
          "invalid_response",
          "We couldn't finish signing out. Please try again.",
          502,
        );
      return target.toString();
    },
    {
      suppressErrorToast: true,
      onSuccess(target) {
        notifySessionChanged();
        window.location.assign(target);
      },
      onError(error) {
        if (error instanceof ApiError && error.code === "account_signout_incomplete") {
          onLocalSignOut?.();
          notifySessionChanged();
        }
      },
    },
  );
  const localEnded =
    command.error instanceof ApiError && command.error.code === "account_signout_incomplete";
  return (
    <div className="mt-8">
      <Button
        type="button"
        variant="outline"
        onClick={() => command.mutate()}
        disabled={command.isPending}
        aria-busy={command.isPending}
        className="w-full"
      >
        {command.isPending ? "Signing out…" : "Sign out"}
      </Button>
      {command.error && (
        <p role="status" className="mt-3 text-sm text-muted-foreground">
          {localEnded
            ? "You are signed out on this device. Try again to finish signing out."
            : "We couldn't finish signing out. Please try again."}
        </p>
      )}
    </div>
  );
}
