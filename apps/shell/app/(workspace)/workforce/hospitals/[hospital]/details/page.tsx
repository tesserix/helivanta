import { OrganisationDetailsPage } from "@/components/organization/organisation-details-page";

export default async function HospitalDetailsPage({
  params,
}: {
  params: Promise<{ hospital: string }>;
}) {
  const { hospital } = await params;
  return <OrganisationDetailsPage kind="hospital" resourceId={hospital} />;
}
