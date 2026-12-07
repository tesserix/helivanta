import { describe, expect, it } from "vitest";
import {
  pharmacyCatalogueImportValidationInputSchema,
  pharmacyCatalogueImportValidationSchema,
} from "./pharmacy-contract";

const id = "019a1b62-0000-7000-8000-000000000001";
const input = { preview_version: 1, expected_version: 0 };
const receipt = {
  id,
  tenant_id: id,
  outlet_id: id,
  batch_id: id,
  preview_id: id,
  actor_subject: "TEST preparer",
  version: 1,
  preview_sha256: "a".repeat(64),
  upload_sha256: "b".repeat(64),
  row_count: 5000,
  processed_row_count: 0,
  matched_row_count: 0,
  review_row_count: 0,
  rejected_row_count: 0,
  state: "prepared",
  input,
  created_at: "2026-12-07T14:00:00Z",
};

describe("immutable validation preparation contract", () => {
  it("retains original intent and source identity without claiming processing", () => {
    expect(pharmacyCatalogueImportValidationInputSchema.parse(input)).toEqual(input);
    expect(pharmacyCatalogueImportValidationSchema.parse(receipt)).toEqual(receipt);
    for (const bad of [
      { ...input, preview_version: 0 },
      { ...input, expected_version: Number.MAX_SAFE_INTEGER },
      { ...input, expected_version: 0.5 },
      { ...input, state: "complete" },
    ]) {
      expect(pharmacyCatalogueImportValidationInputSchema.safeParse(bad).success).toBe(false);
    }
  });

  it("refuses fabricated completed work in a prepared receipt", () => {
    for (const field of [
      "processed_row_count",
      "matched_row_count",
      "review_row_count",
      "rejected_row_count",
    ]) {
      expect(
        pharmacyCatalogueImportValidationSchema.safeParse({ ...receipt, [field]: 1 }).success,
      ).toBe(false);
    }
    for (const bad of [
      { ...receipt, state: "validated" },
      { ...receipt, row_count: 10001 },
      { ...receipt, preview_sha256: "not-a-fingerprint" },
      { ...receipt, source: { approved: true } },
    ]) {
      expect(pharmacyCatalogueImportValidationSchema.safeParse(bad).success).toBe(false);
    }
  });
});
