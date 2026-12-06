package catalogueimport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
)

// ColumnBinding associates an exact source header with an import field.
type ColumnBinding struct {
	Header string `json:"header"`
	Field  string `json:"field"`
}

// MappedRow projects source cells without interpreting their values.
type MappedRow struct {
	SourceRow int
	Fields    map[string]Cell
	Issues    []Issue
}

// MappedSource retains file lineage independently of reusable column bindings.
type MappedSource struct {
	SourceSHA256     string
	SheetName        string
	MappingSHA256    string
	IgnoredBlankRows int
	Rows             []MappedRow
}

// MapSource applies reusable header bindings while retaining every source concern.
func MapSource(source Source, bindings []ColumnBinding) (MappedSource, error) {
	if !validMappingSource(source) || len(bindings) == 0 || len(bindings) > maxColumns {
		return MappedSource{}, ErrInvalidSource
	}
	columns := make(map[string]int, len(bindings))
	usedHeaders := make(map[string]bool, len(bindings))
	for _, binding := range bindings {
		if !mappingField(binding.Field) || usedHeaders[binding.Header] {
			return MappedSource{}, ErrInvalidSource
		}
		if _, exists := columns[binding.Field]; exists {
			return MappedSource{}, ErrInvalidSource
		}
		index := slices.Index(source.Headers, binding.Header)
		if index < 0 {
			return MappedSource{}, ErrInvalidSource
		}
		usedHeaders[binding.Header] = true
		columns[binding.Field] = index
	}
	if _, ok := columns["local_code"]; !ok {
		return MappedSource{}, ErrInvalidSource
	}
	canonical := slices.Clone(bindings)
	slices.SortFunc(canonical, func(a, b ColumnBinding) int { return strings.Compare(a.Header, b.Header) })
	raw, err := json.Marshal(struct {
		Version int             `json:"version"`
		Columns []ColumnBinding `json:"columns"`
	}{Version: 1, Columns: canonical})
	if err != nil {
		return MappedSource{}, ErrInvalidSource
	}
	digest := sha256.Sum256(raw)
	result := MappedSource{SourceSHA256: source.SHA256, SheetName: source.SheetName, MappingSHA256: hex.EncodeToString(digest[:]), IgnoredBlankRows: source.IgnoredBlankRows}
	for _, row := range source.Rows {
		mapped := MappedRow{SourceRow: row.SourceRow, Fields: make(map[string]Cell, len(columns)), Issues: slices.Clone(row.Issues)}
		for field, index := range columns {
			if index < len(row.Cells) {
				mapped.Fields[field] = row.Cells[index]
			}
		}
		result.Rows = append(result.Rows, mapped)
	}
	return result, nil
}

func mappingField(field string) bool {
	switch field {
	case "local_code", "item_class", "brand_name", "generic_name", "dosage_form", "strength", "pack_size", "unit_of_issue", "gtin", "declared_schedule", "hsn_code", "gst_rate_bp", "purchase_price_minor", "mrp_minor", "selling_price_minor", "reorder_level", "is_preferred", "is_stocked", "discount_rule":
		return true
	default:
		return false
	}
}

func validMappingSource(source Source) bool {
	digest, err := hex.DecodeString(source.SHA256)
	if err != nil || len(digest) != sha256.Size || source.SHA256 != strings.ToLower(source.SHA256) || source.IgnoredBlankRows < 0 || source.IgnoredBlankRows > maxRows || len(source.Rows) > maxRows-source.IgnoredBlankRows {
		return false
	}
	headers, err := normalizeHeaders(source.Headers)
	if err != nil || !slices.Equal(headers, source.Headers) || len(source.SheetName) > 256 {
		return false
	}
	prior := 1
	for _, row := range source.Rows {
		if row.SourceRow <= prior || len(row.Cells) > maxColumns || len(row.Issues) > 2*maxColumns {
			return false
		}
		prior = row.SourceRow
		for _, cell := range row.Cells {
			if len(cell.Text) > maxCellBytes {
				return false
			}
			switch cell.Kind {
			case "text", "number", "boolean", "date", "error", "formula":
			default:
				return false
			}
		}
		for _, issue := range row.Issues {
			if issue.Column < 0 || issue.Column > maxColumns {
				return false
			}
			switch issue.Code {
			case "column_count", "formula_cell", "invalid_text", "error_cell":
			default:
				return false
			}
		}
	}
	return true
}
