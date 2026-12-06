package catalogueimport

import (
	"fmt"
	"strings"
	"testing"
)

func TestStageSourcePreservesEveryDuplicateAndOwnerCode(t *testing.T) {
	source := Source{SHA256: strings.Repeat("a", 64), SheetName: "Catalogue", Headers: []string{"Code", "Description"}, IgnoredBlankRows: 2,
		Rows: []Row{
			{SourceRow: 2, Cells: []Cell{{Text: " ab-01 ", Kind: "text"}, {Text: "First", Kind: "text"}}},
			{SourceRow: 4, Cells: []Cell{{Text: "AB-01", Kind: "text"}, {Text: "Second", Kind: "text"}}},
			{SourceRow: 5, Cells: []Cell{{Text: "different", Kind: "text"}, {Text: "Third", Kind: "text"}}},
		},
	}
	bindings := []ColumnBinding{{Header: "Code", Field: "local_code"}, {Header: "Description", Field: "brand_name"}}
	staged, err := StageSource(source, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if len(staged.Rows) != 3 || staged.SourceSHA256 != source.SHA256 || staged.SheetName != source.SheetName || staged.IgnoredBlankRows != 2 || len(staged.MappingSHA256) != 64 {
		t.Fatalf("source lineage/rows not retained: %+v", staged)
	}
	for i, row := range staged.Rows {
		if row.SourceRow != source.Rows[i].SourceRow || row.Fields["local_code"].Text != source.Rows[i].Cells[0].Text {
			t.Fatalf("row %d changed source evidence", i)
		}
		if i < 2 {
			if row.LocalCode != "AB-01" || len(row.Concerns) != 1 || row.Concerns[0] != (RowConcern{Field: "local_code", Code: "duplicate_local_code"}) {
				t.Fatalf("duplicate row %d not independently held: %+v", i, row)
			}
		} else if row.LocalCode != "DIFFERENT" || len(row.Concerns) != 0 {
			t.Fatalf("unique row changed: %+v", row)
		}
	}
	if source.Rows[0].Cells[0].Text != " ab-01 " {
		t.Fatal("source changed")
	}
	staged.Rows[0].Fields["local_code"] = Cell{Text: "MUTATED"}
	if source.Rows[0].Cells[0].Text != " ab-01 " {
		t.Fatal("staging aliases source")
	}
}

func TestStageSourceHoldsMissingInvalidAndNonTextIdentifiers(t *testing.T) {
	cases := []struct {
		name                  string
		cell                  Cell
		wantCode, wantConcern string
	}{
		{"missing", Cell{Text: " \t", Kind: "text"}, "", "missing_local_code"},
		{"numeric", Cell{Text: "123", Kind: "number"}, "", "local_code_not_text"},
		{"formula", Cell{Text: "001", Kind: "formula"}, "", "local_code_not_text"},
		{"date", Cell{Text: "001", Kind: "date"}, "", "local_code_not_text"},
		{"punctuation", Cell{Text: "AB/12", Kind: "text"}, "", "invalid_local_code"},
		{"unicode", Cell{Text: "💊", Kind: "text"}, "", "invalid_local_code"},
		{"too long", Cell{Text: strings.Repeat("A", 41), Kind: "text"}, "", "invalid_local_code"},
		{"boundary", Cell{Text: strings.Repeat("a", 40), Kind: "text"}, strings.Repeat("A", 40), ""},
		{"leading zero", Cell{Text: "001", Kind: "text"}, "001", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := Source{SHA256: strings.Repeat("a", 64), Headers: []string{"Code"}, Rows: []Row{{SourceRow: 2, Cells: []Cell{tc.cell}, Issues: []Issue{{Column: 0, Code: "column_count"}}}}}
			staged, err := StageSource(source, []ColumnBinding{{Header: "Code", Field: "local_code"}})
			if err != nil {
				t.Fatal(err)
			}
			row := staged.Rows[0]
			if row.LocalCode != tc.wantCode || row.Fields["local_code"] != tc.cell || len(row.Issues) != 1 || row.Issues[0].Code != "column_count" {
				t.Fatalf("evidence lost: %+v", row)
			}
			if tc.wantConcern == "" {
				if len(row.Concerns) != 0 {
					t.Fatalf("unexpected concern: %+v", row)
				}
			} else if len(row.Concerns) != 1 || row.Concerns[0] != (RowConcern{Field: "local_code", Code: tc.wantConcern}) {
				t.Fatalf("missing concern %s: %+v", tc.wantConcern, row)
			}
			row.Issues[0].Code = "changed"
			if source.Rows[0].Issues[0].Code != "column_count" {
				t.Fatal("staging aliases source concerns")
			}
		})
	}
}

func TestStageSourceHoldsRaggedRowAndRejectsInvalidMapping(t *testing.T) {
	source := Source{SHA256: strings.Repeat("a", 64), Headers: []string{"Code"}, Rows: []Row{{SourceRow: 3, Cells: []Cell{}}}}
	staged, err := StageSource(source, []ColumnBinding{{Header: "Code", Field: "local_code"}})
	if err != nil || len(staged.Rows) != 1 || len(staged.Rows[0].Concerns) != 1 || staged.Rows[0].Concerns[0].Code != "missing_local_code" {
		t.Fatalf("ragged row lost: %+v %v", staged, err)
	}
	staged, err = StageSource(source, []ColumnBinding{{Header: "Code", Field: "brand_name"}})
	if err != ErrInvalidSource || len(staged.Rows) != 0 {
		t.Fatalf("invalid mapping staged: %+v %v", staged, err)
	}
}

func TestStageSourceRetainsFiveThousandDuplicateRows(t *testing.T) {
	source := Source{SHA256: strings.Repeat("a", 64), Headers: []string{"Code"}, Rows: make([]Row, 5000)}
	for i := range source.Rows {
		source.Rows[i] = Row{SourceRow: i + 2, Cells: []Cell{{Text: fmt.Sprintf("ITEM-%04d", i/2), Kind: "text"}}}
	}
	staged, err := StageSource(source, []ColumnBinding{{Header: "Code", Field: "local_code"}})
	if err != nil || len(staged.Rows) != 5000 {
		t.Fatalf("full batch not staged: %d %v", len(staged.Rows), err)
	}
	for i, row := range staged.Rows {
		if row.SourceRow != i+2 || len(row.Concerns) != 1 || row.Concerns[0].Code != "duplicate_local_code" {
			t.Fatalf("row %d lost duplicate concern: %+v", i, row)
		}
	}
}
