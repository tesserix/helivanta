import { describe, expect, it } from "vitest";
import { pharmacyCatalogueTemplateInputSchema } from "./pharmacy-contract";

const product = "0199e000-0000-7000-8000-000000000001";
const input = () => ({
  expected_version: 0,
  name: "Synthetic dressing preparation",
  state: "active",
  surgery_kit: false,
  effective_from: "2026-12-07",
  reason: "Synthetic configuration acceptance",
  lines: [
    {
      kind: "product",
      product_id: product,
      product_version: 1,
      quantity_units: 2,
      unit_of_issue: "piece",
    },
  ],
});

describe("outlet template command contract", () => {
  it("rejects a BOM-only label as blank", () => {
    expect(
      pharmacyCatalogueTemplateInputSchema.safeParse({ ...input(), name: "\ufeff" }).success,
    ).toBe(false);
  });

  it.each([
    ["\ufeffSynthetic preparation\ufeff", "Synthetic preparation"],
    ["\u0085Synthetic preparation\u0085", "\u0085Synthetic preparation\u0085"],
  ])("normalizes Unicode label whitespace %j", (name, expected) => {
    expect(pharmacyCatalogueTemplateInputSchema.parse({ ...input(), name }).name).toBe(expected);
  });

  it("counts Unicode scalar values consistently with the owner", () => {
    expect(
      pharmacyCatalogueTemplateInputSchema.safeParse({ ...input(), name: "😀".repeat(100) })
        .success,
    ).toBe(true);
    expect(
      pharmacyCatalogueTemplateInputSchema.safeParse({ ...input(), name: "😀".repeat(101) })
        .success,
    ).toBe(false);
  });

  it("retains explicit issue quantities and a false kit indicator", () => {
    expect(pharmacyCatalogueTemplateInputSchema.parse(input())).toEqual(input());
  });

  it.each(["\u0000", "\u001f", "\u007f"])(
    "rejects a control character in template text %j",
    (control) => {
      const value = input();
      for (const key of ["name", "reason"] as const) {
        expect(
          pharmacyCatalogueTemplateInputSchema.safeParse({
            ...value,
            [key]: `Synthetic${control}text`,
          }).success,
        ).toBe(false);
      }
      expect(
        pharmacyCatalogueTemplateInputSchema.safeParse({
          ...value,
          lines: [{ ...value.lines[0], unit_of_issue: `pi${control}ece` }],
        }).success,
      ).toBe(false);
    },
  );

  it("represents a generic formulation without adopting a branded local item", () => {
    const value = {
      ...input(),
      lines: [
        {
          kind: "generic",
          formulation_id: "0199e000-0000-7000-8000-000000000002",
          formulation_version_id: "0199e000-0000-7000-8000-000000000003",
          quantity_units: 2,
          unit_of_issue: "capsule",
        },
      ],
    };
    expect(pharmacyCatalogueTemplateInputSchema.parse(value)).toEqual(value);
    expect(
      pharmacyCatalogueTemplateInputSchema.safeParse({
        ...value,
        lines: [{ kind: "generic", generic_name: "unverified", quantity_units: 1 }],
      }).success,
    ).toBe(false);
  });

  it("requires the exact identity variant and rejects a branded shortcut for a generic", () => {
    expect(
      pharmacyCatalogueTemplateInputSchema.safeParse({
        ...input(),
        lines: [{ ...input().lines[0], kind: "generic" }],
      }).success,
    ).toBe(false);
    expect(
      pharmacyCatalogueTemplateInputSchema.safeParse({
        ...input(),
        lines: [
          {
            ...input().lines[0],
            formulation_id: "0199e000-0000-7000-8000-000000000002",
            formulation_version_id: "0199e000-0000-7000-8000-000000000003",
          },
        ],
      }).success,
    ).toBe(false);
    expect(
      pharmacyCatalogueTemplateInputSchema.safeParse({
        ...input(),
        lines: [
          {
            kind: "generic",
            formulation_id: "0199e000-0000-7000-8000-000000000002",
            quantity_units: 2,
            unit_of_issue: "capsule",
          },
        ],
      }).success,
    ).toBe(false);
  });

  it.each([0, -1, 1.5, 1_000_000_001, Number.MAX_SAFE_INTEGER + 1])(
    "rejects invalid issue quantity %s",
    (quantity_units) => {
      const value = input();
      value.lines[0].quantity_units = quantity_units;
      expect(pharmacyCatalogueTemplateInputSchema.safeParse(value).success).toBe(false);
    },
  );

  it("bounds the line count and requires explicit version, kit and unit fields", () => {
    const valid = input();
    for (const key of ["expected_version", "surgery_kit", "effective_from"] as const) {
      const { [key]: omitted, ...value } = valid;
      void omitted;
      expect(pharmacyCatalogueTemplateInputSchema.safeParse(value).success).toBe(false);
    }
    for (const count of [0, 101]) {
      expect(
        pharmacyCatalogueTemplateInputSchema.safeParse({
          ...valid,
          lines: Array.from({ length: count }, () => valid.lines[0]),
        }).success,
      ).toBe(false);
    }
    const { unit_of_issue: omitted, ...line } = valid.lines[0];
    void omitted;
    expect(
      pharmacyCatalogueTemplateInputSchema.safeParse({ ...valid, lines: [line] }).success,
    ).toBe(false);
  });

  it.each(["2026-02-30", "2026-12-07T00:00:00Z", "yesterday"])(
    "rejects a non-calendar effective date %s",
    (effective_from) => {
      expect(
        pharmacyCatalogueTemplateInputSchema.safeParse({ ...input(), effective_from }).success,
      ).toBe(false);
    },
  );

  it("rejects injected authority, free-text identity and implicit conversions", () => {
    for (const extra of [
      { tenant_id: product },
      { approved_by: "forged" },
      { clinical_authority: "approved" },
    ]) {
      expect(pharmacyCatalogueTemplateInputSchema.safeParse({ ...input(), ...extra }).success).toBe(
        false,
      );
    }
    for (const extra of [{ pack_size: 10 }, { dose: "one daily" }, { brand_name: "unverified" }]) {
      expect(
        pharmacyCatalogueTemplateInputSchema.safeParse({
          ...input(),
          lines: [{ ...input().lines[0], ...extra }],
        }).success,
      ).toBe(false);
    }
  });
});
