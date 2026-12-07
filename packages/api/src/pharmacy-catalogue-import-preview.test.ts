import { describe, expect, it } from "vitest";
import {
  pharmacyCatalogueImportPreviewInputSchema,
  pharmacyCatalogueImportPreviewRowSchema,
  pharmacyCatalogueImportPreviewSchema,
  pharmacyCatalogueImportMappedCellSchema,
} from "./pharmacy-contract";

const id = "019a1b62-0000-7000-8000-000000000001";
const input = {
  source_version: 4,
  expected_preview_version: 0,
  sheet_name: "Source α",
  columns: [{ header: "Code", field: "local_code" }],
};

describe("retained catalogue preview contracts", () => {
  it("retains an optional exact profile revision without changing manual mapping input", () => {
    const reference = { outlet_id: id, profile_id: id, revision_id: id, version: 1 };
    expect(
      pharmacyCatalogueImportPreviewInputSchema.parse({ ...input, mapping_profile: reference }),
    ).toEqual({ ...input, mapping_profile: reference });
    expect(pharmacyCatalogueImportPreviewInputSchema.parse(input)).toEqual(input);
    for (const mapping_profile of [
      { ...reference, version: 0 },
      { ...reference, revision_id: "not-a-record" },
      { ...reference, trusted: true },
    ]) {
      expect(
        pharmacyCatalogueImportPreviewInputSchema.safeParse({ ...input, mapping_profile }).success,
      ).toBe(false);
    }
  });
  it("retains parser date cells without inventing an empty-cell kind", () => {
    const cell = { field: "pack_size", kind: "date", text: "45234" };
    expect(pharmacyCatalogueImportMappedCellSchema.parse(cell)).toEqual(cell);
    expect(
      pharmacyCatalogueImportMappedCellSchema.safeParse({ ...cell, kind: "empty" }).success,
    ).toBe(false);
  });
  it("retains exact selected sheet and column names under an explicit source version", () => {
    expect(pharmacyCatalogueImportPreviewInputSchema.parse(input)).toEqual(input);
    expect(pharmacyCatalogueImportPreviewInputSchema.parse({ ...input, sheet_name: "" })).toEqual({
      ...input,
      sheet_name: "",
    });
    for (const invalid of [
      { ...input, source_version: 0 },
      { ...input, source_version: Number.MAX_SAFE_INTEGER + 1 },
      { ...input, expected_preview_version: -1 },
      { ...input, expected_preview_version: 0.5 },
      { ...input, columns: [] },
      { ...input, columns: Array.from({ length: 65 }, () => input.columns[0]) },
      { ...input, columns: [{ header: "Code", field: "local_code", trusted: true }] },
      { ...input, medicine_id: id },
    ])
      expect(pharmacyCatalogueImportPreviewInputSchema.safeParse(invalid).success).toBe(false);
  });

  it("preserves raw values and source row concerns without numeric coercion", () => {
    const row = {
      id,
      preview_id: id,
      source_row: 27,
      local_code: "TEST-001",
      fields: [
        { field: "pack_size", kind: "text", text: "001.50" },
        { field: "brand_name", kind: "text", text: "Source text" },
      ],
      source_issues: [{ code: "unexpected_cell_kind", column: 4 }],
      concerns: [{ code: "source_cell_issue", field: "local_code" }],
      created_at: "2026-12-07T00:00:00Z",
    };
    expect(pharmacyCatalogueImportPreviewRowSchema.parse(row)).toEqual(row);
    for (const invalid of [
      { ...row, source_row: 0 },
      { ...row, fields: [{ field: "pack_size", kind: "number", text: 1.5 }] },
      { ...row, fields: [{ field: "pack_size", kind: "number", text: "1".repeat(4097) }] },
      { ...row, approved: true },
    ])
      expect(pharmacyCatalogueImportPreviewRowSchema.safeParse(invalid).success).toBe(false);
  });

  it("exposes a retained staged receipt without asserting clinical or stock approval", () => {
    const receipt = {
      id,
      batch_id: id,
      outlet_id: id,
      file_id: id,
      actor_subject: "synthetic-import-editor",
      source_version: 4,
      source_sha256: "a".repeat(64),
      parser_version: "catalogue-source-v1",
      staging_version: "catalogue-staging-v1",
      mapping_sha256: "b".repeat(64),
      preview_version: 1,
      sheet_name: "Source α",
      columns: input.columns,
      row_count: 1,
      ignored_blank_rows: 0,
      blocking_row_count: 1,
      status: "staged",
      created_at: "2026-12-07T00:00:00Z",
    };
    expect(pharmacyCatalogueImportPreviewSchema.parse(receipt)).toEqual(receipt);
    expect(
      pharmacyCatalogueImportPreviewSchema.safeParse({ ...receipt, status: "approved" }).success,
    ).toBe(false);
    expect(
      pharmacyCatalogueImportPreviewSchema.safeParse({ ...receipt, stock_ready: true }).success,
    ).toBe(false);
  });
});
