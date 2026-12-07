import { expect, it } from "vitest";
import {
  pharmacyCatalogueImportSourceColumnsSchema,
  pharmacyCatalogueImportSourceSelectionSchema,
} from "./pharmacy-contract";
const id = "0199e000-0000-7000-8000-000000000001";
const description = {
  batch_id: id,
  outlet_id: id,
  file_id: id,
  source_version: 4,
  source_sha256: "a".repeat(64),
  parser_version: "catalogue-source-v1",
  sheet_name: "",
  columns: [
    { position: 1, header: "Code" },
    { position: 2, header: "Label" },
  ],
};
it("describes bounded source columns without copying raw row values", () => {
  expect(pharmacyCatalogueImportSourceColumnsSchema.parse(description)).toEqual(description);
  for (const invalid of [
    { ...description, columns: [] },
    {
      ...description,
      columns: Array.from({ length: 65 }, (_, i) => ({
        position: i + 1,
        header: `Column ${i + 1}`,
      })),
    },
    { ...description, columns: [{ position: 0, header: "Code" }] },
    { ...description, columns: [{ position: 1, header: "x".repeat(257) }] },
    { ...description, columns: [{ position: 1, header: "Code", sample: "TEST private item" }] },
    { ...description, source_sha256: "A".repeat(64) },
    { ...description, parser_version: "unknown" },
    { ...description, source_url: "PRIVATE" },
  ])
    expect(pharmacyCatalogueImportSourceColumnsSchema.safeParse(invalid).success).toBe(false);
});
it("pins the source version and explicit worksheet choice including CSV's empty selector", () => {
  expect(
    pharmacyCatalogueImportSourceSelectionSchema.parse({ source_version: 4, sheet_name: "" }),
  ).toEqual({ source_version: 4, sheet_name: "" });
  expect(
    pharmacyCatalogueImportSourceSelectionSchema.parse({
      source_version: 4,
      sheet_name: "Stock α",
    }),
  ).toEqual({ source_version: 4, sheet_name: "Stock α" });
  for (const invalid of [
    { source_version: 0, sheet_name: "" },
    { source_version: Number.MAX_SAFE_INTEGER + 1, sheet_name: "" },
    { source_version: 4 },
    { source_version: 4, sheet_name: "Stock\u0000" },
    { source_version: 4, sheet_name: "", actor_subject: "TEST-other" },
  ])
    expect(pharmacyCatalogueImportSourceSelectionSchema.safeParse(invalid).success).toBe(false);
});
