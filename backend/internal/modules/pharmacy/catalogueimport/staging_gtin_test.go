package catalogueimport

import (
	"slices"
	"strings"
	"testing"
)

func TestStageSourceRetainsInvalidGTINForReviewWithoutChangingEvidence(t *testing.T) {
	cases := []struct{ name, text, kind, concern string }{
		{"GTIN8", "96385074", "text", ""},
		{"GTIN12 retains zero", "036000291452", "text", ""},
		{"GTIN13", "4006381333931", "text", ""},
		{"GTIN14", "04006381333931", "text", ""},
		{"plain numeric GTIN", "4006381333931", "number", ""},
		{"surrounding whitespace", " \t4006381333931\n", "text", ""},
		{"blank permits structured matching", " \t", "text", ""},
		{"empty numeric cell", "", "number", ""},
		{"wrong check digit", "4006381333932", "text", "invalid_gtin"},
		{"unsupported length", "400638133393", "text", "invalid_gtin"},
		{"short", "1234567", "text", "invalid_gtin"},
		{"long", "040063813339310", "text", "invalid_gtin"},
		{"unicode digits", "４００６３８１３３３９３１", "text", "invalid_gtin"},
		{"separator", "4006 381333931", "text", "invalid_gtin"},
		{"sign", "+4006381333931", "text", "invalid_gtin"},
		{"fraction", "4006381333931.0", "number", "invalid_gtin"},
		{"exponent", "4.006381333931e12", "number", "invalid_gtin"},
		{"formula", "4006381333931", "formula", "gtin_cell_type_requires_review"},
		{"empty formula", "", "formula", "gtin_cell_type_requires_review"},
		{"error", "4006381333931", "error", "gtin_cell_type_requires_review"},
		{"date", "4006381333931", "date", "gtin_cell_type_requires_review"},
		{"boolean", "1", "boolean", "gtin_cell_type_requires_review"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := Cell{Text: tc.text, Kind: tc.kind}
			source := Source{SHA256: strings.Repeat("a", 64), Headers: []string{"Code", "Barcode"}, Rows: []Row{{SourceRow: 2, Cells: []Cell{{Text: "TEST-01", Kind: "text"}, original}}}}
			staged, err := StageSource(source, []ColumnBinding{{Header: "Code", Field: "local_code"}, {Header: "Barcode", Field: "gtin"}})
			if err != nil || len(staged.Rows) != 1 {
				t.Fatalf("source row lost: %v", err)
			}
			row := staged.Rows[0]
			if row.SourceRow != 2 || row.LocalCode != "TEST-01" || row.Fields["gtin"] != original || source.Rows[0].Cells[1] != original {
				t.Fatal("GTIN validation changed original evidence")
			}
			want := []RowConcern{}
			if tc.concern != "" {
				want = append(want, RowConcern{Field: "gtin", Code: tc.concern})
			}
			if !slices.Equal(want, row.Concerns) {
				t.Fatalf("GTIN review concerns: got %+v, want %+v", row.Concerns, want)
			}
		})
	}
}

func TestStageSourceGTINConcernsRespectMappingAndKeepStableOrder(t *testing.T) {
	source := Source{SHA256: strings.Repeat("a", 64), Headers: []string{"Code", "Barcode", "MRP"}, Rows: []Row{{SourceRow: 2, Cells: []Cell{{Text: "bad/code", Kind: "text"}, {Text: "4006381333932", Kind: "text"}, {Text: "1e3", Kind: "number"}}}}}
	bindings := []ColumnBinding{{Header: "Code", Field: "local_code"}, {Header: "Barcode", Field: "gtin"}, {Header: "MRP", Field: "mrp_minor"}}
	first, err := StageSource(source, bindings)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(bindings)
	second, err := StageSource(source, bindings)
	if err != nil {
		t.Fatal(err)
	}
	want := []RowConcern{{Field: "local_code", Code: "invalid_local_code"}, {Field: "gtin", Code: "invalid_gtin"}, {Field: "mrp_minor", Code: "invalid_minor_units"}}
	if first.MappingSHA256 != second.MappingSHA256 || !slices.Equal(first.Rows[0].Concerns, want) || !slices.Equal(first.Rows[0].Concerns, second.Rows[0].Concerns) {
		t.Fatal("mapping order changed concerns or a field concern was lost")
	}
	unmapped, err := StageSource(source, []ColumnBinding{{Header: "Code", Field: "local_code"}})
	if err != nil || !slices.Equal(unmapped.Rows[0].Concerns, want[:1]) {
		t.Fatal("unmapped barcode was interpreted")
	}
	source.Rows[0].Cells = source.Rows[0].Cells[:1]
	source.Rows[0].Issues = []Issue{{Code: "column_count", Column: 2}}
	missing, err := StageSource(source, bindings)
	if err != nil || len(missing.Rows) != 1 || !slices.Equal(missing.Rows[0].Concerns, []RowConcern{want[0], {Field: "mrp_minor", Code: "missing_minor_units"}}) || len(missing.Rows[0].Issues) != 1 {
		t.Fatal("missing optional GTIN or original row issue was lost")
	}
}
