package catalogueimport_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/tesserix/helivanta/internal/modules/pharmacy/catalogueimport"
)

func TestCSVRetainsExactUntrustedCellsAndSourcePositions(t *testing.T) {
	input := []byte("\xef\xbb\xbf SKU ,Description,Quantity\r\nTEST-1,\"TEST item, 5 mg\",2\r\n\r\nTEST-2,\"TEST multi\nline\",3\r\n")
	parsed, err := catalogueimport.ParseCSV(input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(parsed.Headers, []string{"SKU", "Description", "Quantity"}) {
		t.Fatalf("headers: %#v", parsed.Headers)
	}
	if len(parsed.Rows) != 2 || parsed.Rows[0].SourceRow != 2 || parsed.Rows[1].SourceRow != 4 || parsed.IgnoredBlankRows != 1 {
		t.Fatalf("row lineage: %#v", parsed)
	}
	if parsed.Rows[0].Cells[1].Text != "TEST item, 5 mg" || parsed.Rows[1].Cells[1].Text != "TEST multi\nline" || parsed.Rows[0].Cells[2].Text != "2" || parsed.Rows[0].Cells[2].Kind != "text" {
		t.Fatalf("source cells changed: %#v", parsed.Rows)
	}
	digest := sha256.Sum256(input)
	if parsed.SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatal("digest must bind exact original bytes including BOM and line endings")
	}
	if len(parsed.Rows[0].Issues) != 0 || len(parsed.Rows[1].Issues) != 0 {
		t.Fatalf("unexpected row issues: %#v", parsed.Rows)
	}
}

func TestCSVRejectsAmbiguousHeadersAndInvalidEncoding(t *testing.T) {
	for name, input := range map[string][]byte{
		"duplicate normalized header": []byte(" SKU ,sku\nTEST-1,TEST-2\n"),
		"missing header":              []byte("SKU,,Name\nTEST-1,x,y\n"),
		"header after ignored rows":   []byte("\nSKU,Name\nTEST-1,TEST name\n"),
		"invalid UTF-8":               []byte{'S', 'K', 'U', '\n', 0xff, '\n'},
		"header contains control":     []byte("SKU,PRIVATE\x00HEADER\nTEST-1,TEST\n"),
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := catalogueimport.ParseCSV(input)
			if err == nil {
				t.Fatal("unsafe or ambiguous source accepted")
			}
			if parsed.SHA256 != "" || len(parsed.Rows) != 0 || len(parsed.Headers) != 0 {
				t.Fatal("invalid source returned partial private data")
			}
			if strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("source contents escaped in the error")
			}
		})
	}
}

func TestCSVEnforcesIndependentSourceBounds(t *testing.T) {
	for name, input := range map[string]string{
		"file bytes":   strings.Repeat("x", 5*1024*1024+1),
		"rows":         "SKU\n" + strings.Repeat("TEST-1\n", 10001),
		"ignored rows": "SKU\n" + strings.Repeat("\n", 10001),
		"columns":      strings.Join(headerNames(65), ",") + "\n",
		"header bytes": strings.Repeat("x", 257) + "\n",
		"cell bytes":   "SKU,Name\nTEST-1," + strings.Repeat("x", 4097) + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := catalogueimport.ParseCSV([]byte(input))
			if err == nil {
				t.Fatal("source bound was not enforced")
			}
			if parsed.SHA256 != "" || len(parsed.Rows) != 0 {
				t.Fatal("oversized source returned partial data")
			}
		})
	}
}

func TestCSVRetainsProblemRowsWithoutEvaluatingOrSilentlyDroppingCells(t *testing.T) {
	parsed, err := catalogueimport.ParseCSV([]byte("SKU,Name\nTEST-1\nTEST-2,=PRIVATE_FORMULA()\nTEST-3,PRIVATE\x00CELL\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Rows) != 3 {
		t.Fatal("every nonblank source record must remain reconcilable")
	}
	expected := []catalogueimport.Issue{{Code: "column_count", Column: 0}, {Code: "formula_cell", Column: 2}, {Code: "invalid_text", Column: 2}}
	for index, issue := range expected {
		if len(parsed.Rows[index].Issues) != 1 || parsed.Rows[index].Issues[0] != issue || parsed.Rows[index].SourceRow != index+2 {
			t.Fatalf("row %d: %#v", index, parsed.Rows[index])
		}
	}
	if parsed.Rows[1].Cells[1].Text != "=PRIVATE_FORMULA()" || parsed.Rows[2].Cells[1].Text != "PRIVATE\x00CELL" {
		t.Fatal("untrusted source text was evaluated or changed")
	}
}

func headerNames(count int) []string {
	result := make([]string, count)
	for index := range result {
		result[index] = fmt.Sprintf("Column%d", index)
	}
	return result
}

func FuzzCSVReturnsOnlyBoundedSourcesOrNoPartialData(f *testing.F) {
	f.Add([]byte("SKU,Name\nTEST-1,TEST\n"))
	f.Add([]byte("SKU\n\nTEST-1\n"))
	f.Add([]byte("SKU\n\"unterminated"))
	f.Fuzz(func(t *testing.T, input []byte) {
		parsed, err := catalogueimport.ParseCSV(input)
		if err != nil {
			if parsed.SHA256 != "" || len(parsed.Headers) != 0 || len(parsed.Rows) != 0 {
				t.Fatal("failed parse returned partial data")
			}
			return
		}
		if len(parsed.Headers) < 1 || len(parsed.Headers) > 64 || len(parsed.Rows)+parsed.IgnoredBlankRows > 10000 {
			t.Fatal("source shape exceeded bounds")
		}
		digest := sha256.Sum256(input)
		if parsed.SHA256 != hex.EncodeToString(digest[:]) {
			t.Fatal("source digest changed")
		}
		for _, row := range parsed.Rows {
			if len(row.Cells) > 64 {
				t.Fatal("column bound exceeded")
			}
			for _, cell := range row.Cells {
				if len(cell.Text) > 4096 {
					t.Fatal("cell bound exceeded")
				}
			}
		}
	})
}

func TestCSVAcceptsSupportedBoundariesWithoutTruncatingData(t *testing.T) {
	for name, input := range map[string]string{
		"ten thousand rows":    "SKU\n" + strings.Repeat("TEST-1\n", 10000),
		"sixty four columns":   strings.Join(headerNames(64), ",") + "\n",
		"header byte boundary": strings.Repeat("x", 256) + "\n",
		"cell byte boundary":   "SKU,Name\nTEST-1," + strings.Repeat("x", 4096) + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := catalogueimport.ParseCSV([]byte(input))
			if err != nil {
				t.Fatal(err)
			}
			if name == "ten thousand rows" && len(parsed.Rows) != 10000 {
				t.Fatal("source rows were truncated")
			}
			if name == "cell byte boundary" && len(parsed.Rows[0].Cells[1].Text) != 4096 {
				t.Fatal("source cell was truncated")
			}
		})
	}
}

func TestCSVRetainsEscapedQuoteAndEmbeddedCRLFAtCellBoundary(t *testing.T) {
	for _, value := range []string{strings.Repeat("\"", 4096), strings.Repeat("\n", 4096)} {
		encoded := strings.ReplaceAll(strings.ReplaceAll(value, "\"", "\"\""), "\n", "\r\n")
		parsed, err := catalogueimport.ParseCSV([]byte("Name\r\n\"" + encoded + "\"\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(parsed.Rows) != 1 || parsed.Rows[0].Cells[0].Text != value {
			t.Fatal("quoted source text was lost or truncated")
		}
	}
}

func BenchmarkCSVRejectsWideRecord(b *testing.B) {
	input := []byte(strings.Repeat(",", 5*1024*1024-1) + "\n")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := catalogueimport.ParseCSV(input); err == nil {
			b.Fatal("wide record accepted")
		}
	}
}

func TestCSVRejectsDelimiterStormBeforeAllocatingFieldTables(t *testing.T) {
	input := []byte(strings.Repeat(",", 5*1024*1024-1) + "\n")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := catalogueimport.ParseCSV(input)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, catalogueimport.ErrSourceLimit) {
		t.Fatal("delimiter storm did not return a source limit")
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 16*1024*1024 {
		t.Fatalf("rejected source allocated %d bytes; budget is 16 MiB", allocated)
	}
}
