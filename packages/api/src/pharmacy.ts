import { z } from "zod";
import type { CatalogueProduct } from "./stock-product-contract";
import {
  pharmacyStorageAddressSchema,
  pharmacyLocationInputSchema,
  pharmacyProductInputSchema,
  pharmacyProductFieldsSchema,
  pharmacyStockMovementReceiptSchema,
  pharmacyBatchInputSchema,
  pharmacyStockExpiryFieldsSchema,
  pharmacyTaxRegistrationInputSchema,
  pharmacyTaxClassificationInputSchema,
} from "./pharmacy-contract";
export { v7 as newPharmacyId } from "uuid";
export {
  pharmacyBarcodeLinkInputSchema,
  pharmacyUnusedPaymentRefundFieldsSchema,
  pharmacyBatchInputSchema,
  pharmacyMovementInputSchema,
  pharmacyStockMovementReceiptSchema,
  pharmacyProductFieldsSchema,
  pharmacyLocationInputSchema,
  pharmacyTaxRegistrationInputSchema,
  pharmacyTaxClassificationInputSchema,
  pharmacyPriceControlInputSchema,
  pharmacyServiceChargeInputSchema,
} from "./pharmacy-contract";

export const pharmacyProductFormSchema = pharmacyProductInputSchema.superRefine((value, ctx) => {
  const names = new Set<string>();
  value.ingredients.forEach((ingredient, index) => {
    if (Number(ingredient.strength) <= 0)
      ctx.addIssue({
        code: "custom",
        path: ["ingredients", index, "strength"],
        message: "Enter a positive strength.",
      });
    const key = ingredient.name.toLowerCase();
    if (names.has(key))
      ctx.addIssue({
        code: "custom",
        path: ["ingredients", index, "name"],
        message: "Each ingredient must be unique.",
      });
    names.add(key);
  });
});
export type PharmacyProductInput = z.infer<typeof pharmacyProductInputSchema>;
export type PharmacySupplyNature = "taxable" | "nil_rated" | "exempt";
/** The classification in force on the outlet's date; null means "Not classified". */
export type PharmacyProductTax = {
  classification_code: string;
  supply_nature: PharmacySupplyNature;
  rate_ppm: number;
  effective_from: string;
};
export type PharmacyProduct = z.infer<typeof pharmacyProductFieldsSchema> & {
  id: string;
  outlet_id: string;
  version: number;
  regulatory_status: "pending_review";
  created_at: string;
  updated_at: string;
  tax?: PharmacyProductTax | null;
  drug_master?: CatalogueProduct | null;
};
/** Effective-dated, append-only tax rows report whether they apply today. */
type TaxHistoryRow = {
  id: string;
  outlet_id: string;
  effective_from: string;
  reason: string | null;
  recorded_by: string;
  created_at: string;
  in_force: boolean;
  replaced: boolean;
};
export type PharmacyTaxRegistration = TaxHistoryRow & {
  jurisdiction_code: string;
  identifier_kind: string;
  identifier: string;
};
export type PharmacyTaxClassification = TaxHistoryRow & {
  product_id: string;
  classification_code: string;
  supply_nature: PharmacySupplyNature;
  rate_ppm: number;
  exemption_basis: string | null;
};
export type PharmacyTaxRegistrationInput = z.infer<typeof pharmacyTaxRegistrationInputSchema>;
export type PharmacyTaxClassificationInput = z.infer<typeof pharmacyTaxClassificationInputSchema>;
/** "5" for 50000 ppm, "0.25" for 2500; rates are stored in ppm, shown as percent. */
export function formatRatePercent(ratePPM: number): string {
  const hundredths = Math.round(ratePPM / 100);
  const whole = Math.trunc(hundredths / 100);
  const frac = String(hundredths % 100)
    .padStart(2, "0")
    .replace(/0+$/, "");
  return frac ? `${whole}.${frac}` : String(whole);
}
export type PharmacyLocation = z.infer<typeof pharmacyLocationInputSchema> & {
  id: string;
  outlet_id: string;
  stock_status: "quarantine" | "sellable";
  created_at: string;
};
export type PharmacyBatch = Omit<z.infer<typeof pharmacyBatchInputSchema>, "mrp_minor"> & {
  // Batches received before batch pricing (#1386 A3) have no MRP and can
  // never be released.
  mrp_minor: number | null;
  id: string;
  outlet_id: string;
  product_version: number;
  created_at: string;
};
export type PharmacyMovement = z.infer<typeof pharmacyStockMovementReceiptSchema>;
export type PharmacyRevision = {
  id: string;
  product_id: string;
  version: number;
  snapshot: PharmacyProduct;
  actor_subject: string;
  created_at: string;
};
export type PharmacyStockPosition = z.infer<typeof pharmacyStockExpiryFieldsSchema> & {
  id: string;
  created_at: string;
  batch_id: string;
  location_id: string;
  product_id: string;
  location_code: string;
  location_name: string;
  storage_address?: PharmacyLocation["storage_address"];
  sku: string;
  brand_name: string;
  unit_of_issue: string;
  lot_number: string;
  expires_on: string;
  stock_status: "quarantine" | "sellable";
  expiry_status: "expired" | "unexpired";
  product_status: PharmacyProduct["status"];
  regulatory_status: "pending_review";
  on_hand_units: number;
  receipt_units: string;
  correction_units: string;
  release_units: string;
  sale_units: string;
  return_units: string;
  supplier_dispatch_units: string;
  quarantine_hold_units: string;
  supplier_return_units: string;
};
export type PharmacyStockReconciliation = {
  location_id: string;
  batch_id: string;
  from: string;
  as_of: string;
  opening_units: number;
  receipt_units: string;
  correction_units: string;
  release_units: string;
  sale_units: string;
  return_units: string;
  supplier_dispatch_units: string;
  quarantine_hold_units: string;
  supplier_return_units: string;
  closing_units: number;
  movement_count: number;
};
// Counter sale (#1386 B-1).
export type PharmacyInvoiceProfile = {
  id: string;
  legal_name: string;
  address: string;
  invoice_prefix: string;
  recorded_by: string;
  created_at: string;
};
export type PharmacySaleLine = {
  line_number: number;
  product_id: string;
  batch_id: string;
  location_id: string;
  lot_number: string;
  expires_on: string;
  regulatory_class: string;
  classification_code: string;
  supply_nature: "taxable" | "nil_rated" | "exempt";
  rate_ppm: number;
  mrp_minor: number;
  pack_size: number;
  quantity_units: number;
  amount_minor: number;
  taxable_minor: number;
  cgst_minor: number;
  sgst_minor: number;
  igst_minor: number;
  utgst_minor?: number;
  /** The prescription line a G, H or H1 line dispenses (#1386 B-2b); null for OTC. */
  prescription_id: string | null;
  prescription_line: number | null;
  /** Before discount; amount_minor is what is charged (#1386 B-3). */
  list_amount_minor: number;
  discount_bps: number;
  discount_minor: number;
  /** Units returned on credit notes so far (#1386 C-1); 0 on a quote. */
  returned_units?: number;
  /** The price-control declaration the line sold under (#1371); null when undeclared. */
  price_declaration_id: string | null;
  /** The NPPA ceiling per unit before GST; null when not price-controlled. */
  ceiling_minor: number | null;
  /** Which limit set the list price: the batch MRP or the NPPA ceiling. */
  price_limit: "mrp" | "ceiling";
};
/** A service charge as billed (#1388): its own line, with the version applied. */
export type PharmacySaleCharge = {
  charge_number: number;
  charge_id: string;
  version_id: string;
  code: string;
  name: string;
  /** own_service carries its SAC; principal_supply is taxed as the medicines (CGST Act s.8(a)). */
  tax_treatment: "own_service" | "principal_supply";
  sac_code: string | null;
  supply_nature: "taxable" | "nil_rated" | "exempt";
  rate_ppm: number;
  amount_minor: number;
  taxable_minor: number;
  cgst_minor: number;
  sgst_minor: number;
  igst_minor: number;
  utgst_minor?: number;
  /** Credited on a credit note so far: 0 or the whole amount. */
  credited_minor: number;
};
export type PharmacySaleQuote = {
  place_of_supply?: string;
  currency: string;
  total_minor: number;
  taxable_minor: number;
  cgst_minor: number;
  sgst_minor: number;
  igst_minor: number;
  utgst_minor?: number;
  lines: PharmacySaleLine[];
  charges: PharmacySaleCharge[];
  /** True when every line's product had a price-control declaration in force (#1371). */
  nppa_ceiling_checked: boolean;
};
export type PharmacySaleTender = {
  tender_number: number;
  kind: "cash" | "upi" | "card" | "upi_verified" | "admission_account";
  amount_minor: number;
  tendered_minor: number | null;
  change_minor: number | null;
  reference: string | null;
  /** The paid counter payment a verified UPI tender names (#1386 C-4b). */
  payment_request_id?: string;
};
export type PharmacySale = Omit<PharmacySaleQuote, "lines"> & {
  id: string;
  invoice_number: string;
  financial_year: string;
  sale_date: string;
  seller_legal_name: string;
  seller_address: string;
  seller_gstin: string;
  place_of_supply: string;
  actor_subject: string;
  buyer_name: string | null;
  buyer_phone: string | null;
  /** A registered patient's ids (#1386 B-2c); pharmacy holds nothing else of them. */
  patient_id: string | null;
  patient_hospital_id: string | null;
  /** The admission billed and what it was resolved through (#1387). */
  admission_id: string | null;
  admission_occupancy_id: string | null;
  admission_bed_code: string | null;
  admission_resolved_at: string | null;
  discount_reason: string | null;
  discount_minor: number;
  created_at: string;
  class_origin: "declared_by_outlet";
  lines: PharmacySaleLine[];
  tenders: PharmacySaleTender[];
};
export type PharmacySaleAvailability = {
  product_id: string;
  sellable_units: number;
  nearest_expiry: string | null;
  /** The approved schedule class in force; null when none is approved. */
  regulatory_class: "none" | "G" | "H" | "H1" | "X" | null;
};
/** A counter return as a GST credit note (#1386 C-1). */
export type PharmacyCreditNoteLine = {
  line_number: number;
  sale_line: number;
  product_id: string;
  batch_id: string;
  lot_number: string;
  location_id: string;
  classification_code: string;
  rate_ppm: number;
  quantity_units: number;
  amount_minor: number;
  taxable_minor: number;
  cgst_minor: number;
  sgst_minor: number;
  igst_minor: number;
  utgst_minor?: number;
};
export type PharmacyCreditNote = {
  id: string;
  sale_id: string;
  credit_note_number: string;
  financial_year: string;
  credit_note_date: string;
  invoice_number: string;
  invoice_date: string;
  seller_legal_name: string;
  seller_address: string;
  seller_gstin: string;
  place_of_supply: string;
  currency: string;
  total_minor: number;
  taxable_minor: number;
  cgst_minor: number;
  sgst_minor: number;
  igst_minor: number;
  utgst_minor?: number;
  reason: string;
  recipient_name: string;
  recipient_address: string;
  actor_subject: string;
  created_at: string;
  lines: PharmacyCreditNoteLine[];
  /** Service charges credited whole (#1388). */
  charges: (Omit<PharmacySaleCharge, "charge_id" | "version_id" | "credited_minor"> & {
    sale_charge: number;
  })[];
  refunds: {
    refund_number: number;
    kind: "cash" | "upi" | "card";
    amount_minor: number;
    reference: string | null;
  }[];
};
/** The outlet's discount ceiling in force (#1386 B-3). */
export type PharmacyDiscountCeiling = {
  id: string;
  max_bps: number;
  reason: string;
  recorded_by: string;
  created_at: string;
};
export type PharmacyScope = { tenantId: string; pharmacyId: string; outletId: string };
export function pharmacyRoot(scope: PharmacyScope) {
  return `/pharmacy/pharmacies/${z.string().guid().parse(scope.pharmacyId)}/outlets/${z.string().guid().parse(scope.outletId)}`;
}
export function pharmacyKey(scope: PharmacyScope, ...parts: unknown[]) {
  return ["pharmacy", scope.tenantId, scope.pharmacyId, scope.outletId, ...parts];
}

export {
  pharmacyOrganizationInputSchema,
  pharmacyOutletInputSchema,
  pharmacyAffiliationInputSchema,
} from "./pharmacy-contract";
export type PharmacyOrganization = {
  id: string;
  code: string;
  name: string;
  ownership_type: "independent" | "chain" | "hospital_owned";
  onboarding_status: "draft";
  created_at: string;
  // Present on list rows only (#1767); the dashboard prompts while false.
  business_profile_complete?: boolean;
};
export type PharmacyOutlet = {
  id: string;
  pharmacy_id: string;
  code: string;
  name: string;
  country_code: string;
  timezone: string;
  regulatory_status: "pending_review";
  created_at: string;
};
import type { AffiliationVerificationStatus } from "./pharmacy-affiliations";
export type PharmacyHospitalAffiliation = {
  id: string;
  pharmacy_id: string;
  hospital_id: string;
  /** The hospital's name; set only on a verified affiliation (#1637), null otherwise. */
  hospital_name: string | null;
  relationship: "owner" | "serving" | "partner";
  /** Derived from the verification history (#1416); only "verified" confers anything. */
  verification_status: AffiliationVerificationStatus;
  verification_request_id: string | null;
  verified_at: string | null;
  created_at: string;
};

export { pharmacyPayableLineInputSchema, pharmacySettlementInputSchema } from "./pharmacy-contract";
import { pharmacyPayableInputSchema, pharmacySettlementInputSchema } from "./pharmacy-contract";
export const pharmacyPayableFormSchema = pharmacyPayableInputSchema.superRefine((value, ctx) => {
  if (value.due_on < value.issued_on)
    ctx.addIssue({
      code: "custom",
      path: ["due_on"],
      message: "Due date must be on or after the document date.",
    });
  let total = 0;
  value.lines.forEach((line, index) => {
    if (line.recoverable_tax_minor > line.tax_minor)
      ctx.addIssue({
        code: "custom",
        path: ["lines", index, "recoverable_tax_minor"],
        message: "Recoverable tax cannot exceed tax.",
      });
    if ((line.category === "inventory") !== !!line.receipt_id)
      ctx.addIssue({
        code: "custom",
        path: ["lines", index, "receipt_id"],
        message: "Inventory costs require a receipt; expenses must not link stock.",
      });
    const amount = line.net_minor + line.tax_minor + line.landed_minor;
    total += amount;
    if (amount <= 0)
      ctx.addIssue({
        code: "custom",
        path: ["lines", index, "net_minor"],
        message: "Enter a positive line amount.",
      });
  });
  if (total > 1000000000000)
    ctx.addIssue({
      code: "custom",
      path: ["lines"],
      message: "Document total exceeds the supported limit.",
    });
});
export type PharmacyPayableInput = z.infer<typeof pharmacyPayableInputSchema>;
export type PharmacyPayable = Omit<PharmacyPayableInput, "lines"> & {
  id: string;
  outlet_id: string;
  line_count: number;
  total_minor: number;
  paid_minor: number;
  credit_minor: number;
  outstanding_minor: number;
  actor_subject: string;
  created_at: string;
};
export type PharmacyPayableDetail = PharmacyPayable & { lines: PharmacyPayableInput["lines"] };
export type PharmacySettlementInput = z.infer<typeof pharmacySettlementInputSchema>;
export type PharmacySettlement = PharmacySettlementInput & {
  id: string;
  payable_id: string;
  actor_subject: string;
  created_at: string;
};
export type PharmacyInventoryAudit = {
  id: string;
  product_id: string;
  sku: string;
  brand_name: string;
  unit_of_issue: string;
  currency: string;
  lot_number: string;
  expires_on: string;
  created_at: string;
  on_hand_units: number;
  received_units: number;
  uncosted_receipt_units: number;
  acquisition_cost_minor: string;
  valuation_minor: string | null;
  valuation_status: "complete" | "no_receipts" | "cost_missing" | "valuation_review";
};

import { pharmacySafetyIncidentFieldsSchema } from "./pharmacy-contract";
export const pharmacySafetyIncidentInputSchema = pharmacySafetyIncidentFieldsSchema.superRefine(
  (value, ctx) => {
    if (
      (value.kind === "temperature_excursion") !==
      (value.measured_temperature_millicelsius != null)
    )
      ctx.addIssue({
        code: "custom",
        path: ["measured_temperature_millicelsius"],
        message: "Record a temperature only for a temperature excursion.",
      });
    const date = new Date(value.occurred_at);
    const fraction = value.occurred_at.match(/\.(\d+)/)?.[1] ?? "";
    if (
      date.getUTCFullYear() < 1 ||
      fraction.length > 6 ||
      !/(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$/.test(value.occurred_at)
    )
      ctx.addIssue({
        code: "custom",
        path: ["occurred_at"],
        message: "Use a date from year 1 with at most microsecond precision.",
      });
  },
);
export type PharmacySafetyIncidentInput = z.infer<typeof pharmacySafetyIncidentInputSchema>;
export type PharmacySafetyIncident = Omit<
  PharmacySafetyIncidentInput,
  "location_id" | "measured_temperature_millicelsius"
> & {
  location_id: string | null;
  measured_temperature_millicelsius: number | null;
  id: string;
  outlet_id: string;
  actor_subject: string;
  recorded_at: string;
};

export function formatPharmacyStorageAddress(
  address?: z.infer<typeof pharmacyStorageAddressSchema> | null,
) {
  const parts = (
    [
      ["Zone", address?.zone_code],
      ["Aisle", address?.aisle_code],
      ["Rack", address?.rack_code],
      ["Shelf", address?.shelf_code],
    ] as const
  )
    .filter(([, code]) => code)
    .map(([label, code]) => `${label} ${code}`);
  return parts.length ? parts.join(" · ") : "Address not recorded";
}

/** An outlet's NPPA price-control declaration for a product (#1371). */
export type PharmacyPriceDeclaration = {
  id: string;
  product_id: string;
  controlled: boolean;
  /** Paise per unit of issue, before GST; null when not controlled. */
  ceiling_minor: number | null;
  order_reference: string | null;
  order_date: string | null;
  effective_from: string;
  source: string;
  declared_by: string;
  created_at: string;
  decision: "approved" | "rejected" | null;
  decision_reason: string | null;
  reviewed_by: string | null;
  reviewed_at: string | null;
};

export type PharmacyPriceControl = {
  /** undeclared sells under its MRP alone; blocked is not sold. */
  state: "undeclared" | "blocked" | "in_force";
  today: string;
  in_force: PharmacyPriceDeclaration | null;
  reason: string;
  history: PharmacyPriceDeclaration[];
};

/** A version of an outlet's service charge (#1388). */
export type PharmacyServiceChargeVersion = {
  id: string;
  charge_id: string;
  code: string;
  name: string;
  channel: "counter" | "ward_delivery";
  amount_minor: number;
  status: "available" | "withdrawn";
  tax_treatment: "own_service" | "principal_supply";
  sac_code: string | null;
  supply_nature: "taxable" | "nil_rated" | "exempt" | null;
  rate_ppm: number | null;
  exemption_basis: string | null;
  tax_basis: string;
  effective_from: string;
  declared_by: string;
  created_at: string;
  decision: "approved" | "rejected" | null;
  decision_reason: string | null;
  reviewed_by: string | null;
  reviewed_at: string | null;
};

export type PharmacyServiceCharge = {
  id: string;
  code: string;
  today: string;
  /** The version billed today; null while the latest awaits review or none has started. */
  in_force: PharmacyServiceChargeVersion | null;
  latest: PharmacyServiceChargeVersion | null;
  history?: PharmacyServiceChargeVersion[];
};
