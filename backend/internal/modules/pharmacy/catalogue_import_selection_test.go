package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // own owner wire contract under test
	"github.com/tesserix/helivanta/internal/testutil"
	"gorm.io/gorm"
)

func TestCatalogueImportSelectionEmptyHeadIsPrivateAndAudited(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	preview := uuid.Must(uuid.NewV7())
	path := s.path + "/previews/" + preview.String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`, s.progress(t)["source_version"])
	created := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	rows := do(s.r, "GET", path+"/rows", "editor", "")
	require.Equal(t, 200, rows.Code, rows.Body.String())
	var page struct {
		Data []pharmacy.CatalogueImportPreviewRow `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rows.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	row := page.Data[0].ID
	root := path + "/rows/" + row.String() + "/selections"
	head := do(s.r, "GET", root+"/latest", "editor", "")
	require.Equal(t, 200, head.Code, head.Body.String())
	require.JSONEq(t, fmt.Sprintf(`{"tenant_id":%q,"outlet_id":%q,"batch_id":%q,"preview_id":%q,"row_id":%q,"selection":null}`, testutil.TenantA, pharmaOutlet, s.input.BatchID, preview, row), head.Body.String())
	for token, want := range map[string]int{"reader": 404, "sibling": 404, "foreign": 404, "denied": 403, "unknown": 401} {
		got := do(s.r, "GET", root+"/latest", token, "")
		require.Equal(t, want, got.Code, got.Body.String())
		require.NotContains(t, got.Body.String(), row.String())
	}
	missing := do(s.r, "GET", root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", "")
	require.Equal(t, 404, missing.Code, missing.Body.String())
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("audit_events").Where("tenant_id=? AND actor_subject=? AND action=? AND resource_id=?", testutil.TenantA, "user-editor", "catalogue_import_selection_read", row).Count(&count).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, count, "Empty selection reads retain attributable evidence")
		return nil
	}))
}
