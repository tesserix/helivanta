package catalogueimport

import (
	"errors"
	"testing"
)

func TestSourceInspectionAcceptsSupportedBoundedFilesWithoutResolvingConcerns(t *testing.T) {
	csv := []byte("Code,Label\nTEST-1,=PRIVATE-EXPRESSION\n")
	if err := InspectSource(csv, "text/csv"); err != nil {
		t.Fatal(err)
	}
	source, err := ParseCSV(csv)
	if err != nil || len(source.Rows) != 1 || len(source.Rows[0].Issues) != 1 || source.Rows[0].Issues[0].Code != "formula_cell" {
		t.Fatal("source admission resolved or lost a formula concern")
	}
	workbook := zipWorkbook(t, workbookParts())
	if err := InspectSource(workbook, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"); err != nil {
		t.Fatal(err)
	}
}

func TestSourceInspectionRejectsMismatchedUnsupportedAndMalformedFiles(t *testing.T) {
	workbook := zipWorkbook(t, workbookParts())
	for _, tc := range []struct {
		name, mime string
		data       []byte
	}{
		{name: "CSV cannot become workbook", mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data: []byte("Code\nTEST-1\n")},
		{name: "workbook cannot become CSV", mime: "text/csv", data: workbook},
		{name: "HTML unsupported", mime: "text/html", data: []byte("Code\nTEST-1\n")},
		{name: "PNG unsupported", mime: "image/png", data: []byte("Code\nTEST-1\n")},
		{name: "no implicit charset", mime: "text/csv; charset=utf-8", data: []byte("Code\nTEST-1\n")},
		{name: "empty CSV", mime: "text/csv"},
		{name: "malformed CSV", mime: "text/csv", data: []byte("Code,Label\nTEST-1,\"PRIVATE malformed")},
		{name: "macros unsupported", mime: "application/vnd.ms-excel.sheet.macroEnabled.12", data: workbook},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := InspectSource(tc.data, tc.mime); !errors.Is(err, ErrInvalidSource) {
				t.Fatalf("invalid source admitted: %v", err)
			}
		})
	}
}
