package supply

import (
	"bytes"
	"encoding/json"
	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical private projection.
	"github.com/tesserix/helivanta/pkg/supplierorder"
)

func referenceConnectionConfigurationOf(c referenceSupplierConnection) (supplycontract.SupplierReferenceConnectionConfiguration, error) {
	if !validReferenceSupplierConnectionRecord(c) {
		return supplycontract.SupplierReferenceConnectionConfiguration{}, errSupplierExchangeUnavailable
	}
	return supplycontract.SupplierReferenceConnectionConfiguration{ID: c.ID, Synthetic: true, Profile: c.Profile, Name: c.Name, Version: c.Version, Status: c.Status, Endpoint: c.Endpoint, ValidFrom: c.ValidFrom, ExpiresAt: c.ExpiresAt, RecordedAt: c.RecordedAt}, nil
}

func referenceConnectionInput(tenant, id uuid.UUID, input supplycontract.SupplierReferenceConnectionInput) (referenceSupplierConnectionInput, error) {
	if !input.Synthetic || input.ExpectedVersion < 0 || input.ExpectedVersion >= 9007199254740991 {
		return referenceSupplierConnectionInput{}, errSupplierExchangeInvalid
	}
	return normalizeReferenceConnectionInput(tenant, id, referenceSupplierConnectionInput{Name: input.Name, Endpoint: input.Endpoint, CredentialReference: "synthetic-test/" + tenant.String() + "/" + id.String(), Status: input.Status, Reason: input.Reason, ValidFrom: input.ValidFrom, ExpiresAt: input.ExpiresAt})
}

func decodeReferenceConnectionCommand(raw []byte) (supplycontract.SupplierReferenceConnectionInput, error) {
	var input supplycontract.SupplierReferenceConnectionInput
	if supplierorder.DecodeObject(raw, &input) != nil {
		return input, errSupplierExchangeInvalid
	}

	var fields, canonical map[string]json.RawMessage
	encoded, err := json.Marshal(input)
	if err != nil || json.Unmarshal(raw, &fields) != nil || json.Unmarshal(encoded, &canonical) != nil || len(fields) != len(canonical) {
		return input, errSupplierExchangeInvalid
	}
	for name := range canonical {
		value, exists := fields[name]
		if !exists || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return input, errSupplierExchangeInvalid
		}
	}
	return input, nil
}
