import { notFound } from "next/navigation";
import { GuardedLink as Link, PageHeading } from "@helivanta/ui";
import { documentation } from "@/lib/documentation-content";
import { requireDocumentationSession } from "@/lib/documentation-session";

export default async function DocumentationTestCase({
  params,
}: {
  params: Promise<{ module: string; caseId: string }>;
}) {
  await requireDocumentationSession();
  const selected = await params;
  const item =
    selected.module === "pharmacy" &&
    documentation.cases.find((entry) => entry.id === selected.caseId);
  if (!item) notFound();
  return (
    <article className="max-w-3xl space-y-6">
      <Link href="/docs/pharmacy/tests" className="text-sm underline underline-offset-4">
        All pharmacy manual cases
      </Link>
      <PageHeading
        title={`${item.id} ${item.title}`}
        description={`${item.model} · ${item.area}`}
      />
      <dl className="grid gap-3 text-sm">
        <div>
          <dt className="font-semibold">Who performs it</dt>
          <dd>{item.actor}</dd>
        </div>
        <div>
          <dt className="font-semibold">Execution</dt>
          <dd>{item.execution}</dd>
        </div>
        <div>
          <dt className="font-semibold">Prerequisite gate</dt>
          <dd>{item.gate}</dd>
        </div>
      </dl>
      <p className="text-sm text-muted-foreground">
        O owner · M manager · C stocktake counter · R reviewer · S receiver · P pharmacist · F
        finance · V operator. Current exact authority and genuine independence are still required.
      </p>
      <section className="space-y-3">
        <h3 className="text-lg font-semibold">Before you start</h3>
        <p className="leading-7">{item.prerequisites}</p>
      </section>
      <section className="space-y-3">
        <h3 className="text-lg font-semibold">Steps</h3>
        <ol className="list-decimal space-y-3 pl-6">
          {item.steps.map((step, index) => (
            <li key={`${index}-${step}`} className="leading-7">
              {step}
            </li>
          ))}
        </ol>
      </section>
      <section className="space-y-3">
        <h3 className="text-lg font-semibold">Expected screen</h3>
        <p className="leading-7">{item.expectedScreen}</p>
      </section>
      <section className="space-y-3">
        <h3 className="text-lg font-semibold">Expected stock money and evidence</h3>
        <p className="leading-7">{item.expectedEffects}</p>
      </section>
      <section className="space-y-3">
        <h3 className="text-lg font-semibold">Adverse or recovery check</h3>
        <p className="leading-7">{item.adverseCheck}</p>
      </section>
      <p className="text-sm text-muted-foreground">
        This procedure is NOT RUN until you execute it. Record PASS, FAIL or BLOCKED only from
        actual evidence. Never use real patient data, real money or unapproved production fault
        injection.
      </p>
      <div className="flex flex-wrap gap-4">
        <Link href="/docs/pharmacy/downloads" className="underline underline-offset-4">
          Download blank results sheet
        </Link>
        <Link href="/docs/pharmacy/roles" className="underline underline-offset-4">
          Roles and independent review
        </Link>
        <Link href="/docs/pharmacy/tests" className="underline underline-offset-4">
          Back to test library
        </Link>
      </div>
    </article>
  );
}
