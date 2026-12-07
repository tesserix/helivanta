package pharmacy_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testutil"
	"gorm.io/gorm"
)

func TestCatalogueImportPreviewSQLRetainsScopedCompleteImmutableAdmissions(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	id := uuid.Must(uuid.NewV7())
	path := s.path + "/previews/" + id.String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, s.progress(t)["source_version"])
	original := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, original.Code, original.Body.String())
	tables := []string{"pharmacy_catalogue_import_previews", "pharmacy_catalogue_import_preview_rows"}
	for _, table := range tables {
		for _, tenant := range []string{testutil.TenantA, testutil.TenantB} {
			require.NoError(t, s.db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
				var count int64
				if err := tx.Table(table).Count(&count).Error; err != nil {
					return err
				}
				require.Zero(t, count, "Tenant identity without current outlet scope cannot disclose a preview")
				return nil
			}))
		}
		for _, statement := range []string{"UPDATE " + table + " SET snapshot=snapshot", "DELETE FROM " + table, "TRUNCATE " + table} {
			require.Error(t, catalogueTx(t, s.db, func(tx *gorm.DB) error { return tx.Exec(statement).Error }))
		}
	}
	laterRow := uuid.Must(uuid.NewV7()).String()
	err = catalogueTx(t, s.db, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO pharmacy_catalogue_import_preview_rows(id,tenant_id,outlet_id,preview_id,actor_subject,source_row,snapshot,created_at)
 SELECT ?,tenant_id,outlet_id,preview_id,actor_subject,3,jsonb_set(jsonb_set(snapshot,'{id}',to_jsonb(?::text)),'{source_row}','3'::jsonb),created_at
 FROM pharmacy_catalogue_import_preview_rows WHERE preview_id=?`, laterRow, laterRow, id).Error
	})
	require.ErrorContains(t, err, "catalogue preview rows require the original admission")
	incomplete := uuid.Must(uuid.NewV7()).String()
	err = catalogueTx(t, s.db, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO pharmacy_catalogue_import_previews(id,tenant_id,outlet_id,batch_id,file_id,source_version,source_generation,released_generation,expected_preview_version,preview_version,actor_subject,request_hash,snapshot,created_at)
 SELECT ?,tenant_id,outlet_id,batch_id,file_id,source_version,source_generation,released_generation,1,2,actor_subject,request_hash,jsonb_set(jsonb_set(snapshot,'{id}',to_jsonb(?::text)),'{preview_version}','2'::jsonb),created_at
 FROM pharmacy_catalogue_import_previews WHERE id=?`, incomplete, incomplete, id).Error
	})
	require.ErrorContains(t, err, "catalogue preview incomplete")
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		for _, table := range tables {
			var count int64
			if err := tx.Table(table).Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, int64(1), count, table)
		}
		return nil
	}))
	recovered := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, original.Body.String(), recovered.Body.String())
}
