package supply

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated data-only wire models.
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
)

// prepareReferenceSupplierTransmission freezes evidence; current actor/source admission remains an owner API gate.
func prepareReferenceSupplierTransmission(tenant uuid.UUID, scope sellerOrderScope, id uuid.UUID, actor supplierorder.Actor, input supplycontract.SupplierReferenceTransmissionInput, order supplierorder.SupplierOrder, at time.Time) (supplycontract.SupplierReferenceTransmission, error) {
	var empty supplycontract.SupplierReferenceTransmission
	if id.Version() != 7 || id.Variant() != uuid.RFC4122 || !referenceSupplierID(input.ConnectionID) || input.ExpectedOrderVersion < 1 || input.ExpectedOrderVersion > 9007199254740991 || !suppliertrade.Text(input.Reason, 500) || !suppliertrade.Text(actor.Subject, 200) || actor.StaffID == uuid.Nil || actor.StaffID.Variant() != uuid.RFC4122 || at.IsZero() || supplierorder.ValidateRecord(order) != nil {
		return empty, errSupplierExchangeInvalid
	}
	source := order.Terms.Seller
	if order.Side != "seller" || order.OwnerTenantID != tenant || scope.order != order.ID || source.Product != scope.product || source.OrganizationID != scope.organization || source.LocationID != scope.location || source.TenantID != tenant {
		return empty, supplierorder.ErrIneligible
	}
	if scope.hospital == uuid.Nil {
		if scope.department != uuid.Nil || source.HospitalID != nil {
			return empty, supplierorder.ErrIneligible
		}
	} else if scope.product != "pharmacy" || scope.department == uuid.Nil || source.HospitalID == nil || *source.HospitalID != scope.hospital {
		return empty, supplierorder.ErrIneligible
	}
	if input.ExpectedOrderVersion != order.Version || order.RemotePhase != "approved" || (order.Status != "incoming" && order.Status != "accepted") || order.RemoteEpoch < 1 || at.Before(order.UpdatedAt) || at.Before(order.Terms.ValidFrom) || !at.Before(order.Input.ExpiresAt) || !at.Before(order.Terms.ExpiresAt) {
		return empty, errSupplierExchangeConflict
	}
	document := supplycontract.ReferenceSupplierDocument{Profile: supplycontract.ReferenceSupplierProfile, ConnectionID: input.ConnectionID, OrderID: order.ID, Revision: order.RemoteEpoch, Lines: make([]supplycontract.ReferenceSupplierLine, 0, len(order.Input.Lines))}
	for _, line := range order.Input.Lines {
		document.Lines = append(document.Lines, supplycontract.ReferenceSupplierLine{ID: line.ID, SupplierSku: "TEST-" + strings.ToUpper(line.Product.ProductID.String()), Units: strconv.FormatInt(line.QuantityUnits, 10), UnitCode: line.UnitCode})
	}
	if !validReferenceSupplierDocument(document) {
		return empty, errSupplierExchangeInvalid
	}
	retained := supplycontract.SupplierReferenceTransmission{ID: id, OwnerTenantID: tenant, SourceProduct: scope.product, SourceOrganizationID: scope.organization, SourceLocationID: scope.location, OrderID: order.ID, SourceOrderVersion: order.Version, SourceBuyerEpoch: order.RemoteEpoch, SourceInputSha256: order.InputSha256, Input: input, Document: document, ActorSubject: actor.Subject, ActorStaffID: actor.StaffID, RecordedAt: at.UTC().Truncate(time.Microsecond)}
	if scope.hospital != uuid.Nil {
		retained.SourceHospitalID, retained.SourceDepartmentID = &scope.hospital, &scope.department
	}
	intent, err := json.Marshal([]any{tenant, scope.product, scope.organization, scope.location, retained.SourceHospitalID, retained.SourceDepartmentID, order.ID, order.Version, order.RemoteEpoch, order.InputSha256, input, document, actor.Subject, actor.StaffID})
	if err != nil {
		return empty, errSupplierExchangeInvalid
	}
	digest := sha256.Sum256(append([]byte("helivanta.supplier-reference-transmission.v1\x00"), intent...))
	retained.IntentSha256 = hex.EncodeToString(digest[:])
	return retained, nil
}
