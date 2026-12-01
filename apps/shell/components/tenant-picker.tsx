"use client";

import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  beginTenantTransition,
  clearPermissionsCache,
  clearRenewAt,
  notifySessionChanged,
  useApiMutation,
  useApiQuery,
  accountProfileSchema,
} from "@helivanta/api";
import { Button, ConfirmDialog, useConfirmLeave } from "@helivanta/ui";

export function TenantPicker() {
  const profileQuery = useApiQuery(["iam", "me", "profile"], "/iam/me/profile");
  const profile = accountProfileSchema.safeParse(profileQuery.data);
  const tenantName =
    !profileQuery.isError && profile.success ? profile.data.tenant_name : undefined;
  const [confirming, setConfirming] = useState(false);
  const confirmLeave = useConfirmLeave();
  const cache = useQueryClient();
  const switchAccount = useApiMutation(
    async () => {
      beginTenantTransition();
      let confirmed = false;
      try {
        const result = await fetch("/logout", { method: "POST" });
        confirmed = result.ok && (await result.json()).ok === true;
      } catch {
        // Unconfirmed, below.
      }
      clearPermissionsCache();
      clearRenewAt();
      cache.clear();
      notifySessionChanged();
      // POST /logout revoked the session and ended the Zitadel session
      // (#915 spec D4) before this line runs, so the next sign-in can never
      // ride on the current one. Someone who asked to switch goes straight to
      // a fresh sign-in (#1947 D6): ?again=1 starts email-login without
      // consulting any session (#1830 D1). A sign-out it did not confirm has
      // still dropped this browser's session cookie, so the current account
      // is gone either way; the failure landing never resumes a session and
      // is never skipped (#915 C1).
      window.location.href = confirmed ? "/login?again=1" : "/login?signout=failed";
    },
    { suppressErrorToast: true },
  );

  return (
    <div className="space-y-2">
      <div className="flex items-center gap-3">
        <span
          role="status"
          aria-label="Current tenant"
          title={tenantName}
          className="max-w-48 truncate text-sm font-medium"
        >
          {tenantName ?? (profileQuery.isPending ? "Loading account…" : "Account name unavailable")}
        </span>
        <Button
          variant="outline"
          onClick={() => confirmLeave(() => setConfirming(true))}
          disabled={switchAccount.isPending}
        >
          Switch account
        </Button>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Switch account?"
        description="You'll be signed out on all your devices."
        confirmLabel="Sign out and switch"
        busy={switchAccount.isPending}
        onConfirm={() => {
          setConfirming(false);
          switchAccount.mutate();
        }}
      />
    </div>
  );
}
