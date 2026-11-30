"use client";
import { Button, GuardedLink as Link, PageHeading } from "@helivanta/ui";
export default function DocumentationError({ reset }: { reset: () => void }) {
  return (
    <section className="space-y-4">
      <PageHeading
        title="Documentation is temporarily unavailable"
        description="Account verification or the reader could not complete. No new access has been granted."
      />
      <Button type="button" onClick={reset}>
        Try documentation again
      </Button>
      <Link href="/dashboard" className="ml-4 underline underline-offset-4">
        Back to workspace
      </Link>
    </section>
  );
}
