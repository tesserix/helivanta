package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCatalogueImportPreviewRetainsCleanSourceLineageAndMappedRows(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	version := s.progress(t)["source_version"]
	id := uuid.Must(uuid.NewV7())
	path := s.path + "/previews/" + id.String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"CSV","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, version)
	created := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.Equal(t, id.String(), receipt["id"])
	require.Equal(t, version, receipt["source_version"])
	require.Equal(t, s.input.FileID, receipt["file_id"])
	require.Equal(t, "CSV", receipt["sheet_name"])
	require.Equal(t, float64(1), receipt["preview_version"])
	require.Equal(t, float64(1), receipt["row_count"])
	require.Equal(t, "staged", receipt["status"])
	reader := s.r
	recovered := do(reader, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, created.Body.String(), recovered.Body.String())
	rows := do(reader, "GET", path+"/rows", "reader", "")
	require.Equal(t, 200, rows.Code, rows.Body.String())
	var page struct {
		Rows []struct {
			SourceRow int                                    `json:"source_row"`
			LocalCode string                                 `json:"local_code"`
			Fields    map[string]struct{ Kind, Text string } `json:"fields"`
		} `json:"rows"`
		NextSourceRow *int `json:"next_source_row"`
	}
	require.NoError(t, json.Unmarshal(rows.Body.Bytes(), &page))
	require.Len(t, page.Rows, 1)
	require.Equal(t, 2, page.Rows[0].SourceRow)
	require.Equal(t, "TEST-001", page.Rows[0].LocalCode)
	require.Equal(t, "text", page.Rows[0].Fields["brand_name"].Kind)
	require.Equal(t, "TEST private item", page.Rows[0].Fields["brand_name"].Text)
	require.Nil(t, page.NextSourceRow)
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_previews").Where("id=?", id).Count(&count).Error; err != nil {
			return err
		}
		require.Equal(t, int64(1), count)
		return nil
	}))
	require.Equal(t, version, s.progress(t)["source_version"])
}
