package catalogueimport

import (
	"slices"
	"strings"
	"testing"
)

func TestStageSourceRetainsExactMinorUnitPriceConcerns(t *testing.T) {
	cases := []struct {
		name, text, kind, concern string
	}{
		{"zero is explicit", "0", "text", ""},
		{"leading zeros", "000250", "text", ""},
		{"trimmed integer", " 250 ", "text", ""},
		{"integer spreadsheet value", "250", "number", ""},
		{"owner maximum", "1000000000000", "number", ""},
		{"empty is unknown", "", "text", "missing_minor_units"},
		{"whitespace is unknown", " \t ", "text", "missing_minor_units"},
		{"fraction cannot imply major units", "12.50", "text", "invalid_minor_units"},
		{"fractional numeric source", "12.50", "number", "invalid_minor_units"},
		{"exponent format needs review", "2.5E2", "number", "invalid_minor_units"},
		{"separator needs review", "1,000", "text", "invalid_minor_units"},
		{"currency prefix needs review", "₹250", "text", "invalid_minor_units"},
		{"negative", "-1", "text", "invalid_minor_units"},
		{"signed", "+1", "text", "invalid_minor_units"},
		{"owner overflow", "1000000000001", "number", "invalid_minor_units"},
		{"integer overflow", "9223372036854775808", "text", "invalid_minor_units"},
		{"wide bounded overflow", strings.Repeat("9", 4096), "text", "invalid_minor_units"},
		{"non-ASCII digits need review", "٢٥٠", "text", "invalid_minor_units"},
		{"formula is not a price", "250", "formula", "price_cell_type_requires_review"},
		{"boolean is not a price", "1", "boolean", "price_cell_type_requires_review"},
		{"error is not a price", "250", "error", "price_cell_type_requires_review"},
	}
	for _, field := range []string{"purchase_price_minor", "mrp_minor", "selling_price_minor"} {
		t.Run(field, func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					original := Cell{Text: tc.text, Kind: tc.kind}
					source := Source{SHA256: strings.Repeat("a", 64), Headers: []string{"Code", "Price"}, Rows: []Row{{SourceRow: 2, Cells: []Cell{{Text: "TEST-01", Kind: "text"}, original}}}}
					staged, err := StageSource(source, []ColumnBinding{{Header: "Code", Field: "local_code"}, {Header: "Price", Field: field}})
					if err != nil || len(staged.Rows) != 1 {
						t.Fatalf("original row was lost: %v", err)
					}
					row := staged.Rows[0]
					if row.Fields[field] != original || source.Rows[0].Cells[1] != original || row.SourceRow != 2 || row.LocalCode != "TEST-01" {
						t.Fatal("price validation changed source evidence")
					}
					if tc.concern == "" {
						if len(row.Concerns) != 0 {
							t.Fatalf("valid exact minor units held: %+v", row.Concerns)
						}
					} else if !slices.Equal(row.Concerns, []RowConcern{{Field: field, Code: tc.concern}}) {
						t.Fatalf("unsafe or unknown price was not retained for review: %+v", row.Concerns)
					}
				})
			}
		})
	}
}

func TestStageSourcePriceConcernsHaveStableOrderAcrossMappingOrder(t *testing.T) {
	source := Source{SHA256: strings.Repeat("a", 64), Headers: []string{"Code", "Cost", "MRP", "Sale"}, Rows: []Row{{SourceRow: 2, Cells: []Cell{{Text: "TEST-01", Kind: "text"}, {Text: "12.50", Kind: "text"}, {Text: "1e3", Kind: "number"}, {Text: "-1", Kind: "text"}}}}}
	bindings := []ColumnBinding{{Header: "Code", Field: "local_code"}, {Header: "Cost", Field: "purchase_price_minor"}, {Header: "MRP", Field: "mrp_minor"}, {Header: "Sale", Field: "selling_price_minor"}}
	first, err := StageSource(source, bindings)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(bindings)
	second, err := StageSource(source, bindings)
	if err != nil {
		t.Fatal(err)
	}
	want := []RowConcern{{Field: "purchase_price_minor", Code: "invalid_minor_units"}, {Field: "mrp_minor", Code: "invalid_minor_units"}, {Field: "selling_price_minor", Code: "invalid_minor_units"}}
	if first.MappingSHA256 != second.MappingSHA256 || !slices.Equal(first.Rows[0].Concerns, want) || !slices.Equal(first.Rows[0].Concerns, second.Rows[0].Concerns) {
		t.Fatal("mapping order changed retained price concerns")
	}
}

func TestStageSourceMissingMappedPriceStaysUnknown(t *testing.T) {
	source := Source{SHA256: strings.Repeat("a", 64), Headers: []string{"Code", "Price"}, Rows: []Row{{SourceRow: 2, Cells: []Cell{{Text: "TEST-01", Kind: "text"}}, Issues: []Issue{{Code: "column_count", Column: 2}}}}}
	staged, err := StageSource(source, []ColumnBinding{{Header: "Code", Field: "local_code"}, {Header: "Price", Field: "mrp_minor"}})
	if err != nil || len(staged.Rows) != 1 {
		t.Fatalf("ragged row was lost: %v", err)
	}
	if !slices.Equal(staged.Rows[0].Concerns, []RowConcern{{Field: "mrp_minor", Code: "missing_minor_units"}}) || len(staged.Rows[0].Issues) != 1 {
		t.Fatal("missing price became implicit zero or source issue was discarded")
	}
	withoutPrice, err := StageSource(source, []ColumnBinding{{Header: "Code", Field: "local_code"}})
	if err != nil || len(withoutPrice.Rows[0].Concerns) != 0 {
		t.Fatal("an unmapped column was interpreted as a price")
	}
}
