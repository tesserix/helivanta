package pharmacy

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

var errCatalogueImportSelectionInput = errors.New("invalid catalogue row selection")

func (in *CatalogueImportSelectionInput) UnmarshalJSON(data []byte) error {
	if cataloguePreviewObject(data, "preview_version", "expected_version", "version_id", "formulation_version_id", "reason") != nil {
		return errCatalogueImportSelectionInput
	}
	type wire CatalogueImportSelectionInput
	var decoded wire
	if json.Unmarshal(data, &decoded) != nil {
		return errCatalogueImportSelectionInput
	}
	decoded.Reason = strings.TrimSpace(decoded.Reason)
	if decoded.PreviewVersion < 1 || decoded.PreviewVersion > 9007199254740991 ||
		decoded.ExpectedVersion < 0 || decoded.ExpectedVersion > 9007199254740990 ||
		decoded.VersionID == uuid.Nil || decoded.FormulationVersionID == uuid.Nil ||
		utf8.RuneCountInString(decoded.Reason) < 5 || len(decoded.Reason) > 300 ||
		strings.ContainsFunc(decoded.Reason, unicode.IsControl) {
		return errCatalogueImportSelectionInput
	}
	*in = CatalogueImportSelectionInput(decoded)
	return nil
}
