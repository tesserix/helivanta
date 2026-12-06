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
func prepareReferenceSupplierTransmission(tenant uuid.UUID, scope sellerOrderScope, id uuid.UUID, actor supplierorder.Actor, input supplycontract.SupplierReferenceTransmissionInput, order supplierorder.SupplierOrder, connection referenceSupplierConnection, at time.Time) (supplycontract.SupplierReferenceTransmission, error) {
	var empty supplycontract.SupplierReferenceTransmission
	if id.Version() != 7 || id.Variant() != uuid.RFC4122 || !referenceSupplierID(input.ConnectionID) || input.ExpectedConnectionVersion < 1 || input.ExpectedConnectionVersion > 9007199254740991 || input.ExpectedOrderVersion < 1 || input.ExpectedOrderVersion > 9007199254740991 || !suppliertrade.Text(input.Reason, 500) || !suppliertrade.Text(actor.Subject, 200) || actor.StaffID == uuid.Nil || actor.StaffID.Variant() != uuid.RFC4122 || at.IsZero() || supplierorder.ValidateRecord(order) != nil {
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
	if !referenceConnectionMatchesSource(connection, tenant, scope) || connection.ID != input.ConnectionID {
		return empty, supplierorder.ErrIneligible
	}
	if !validReferenceSupplierConnectionRecord(connection) {
		return empty, errSupplierExchangeUnavailable
	}
	if connection.Version != input.ExpectedConnectionVersion || connection.Status != "active" || at.Before(connection.RecordedAt) || at.Before(connection.ValidFrom) || !at.Before(connection.ExpiresAt) {
		return empty, errSupplierExchangeConflict
	}
	document := supplycontract.ReferenceSupplierDocument{Profile: supplycontract.ReferenceSupplierProfile, ConnectionID: input.ConnectionID, OrderID: order.ID, Revision: order.RemoteEpoch, Lines: make([]supplycontract.ReferenceSupplierLine, 0, len(order.Input.Lines))}
	for _, line := range order.Input.Lines {
		document.Lines = append(document.Lines, supplycontract.ReferenceSupplierLine{ID: line.ID, SupplierSku: "TEST-" + strings.ToUpper(line.Product.ProductID.String()), Units: strconv.FormatInt(line.QuantityUnits, 10), UnitCode: line.UnitCode})
	}
	if !validReferenceSupplierDocument(document) {
		return empty, errSupplierExchangeInvalid
	}
	retained := supplycontract.SupplierReferenceTransmission{ID: id, OwnerTenantID: tenant, SourceProduct: scope.product, SourceOrganizationID: scope.organization, SourceLocationID: scope.location, OrderID: order.ID, ConnectionVersion: connection.Version, ConnectionSha256: connection.ConfigurationSha256, SourceOrderVersion: order.Version, SourceBuyerEpoch: order.RemoteEpoch, SourceInputSha256: order.InputSha256, Input: input, Document: document, ActorSubject: actor.Subject, ActorStaffID: actor.StaffID, RecordedAt: at.UTC().Truncate(time.Microsecond)}
	if scope.hospital != uuid.Nil {
		retained.SourceHospitalID, retained.SourceDepartmentID = &scope.hospital, &scope.department
	}
	digest, err := referenceSupplierTransmissionFingerprint(retained)
	if err != nil {
		return empty, errSupplierExchangeInvalid
	}
	retained.IntentSha256 = digest
	return retained, nil
}

func referenceSupplierTransmissionFingerprint(r supplycontract.SupplierReferenceTransmission) (string, error) {
	intent, err := json.Marshal([]any{r.OwnerTenantID, r.SourceProduct, r.SourceOrganizationID, r.SourceLocationID, r.SourceHospitalID, r.SourceDepartmentID, r.ConnectionVersion, r.ConnectionSha256, r.OrderID, r.SourceOrderVersion, r.SourceBuyerEpoch, r.SourceInputSha256, r.Input, r.Document, r.ActorSubject, r.ActorStaffID})
	if err != nil {
		return "", errSupplierExchangeInvalid
	}
	digest := sha256.Sum256(append([]byte("helivanta.supplier-reference-transmission.v1\x00"), intent...))
	return hex.EncodeToString(digest[:]), nil
}

// decodeReferenceSupplierTransmission validates historical evidence without re-evaluating a later live order.
func decodeReferenceSupplierTransmission(raw []byte, tenant uuid.UUID, scope sellerOrderScope, id uuid.UUID) (supplycontract.SupplierReferenceTransmission, error) {
	var r supplycontract.SupplierReferenceTransmission
	empty := supplycontract.SupplierReferenceTransmission{}
	if suppliertrade.DecodeBoundedObject(raw, &r, supplycontract.ReferenceSupplierMaximumBytes) != nil {
		return empty, errSupplierExchangeUnavailable
	}
	return validateReferenceSupplierTransmission(r, tenant, scope, id)
}

func validateReferenceSupplierTransmission(r supplycontract.SupplierReferenceTransmission, tenant uuid.UUID, scope sellerOrderScope, id uuid.UUID) (supplycontract.SupplierReferenceTransmission, error) {
	empty := supplycontract.SupplierReferenceTransmission{}
	if tenant == uuid.Nil || r.OwnerTenantID != tenant || r.ID != id || id.Version() != 7 || id.Variant() != uuid.RFC4122 ||
		r.OrderID != scope.order || r.SourceProduct != scope.product || (r.SourceProduct != "supply" && r.SourceProduct != "pharmacy") ||
		r.SourceOrganizationID != scope.organization || r.SourceLocationID != scope.location || scope.organization == uuid.Nil || scope.location == uuid.Nil ||
		!suppliertrade.Text(r.ActorSubject, 200) || r.ActorStaffID == uuid.Nil || r.ActorStaffID.Variant() != uuid.RFC4122 ||
		r.RecordedAt.IsZero() || r.SourceOrderVersion < 1 || r.SourceOrderVersion > 9007199254740991 || r.SourceBuyerEpoch < 1 || r.SourceBuyerEpoch > 9007199254740991 ||
		r.ConnectionVersion < 1 || r.ConnectionVersion > 9007199254740991 || r.Input.ExpectedConnectionVersion != r.ConnectionVersion || r.Input.ExpectedOrderVersion != r.SourceOrderVersion || !suppliertrade.Text(r.Input.Reason, 500) ||
		!validReferenceSupplierDocument(r.Document) || r.Document.OrderID != r.OrderID || r.Document.ConnectionID != r.Input.ConnectionID || r.Document.Revision != r.SourceBuyerEpoch {
		return empty, errSupplierExchangeUnavailable
	}
	if scope.hospital == uuid.Nil {
		if scope.department != uuid.Nil || r.SourceHospitalID != nil || r.SourceDepartmentID != nil {
			return empty, errSupplierExchangeUnavailable
		}
	} else if scope.product != "pharmacy" || scope.department == uuid.Nil || r.SourceHospitalID == nil || r.SourceDepartmentID == nil || *r.SourceHospitalID != scope.hospital || *r.SourceDepartmentID != scope.department {
		return empty, errSupplierExchangeUnavailable
	}
	sourceDigest, err := hex.DecodeString(r.SourceInputSha256)
	if err != nil || len(sourceDigest) != sha256.Size || hex.EncodeToString(sourceDigest) != r.SourceInputSha256 {
		return empty, errSupplierExchangeUnavailable
	}
	connectionDigest, err := hex.DecodeString(r.ConnectionSha256)
	if err != nil || len(connectionDigest) != sha256.Size || hex.EncodeToString(connectionDigest) != r.ConnectionSha256 {
		return empty, errSupplierExchangeUnavailable
	}
	fingerprint, err := referenceSupplierTransmissionFingerprint(r)
	if err != nil || fingerprint != r.IntentSha256 {
		return empty, errSupplierExchangeUnavailable
	}
	return r, nil
}
