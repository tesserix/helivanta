package pharmacy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var errCatalogueImportPreviewInput = errors.New("invalid catalogue preview mapping")
var cataloguePreviewFieldName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func cataloguePreviewObject(data []byte, names ...string) error {
	return cataloguePreviewObjectFields(data, names, nil)
}

func cataloguePreviewObjectFields(data []byte, names, optional []string) error {
	if len(data) > 65536 || !utf8.Valid(data) {
		return errCatalogueImportPreviewInput
	}
	fields := make(map[string]bool, len(names))
	for _, name := range names {
		fields[name] = false
	}
	optionalFields := make(map[string]bool, len(optional))
	for _, name := range optional {
		fields[name] = false
		optionalFields[name] = true
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return errCatalogueImportPreviewInput
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return errCatalogueImportPreviewInput
		}
		name, ok := token.(string)
		seen, known := fields[name]
		if !ok || !known || seen {
			return errCatalogueImportPreviewInput
		}
		fields[name] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil || !optionalFields[name] && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errCatalogueImportPreviewInput
		}
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return errCatalogueImportPreviewInput
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errCatalogueImportPreviewInput
	}
	for _, name := range names {
		if !fields[name] {
			return errCatalogueImportPreviewInput
		}
	}
	return nil
}

func (in *CatalogueImportColumnBinding) UnmarshalJSON(data []byte) error {
	if err := cataloguePreviewObject(data, "header", "field"); err != nil {
		return err
	}
	type wire CatalogueImportColumnBinding
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return errCatalogueImportPreviewInput
	}
	if strings.TrimSpace(decoded.Header) == "" || len(decoded.Header) > 256 || strings.ContainsFunc(decoded.Header, unicode.IsControl) || !cataloguePreviewFieldName.MatchString(decoded.Field) {
		return errCatalogueImportPreviewInput
	}
	*in = CatalogueImportColumnBinding(decoded)
	return nil
}

func (in *CatalogueImportPreviewInput) UnmarshalJSON(data []byte) error {
	if err := cataloguePreviewObjectFields(data, []string{"source_version", "expected_preview_version", "sheet_name", "columns"}, []string{"mapping_profile"}); err != nil {
		return err
	}
	type wire CatalogueImportPreviewInput
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return errCatalogueImportPreviewInput
	}
	if decoded.SourceVersion < 1 || decoded.SourceVersion > 9007199254740991 || decoded.ExpectedPreviewVersion < 0 || decoded.ExpectedPreviewVersion > 9007199254740990 || decoded.SheetName != "" && strings.TrimSpace(decoded.SheetName) == "" || len(decoded.SheetName) > 256 || strings.ContainsFunc(decoded.SheetName, unicode.IsControl) || len(decoded.Columns) < 1 || len(decoded.Columns) > 64 {
		return errCatalogueImportPreviewInput
	}
	headers := make(map[string]bool, len(decoded.Columns))
	fields := make(map[string]bool, len(decoded.Columns))
	for _, binding := range decoded.Columns {
		if headers[binding.Header] || fields[binding.Field] {
			return errCatalogueImportPreviewInput
		}
		headers[binding.Header] = true
		fields[binding.Field] = true
	}
	if !fields["local_code"] {
		return errCatalogueImportPreviewInput
	}
	*in = CatalogueImportPreviewInput(decoded)
	return nil
}
