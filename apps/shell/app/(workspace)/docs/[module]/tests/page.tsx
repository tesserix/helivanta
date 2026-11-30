import { notFound } from "next/navigation";
import { GuardedLink as Link, PageHeading } from "@helivanta/ui";
import { DocumentationCases } from "@/components/documentation/case-index";
import { documentation } from "@/lib/documentation-content";
import { requireDocumentationSession } from "@/lib/documentation-session";

export default async function DocumentationTestIndex({
  params,
}: {
  params: Promise<{ module: string }>;
}) {
  await requireDocumentationSession();
  if ((await params).module !== "pharmacy") notFound();
  const cases = documentation.cases.map(({ id, title, model, area, actor, execution, gate }) => ({
    id,
    title,
    model,
    area,
    actor,
    execution,
    gate,
  }));
  return (
    <div className="max-w-4xl space-y-5">
      <PageHeading
        title="Pharmacy manual test cases"
        description="Follow only authorised procedures on approved synthetic fixtures. Reading a test does not execute it."
        actions={
          <Link href="/docs/pharmacy/downloads" className="underline underline-offset-4">
            Download blank results
          </Link>
        }
      />
      <p className="text-sm text-muted-foreground">
        Actor labels: O owner · M manager · C stocktake counter · R reviewer · S receiver · P
        pharmacist · F finance · V operator. These describe responsibility, not permission grants.
      </p>
      <Link
        href="/docs/pharmacy/manual-testing"
        className="inline-block underline underline-offset-4"
      >
        Read the safe fixtures and manual testing guide
      </Link>
      <DocumentationCases cases={cases} />
    </div>
  );
}
