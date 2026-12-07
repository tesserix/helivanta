import { describe, expect, it } from "vitest";
import {
  pharmacyCatalogueImportSourceInputSchema,
  pharmacyCatalogueImportBatchSourceSchema,
} from "./pharmacy-contract";

const file = "0199e000-0000-7000-8000-000000000021";
const input = {
  file_id: file,
  filename: "TEST catalogue.csv",
  content_type: "text/csv",
  size: 38,
  sha256: "a".repeat(64),
};

describe("private catalogue source intent contract", () => {
  it("accepts exact bounded CSV/XLSX metadata without file bytes or supplied authority", () => {
    expect(pharmacyCatalogueImportSourceInputSchema.parse(input)).toEqual(input);
    expect(
      pharmacyCatalogueImportSourceInputSchema.parse({
        ...input,
        filename: " TEST 💊 catalogue.xlsx ",
        content_type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        size: 5 * 1024 * 1024,
      }).filename,
    ).toBe("TEST 💊 catalogue.xlsx");
    for (const extra of [
      { tenant_id: file },
      { actor_subject: "another-owner" },
      { source_status: "available" },
      { file_bytes: "PRIVATE" },
    ]) {
      expect(
        pharmacyCatalogueImportSourceInputSchema.safeParse({ ...input, ...extra }).success,
      ).toBe(false);
    }
  });

  it.each([
    { file_id: "00000000-0000-0000-0000-000000000000" },
    { file_id: "0199e000-0000-4000-8000-000000000021" },
    { filename: " " },
    { filename: "../TEST.csv" },
    { filename: "TEST\\catalogue.csv" },
    { filename: "TEST\u0000.csv" },
    { filename: "TEST\u0085.csv" },
    { filename: "a".repeat(181) },
    { size: 0 },
    { size: 1.5 },
    { size: 5 * 1024 * 1024 + 1 },
    { content_type: "text/csv; charset=utf-8" },
    { content_type: "image/png" },
    { sha256: "A".repeat(64) },
    { sha256: "a".repeat(63) },
  ])("rejects an invalid intent: %j", (invalid) => {
    expect(
      pharmacyCatalogueImportSourceInputSchema.safeParse({ ...input, ...invalid }).success,
    ).toBe(false);
  });

  it("keeps source progress separate from catalogue approval", () => {
    const receipt = {
      ...input,
      id: "0199e000-0000-7000-8000-000000000022",
      outlet_id: "0199e000-0000-7000-8000-000000000023",
      source_status: "upload_pending",
      source_version: 1,
      sheet_names: null,
      scan_attempt: 1,
      actor_subject: "TEST actor",
      created_at: "2026-12-06T16:00:00Z",
      updated_at: "2026-12-06T16:00:00Z",
      uploaded_at: null,
      scanned_at: null,
      failure_code: null,
    };
    expect(pharmacyCatalogueImportBatchSourceSchema.parse(receipt)).toEqual(receipt);
    expect(
      pharmacyCatalogueImportBatchSourceSchema.safeParse({ ...receipt, source_status: "approved" })
        .success,
    ).toBe(false);
    expect(
      pharmacyCatalogueImportBatchSourceSchema.safeParse({ ...receipt, source_url: "PRIVATE" })
        .success,
    ).toBe(false);
  });
});

it("separates reusable mapping input from immutable owner revision facts", async () => {
  const schemas = await import("./pharmacy-contract");
  const input = {
    expected_version: 0,
    name: "TEST legacy export mapping",
    state: "active",
    content_type: "text/csv",
    columns: [{ header: "Code", field: "local_code" }],
    reason: "TEST reviewed source header meaning",
  };
  expect(schemas.pharmacyCatalogueImportMappingInputSchema.parse(input)).toEqual(input);
  for (const changed of [
    { ...input, actor_subject: "TEST supplied actor" },
    { ...input, file_id: "0199e000-0000-7000-8000-000000000001" },
    { ...input, expected_version: -1 },
    { ...input, state: "approved" },
    { ...input, content_type: "application/pdf" },
    { ...input, columns: [] },
  ])
    expect(schemas.pharmacyCatalogueImportMappingInputSchema.safeParse(changed).success).toBe(
      false,
    );
});
