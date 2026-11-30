import { PageHeading } from "@helivanta/ui";
import { DocumentationSearch } from "@/components/documentation/search";
import { documentationSearchEntries } from "@/lib/documentation-content";
import { requireDocumentationSession } from "@/lib/documentation-session";

export default async function DocumentationSearchPage() {
  await requireDocumentationSession();
  return (
    <div className="max-w-4xl">
      <PageHeading
        title="Search documentation"
        description="Find a pharmacy concept, workflow or exact manual test case."
      />
      <DocumentationSearch entries={documentationSearchEntries()} />
    </div>
  );
}
