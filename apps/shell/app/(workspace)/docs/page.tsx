import { GuardedLink as Link, PageHeading, Panel } from "@helivanta/ui";
import { requireDocumentationSession } from "@/lib/documentation-session";

export default async function DocumentationHome() {
  await requireDocumentationSession();
  return (
    <div className="max-w-4xl space-y-6">
      <PageHeading
        title="Understand your workflows"
        description="Read the domain, follow a task and check its expected outcomes. Documentation is part of your signed-in Helivanta workspace."
        actions={
          <Link href="/docs/search" className="underline underline-offset-4">
            Search documentation
          </Link>
        }
      />
      <div className="grid gap-4 sm:grid-cols-2">
        {[
          [
            "Start with pharmacy",
            "/docs/pharmacy",
            "Understand hospital-owned and independent pharmacies, outlets and stock.",
          ],
          [
            "Follow the stock journey",
            "/docs/pharmacy/stock",
            "Trace receipt, quarantine, release, sale and return with worked quantities.",
          ],
          [
            "Test a workflow",
            "/docs/pharmacy/tests",
            "Use 79 manual procedures with prerequisites, expected outcomes and recovery checks.",
          ],
          [
            "Understand access",
            "/docs/pharmacy/availability",
            "Separate documentation, current feature availability and authority to operate.",
          ],
        ].map(([title, href, text]) => (
          <Panel key={href}>
            <h3 className="mb-2 font-semibold">
              <Link href={href} className="underline underline-offset-4">
                {title}
              </Link>
            </h3>
            <p className="text-sm leading-6 text-muted-foreground">{text}</p>
          </Panel>
        ))}
      </div>
      <p className="leading-7">
        Guides use reviewed product explanations and synthetic examples. They do not enable a
        feature, grant a duty or provide treatment advice. A manual procedure starts NOT RUN until
        its actual assertions are executed and evidenced.
      </p>
      <Link href="/docs/pharmacy/downloads" className="inline-block underline underline-offset-4">
        Download the printable guide and blank results sheet
      </Link>
    </div>
  );
}
