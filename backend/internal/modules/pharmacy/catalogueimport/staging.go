package catalogueimport

import (
	"regexp"
	"strings"

	"github.com/tesserix/helivanta/pkg/stockproduct"
)

// RowConcern holds an unresolved field problem without copying private values.
type RowConcern struct {
	Field string
	Code  string
}

// StagedRow retains source evidence separately from an interpreted local code.
type StagedRow struct {
	MappedRow
	LocalCode string
	Concerns  []RowConcern
}

// StagedSource retains all source rows; it is not catalogue matching or approval.
type StagedSource struct {
	SourceSHA256     string
	SheetName        string
	MappingSHA256    string
	IgnoredBlankRows int
	Rows             []StagedRow
}

var localCodePattern = regexp.MustCompile(stockproduct.CatalogueSKUPattern)

// StageSource applies local-code, GTIN and minor-unit checks without writing items.
func StageSource(source Source, bindings []ColumnBinding) (StagedSource, error) {
	mapped, err := MapSource(source, bindings)
	if err != nil {
		return StagedSource{}, err
	}
	staged := StagedSource{
		SourceSHA256:     mapped.SourceSHA256,
		SheetName:        mapped.SheetName,
		MappingSHA256:    mapped.MappingSHA256,
		IgnoredBlankRows: mapped.IgnoredBlankRows,
		Rows:             make([]StagedRow, 0, len(mapped.Rows)),
	}
	counts := make(map[string]int, len(mapped.Rows))
	mappedFields := make(map[string]bool, len(bindings))
	for _, binding := range bindings {
		mappedFields[binding.Field] = true
	}
	for _, row := range mapped.Rows {
		next := StagedRow{MappedRow: row}
		cell, present := row.Fields["local_code"]
		concern := ""
		switch {
		case !present || (cell.Kind == "text" && strings.TrimSpace(cell.Text) == ""):
			concern = "missing_local_code"
		case cell.Kind != "text":
			concern = "local_code_not_text"
		default:
			code := strings.ToUpper(strings.TrimSpace(cell.Text))
			if localCodePattern.MatchString(code) {
				next.LocalCode = code
				counts[code]++
			} else {
				concern = "invalid_local_code"
			}
		}
		if concern != "" {
			next.Concerns = append(next.Concerns, RowConcern{Field: "local_code", Code: concern})
		}
		if mappedFields["gtin"] {
			if concern := stagedGTINConcern(row.Fields["gtin"]); concern != "" {
				next.Concerns = append(next.Concerns, RowConcern{Field: "gtin", Code: concern})
			}
		}
		for _, field := range stagedPriceFields {
			if !mappedFields[field] {
				continue
			}
			cell, present := row.Fields[field]
			if concern := stagedPriceConcern(cell, present); concern != "" {
				next.Concerns = append(next.Concerns, RowConcern{Field: field, Code: concern})
			}
		}
		staged.Rows = append(staged.Rows, next)
	}
	for i := range staged.Rows {
		row := &staged.Rows[i]
		if row.LocalCode != "" && counts[row.LocalCode] > 1 {
			row.Concerns = append(row.Concerns, RowConcern{Field: "local_code", Code: "duplicate_local_code"})
		}
	}
	return staged, nil
}
