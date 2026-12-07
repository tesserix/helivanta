import { SourceSupplierOperations } from "@/components/suppliers/source-supplier-operations";

export default async function SupplierConnectionsPage({
  params,
}: {
  params: Promise<{ product: string; organization: string; location: string }>;
}) {
  const { product, organization, location } = await params;
  return (
    <SourceSupplierOperations
      product={product}
      organizationId={organization}
      locationId={location}
      view="connections"
    />
  );
}
