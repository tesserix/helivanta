import { GuardedLink as Link, PageHeading } from "@helivanta/ui";
import { requireDocumentationSession } from "@/lib/documentation-session";

export default async function DocumentationGlossary() {
  await requireDocumentationSession();
  const terms = [
    [
      "Tenant",
      "The customer isolation boundary. A submitted ID or shared email is not authority.",
      "roles",
    ],
    ["Pharmacy and outlet", "The business organisation and its exact branch stock scope.", "setup"],
    ["Product", "Formulation, strength, manufacturer, pack and unit identity.", "concepts"],
    ["Batch or lot", "A particular product lot with its own expiry and printed MRP.", "concepts"],
    ["Quarantine", "Physically retained stock that is not yet sellable.", "receiving"],
    [
      "Sellable and dispensable",
      "Availability predicates are separate from full sale eligibility and professional authority.",
      "stock",
    ],
    [
      "FEFO",
      "Earliest expiry first among otherwise eligible stock; not a safety override.",
      "counter",
    ],
    [
      "Stocktake",
      "Frozen book snapshot, physical observations and independent adjustment review.",
      "stocktakes",
    ],
    ["GTIN", "Pack barcode identity; scanning does not post a transaction.", "barcode"],
    [
      "Credit note",
      "A retained original-sale-linked financial reversal with supported return consequences.",
      "returns",
    ],
    [
      "Supplier credit",
      "Separately evidenced supplier financial credit and its allocation, not proof from outward dispatch.",
      "supplier-returns",
    ],
    [
      "GST components",
      "CGST, SGST, IGST or UTGST as determined by the supported profile and effective inputs.",
      "tax",
    ],
    [
      "Independent review",
      "The exact current reviewer purpose and genuine separation from participants.",
      "roles",
    ],
    [
      "Available feature",
      "An effective account-bound capability; not permission to perform every operation.",
      "availability",
    ],
  ];
  return (
    <article className="max-w-3xl space-y-6">
      <PageHeading
        title="Pharmacy glossary"
        description="Recognise the records and boundaries before following a task."
      />
      <dl className="space-y-6">
        {terms.map(([term, meaning, slug]) => (
          <div key={term} className="space-y-2">
            <dt className="text-lg font-semibold">{term}</dt>
            <dd className="leading-7">
              {meaning}{" "}
              <Link href={`/docs/pharmacy/${slug}`} className="underline underline-offset-4">
                Read more
              </Link>
            </dd>
          </div>
        ))}
      </dl>
    </article>
  );
}
