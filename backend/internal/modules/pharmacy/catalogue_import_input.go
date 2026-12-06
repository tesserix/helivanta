package pharmacy

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

var errCatalogueImportInput = errors.New("invalid catalogue source intent")

func (in *CatalogueImportSourceInput) UnmarshalJSON(data []byte) error {
	if !utf8.Valid(data) {
		return errCatalogueImportInput
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('{') {
		return errCatalogueImportInput
	}
	seen := make(map[string]bool, 5)
	var fileID string
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return errCatalogueImportInput
		}
		name, ok := token.(string)
		if !ok || seen[name] {
			return errCatalogueImportInput
		}
		seen[name] = true
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return errCatalogueImportInput
		}
		if name == "file_id" {
			if err := json.Unmarshal(raw, &fileID); err != nil {
				return errCatalogueImportInput
			}
		}
	}
	type wire CatalogueImportSourceInput
	var decoded wire
	decoder = json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return errCatalogueImportInput
	}
	if decoded.FileID.Version() != 7 || decoded.FileID.Variant() != uuid.RFC4122 || !strings.EqualFold(fileID, decoded.FileID.String()) {
		return errCatalogueImportInput
	}
	decoded.Filename = trimCatalogueTemplateText(decoded.Filename)
	if strings.ContainsAny(decoded.Filename, "/\\") || strings.ContainsFunc(decoded.Filename, unicode.IsControl) || !sha256Pattern.MatchString(decoded.Sha256) {
		return errCatalogueImportInput
	}
	*in = CatalogueImportSourceInput(decoded)
	return nil
}
