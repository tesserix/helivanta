import { notFound } from "next/navigation";
import { PageHeading, Panel } from "@helivanta/ui";
import { requireDocumentationSession } from "@/lib/documentation-session";
import manifest from "@/content/docs/downloads/manifest.json";

export default async function DownloadsPage({ params }: { params: Promise<{ module: string }> }) {
  await requireDocumentationSession();
  if ((await params).module !== "pharmacy") notFound();
  return (
    <div className="max-w-3xl space-y-6">
      <PageHeading
        title="Take the pharmacy guide with you"
        description="Versioned customer guidance and a blank manual-test results sheet."
      />
      <p>
        Content version {manifest.version}. All 79 cases start NOT RUN. Record results only after
        performing each procedure with its prerequisites met.
      </p>
      <p>
        These files require a current signed-in session. Store downloaded copies securely and keep
        patient details out of test evidence.
      </p>
      <Panel>
        <h3 className="text-lg font-semibold">Printable pharmacy guide</h3>
        <p className="my-3 text-sm text-muted-foreground">
          Domain, workflows, known limits and all test procedures.
        </p>
        <a
          href="/docs/downloads/pharmacy-guide.pdf"
          className="font-medium underline underline-offset-4"
        >
          Download pharmacy guide (PDF)
        </a>
      </Panel>
      <Panel>
        <h3 className="text-lg font-semibold">Blank test results sheet</h3>
        <p className="my-3 text-sm text-muted-foreground">
          Case IDs, roles and columns for actual results and evidence. No results are pre-filled.
        </p>
        <a
          href="/docs/downloads/pharmacy-results.csv"
          className="font-medium underline underline-offset-4"
        >
          Download results sheet (CSV)
        </a>
      </Panel>
    </div>
  );
}
