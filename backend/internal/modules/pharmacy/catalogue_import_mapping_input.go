package pharmacy

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"

	"github.com/tesserix/helivanta/internal/modules/pharmacy/catalogueimport" //nolint:depguard // owning module's canonical mapping vocabulary
)

var errCatalogueMappingInput = errors.New("invalid reusable catalogue mapping")

func validCatalogueMappingInput(in CatalogueImportMappingInput) bool {
	if in.ExpectedVersion < 0 || in.ExpectedVersion > 9007199254740990 ||
		len(in.Name) < 1 || len(in.Name) > 100 || len(in.Reason) < 5 || len(in.Reason) > 300 ||
		strings.ContainsFunc(in.Name, unicode.IsControl) || strings.ContainsFunc(in.Reason, unicode.IsControl) ||
		in.State != "active" && in.State != "retired" ||
		in.ContentType != "text/csv" && in.ContentType != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		len(in.Columns) < 1 || len(in.Columns) > 64 {
		return false
	}
	headers, fields := make(map[string]bool, len(in.Columns)), make(map[string]bool, len(in.Columns))
	for _, column := range in.Columns {
		if strings.TrimSpace(column.Header) == "" || len(column.Header) > 256 || strings.ContainsFunc(column.Header, unicode.IsControl) ||
			!catalogueimport.ValidField(column.Field) || headers[column.Header] || fields[column.Field] {
			return false
		}
		headers[column.Header], fields[column.Field] = true, true
	}
	return fields["local_code"]
}

func (in *CatalogueImportMappingInput) UnmarshalJSON(data []byte) error {
	if cataloguePreviewObject(data, "expected_version", "name", "state", "content_type", "columns", "reason") != nil {
		return errCatalogueMappingInput
	}
	type wire CatalogueImportMappingInput
	var decoded wire
	if json.Unmarshal(data, &decoded) != nil {
		return errCatalogueMappingInput
	}
	decoded.Name, decoded.Reason = strings.TrimSpace(decoded.Name), strings.TrimSpace(decoded.Reason)
	candidate := CatalogueImportMappingInput(decoded)
	if !validCatalogueMappingInput(candidate) {
		return errCatalogueMappingInput
	}
	*in = candidate
	return nil
}
