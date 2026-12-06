package pharmacy_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCatalogueImportSourceColumnsDescribeOnlyTheReleasedSourceVersion(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	version := s.progress(t)["source_version"]
	path := fmt.Sprintf("%s/source/columns?source_version=%.0f&sheet_name=", s.path, version)
	response := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, response.Code, response.Body.String())
	var result map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	digest := sha256.Sum256(catalogueSourceCSV)
	require.Equal(t, map[string]any{
		"batch_id":       s.input.BatchID,
		"outlet_id":      s.input.OutletID,
		"file_id":        s.input.FileID,
		"source_version": version,
		"source_sha256":  hex.EncodeToString(digest[:]),
		"parser_version": "catalogue-source-v1",
		"sheet_name":     "",
		"columns": []any{
			map[string]any{"position": float64(1), "header": "Code"},
			map[string]any{"position": float64(2), "header": "Label"},
		},
	}, result)
	require.NotContains(t, response.Body.String(), "TEST private item")
	require.NotContains(t, response.Body.String(), "storage.googleapis.com")
	require.Equal(t, version, s.progress(t)["source_version"])
}
