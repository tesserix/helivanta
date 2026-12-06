package catalogueimport_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/tesserix/helivanta/internal/modules/pharmacy/catalogueimport"
)

func workbookParts() map[string]string {
	return map[string]string{
		"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/></Types>`,
		"_rels/.rels":                `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Items" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="1" uniqueCount="1"><si><t>000123</t></si></sst>`,
		"xl/worksheets/sheet1.xml":   `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Local code</t></is></c><c r="B1" t="inlineStr"><is><t>Label</t></is></c><c r="C1" t="inlineStr"><is><t>Quantity</t></is></c></row><row r="2"><c r="A2" t="s"><v>0</v></c><c r="B2" t="inlineStr"><is><r><t xml:space="preserve">TEST </t></r><r><t>capsule 5 mg</t></r></is></c><c r="C2"><v>12.50</v></c></row><row r="3"><c r="A3" t="inlineStr"><is><t>TEST-FORMULA</t></is></c><c r="B3" t="str"><f>CONCAT(&quot;TEST&quot;,&quot; expression&quot;)</f><v>PRIVATE-CACHED-VALUE</v></c><c r="C3"><v>1</v></c></row></sheetData></worksheet>`,
	}
}

func zipWorkbook(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write([]byte(parts[name])); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestXLSXRetainsTextNumericLexemesAndFormulaConcernsWithoutCachedValues(t *testing.T) {
	input := zipWorkbook(t, workbookParts())
	names, err := catalogueimport.XLSXSheetNames(input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"Items"}) {
		t.Fatalf("sheet names: %#v", names)
	}
	source, err := catalogueimport.ParseXLSX(input, "")
	if err != nil {
		t.Fatal(err)
	}
	if source.SheetName != "Items" || !reflect.DeepEqual(source.Headers, []string{"Local code", "Label", "Quantity"}) || len(source.Rows) != 2 {
		t.Fatalf("source shape: %#v", source)
	}
	expected := []catalogueimport.Cell{{Text: "000123", Kind: "text"}, {Text: "TEST capsule 5 mg", Kind: "text"}, {Text: "12.50", Kind: "number"}}
	if !reflect.DeepEqual(source.Rows[0].Cells, expected) || source.Rows[0].SourceRow != 2 {
		t.Fatalf("source meaning changed: %#v", source.Rows[0])
	}
	formula := source.Rows[1]
	if formula.SourceRow != 3 || formula.Cells[1].Kind != "formula" || formula.Cells[1].Text != `CONCAT("TEST"," expression")` || !reflect.DeepEqual(formula.Issues, []catalogueimport.Issue{{Code: "formula_cell", Column: 2}}) {
		t.Fatalf("formula concern: %#v", formula)
	}
	for _, row := range source.Rows {
		for _, cell := range row.Cells {
			if cell.Text == "PRIVATE-CACHED-VALUE" {
				t.Fatal("cached formula result became import data")
			}
		}
	}
	digest := sha256.Sum256(input)
	if source.SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatal("file digest changed")
	}
}

func TestXLSXRejectsSparseOutOfBoundsRowsBeforeWorksheetAllocation(t *testing.T) {
	parts := workbookParts()
	parts["xl/worksheets/sheet1.xml"] = strings.Replace(parts["xl/worksheets/sheet1.xml"], "</sheetData>", `<row r="1048576"><c r="A1048576" t="inlineStr"><is><t>Over bound</t></is></c></row></sheetData>`, 1)
	input := zipWorkbook(t, parts)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	source, err := catalogueimport.ParseXLSX(input, "")
	runtime.ReadMemStats(&after)
	if !errors.Is(err, catalogueimport.ErrSourceLimit) || !reflect.DeepEqual(source, catalogueimport.Source{}) {
		t.Fatalf("expected no partial data and limit error, got %v", err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 16*1024*1024 {
		t.Fatalf("rejected sparse worksheet allocated %d bytes; budget is 16 MiB", allocated)
	}
}

func TestXLSXRejectsUnsafeOrAmbiguousSourcesWithoutPartialData(t *testing.T) {
	tests := []struct {
		name   string
		change func(map[string]string)
		sheet  string
		want   error
	}{
		{name: "external relationship", change: func(p map[string]string) {
			p["xl/_rels/workbook.xml.rels"] = strings.Replace(p["xl/_rels/workbook.xml.rels"], "</Relationships>", `<Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.invalid/private" TargetMode="External"/></Relationships>`, 1)
		}, want: catalogueimport.ErrInvalidSource},
		{name: "macro", change: func(p map[string]string) { p["xl/vbaProject.bin"] = "TEST" }, want: catalogueimport.ErrInvalidSource},
		{name: "duplicate headers", change: func(p map[string]string) {
			p["xl/worksheets/sheet1.xml"] = strings.Replace(p["xl/worksheets/sheet1.xml"], "<t>Label</t>", "<t>local CODE</t>", 1)
		}, want: catalogueimport.ErrInvalidSource},
		{name: "header formula", change: func(p map[string]string) {
			p["xl/worksheets/sheet1.xml"] = strings.Replace(p["xl/worksheets/sheet1.xml"], `<c r="A1" t="inlineStr"><is><t>Local code</t></is></c>`, `<c r="A1" t="str"><f>CONCAT("Local"," code")</f><v>Local code</v></c>`, 1)
		}, want: catalogueimport.ErrInvalidSource},
		{name: "malformed worksheet", change: func(p map[string]string) {
			p["xl/worksheets/sheet1.xml"] = strings.TrimSuffix(p["xl/worksheets/sheet1.xml"], "</worksheet>")
		}, want: catalogueimport.ErrInvalidSource},
		{name: "duplicate cell reference", change: func(p map[string]string) {
			p["xl/worksheets/sheet1.xml"] = strings.Replace(p["xl/worksheets/sheet1.xml"], `r="B2"`, `r="A2"`, 1)
		}, want: catalogueimport.ErrInvalidSource},
		{name: "empty formula with cached value", change: func(p map[string]string) {
			p["xl/worksheets/sheet1.xml"] = strings.Replace(p["xl/worksheets/sheet1.xml"], `<f>CONCAT(&quot;TEST&quot;,&quot; expression&quot;)</f>`, `<f/>`, 1)
		}, want: catalogueimport.ErrInvalidSource},
		{name: "missing sheet", sheet: "Other", want: catalogueimport.ErrInvalidSource},
		{name: "path traversal", change: func(p map[string]string) { p["../private.xml"] = "TEST" }, want: catalogueimport.ErrInvalidSource},
		{name: "control text", change: func(p map[string]string) {
			p["xl/sharedStrings.xml"] = strings.Replace(p["xl/sharedStrings.xml"], "000123", "TEST_x0001_CODE", 1)
		}, want: nil},
		{name: "cell bound", change: func(p map[string]string) {
			p["xl/sharedStrings.xml"] = strings.Replace(p["xl/sharedStrings.xml"], "000123", strings.Repeat("x", 4097), 1)
		}, want: catalogueimport.ErrSourceLimit},
		{name: "column bound", change: func(p map[string]string) {
			p["xl/worksheets/sheet1.xml"] = strings.Replace(p["xl/worksheets/sheet1.xml"], "</row>", `<c r="BM1" t="inlineStr"><is><t>Over bound</t></is></c></row>`, 1)
		}, want: catalogueimport.ErrSourceLimit},
		{name: "row bound", change: func(p map[string]string) {
			p["xl/worksheets/sheet1.xml"] = strings.Replace(p["xl/worksheets/sheet1.xml"], "</sheetData>", `<row r="10002"><c r="A10002" t="inlineStr"><is><t>Over bound</t></is></c></row></sheetData>`, 1)
		}, want: catalogueimport.ErrSourceLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := workbookParts()
			if tt.change != nil {
				tt.change(parts)
			}
			source, err := catalogueimport.ParseXLSX(zipWorkbook(t, parts), tt.sheet)
			if tt.want == nil {
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(source.Rows[0].Issues, []catalogueimport.Issue{{Code: "invalid_text", Column: 1}}) {
					t.Fatalf("invalid text concern missing: %#v", source.Rows[0].Issues)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("error=%v want=%v", err, tt.want)
			}
			if !reflect.DeepEqual(source, catalogueimport.Source{}) {
				t.Fatal("invalid workbook returned partial data")
			}
		})
	}
}

func TestXLSXRequiresDeliberateSheetSelection(t *testing.T) {
	parts := workbookParts()
	parts["xl/workbook.xml"] = strings.Replace(parts["xl/workbook.xml"], "</sheets>", `<sheet name="Other" sheetId="2" r:id="rId3"/></sheets>`, 1)
	parts["xl/_rels/workbook.xml.rels"] = strings.Replace(parts["xl/_rels/workbook.xml.rels"], "</Relationships>", `<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/></Relationships>`, 1)
	parts["xl/worksheets/sheet2.xml"] = parts["xl/worksheets/sheet1.xml"]
	parts["[Content_Types].xml"] = strings.Replace(parts["[Content_Types].xml"], "</Types>", `<Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`, 1)
	input := zipWorkbook(t, parts)
	names, err := catalogueimport.XLSXSheetNames(input)
	if err != nil || !reflect.DeepEqual(names, []string{"Items", "Other"}) {
		t.Fatalf("sheet choices: %v %v", names, err)
	}
	if source, err := catalogueimport.ParseXLSX(input, ""); !errors.Is(err, catalogueimport.ErrInvalidSource) || !reflect.DeepEqual(source, catalogueimport.Source{}) {
		t.Fatalf("ambiguous sheet accepted: %v", err)
	}
	source, err := catalogueimport.ParseXLSX(input, "Other")
	if err != nil || source.SheetName != "Other" || len(source.Rows) != 2 || source.Rows[0].Cells[0].Text != "000123" {
		t.Fatalf("explicit sheet extraction: %v", err)
	}
}

func TestXLSXRejectsArchiveExpansionAndEntryLimits(t *testing.T) {
	parts := workbookParts()
	parts["xl/over-limit.xml"] = strings.Repeat("x", 32*1024*1024+1)
	for name, input := range map[string][]byte{"expansion": zipWorkbook(t, parts), "original file size": make([]byte, 5*1024*1024+1), "not an archive": []byte("TEST source is not a workbook")} {
		t.Run(name, func(t *testing.T) {
			names, err := catalogueimport.XLSXSheetNames(input)
			if err == nil || names != nil {
				t.Fatal("invalid workbook exposed sheet choices")
			}
			source, err := catalogueimport.ParseXLSX(input, "")
			if err == nil || !reflect.DeepEqual(source, catalogueimport.Source{}) {
				t.Fatal("invalid workbook returned source data")
			}
		})
	}
	parts = workbookParts()
	for index := 0; index < 129; index++ {
		parts[fmt.Sprintf("extra/%d.xml", index)] = "<x/>"
	}
	if _, err := catalogueimport.XLSXSheetNames(zipWorkbook(t, parts)); !errors.Is(err, catalogueimport.ErrSourceLimit) {
		t.Fatalf("entry limit: %v", err)
	}
}
