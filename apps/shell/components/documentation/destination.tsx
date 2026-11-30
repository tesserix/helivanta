"use client";

import {
  capabilityForPage,
  useApiQuery,
  usePermissions,
  useReleaseCapabilities,
  type PermissionsResponse,
} from "@helivanta/api";
import { GuardedLink as Link, ZONES } from "@helivanta/ui";

export function DocumentationDestination({ href }: { href: string }) {
  const { isLoading, tenantId, subject } = usePermissions();
  const release = useReleaseCapabilities();
  const identity = useApiQuery<PermissionsResponse>(
    ["iam", "me", "permissions"],
    "/iam/me/permissions",
    { staleTime: 0, retry: false },
  );
  const page = ZONES.flatMap((zone) => zone.pages).find((item) => item.href === href);
  const checking =
    isLoading ||
    identity.isFetching ||
    release.isLoading ||
    release.isTransitioning ||
    !tenantId ||
    !subject;
  if (!page || checking)
    return (
      <p role="status" className="text-sm text-muted-foreground">
        Checking this account’s workspace access…
      </p>
    );
  if (release.error || identity.error)
    return (
      <p className="text-sm text-muted-foreground">
        Current feature availability is unavailable. You can continue reading this guide.
      </p>
    );
  if (
    !release.available(capabilityForPage(href)) ||
    !(
      identity.data?.subject === subject &&
      identity.data?.tenant_id === tenantId &&
      (page.permission === "public" ||
        identity.data.data.includes(page.permission) ||
        page.alternativePermissions?.some((permission) => identity.data?.data.includes(permission)))
    )
  )
    return (
      <p className="text-sm text-muted-foreground">
        This workspace is not available to this account. Reading its guide does not enable it.
      </p>
    );
  return (
    <div className="space-y-2">
      <Link href={href} className="font-medium underline underline-offset-4">
        Open {page.label}
      </Link>
      <p className="text-sm text-muted-foreground">
        Feature enabled for this account. Current outlet, duty and operation prerequisites are
        checked in the workspace.
      </p>
    </div>
  );
}
