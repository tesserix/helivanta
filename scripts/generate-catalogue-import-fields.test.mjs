import assert from "node:assert/strict";
import test from "node:test";
import { renderCatalogueImportFields } from "./generate-catalogue-import-fields.mjs";
const valid = {
  version: 1,
  fields: [
    { field: "local_code", label: "Local code" },
    { field: "brand_name", label: "Brand name" },
  ],
};
test("rejects ambiguous or incomplete mapping choices before generating either consumer", () => {
  for (const input of [
    null,
    { ...valid, version: 2 },
    { ...valid, fields: [] },
    { ...valid, fields: [valid.fields[1]] },
    { ...valid, fields: [valid.fields[0], valid.fields[0]] },
    { ...valid, fields: [valid.fields[0], { field: "brand_name", label: "Local code" }] },
    { ...valid, fields: [valid.fields[0], { field: "bad field", label: "PRIVATE" }] },
    { ...valid, fields: [valid.fields[0], { field: "brand_name", label: "PRIVATE\n" }] },
  ]) {
    assert.throws(
      () => renderCatalogueImportFields(input),
      (error) => error.message === "Invalid catalogue import field contract.",
    );
  }
});
test("offers only the published mapping choices and rejects unknown source targets", async () => {
  const { pharmacyCatalogueImportFields: choices, pharmacyCatalogueImportFieldSchema: schema } =
    await import("../packages/api/src/pharmacy-catalogue-import-fields-contract.ts");
  assert.ok(
    choices.some((option) => option.value === "local_code" && option.label === "Local code"),
  );
  assert.equal(choices.length, 20);
  assert.ok(
    choices.some((option) => option.value === "manufacturer" && option.label === "Manufacturer"),
  );
  for (const choice of choices) assert.equal(schema.safeParse(choice.value).success, true);
  assert.equal(schema.safeParse("supplier_arbitrary_field").success, false);
  assert.equal(schema.safeParse("").success, false);
});
