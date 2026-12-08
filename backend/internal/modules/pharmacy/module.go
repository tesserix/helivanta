// Package pharmacy owns pharmacy directories, catalogue, stock, operational payables
// and dispense tasks. Clinical integrations use published contracts.
package pharmacy

import (
	_ "embed"
	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/insights"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// indiaOnlySchema refuses Pakistan rows before the country is gone (#1287).
//
//go:embed interstate_igst.sql
var interstateIGSTSchema string

//go:embed union_territory_gst.sql
var unionTerritoryGSTSchema string

//go:embed low_stock_scope_read.sql
var lowStockScopeReadSchema string

//go:embed reorder_levels.sql
var reorderLevelsSchema string

//go:embed supplier_returns.sql
var supplierReturnSchema string

//go:embed supplier_return_dispatch.sql
var supplierReturnDispatchSchema string

//go:embed supplier_return_note.sql
var supplierReturnNoteSchema string

//go:embed supplier_credit_documents.sql
var supplierCreditDocumentsSchema string

//go:embed supplier_credit_matching.sql
var supplierCreditMatchingSchema string

//go:embed supplier_credit_allocations.sql
var supplierCreditAllocationsSchema string

//go:embed purchase_tax.sql
var purchaseTaxSchema string

//go:embed ward_indents.sql
var wardIndentsSchema string

//go:embed tally_ledger_maps.sql
var tallyLedgerMapsSchema string

//go:embed stock_hold.sql
var stockHoldSchema string

//go:embed stocktake.sql
var stocktakeSchema string

//go:embed stocktake_snapshot_validation.sql
var stocktakeSnapshotValidationSchema string

//go:embed stocktake_source_recovery.sql
var stocktakeSourceRecoverySchema string

//go:embed stocktake_latest_observations.sql
var stocktakeLatestObservationsSchema string

//go:embed stocktake_hospital_choices.sql
var stocktakeHospitalChoicesSchema string

//go:embed stocktake_hospital.sql
var stocktakeHospitalSchema string

//go:embed stocktake_operating.sql
var stocktakeOperatingSchema string

//go:embed stock_overview.sql
var stockOverviewSchema string

//go:embed india_only.sql
var indiaOnlySchema string

//go:embed retail_licence_revocation.sql
var retailLicenceRevocationSchema string

//go:embed licences.sql
var licencesSchema string

//go:embed schedule_class.sql
var scheduleClassSchema string

//go:embed release.sql
var releaseSchema string

//go:embed verification_policy_contract_generated.sql
var verificationPolicyContractSchema string

//go:embed verification_policy_draft.sql
var verificationPolicyDraftSchema string

//go:embed prescriptions.sql
var prescriptionsSchema string

//go:embed prescription_sale.sql
var prescriptionSaleSchema string

//go:embed discounts.sql
var discountsSchema string

//go:embed credit_notes.sql
var creditNotesSchema string

//go:embed daily_report.sql
var dailyReportSchema string

//go:embed payment_requests.sql
var paymentRequestsSchema string

//go:embed verified_upi.sql
var verifiedUPISchema string

//go:embed affiliation_verification.sql
var affiliationVerificationSchema string

//go:embed registered_patients.sql
var registeredPatientsSchema string

//go:embed hospital_names.sql
var hospitalNamesSchema string

//go:embed registered_patient_sale.sql
var registeredPatientSaleSchema string

//go:embed prescription_sale_evidence.sql
var prescriptionSaleEvidenceSchema string

//go:embed unused_payment_refunds.sql
var unusedPaymentRefundsSchema string

//go:embed licence_evidence.sql
var licenceEvidenceSchema string

//go:embed licence_evidence_review.sql
var licenceEvidenceReviewSchema string

//go:embed tax_command_identity.sql
var taxCommandIdentitySchema string

//go:embed schedule_lowering.sql
var scheduleLoweringSchema string

//go:embed lot_block_rule.sql
var lotBlockRuleSchema string

//go:embed admission_sale.sql
var admissionSaleSchema string

//go:embed sale.sql
var saleSchema string

//go:embed barcodes.sql
var barcodesSchema string

//go:embed catalogue.sql
var catalogueSchema string

//go:embed catalogue_templates.sql
var catalogueTemplatesSchema string

//go:embed catalogue_import_batches.sql
var catalogueImportBatchesSchema string

//go:embed catalogue_import_previews.sql
var catalogueImportPreviewsSchema string

//go:embed catalogue_import_mapping_profiles.sql
var catalogueImportMappingProfilesSchema string

//go:embed catalogue_import_selections.sql
var catalogueImportSelectionsSchema string

//go:embed catalogue_import_validations.sql
var catalogueImportValidationsSchema string

//go:embed catalogue_validation_versions.sql
var catalogueValidationVersionsSchema string

//go:embed catalogue_validation_identity_v3.sql
var catalogueValidationIdentityV3Schema string

//go:embed catalogue_template_heads.sql
var catalogueTemplateHeadsSchema string

//go:embed drug_catalogue.sql
var drugCatalogueSchema string

//go:embed inventory.sql
var inventorySchema string

//go:embed payables.sql
var payablesSchema string

//go:embed batch_safety.sql
var batchSafetySchema string

//go:embed tax.sql
var taxSchema string

//go:embed dispense_lists.sql
var dispenseListsSchema string

//go:embed storage_address.sql
var storageAddressSchema string

//go:embed price_control.sql
var priceControlSchema string

//go:embed service_charges.sql
var serviceChargesSchema string

//go:embed opd_encounters.sql
var opdEncountersSchema string

//go:embed item_categories.sql
var itemCategoriesSchema string

//go:embed staff_department_bindings.sql
var staffDepartmentBindingsSchema string

const (
	PermAccountsRead    authz.Permission = "pharmacy.accounts.read"
	PermAccountsWrite   authz.Permission = "pharmacy.accounts.write"
	PermAccountsPayment authz.Permission = "pharmacy.accounts.payment"
	PermAccountsAdjust  authz.Permission = "pharmacy.accounts.adjust"
	PermAccountsExport  authz.Permission = "pharmacy.accounts.export"
	PermStockRead       authz.Permission = "pharmacy.stock.read"
	PermStockReceive    authz.Permission = "pharmacy.stock.receive"
	PermStockCorrect    authz.Permission = "pharmacy.stock.correct"
	PermStocktakeRead   authz.Permission = "pharmacy.stocktake.read"
	PermStocktakeCount  authz.Permission = "pharmacy.stocktake.count"
	PermStocktakeReview authz.Permission = "pharmacy.stocktake.review"
	PermIndentRead      authz.Permission = "pharmacy.indent.read"
	PermIndentRaise     authz.Permission = "pharmacy.indent.raise"
	PermIndentFulfil    authz.Permission = "pharmacy.indent.fulfil"
	PermStockQuarantine authz.Permission = "pharmacy.stock.quarantine"
	PermCatalogueRead   authz.Permission = "pharmacy.catalogue.read"
	PermCatalogueWrite  authz.Permission = "pharmacy.catalogue.write"
	PermAccessManage    authz.Permission = "pharmacy.access.manage"
	// PermTaxManage sets outlet registrations and product rates. It is apart
	// from catalogue.write: a wrong rate taxes every sale of the product.
	PermTaxManage authz.Permission = "pharmacy.tax.manage"
	// Outlet drug licences (#1386 A1): entered by one owner, reviewed by another.
	PermLicenceManage       authz.Permission = "pharmacy.licence.manage"
	PermLicenceReview       authz.Permission = "pharmacy.licence.review"
	PermLicenceEvidenceRead authz.Permission = "pharmacy.licence.evidence.read"
	// Declared schedule class (#1386 A2): declared by one person, reviewed by another.
	PermScheduleDeclare authz.Permission = "pharmacy.schedule.declare"
	PermScheduleReview  authz.Permission = "pharmacy.schedule.review"
	// PermScheduleCountersign lets the pharmacy owner answer for a request to
	// lower a schedule class; Helivanta decides it (#1681).
	PermScheduleCountersign authz.Permission = "pharmacy.schedule.countersign"
	// NPPA ceiling prices (#1371): declared by one person, reviewed by another.
	PermPriceControlDeclare authz.Permission = "pharmacy.price_control.declare"
	PermPriceControlReview  authz.Permission = "pharmacy.price_control.review"
	// Service charges (#1388): one person declares a version, another reviews it.
	PermServiceChargeDeclare authz.Permission = "pharmacy.service_charge.declare"
	PermServiceChargeReview  authz.Permission = "pharmacy.service_charge.review"
	// Item categories (#988): a product's category is declared by one person, reviewed by another.
	PermCategoryDeclare authz.Permission = "pharmacy.category.declare"
	PermCategoryReview  authz.Permission = "pharmacy.category.review"
	// PermStockRelease moves stock from quarantine to sellable (#1386 A3).
	PermStockRelease authz.Permission = "pharmacy.stock.release"
	// Counter sale (#1386 B-1).
	PermSaleCreate authz.Permission = "pharmacy.sale.create"
	PermSaleRead   authz.Permission = "pharmacy.sale.read"
	// Prescriptions are patient data: the pharmacist alone records and reads
	// them (#1386 B-2a); the owner's work needs neither.
	PermPrescriptionRecord authz.Permission = "pharmacy.prescription.record"
	PermPrescriptionRead   authz.Permission = "pharmacy.prescription.read"
	// PermSaleDiscount has no system role: a tenant administrator assigns it
	// (#1386 B-3, decision 3). PermDiscountManage records the outlet ceiling.
	PermSaleDiscount   authz.Permission = "pharmacy.sale.discount"
	PermDiscountManage authz.Permission = "pharmacy.discount.manage"
	// PermSaleReturn issues a credit note for goods returned (#1386 C-1).
	PermSaleReturn      authz.Permission = "pharmacy.sale.return"
	PermDispenseRead    authz.Permission = "pharmacy.dispense.read"
	PermDispenseFulfil  authz.Permission = "pharmacy.dispense.fulfil"
	PermMedicationRead  authz.Permission = "pharmacy.medication.read"
	PermMedicationWrite authz.Permission = "pharmacy.medication.write"
)

type Module struct{}

func New() *Module { return &Module{} }

//go:embed acquisition_receipts.sql
var acquisitionReceiptsSchema string

//go:embed supplier_receiving_release.sql
var supplierReceivingReleaseSchema string

//go:embed supplier_receiving_lists.sql
var supplierReceivingListsSchema string

//go:embed supplier_receiving_corrections.sql
var supplierReceivingCorrectionsSchema string

//go:embed supplier_receiving.sql
var supplierReceivingSchema string

//go:embed fulfilment_stock.sql
var fulfilmentStockSchema string

//go:embed supplier_fulfilment.sql
var supplierFulfilmentSchema string

func (m *Module) Name() string { return "pharmacy" }

func (m *Module) Permissions() []authz.Grant {
	return []authz.Grant{{Permission: PermStocktakeRead}, {Permission: PermStocktakeCount}, {Permission: PermStocktakeReview}, {Permission: PermIndentRead}, {Permission: PermIndentRaise}, {Permission: PermStockFulfil}, {Permission: PermHospitalFulfilmentUse}, {Permission: PermHospitalReceivingUse}, {Permission: PermHospitalReceivingReview},
		{Permission: PermStaffBindingRead},
		{Permission: PermStaffBindingPrepare},
		{Permission: PermStaffBindingReview},
		{Permission: PermSupplierReturnRead, Roles: []authz.Role{authz.RolePharmacyOwner, authz.RolePharmacyPurchasing}},
		{Permission: PermSupplierReturnPrepare, Roles: []authz.Role{authz.RolePharmacyOwner, authz.RolePharmacyPurchasing}},
		{Permission: PermSupplierReturnDispatch, Roles: []authz.Role{authz.RolePharmacyOwner, authz.RolePharmacyPurchasing}},
		{Permission: PermAccountsRead, Roles: []authz.Role{authz.RolePharmacyOwner, authz.RolePharmacyPurchasing}},
		{Permission: PermAccountsWrite, Roles: []authz.Role{authz.RolePharmacyOwner, authz.RolePharmacyPurchasing}},
		{Permission: PermAccountsPayment, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermAccountsAdjust, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermAccountsExport, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermStockRead, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing, authz.RolePharmacyInventory}},
		{Permission: PermStockReceive, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner, authz.RolePharmacyInventory}},
		{Permission: PermStockCorrect, Roles: []authz.Role{authz.RolePharmacyOwner, authz.RolePharmacyInventory}},
		{Permission: PermStockQuarantine, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner, authz.RolePharmacyInventory}},
		{Permission: PermCatalogueRead, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing, authz.RolePharmacyInventory}},
		{Permission: PermCatalogueWrite, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing}},
		{Permission: PermAccessManage, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermTaxManage, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermTradingScopeRead, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermTradingScopePrepare, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermTradingScopeReview, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermLicenceManage, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermLicenceReview, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermLicenceEvidenceRead, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermScheduleDeclare, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner}},
		{Permission: PermScheduleReview, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner}},
		{Permission: PermScheduleCountersign, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermCategoryDeclare, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner}},
		{Permission: PermCategoryReview, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner}},
		{Permission: PermPriceControlDeclare, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner}},
		{Permission: PermPriceControlReview, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner}},
		{Permission: PermServiceChargeDeclare, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermServiceChargeReview, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermStockRelease, Roles: []authz.Role{authz.RolePharmacist}},
		{Permission: PermSaleCreate, Roles: []authz.Role{authz.RolePharmacist}},
		{Permission: PermIndentFulfil, Roles: []authz.Role{authz.RolePharmacist}},
		{Permission: PermSaleRead, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner}},
		{Permission: PermPrescriptionRecord, Roles: []authz.Role{authz.RolePharmacist}},
		{Permission: PermPrescriptionRead, Roles: []authz.Role{authz.RolePharmacist}},
		{Permission: PermSaleDiscount},
		{Permission: PermDiscountManage, Roles: []authz.Role{authz.RolePharmacyOwner}},
		{Permission: PermSaleReturn, Roles: []authz.Role{authz.RolePharmacist}},
		{Permission: PermDispenseRead, Roles: []authz.Role{authz.RolePharmacist, authz.RoleDoctor}},
		{Permission: PermDispenseFulfil, Roles: []authz.Role{authz.RolePharmacist}},
		{Permission: PermMedicationRead, Roles: []authz.Role{authz.RolePharmacist}},
		{Permission: PermMedicationWrite, Roles: []authz.Role{authz.RolePharmacist}},
	}
}

func (m *Module) Migrations() []tenantdb.Migration {
	return []tenantdb.Migration{{
		ID: "0001_pharmacy",
		SQL: `
			CREATE TABLE pharmacy_medications (
			  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			  tenant_id uuid NOT NULL,
			  name text NOT NULL,
			  strength text NOT NULL DEFAULT '',
			  created_at timestamptz NOT NULL DEFAULT now()
			);
			ALTER TABLE pharmacy_medications ENABLE ROW LEVEL SECURITY;
			ALTER TABLE pharmacy_medications FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON pharmacy_medications
			  USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
			  WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
			CREATE INDEX ON pharmacy_medications (tenant_id, created_at DESC);

			CREATE TABLE pharmacy_dispenses (
			  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			  tenant_id uuid NOT NULL,
			  visit_id uuid NOT NULL,
			  patient_name text NOT NULL,
			  medication text NOT NULL DEFAULT '',
			  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','dispensed')),
			  dispensed_at timestamptz,
			  created_at timestamptz NOT NULL DEFAULT now()
			);
			ALTER TABLE pharmacy_dispenses ENABLE ROW LEVEL SECURITY;
			ALTER TABLE pharmacy_dispenses FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON pharmacy_dispenses
			  USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
			  WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
			CREATE INDEX ON pharmacy_dispenses (tenant_id, created_at DESC);`,
	}, {
		ID: "0002_pharmacy",
		// USING moves to the shared predicate so group-tenant
		// visibility can later be enabled in one place. WITH CHECK
		// deliberately stays pinned to strict equality: reads may
		// widen, writes must always land in exactly one tenant.
		SQL: `
			ALTER POLICY tenant_isolation ON pharmacy_medications
			  USING (hms_tenant_visible(tenant_id))
			  WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
			ALTER POLICY tenant_isolation ON pharmacy_dispenses
			  USING (hms_tenant_visible(tenant_id))
			  WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);`,
	}, {
		ID: "0003_pharmacy",
		// Every row change lands in audit_events with its actor (#54).
		SQL: `
			CREATE TRIGGER pharmacy_medications_audit AFTER INSERT OR UPDATE OR DELETE ON pharmacy_medications
			  FOR EACH ROW EXECUTE FUNCTION audit_record_change();
			CREATE TRIGGER pharmacy_dispenses_audit AFTER INSERT OR UPDATE OR DELETE ON pharmacy_dispenses
			  FOR EACH ROW EXECUTE FUNCTION audit_record_change();`,
	}, {ID: "0004_pharmacy", SQL: catalogueSchema}, {ID: "0005_pharmacy", SQL: inventorySchema}, {ID: "0006_pharmacy", SQL: payablesSchema}, {ID: "0007_pharmacy", SQL: batchSafetySchema}, {ID: "0008_pharmacy", SQL: storageAddressSchema}, {ID: "0009_pharmacy", SQL: taxSchema}, {ID: "0010_pharmacy", SQL: dispenseListsSchema}, {ID: "0011_pharmacy", SQL: indiaOnlySchema}, {ID: "0012_pharmacy", SQL: licencesSchema}, {ID: "0013_pharmacy", SQL: scheduleClassSchema}, {ID: "0014_pharmacy", SQL: releaseSchema}, {ID: "0015_pharmacy", SQL: saleSchema}, {ID: "0016_pharmacy", SQL: prescriptionsSchema}, {ID: "0017_pharmacy", SQL: prescriptionSaleSchema}, {ID: "0018_pharmacy", SQL: discountsSchema}, {ID: "0019_pharmacy", SQL: creditNotesSchema}, {ID: "0020_pharmacy", SQL: dailyReportSchema}, {ID: "0021_pharmacy", SQL: paymentRequestsSchema}, {ID: "0022_pharmacy", SQL: verifiedUPISchema}, {ID: "0023_pharmacy", SQL: affiliationVerificationSchema}, {ID: "0024_pharmacy", SQL: stockOverviewSchema}, {ID: "0025_pharmacy", SQL: registeredPatientsSchema}, {ID: "0026_pharmacy", SQL: registeredPatientSaleSchema}, {ID: "0027_pharmacy", SQL: admissionSaleSchema}, {ID: "0028_pharmacy", SQL: unusedPaymentRefundsSchema}, {ID: "0029_pharmacy", SQL: priceControlSchema}, {ID: "0030_pharmacy", SQL: licenceEvidenceSchema}, {ID: "0031_pharmacy", SQL: serviceChargesSchema}, {ID: "0032_pharmacy", SQL: opdEncountersSchema}, {ID: "0033_pharmacy", SQL: itemCategoriesSchema}, {ID: "0034_pharmacy_staff_department_bindings", SQL: staffDepartmentBindingsSchema}, {ID: "0035_pharmacy_trading_scope", SQL: tradingScopeContractSchema + tradingScopesSchema}, {ID: "0036_pharmacy_trading_source", SQL: tradingSourceSchema}, {ID: "0037_pharmacy_order_products", SQL: orderProductsSchema}, {ID: "0038_pharmacy_operating_receipts", SQL: operatingReceiptsSchema}, {ID: "0039_pharmacy_supplier_fulfilment", SQL: supplierFulfilmentSchema + fulfilmentStockSchema + supplierReceivingSchema}, {ID: "0040_pharmacy_supplier_receiving_corrections", SQL: supplierReceivingCorrectionsSchema}, {ID: "0041_pharmacy_supplier_receiving_lists", SQL: supplierReceivingListsSchema}, {ID: "0042_pharmacy_supplier_receiving_release", SQL: supplierReceivingReleaseSchema}, {ID: "0043_pharmacy_acquisition_receipts", SQL: acquisitionReceiptsSchema}, {ID: "0044_pharmacy_business_profile", SQL: businessProfileSchema}, {ID: "0045_pharmacy_hospital_names", SQL: hospitalNamesSchema}, {ID: "0046_pharmacy_licence_evidence_review", SQL: licenceEvidenceReviewSchema}, {ID: "0047_pharmacy_drug_catalogue", SQL: drugCatalogueSchema}, {ID: "0047_pharmacy_operating_location_choices", SQL: operatingLocationChoicesSchema}, {ID: "0048_pharmacy_tax_command_identity", SQL: taxCommandIdentitySchema}, {ID: "0050_pharmacy_schedule_lowering", SQL: scheduleLoweringSchema}, {ID: "0051_pharmacy_lot_block_rule", SQL: lotBlockRuleSchema}, {ID: "0052_pharmacy_reorder_levels", SQL: reorderLevelsSchema}, {ID: "0053_pharmacy_stocktakes", SQL: stocktakeSchema}, {ID: "0054_pharmacy_stock_holds", SQL: stockHoldSchema}, {ID: "0055_pharmacy_supplier_return_drafts", SQL: supplierReturnSchema}, {ID: "0056_pharmacy_supplier_return_dispatch", SQL: supplierReturnDispatchSchema}, {ID: "0057_pharmacy_supplier_return_note", SQL: supplierReturnNoteSchema}, {ID: "0058_pharmacy_supplier_credit_documents", SQL: supplierCreditDocumentsSchema}, {ID: "0059_pharmacy_supplier_credit_matching", SQL: supplierCreditMatchingSchema}, {ID: "0060_pharmacy_supplier_credit_allocations", SQL: supplierCreditAllocationsSchema}, {ID: "0061_pharmacy_supplier_credit_source_indexes", ConcurrentIndexes: supplierCreditSourceIndexes()}, {ID: "0062_pharmacy_tally_ledger_maps", SQL: tallyLedgerMapsSchema}, {ID: "0062_pharmacy_operating_fulfilment_audit", SQL: operatingFulfilmentAuditSchema}, {ID: "0063_pharmacy_payable_credit_journal", ConcurrentIndexes: payableCreditJournalIndexes()}, {ID: "0064_pharmacy_stocktake_snapshot_validation", SQL: stocktakeSnapshotValidationSchema}, {ID: "0065_pharmacy_stocktake_operating", SQL: stocktakeOperatingSchema}, {ID: "0066_pharmacy_stocktake_hospital", SQL: stocktakeHospitalSchema}, {ID: "0067_pharmacy_stocktake_hospital_choices", SQL: stocktakeHospitalChoicesSchema}, {ID: "0068_pharmacy_stocktake_hospital_choice_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "pharmacy_stocktake_hospital_choice_page", Table: "pharmacy_staff_department_bindings", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "department_id"}, {Name: "status"}, {Name: "created_at", Descending: true}, {Name: "id", Descending: true}}}}}, {ID: "0069_pharmacy_stocktake_latest_observations", SQL: stocktakeLatestObservationsSchema}, {ID: "0070_pharmacy_stocktake_source_recovery", SQL: stocktakeSourceRecoverySchema}, {ID: "0071_pharmacy_low_stock_scope_read", SQL: lowStockScopeReadSchema}, {ID: "0072_pharmacy_interstate_igst", SQL: interstateIGSTSchema}, {ID: "0073_pharmacy_union_territory_gst", SQL: unionTerritoryGSTSchema}, {ID: "0074_pharmacy_purchase_tax_evidence", SQL: purchaseTaxSchema}, {ID: "0075_pharmacy_purchase_export_day", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "pharmacy_purchase_export_day", Table: "pharmacy_payables", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "outlet_id"}, {Name: "issued_on"}, {Name: "created_at"}, {Name: "id"}}}}}, {ID: "0076_pharmacy_verification_policy_preparation", SQL: verificationPolicyContractSchema + verificationPolicyDraftSchema}, {ID: "0077_pharmacy_barcodes", SQL: barcodesSchema}, {ID: "0078_pharmacy_business_profiles", SQL: businessProfilesSchema}, {ID: "0079_pharmacy_prescription_sale_evidence", SQL: prescriptionSaleEvidenceSchema}, {ID: "0080_pharmacy_ward_indents", SQL: wardIndentsSchema}, {ID: "0081_pharmacy_retail_licence_revocation", SQL: retailLicenceRevocationSchema}, {ID: "0082_pharmacy_catalogue_templates", SQL: catalogueTemplatesSchema}, {ID: "0083_pharmacy_catalogue_template_heads", SQL: catalogueTemplateHeadsSchema}, {ID: "0084_pharmacy_catalogue_import_batches", SQL: catalogueImportBatchesSchema}, {ID: "0085_pharmacy_catalogue_import_previews", SQL: catalogueImportPreviewsSchema}, {ID: "0086_pharmacy_catalogue_import_mapping_profiles", SQL: catalogueImportMappingProfilesSchema}, {ID: "0087_pharmacy_catalogue_import_selections", SQL: catalogueImportSelectionsSchema}, {ID: "0088_pharmacy_catalogue_import_validations", SQL: catalogueImportValidationsSchema}, {ID: "0089_pharmacy_catalogue_validation_versions", SQL: catalogueValidationVersionsSchema}, {ID: "0090_pharmacy_catalogue_validation_identity_v3", SQL: catalogueValidationIdentityV3Schema}}
}

func (m *Module) Routes(r *platform.Router, deps platform.Deps) {
	g := r.Group("/pharmacy")
	g.GET("/insights", PermDispenseRead, requirePharmacyTenant, insights.Counts(deps.DB, "pharmacy_dispenses", "status", []string{"pending", "dispensed"}))
	registryRoutes(g, deps)
	staffDepartmentBindingRoutes(g, deps, deps.StaffActors)
	admissionRoutes(g, deps)
	catalogueRoutes(g, deps)
	outletAccessGrantRoutes(g, deps)
	tradingScopeRoutes(g, deps)
	licenceRevocationRoutes(g, deps)
	inventoryRoutes(g, deps)
	registerSupplierFulfilment(g, deps)
	supplierReceivingRoutes(g, deps)
	payableRoutes(g, deps)
	meds := &medicationHandlers{db: deps.DB}
	disp := &dispenseHandlers{db: deps.DB}

	g.POST("/medications", PermMedicationWrite, meds.create)
	platform.ListRoute(g, "/medications", PermMedicationRead, meds.list)
	platform.ListRoute(g, "/dispenses", PermDispenseRead, disp.list)
	platform.CountedListRoute[dispense](g, deps.DB, "/dispenses/waiting", PermDispenseRead,
		tenantdb.Keyset{Column: "created_at", Direction: pagination.OldestFirst}, dispenseStatus("pending"))
	platform.CountedListRoute[dispensedRow](g, deps.DB, "/dispenses/dispensed", PermDispenseRead,
		tenantdb.Keyset{Column: "dispensed_at", Direction: pagination.NewestFirst}, dispenseStatus("dispensed"))
	g.POST("/dispenses/:id/dispense", PermDispenseFulfil, disp.fulfil)
}

// Publishes declares the module's clinical, catalogue, inventory and financial events.
func (m *Module) Publishes() []string {
	return []string{pharmacycontract.SubjectCatalogueSourceScanRequested, pharmacycontract.SubjectCatalogueSourceChanged, pharmacycontract.SubjectWardIndentRaised, pharmacycontract.SubjectWardIndentClosed, pharmacycontract.SubjectSupplierCreditChanged, pharmacycontract.SubjectSupplierReceivingRecorded, pharmacycontract.SubjectSupplierDispatchRecorded, pharmacycontract.SubjectStaffDepartmentBindingChanged, pharmacycontract.SubjectLicenceEvidenceScanRequested, pharmacycontract.SubjectLicenceEvidenceChanged, pharmacycontract.SubjectUnusedPaymentRefundRecorded, pharmacycontract.SubjectCatalogueUpdated, pharmacycontract.SubjectStockMovementRecorded, pharmacycontract.SubjectPayableRecorded, pharmacycontract.SubjectSettlementRecorded, pharmacycontract.SubjectBatchSafetyRecorded, pharmacycontract.SubjectSalePosted, pharmacycontract.SubjectPrescriptionImageScanRequested, pharmacycontract.SubjectPrescriptionImageChanged, pharmacycontract.SubjectCreditNoteIssued, pharmacycontract.SubjectPaymentRequested, pharmacycontract.SubjectPaymentCancelled, pharmacycontract.SubjectAffiliationVerificationRequested, pharmacycontract.SubjectAffiliationVerificationWithdrawn, pharmacycontract.SubjectAffiliationDecisionReceived, pharmacycontract.SubjectHospitalNameReceived, pharmacycontract.SubjectAdmissionChargePosted, pharmacycontract.SubjectAdmissionChargeReversed}
}

// DirectedSubjects declares none: this module publishes nothing that
// creates data in another tenant.
func (m *Module) DirectedSubjects() []string { return nil }

// DirectedWriteTables declares none: this module writes no table on
// behalf of another tenant.
func (m *Module) DirectedWriteTables() []string { return nil }
