package pharmacy_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCatalogueImportValidationSQLRequiresTheExactCompleteSourceWindow(t *testing.T) {
	s, path := catalogueProcessingFixture(t, catalogueMatchedCSV(101))
	oldValidation := path[len(path)-36:]
	oldChunk := uuid.Must(uuid.NewV7()).String()
	first := do(s.r, "PUT", path+"/chunks/"+oldChunk, "editor", `{"expected_offset":0}`)
	require.Equal(t, 201, first.Code, first.Body.String())
	preview := path[:strings.LastIndex(path, "/validations/")]
	nextValidation := uuid.Must(uuid.NewV7()).String()
	manifest := do(s.r, "PUT", preview+"/validations/"+nextValidation, "editor", `{"preview_version":1,"expected_version":1}`)
	require.Equal(t, 201, manifest.Code, manifest.Body.String())
	clone := func(tx *gorm.DB, mode string) error {
		if mode != "missing source admission" {
			if err := tx.Exec(`SELECT set_config('app.pharmacy_catalogue_source_snapshot',(snapshot->'source_snapshot')::text,true) FROM pharmacy_catalogue_import_validation_chunks WHERE id=?`, oldChunk).Error; err != nil {
				return err
			}
			if mode == "mismatched source admission" {
				if err := tx.Exec(`SELECT set_config('app.pharmacy_catalogue_source_snapshot',(current_setting('app.pharmacy_catalogue_source_snapshot')::jsonb||jsonb_build_object('sha256',repeat('0',64)))::text,true)`).Error; err != nil {
					return err
				}
			}
		}
		chunk := uuid.Must(uuid.NewV7()).String()
		var at time.Time
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
			return err
		}
		patch := `{}`
		matched, held := 100, 0
		if mode == "fabricated counts" {
			matched, held = 99, 1
			patch = `{"matched_row_count":99,"review_row_count":1}`
		}
		err := tx.Exec(`INSERT INTO pharmacy_catalogue_import_validation_chunks
   (id,tenant_id,outlet_id,validation_id,preview_id,actor_subject,start_offset,row_count,matched_row_count,review_row_count,rejected_row_count,request_hash,proposal_sha256,snapshot,created_at)
   SELECT ?::uuid,tenant_id,outlet_id,?::uuid,preview_id,actor_subject,start_offset,row_count,?,?,rejected_row_count,request_hash,proposal_sha256,
   snapshot||jsonb_build_object('id',?::text,'validation_id',?::text,'created_at',?::text)||?::jsonb,?::timestamptz
   FROM pharmacy_catalogue_import_validation_chunks WHERE id=?`, chunk, nextValidation, matched, held, chunk, nextValidation, at.UTC().Format(time.RFC3339Nano), patch, at, oldChunk).Error
		if err != nil {
			return err
		}
		if mode == "no outcomes" {
			return nil
		}
		ordinal := "ordinal"
		limit := 100
		if mode == "missing outcome" {
			limit = 99
		}
		if mode == "wrong source window" {
			ordinal = "(ordinal+1)%100"
		}
		// These two fixed expressions are test-owned; no request data enters SQL syntax.
		return tx.Exec(`INSERT INTO pharmacy_catalogue_import_validation_rows
   (id,tenant_id,outlet_id,validation_id,chunk_id,preview_id,actor_subject,ordinal,snapshot,created_at)
   SELECT id,tenant_id,outlet_id,?::uuid,?::uuid,preview_id,actor_subject,`+ordinal+`,snapshot,?::timestamptz
   FROM pharmacy_catalogue_import_validation_rows WHERE validation_id=? AND ordinal<?`, nextValidation, chunk, at, oldValidation, limit).Error
	}
	rollback := errors.New("TEST roll back valid complete-chunk control")
	control := catalogueTx(t, s.db, func(tx *gorm.DB) error {
		if err := clone(tx, "complete"); err != nil {
			return err
		}
		if err := tx.Exec("SET CONSTRAINTS ALL IMMEDIATE").Error; err != nil {
			return err
		}
		return rollback
	})
	require.ErrorIs(t, control, rollback, "Positive control must execute the actual deferred completion check")
	for _, mode := range []string{"no outcomes", "missing outcome", "wrong source window", "fabricated counts", "missing source admission", "mismatched source admission"} {
		t.Run(mode, func(t *testing.T) {
			err := catalogueTx(t, s.db, func(tx *gorm.DB) error {
				if err := clone(tx, mode); err != nil {
					return err
				}
				if err := tx.Exec("SET CONSTRAINTS ALL IMMEDIATE").Error; err != nil {
					return err
				}
				return rollback
			})
			require.Error(t, err)
			require.NotErrorIs(t, err, rollback, "The database must refuse admission/completion before the controlled rollback")
		})
	}
	for _, table := range []string{"pharmacy_catalogue_import_validation_chunks", "pharmacy_catalogue_import_validation_rows"} {
		require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
			var count int64
			if err := tx.Table(table).Where("validation_id=?", nextValidation).Count(&count).Error; err != nil {
				return err
			}
			require.Zero(t, count, "Failed commands must not manufacture progress")
			return nil
		}))
		for _, verb := range []string{"UPDATE " + table + " SET snapshot=snapshot", "DELETE FROM " + table, "TRUNCATE " + table} {
			require.Error(t, catalogueTx(t, s.db, func(tx *gorm.DB) error { return tx.Exec(verb).Error }))
		}
	}
}
