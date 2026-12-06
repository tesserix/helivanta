package catalogueimport_test

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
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
