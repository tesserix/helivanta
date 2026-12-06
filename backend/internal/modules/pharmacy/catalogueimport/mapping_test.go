package catalogueimport_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tesserix/helivanta/internal/modules/pharmacy/catalogueimport"
)

func TestMappingRetainsSourceMeaningAndReusesBindingsAcrossReorderedFiles(t *testing.T) {
	first, err := catalogueimport.ParseCSV([]byte("Code,Label,Amount\n000123,TEST capsule,12.50\n"))
	if err != nil {
		t.Fatal(err)
	}
	bindings := []catalogueimport.ColumnBinding{{Header: "Code", Field: "local_code"}, {Header: "Label", Field: "brand_name"}, {Header: "Amount", Field: "purchase_price_minor"}}
	mapped, err := catalogueimport.MapSource(first, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if mapped.SourceSHA256 != first.SHA256 || len(mapped.Rows) != 1 || mapped.Rows[0].SourceRow != 2 {
		t.Fatalf("source lineage lost: %#v", mapped)
	}
	expected := map[string]catalogueimport.Cell{"local_code": {Text: "000123", Kind: "text"}, "brand_name": {Text: "TEST capsule", Kind: "text"}, "purchase_price_minor": {Text: "12.50", Kind: "text"}}
	if !reflect.DeepEqual(mapped.Rows[0].Fields, expected) {
		t.Fatalf("mapping interpreted or dropped source text: %#v", mapped.Rows[0].Fields)
	}
	second, err := catalogueimport.ParseCSV([]byte("Amount,Code,Label\n12.50,000123,TEST capsule\n"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := catalogueimport.MapSource(second, []catalogueimport.ColumnBinding{bindings[2], bindings[0], bindings[1]})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(other.Rows[0].Fields, expected) || other.MappingSHA256 != mapped.MappingSHA256 || other.SourceSHA256 == mapped.SourceSHA256 {
		t.Fatal("reused mapping lost stable meaning or exact file identity")
	}
	if len(mapped.MappingSHA256) != 64 {
		t.Fatal("missing mapping fingerprint")
	}
	mapped.Rows[0].Fields["local_code"] = catalogueimport.Cell{Text: "changed", Kind: "text"}
	if first.Rows[0].Cells[0].Text != "000123" {
		t.Fatal("mapping mutated the source")
	}
}

func TestMappingRejectsAmbiguousBindingsWithoutPartialResults(t *testing.T) {
	source, err := catalogueimport.ParseCSV([]byte("Code,Label\nTEST-1,TEST capsule\n"))
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string][]catalogueimport.ColumnBinding{
		"missing code":        {{Header: "Label", Field: "brand_name"}},
		"missing header":      {{Header: "Other", Field: "local_code"}},
		"unknown field":       {{Header: "Code", Field: "local_code"}, {Header: "Label", Field: "tenant_id"}},
		"duplicate field":     {{Header: "Code", Field: "local_code"}, {Header: "Label", Field: "local_code"}},
		"duplicate header":    {{Header: "Code", Field: "local_code"}, {Header: "Code", Field: "brand_name"}},
		"case changed header": {{Header: "code", Field: "local_code"}},
		"empty":               {},
	}
	for name, bindings := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := catalogueimport.MapSource(source, bindings)
			if !errors.Is(err, catalogueimport.ErrInvalidSource) || !reflect.DeepEqual(result, catalogueimport.MappedSource{}) {
				t.Fatalf("invalid mapping returned data: %v", err)
			}
			if strings.Contains(err.Error(), "TEST capsule") {
				t.Fatal("mapping error disclosed cell contents")
			}
		})
	}
}

func TestMappingKeepsConcernsFromIgnoredColumnsAndBlankRowReconciliation(t *testing.T) {
	source, err := catalogueimport.ParseCSV([]byte("Code,Ignored\nTEST-1,=PRIVATE-EXPRESSION\n\nTEST-2,valid\n"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := catalogueimport.MapSource(source, []catalogueimport.ColumnBinding{{Header: "Code", Field: "local_code"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IgnoredBlankRows != 1 || len(result.Rows) != 2 || result.Rows[1].SourceRow != 4 {
		t.Fatal("source reconciliation changed")
	}
	if !reflect.DeepEqual(result.Rows[0].Issues, []catalogueimport.Issue{{Code: "formula_cell", Column: 2}}) {
		t.Fatal("ignored formula concern disappeared")
	}
	result.Rows[0].Issues[0].Code = "changed"
	if source.Rows[0].Issues[0].Code != "formula_cell" {
		t.Fatal("mapping shares mutable concerns with the original source")
	}
}
