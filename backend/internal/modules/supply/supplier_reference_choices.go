package supply

import (
	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical choice projection.
	"time"
)

type referenceConnectionChoice struct {
	supplycontract.SupplierReferenceConnectionChoice
}

func (c referenceConnectionChoice) PageKey() (time.Time, uuid.UUID) { return c.RecordedAt, c.ID }
func referenceConnectionChoiceAt(c referenceSupplierConnection, at time.Time) (referenceConnectionChoice, error) {
	if !validReferenceSupplierConnectionRecord(c) {
		return referenceConnectionChoice{}, errSupplierExchangeUnavailable
	}
	if c.Status != "active" || at.Before(c.RecordedAt) || at.Before(c.ValidFrom) || !at.Before(c.ExpiresAt) {
		return referenceConnectionChoice{}, errSupplierExchangeConflict
	}
	return referenceConnectionChoice{SupplierReferenceConnectionChoice: supplycontract.SupplierReferenceConnectionChoice{ID: c.ID, Synthetic: true, Profile: c.Profile, Name: c.Name, Version: c.Version, ValidFrom: c.ValidFrom, ExpiresAt: c.ExpiresAt, RecordedAt: c.RecordedAt, ObservedAt: at.UTC()}}, nil
}
