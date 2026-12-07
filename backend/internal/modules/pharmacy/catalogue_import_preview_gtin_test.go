package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	pharmacy "github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // own module public receipt under test
)

func TestCatalogueImportPreviewRetainsInvalidMappedGTINAndOriginalReplay(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	path := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	input := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"gtin"}]}`, s.progress(t)["source_version"])
	created := do(s.r, "PUT", path, "editor", input)
	require.Equal(t, 201, created.Code, created.Body.String())
	var receipt pharmacy.CatalogueImportPreview
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.Equal(t, 1, receipt.RowCount)
	require.Equal(t, 1, receipt.BlockingRowCount)
	rows := do(s.r, "GET", path+"/rows", "reader", "")
	require.Equal(t, 200, rows.Code, rows.Body.String())
	var page struct {
		Data []pharmacy.CatalogueImportPreviewRow `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rows.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.Equal(t, []pharmacy.CatalogueImportRowConcern{{Field: "gtin", Code: "invalid_gtin"}}, page.Data[0].Concerns)
	require.Contains(t, page.Data[0].Fields, pharmacy.CatalogueImportMappedCell{Field: "gtin", Kind: "text", Text: "TEST private item"})
	require.Equal(t, 2, page.Data[0].SourceRow)
	replayed := do(s.r, "PUT", path, "editor", input)
	require.Equal(t, 200, replayed.Code, replayed.Body.String())
	require.JSONEq(t, created.Body.String(), replayed.Body.String())
	require.Equal(t, 404, do(s.r, "GET", path+"/rows", "foreign", "").Code)
}
