package supply

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module data-only contract.
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"gorm.io/gorm"
)

//go:embed supplier_reference_acknowledgements.sql
var supplierReferenceAcknowledgementsSchema string

func normalizeReferenceAcknowledgement(document supplycontract.ReferenceSupplierDocument, ack supplycontract.ReferenceSupplierAcknowledgement) (supplycontract.ReferenceSupplierAcknowledgement, error) {
	if !validReferenceSupplierDocument(document) || !validReferenceSupplierAcknowledgement(document, ack) {
		return supplycontract.ReferenceSupplierAcknowledgement{}, errSupplierExchangeInvalid
	}
	lines := make(map[uuid.UUID]supplycontract.ReferenceSupplierAcknowledgementLine, len(ack.Lines))
	for _, line := range ack.Lines {
		lines[line.LineID] = line
	}
	ack.Lines = make([]supplycontract.ReferenceSupplierAcknowledgementLine, 0, len(document.Lines))
	for _, line := range document.Lines {
		ack.Lines = append(ack.Lines, lines[line.ID])
	}
	return ack, nil
}

func referenceAcknowledgementFingerprint(r supplycontract.SupplierReferenceAcknowledgementEvidence) (string, error) {
	raw, err := json.Marshal([]any{r.ID, r.OwnerTenantID, r.TransmissionID, r.TransmissionIntentSha256, r.Acknowledgement, r.ActorSubject, r.ActorStaffID, r.RecordedAt.UTC()})
	if err != nil {
		return "", errSupplierExchangeInvalid
	}
	digest := sha256.Sum256(append([]byte("helivanta.supplier-reference-acknowledgement.v1\x00"), raw...))
	return hex.EncodeToString(digest[:]), nil
}

func decodeReferenceAcknowledgementEvidence(raw []byte, parent supplycontract.SupplierReferenceTransmission) (supplycontract.SupplierReferenceAcknowledgementEvidence, error) {
	empty := supplycontract.SupplierReferenceAcknowledgementEvidence{}
	var r supplycontract.SupplierReferenceAcknowledgementEvidence
	if suppliertrade.DecodeBoundedObject(raw, &r, supplycontract.ReferenceSupplierMaximumBytes) != nil || r.ID.Version() != 7 || r.ID.Variant() != uuid.RFC4122 || r.OwnerTenantID != parent.OwnerTenantID || r.TransmissionID != parent.ID || r.TransmissionIntentSha256 != parent.IntentSha256 || !suppliertrade.Text(r.ActorSubject, 200) || r.ActorStaffID == uuid.Nil || r.ActorStaffID.Variant() != uuid.RFC4122 || r.RecordedAt.IsZero() || r.RecordedAt.Before(parent.RecordedAt) {
		return empty, errSupplierExchangeUnavailable
	}
	normalized, err := normalizeReferenceAcknowledgement(parent.Document, r.Acknowledgement)
	if err != nil || !reflect.DeepEqual(normalized, r.Acknowledgement) {
		return empty, errSupplierExchangeUnavailable
	}
	digest, err := referenceAcknowledgementFingerprint(r)
	if err != nil || digest != r.EvidenceSha256 {
		return empty, errSupplierExchangeUnavailable
	}
	return r, nil
}

func loadReferenceAcknowledgementEvidence(tx *gorm.DB, parent supplycontract.SupplierReferenceTransmission) (supplycontract.SupplierReferenceAcknowledgementEvidence, error) {
	var row struct{ Body json.RawMessage }
	if err := tx.Table("supply_supplier_reference_acknowledgements").Select("body").Where("tenant_id=? AND transmission_id=?", parent.OwnerTenantID, parent.ID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return supplycontract.SupplierReferenceAcknowledgementEvidence{}, gorm.ErrRecordNotFound
		}
		return supplycontract.SupplierReferenceAcknowledgementEvidence{}, errSupplierExchangeUnavailable
	}
	return decodeReferenceAcknowledgementEvidence(row.Body, parent)
}

// recordReferenceSupplierAcknowledgement retains transport evidence only. The owner must admit the current observer and the response provenance before calling it.
func recordReferenceSupplierAcknowledgement(tx *gorm.DB, tenant uuid.UUID, scope sellerOrderScope, transmission, id uuid.UUID, actor supplierorder.Actor, ack supplycontract.ReferenceSupplierAcknowledgement, at time.Time) (supplycontract.SupplierReferenceAcknowledgementEvidence, bool, error) {
	empty := supplycontract.SupplierReferenceAcknowledgementEvidence{}
	if id.Version() != 7 || id.Variant() != uuid.RFC4122 || !suppliertrade.Text(actor.Subject, 200) || actor.StaffID == uuid.Nil || actor.StaffID.Variant() != uuid.RFC4122 || at.IsZero() {
		return empty, false, errSupplierExchangeInvalid
	}
	if err := purchaseOrderLock(tx, tenant.String(), scope.order); err != nil {
		return empty, false, errSupplierExchangeUnavailable
	}
	parent, err := loadReferenceSupplierTransmission(tx, tenant, scope, transmission)
	if err != nil {
		return empty, false, err
	}
	normalized, err := normalizeReferenceAcknowledgement(parent.Document, ack)
	if err != nil {
		return empty, false, err
	}
	retained, err := loadReferenceAcknowledgementEvidence(tx, parent)
	if err == nil {
		if !reflect.DeepEqual(retained.Acknowledgement, normalized) {
			return empty, false, errSupplierExchangeConflict
		}
		return retained, true, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return empty, false, err
	}
	if at.Before(parent.RecordedAt) {
		return empty, false, errSupplierExchangeInvalid
	}
	retained = supplycontract.SupplierReferenceAcknowledgementEvidence{ID: id, OwnerTenantID: tenant, TransmissionID: parent.ID, TransmissionIntentSha256: parent.IntentSha256, Acknowledgement: normalized, ActorSubject: actor.Subject, ActorStaffID: actor.StaffID, RecordedAt: at.UTC().Truncate(time.Microsecond)}
	retained.EvidenceSha256, err = referenceAcknowledgementFingerprint(retained)
	if err != nil {
		return empty, false, err
	}
	body, err := json.Marshal(retained)
	if err != nil || len(body) > supplycontract.ReferenceSupplierMaximumBytes {
		return empty, false, errSupplierExchangeInvalid
	}
	result := tx.Exec(`INSERT INTO supply_supplier_reference_acknowledgements(tenant_id,id,transmission_id,transmission_intent_sha256,evidence_sha256,actor_subject,actor_staff_id,body,recorded_at)VALUES(?,?,?,?,?,?,?,?::jsonb,?)`, tenant, id, parent.ID, parent.IntentSha256, retained.EvidenceSha256, actor.Subject, actor.StaffID, string(body), retained.RecordedAt)
	if result.Error != nil || result.RowsAffected != 1 {
		return empty, false, errSupplierExchangeUnavailable
	}
	return retained, false, nil
}
