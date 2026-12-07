package pharmacy

import (
	"encoding/json"
	"errors"
)

func (i *CatalogueImportValidationInput) UnmarshalJSON(data []byte) error {
	if err := cataloguePreviewObject(data, "preview_version", "expected_version"); err != nil {
		return err
	}
	type plain CatalogueImportValidationInput
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value.PreviewVersion < 1 || value.PreviewVersion > 9007199254740991 || value.ExpectedVersion < 0 || value.ExpectedVersion > 9007199254740990 {
		return errors.New("invalid validation versions")
	}
	*i = CatalogueImportValidationInput(value)
	return nil
}
