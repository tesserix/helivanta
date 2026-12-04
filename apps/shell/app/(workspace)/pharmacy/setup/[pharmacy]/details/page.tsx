import { OrganisationDetailsPage } from "@/components/organization/organisation-details-page";

export default async function PharmacyDetailsPage({
  params,
}: {
  params: Promise<{ pharmacy: string }>;
}) {
  const { pharmacy } = await params;
  return <OrganisationDetailsPage kind="pharmacy" resourceId={pharmacy} />;
}
