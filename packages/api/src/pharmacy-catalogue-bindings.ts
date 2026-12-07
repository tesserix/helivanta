import type { z } from "zod";
import type { pharmacyCatalogueImportColumnBindingSchema } from "./pharmacy-contract";
import { pharmacyCatalogueImportFieldSchema } from "./pharmacy-catalogue-import-fields-contract";

export function validateCatalogueImportBindings(
  columns: z.infer<typeof pharmacyCatalogueImportColumnBindingSchema>[],
) {
  if (
    columns.some((binding) => !pharmacyCatalogueImportFieldSchema.safeParse(binding.field).success)
  ) {
    throw new Error("Choose a supported catalogue import field before staging.");
  }
  if (
    columns.some(
      (binding) =>
        !binding.header.trim() ||
        /\p{Cc}/u.test(binding.header) ||
        new TextEncoder().encode(binding.header).length > 256,
    ) ||
    !columns.some((binding) => binding.field === "local_code") ||
    new Set(columns.map((binding) => binding.header)).size !== columns.length ||
    new Set(columns.map((binding) => binding.field)).size !== columns.length
  ) {
    throw new Error("Map local code once and use each source header and target only once.");
  }
}
