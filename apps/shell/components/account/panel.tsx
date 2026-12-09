"use client";

import { useState } from "react";
import { Button } from "@tesserix/web";
import { ApiError, useApiQuery } from "@helivanta/api";
import { isRefusal, RequestFailure, Panel, PageHeading } from "@helivanta/ui";
import { loadAccount } from "@/lib/account-api";
import { ACCOUNT_LOGOUT_ORIGIN } from "@/lib/account-mode";
import { AccountSignOut } from "./sign-out";

export function AccountPanel() {
  const [locallySignedOut, setLocallySignedOut] = useState(false);
  const profile = useApiQuery(["cognito-account"], "/auth/account", {
    fetcher: loadAccount,
    enabled: !locallySignedOut,
    gcTime: 0,
    retry: false,
  });
  const refused = isRefusal(profile.error);
  return (
    <main
      className="grid min-h-svh place-items-center bg-background px-6 py-12 text-foreground"
      data-auth-surface="cognito-account"
    >
      <Panel className="w-full max-w-md">
        <p className="mb-8 text-sm font-semibold tracking-wide">
          Helivanta{" "}
          <span className="ml-2 rounded-sm bg-muted px-2 py-1 text-xs font-normal text-muted-foreground">
            Dev
          </span>
        </p>
        <PageHeading title={locallySignedOut ? "Finish signing out" : "Your account"} />
        {locallySignedOut ? (
          <p className="mt-4 text-sm leading-6 text-muted-foreground">
            Your account is signed out on this device.
          </p>
        ) : (
          <>
            {profile.isPending && (
              <p role="status" className="mt-4 text-sm text-muted-foreground">
                Checking your sign-in…
              </p>
            )}
            {profile.error && (
              <div className="mt-4">
                <RequestFailure
                  error={profile.error}
                  message="Your account is temporarily unavailable."
                  retry={() => profile.refetch()}
                />
              </div>
            )}
            {profile.error instanceof ApiError &&
              profile.error.status === 401 &&
              !locallySignedOut && (
                <Button asChild className="mt-4">
                  <a href="/login">Sign in</a>
                </Button>
              )}
            {!refused && profile.data && (
              <>
                <p className="mt-4 font-medium">{profile.data.name || "You’re signed in"}</p>
                <p className="mt-1 break-words text-sm text-muted-foreground">
                  {profile.data.email}
                </p>
                <p className="mt-6 rounded-lg bg-muted p-4 text-sm leading-6">
                  Hospital workspaces are not available in this development environment yet.
                </p>
              </>
            )}
          </>
        )}
        <AccountSignOut
          logoutOrigin={ACCOUNT_LOGOUT_ORIGIN}
          onLocalSignOut={() => setLocallySignedOut(true)}
        />
      </Panel>
    </main>
  );
}
