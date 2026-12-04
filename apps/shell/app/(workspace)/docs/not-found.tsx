import { GuardedLink as Link, PageHeading } from "@helivanta/ui";
export default function DocumentationNotFound() {
  return (
    <section>
      <PageHeading
        title="Documentation page not found"
        description="This topic or case is not in the published library. Browse the current topics or search by case ID."
      />
      <Link href="/docs" className="underline underline-offset-4">
        Documentation home
      </Link>
    </section>
  );
}
