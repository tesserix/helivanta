package supply

import (
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated data-only wire models.
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"gorm.io/gorm"
)

//go:embed supplier_exchange_bounds_generated.sql
var supplierExchangeBoundsSchema string

//go:embed supplier_reference_transmission_connections.sql
var supplierReferenceTransmissionConnectionsSchema string

//go:embed supplier_reference_transmissions.sql
var supplierReferenceTransmissionsSchema string

//go:embed supplier_reference_approval_identity.sql
var supplierReferenceApprovalIdentitySchema string

func insertReferenceSupplierTransmission(tx *gorm.DB, receipt supplycontract.SupplierReferenceTransmission) error {
	body, err := json.Marshal(receipt)
	if err != nil {
		return errSupplierExchangeInvalid
	}
	result := tx.Exec(`INSERT INTO supply_supplier_reference_transmissions(
 tenant_id,id,order_id,connection_id,connection_version,connection_sha256,source_product,source_organization_id,source_location_id,
 source_hospital_id,source_department_id,source_order_version,source_buyer_epoch,source_input_sha256,
 intent_sha256,actor_subject,actor_staff_id,body,recorded_at)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?::jsonb,?)`,
		receipt.OwnerTenantID, receipt.ID, receipt.OrderID, receipt.Input.ConnectionID, receipt.ConnectionVersion, receipt.ConnectionSha256, receipt.SourceProduct,
		receipt.SourceOrganizationID, receipt.SourceLocationID, receipt.SourceHospitalID, receipt.SourceDepartmentID,
		receipt.SourceOrderVersion, receipt.SourceBuyerEpoch, receipt.SourceInputSha256, receipt.IntentSha256,
		receipt.ActorSubject, receipt.ActorStaffID, string(body), receipt.RecordedAt)
	if result.Error != nil {
		return referenceTransmissionInsertError(result.Error)
	}
	if result.RowsAffected != 1 {
		return errSupplierExchangeUnavailable
	}
	return nil
}

func referenceTransmissionInsertError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.TableName == "" || pg.TableName == "supply_supplier_reference_transmissions") && (pg.Code == "23505" || pg.Code == "23514") {
		return errSupplierExchangeConflict
	}
	return errSupplierExchangeUnavailable
}

func loadReferenceSupplierTransmission(tx *gorm.DB, tenant uuid.UUID, scope sellerOrderScope, id uuid.UUID) (supplycontract.SupplierReferenceTransmission, error) {
	var row struct{ Body json.RawMessage }
	query := tx.Table("supply_supplier_reference_transmissions").Select("body").Where("tenant_id=? AND id=? AND order_id=? AND source_product=? AND source_organization_id=? AND source_location_id=?", tenant, id, scope.order, scope.product, scope.organization, scope.location)
	if scope.hospital == uuid.Nil {
		query = query.Where("source_hospital_id IS NULL AND source_department_id IS NULL")
	} else {
		query = query.Where("source_hospital_id=? AND source_department_id=?", scope.hospital, scope.department)
	}
	if err := query.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return supplycontract.SupplierReferenceTransmission{}, gorm.ErrRecordNotFound
		}
		return supplycontract.SupplierReferenceTransmission{}, errSupplierExchangeUnavailable
	}
	return decodeReferenceSupplierTransmission(row.Body, tenant, scope, id)
}

// prepareOrRecoverReferenceTransmission is transaction-local; callers must first admit the current source actor.
func prepareOrRecoverReferenceTransmission(tx *gorm.DB, tenant uuid.UUID, scope sellerOrderScope, id uuid.UUID, actor supplierorder.Actor, input supplycontract.SupplierReferenceTransmissionInput, at time.Time) (supplycontract.SupplierReferenceTransmission, bool, error) {
	empty := supplycontract.SupplierReferenceTransmission{}
	if err := purchaseOrderLock(tx, tenant.String(), scope.order); err != nil {
		return empty, false, errSupplierExchangeUnavailable
	}
	retained, err := loadReferenceSupplierTransmission(tx, tenant, scope, id)
	if err == nil {
		if retained.Input != input || retained.ActorSubject != actor.Subject || retained.ActorStaffID != actor.StaffID {
			return empty, false, supplierorder.ErrConflict
		}
		return retained, true, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return empty, false, err
	}
	source, err := loadPurchaseOrder(tx, tenant.String(), scope.order)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return empty, false, gorm.ErrRecordNotFound
		}
		return empty, false, errSupplierExchangeUnavailable
	}
	var existing struct{ ID uuid.UUID }
	err = tx.Table("supply_supplier_reference_transmissions").Select("id").Where("tenant_id=? AND order_id=? AND source_buyer_epoch=?", tenant, scope.order, source.Order.RemoteEpoch).Take(&existing).Error
	if err == nil {
		return empty, false, supplierorder.ErrConflict
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return empty, false, errSupplierExchangeUnavailable
	}
	if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, tenant.String()+":supplier-reference-connection:"+input.ConnectionID.String()).Error; err != nil {
		return empty, false, errSupplierExchangeUnavailable
	}
	connection, err := loadReferenceSupplierConnection(tx, tenant, scope, input.ConnectionID)
	if err != nil {
		return empty, false, err
	}
	retained, err = prepareReferenceSupplierTransmission(tenant, scope, id, actor, input, source.Order, connection, at)
	if err != nil {
		return empty, false, err
	}
	if err := insertReferenceSupplierTransmission(tx, retained); err != nil {
		return empty, false, err
	}
	return retained, false, nil
}
