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
import Link from "next/link";
import { Button, PanelLink } from "@helivanta/ui";

type Prompt = { href: string; name: string };
const LIMIT = 5;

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
  // The server filters to what is missing (#1767 review I2); one row past the five shown says more remain.
  const hospitals = useApiQuery<Page<Hospital>>(
    ["workforce", "hospitals", scope?.tenantId, scope?.subject, "profile-prompt"],
    `/workforce/hospitals?business_profile=missing&limit=${LIMIT + 1}`,
    {
      enabled: hospitalsAllowed,
      gcTime: 0,
      request: scope ? enrollmentRequestOptions(scope) : undefined,
    },
  );
  const pharmacies = useApiQuery<Page<PharmacyOrganization>>(
    ["pharmacy", scope?.tenantId, "organizations", "profile-prompt"],
    `/pharmacy/pharmacies?business_profile=missing&limit=${LIMIT + 1}`,
    { enabled: pharmaciesAllowed, gcTime: 0, request: { cache: "no-store" } },
  );
  const settled = <T,>(query: { data?: Page<T>; error: unknown; isFetching: boolean }) =>
    !query.error && !query.isFetching && query.data ? query.data : undefined;
  const hospitalPage = hospitalsAllowed ? settled(hospitals) : undefined;
  const pharmacyPage = pharmaciesAllowed ? settled(pharmacies) : undefined;
  const hospitalPrompts: Prompt[] = (hospitalPage?.data ?? [])
    // A reader cannot save, and a missing flag (an older API) is not "incomplete".
    .filter((row) => row.access_level === "manager" && row.business_profile_complete === false)
    .map((row) => ({ href: `/workforce/hospitals/${row.id}/details`, name: row.name }));
  const pharmacyPrompts: Prompt[] = (pharmacyPage?.data ?? [])
    .filter((row) => row.business_profile_complete === false)
    .map((row) => ({ href: `/pharmacy/setup/${row.id}/details`, name: row.name }));
  const prompts = [...hospitalPrompts, ...pharmacyPrompts];
  const shownHospitals = Math.min(hospitalPrompts.length, LIMIT);
  const shownPharmacies = Math.min(pharmacyPrompts.length, LIMIT - shownHospitals);
  const hospitalsLeft = hospitalPrompts.length > shownHospitals || !!hospitalPage?.page.has_more;
  const pharmaciesLeft = pharmacyPrompts.length > shownPharmacies || !!pharmacyPage?.page.has_more;
  // "See all" opens the list of what is left over, on a page the viewer can reach:
  // Staff for hospitals, pharmacy setup for pharmacies only (#1767).
  const seeAll =
    hospitalsLeft && hospitalsAllowed
      ? "/workforce?business_profile=missing"
      : pharmaciesLeft && pharmaciesAllowed
        ? "/pharmacy/setup?business_profile=missing"
        : null;
  if (prompts.length === 0) return null;
  return (
    <nav aria-label="Finish setting up" className="mb-6 grid gap-3">
      {prompts.slice(0, LIMIT).map((prompt) => (
        // Each opens a page holding only that resource's details (#1938).
        <PanelLink
          key={prompt.href}
          href={prompt.href}
          className="flex flex-wrap items-center justify-between gap-3"
        >
          <div>
            <div className="font-medium">Add organisation details for {prompt.name}</div>
            <p className="mt-1 text-sm text-muted-foreground">
              Add a contact phone, organisation email and the head office and main branch addresses.
            </p>
          </div>
          {/* The card is the link; a button inside a link is invalid, so the action only looks like one. */}
          <Button asChild size="sm">
            <span>Add details</span>
          </Button>
        </PanelLink>
      ))}
      {seeAll && (
        <p className="text-sm text-muted-foreground">
          More hospitals and pharmacies need organisation details.{" "}
          <Link href={seeAll} className="underline underline-offset-4">
            See all
          </Link>
        </p>
      )}
    </nav>
  );
}
