import { pharmacyCatalogueImportFields, type PharmacyCatalogueMapping } from "@helivanta/api";

export function CatalogueMappingDetails({ mapping }: { mapping: PharmacyCatalogueMapping }) {
  return (
    <details>
      <summary className="cursor-pointer font-medium">
        {mapping.name} — version {mapping.version} (
        {mapping.state === "active" ? "Active" : "Retired"})
      </summary>
      <p className="mt-2 text-sm">
        {mapping.content_type === "text/csv" ? "CSV" : "Excel workbook"} ·{" "}
        {new Date(mapping.created_at).toLocaleString()}
      </p>
      <p className="text-sm">Reason: {mapping.reason}</p>
      <ul className="mt-2 space-y-1 text-sm">
        {mapping.columns.map((binding) => (
          <li key={binding.header}>
            {binding.header} →{" "}
            {pharmacyCatalogueImportFields.find((field) => field.value === binding.field)?.label ??
              "Unavailable target"}
          </li>
        ))}
      </ul>
    </details>
  );
}
