"use client";

import {
  capabilityForPage,
  enrollmentRequestOptions,
  useApiQuery,
  usePermissions,
  useReleaseCapabilities,
  useTenantTransition,
  type Hospital,
  type Page,
  type PermissionsResponse,
  type PharmacyOrganization,
} from "@helivanta/api";
import { PanelLink } from "@helivanta/ui";

type Prompt = { href: string; name: string };

// #1767 D3: signup no longer asks for contacts and addresses, so the dashboard
// asks for them, only of a viewer who can save them, until they are saved. It
// cannot be dismissed; saving is what removes it. Convenience only: the API
// enforces who may write.
export function BusinessProfilePrompt() {
  const transition = useTenantTransition();
  const { can } = usePermissions();
  const release = useReleaseCapabilities();
  const identity = useApiQuery<PermissionsResponse>(
    ["iam", "me", "permissions"],
    "/iam/me/permissions",
    { enabled: !transition },
  );
  const scope =
    identity.data?.tenant_id && identity.data.subject
      ? { tenantId: identity.data.tenant_id, subject: identity.data.subject }
      : null;
  const ready = !transition && !!scope && !identity.isFetching && !release.error;
  const hospitalsAllowed =
    ready && can("workforce.hospital.manage") && release.available(capabilityForPage("/workforce"));
  const pharmaciesAllowed =
    ready &&
    can("pharmacy.access.manage") &&
    release.available(capabilityForPage("/pharmacy/setup"));
  // shortcut: reads the first page of each list (the hospitals or pharmacies a
  // tenant starts with); upgrade to paging if tenants manage more than a page.
  const hospitals = useApiQuery<Page<Hospital>>(
    ["workforce", "hospitals", scope?.tenantId, scope?.subject, "profile-prompt"],
    "/workforce/hospitals",
    {
      enabled: hospitalsAllowed,
      gcTime: 0,
      request: scope ? enrollmentRequestOptions(scope) : undefined,
    },
  );
  const pharmacies = useApiQuery<Page<PharmacyOrganization>>(
    ["pharmacy", scope?.tenantId, "organizations", "profile-prompt"],
    "/pharmacy/pharmacies",
    { enabled: pharmaciesAllowed, gcTime: 0, request: { cache: "no-store" } },
  );
  const settled = <T,>(query: { data?: Page<T>; error: unknown; isFetching: boolean }) =>
    !query.error && !query.isFetching ? (query.data?.data ?? []) : [];
  const prompts: Prompt[] = [
    ...(hospitalsAllowed ? settled(hospitals) : [])
      // A reader cannot save, and a missing flag (an older API) is not "incomplete".
      .filter((row) => row.access_level === "manager" && row.business_profile_complete === false)
      .map((row) => ({
        href: `/workforce?hospital=${row.id}&details=edit`,
        name: row.name,
      })),
    ...(pharmaciesAllowed ? settled(pharmacies) : [])
      .filter((row) => row.business_profile_complete === false)
      .map((row) => ({
        href: `/pharmacy/setup?pharmacy=${row.id}&details=edit`,
        name: row.name,
      })),
  ];
  if (prompts.length === 0) return null;
  return (
    <nav aria-label="Finish setting up" className="mb-6 grid gap-3">
      {prompts.map((prompt) => (
        <PanelLink key={prompt.href} href={prompt.href}>
          <div className="font-medium">Add organisation details for {prompt.name}</div>
          <p className="mt-1 text-sm text-muted-foreground">
            Add a contact phone, organisation email and the head office and main branch addresses.
          </p>
        </PanelLink>
      ))}
    </nav>
  );
}
