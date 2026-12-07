// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  CatalogueValidationChunkContract,
  CatalogueValidationProgressContract,
  CatalogueValidationRowResultContract,
} from "./catalogue-import-validation-contract";

function actual(name: string): unknown {
  return JSON.parse(
    readFileSync(
      new URL(`./__fixtures__/catalogue-validation/${name}.json`, import.meta.url),
      "utf8",
    ),
  );
}

describe("actual Pharmacy validation responses", () => {
  it.each(["catalogue-identity-v1", "catalogue-identity-v2", "catalogue-identity-v3"])(
    "accepts retained and current validator envelopes: %s",
    (version) => {
      const chunk = CatalogueValidationChunkContract.parse(actual("last-chunk"));
      const progress = CatalogueValidationProgressContract.parse(actual("progress"));
      expect(
        CatalogueValidationChunkContract.parse({ ...chunk, validator_version: version })
          .validator_version,
      ).toBe(version);
      expect(
        CatalogueValidationProgressContract.parse({ ...progress, validator_version: version })
          .validator_version,
      ).toBe(version);
      expect(
        CatalogueValidationChunkContract.safeParse({
          ...chunk,
          validator_version: "catalogue-identity-v4",
        }).success,
      ).toBe(false);
      expect(
        CatalogueValidationProgressContract.safeParse({
          ...progress,
          validator_version: "catalogue-identity-v4",
        }).success,
      ).toBe(false);
    },
  );

  it("accepts a matched row with the shared Drug Master wire schema", () => {
    const row = CatalogueValidationRowResultContract.parse(actual("matched-row"));
    expect(row.status).toBe("matched");
    expect(row.match_method).toBe("gtin");
    expect(row.lookup_status).toBe("queried");
    expect(row.source?.version_id).toBe(row.candidate_version_ids[0]);
    expect(row.concerns).toEqual([]);
    expect(row.source_issues).toEqual([]);
  });

  it("retains invalid source evidence rather than fabricating a lookup", () => {
    const chunk = CatalogueValidationChunkContract.parse(actual("last-chunk"));
    expect(chunk.start_offset).toBe(100);
    expect(chunk.next_offset).toBe(101);
    expect(chunk.row_count).toBe(chunk.rows.length);
    expect(chunk.rejected_row_count).toBe(1);
    const row = chunk.rows[0]!;
    expect(row.source_row).toBe(102);
    expect(row.status).toBe("invalid");
    expect(row.lookup_status).toBe("not_attempted");
    expect(row.source).toBeUndefined();
    expect(row.concerns).toContainEqual({ field: "gtin", code: "invalid_gtin" });
  });

  it("reports all101 rows without claiming approval or import readiness", () => {
    const progress = CatalogueValidationProgressContract.parse(actual("progress"));
    expect(progress.processing_complete).toBe(true);
    expect(progress.row_count).toBe(101);
    expect(progress.processed_row_count).toBe(
      progress.matched_row_count + progress.review_row_count + progress.rejected_row_count,
    );
    expect(progress.state).toBe("review_required");
    expect(
      CatalogueValidationProgressContract.safeParse({ ...progress, state: "ready" }).success,
    ).toBe(false);
  });
});
