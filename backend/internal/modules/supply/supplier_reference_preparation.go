package supply

import (
	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical preparation command and safe receipt.
	"github.com/tesserix/helivanta/pkg/suppliertrade"
)

func decodeReferencePreparationCommand(raw []byte) (supplycontract.SupplierReferenceTransmissionInput, error) {
	var command supplycontract.SupplierReferencePreparationInput
	if suppliertrade.DecodeBoundedObject(raw, &command, supplycontract.ReferenceSupplierMaximumBytes) != nil || !command.Synthetic {
		return supplycontract.SupplierReferenceTransmissionInput{}, errSupplierExchangeInvalid
	}
	input := command.Intent
	if input.ExpectedOrderVersion < 1 || input.ExpectedOrderVersion > 9007199254740991 || input.ExpectedConnectionVersion < 1 || input.ExpectedConnectionVersion > 9007199254740991 || !referenceSupplierID(input.ConnectionID) || !suppliertrade.Text(input.Reason, 500) {
		return supplycontract.SupplierReferenceTransmissionInput{}, errSupplierExchangeInvalid
	}
	return input, nil
}

func referencePreparationReceipt(tenant uuid.UUID, scope sellerOrderScope, retained supplycontract.SupplierReferenceTransmission) (supplycontract.SupplierReferencePreparationReceipt, error) {
	r, err := validateReferenceSupplierTransmission(retained, tenant, scope, retained.ID)
	if err != nil {
		return supplycontract.SupplierReferencePreparationReceipt{}, err
	}
	return supplycontract.SupplierReferencePreparationReceipt{ID: r.ID, Synthetic: true, SourceOrderVersion: r.SourceOrderVersion, ConnectionVersion: r.ConnectionVersion, Document: r.Document, RecordedAt: r.RecordedAt}, nil
}
