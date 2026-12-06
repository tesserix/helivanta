package supply

import (
	_ "embed"
	"encoding/json"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated data-only wire models.
	"gorm.io/gorm"
)

//go:embed supplier_exchange_bounds_generated.sql
var supplierExchangeBoundsSchema string

//go:embed supplier_reference_transmissions.sql
var supplierReferenceTransmissionsSchema string

func insertReferenceSupplierTransmission(tx *gorm.DB, receipt supplycontract.SupplierReferenceTransmission) error {
	body, err := json.Marshal(receipt)
	if err != nil {
		return errSupplierExchangeInvalid
	}
	result := tx.Exec(`INSERT INTO supply_supplier_reference_transmissions(
 tenant_id,id,order_id,connection_id,source_product,source_organization_id,source_location_id,
 source_hospital_id,source_department_id,source_order_version,source_buyer_epoch,source_input_sha256,
 intent_sha256,actor_subject,actor_staff_id,body,recorded_at)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?::jsonb,?)`,
		receipt.OwnerTenantID, receipt.ID, receipt.OrderID, receipt.Input.ConnectionID, receipt.SourceProduct,
		receipt.SourceOrganizationID, receipt.SourceLocationID, receipt.SourceHospitalID, receipt.SourceDepartmentID,
		receipt.SourceOrderVersion, receipt.SourceBuyerEpoch, receipt.SourceInputSha256, receipt.IntentSha256,
		receipt.ActorSubject, receipt.ActorStaffID, string(body), receipt.RecordedAt)
	if result.Error != nil || result.RowsAffected != 1 {
		return errSupplierExchangeUnavailable
	}
	return nil
}
