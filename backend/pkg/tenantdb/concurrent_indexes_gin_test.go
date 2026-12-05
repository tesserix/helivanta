package tenantdb_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestConcurrentTrigramIndexUsesRequestedMethodAndOperatorClass(t *testing.T) {
	db := openMigrated(t)
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{
		ID: "test_trigram_extension", SQL: `CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
	}}))
	migration := tenantdb.Migration{ID: "test_widgets_trigram", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{
		Name: "widgets_name_trigram", Table: "widgets", Method: "gin",
		Columns: []tenantdb.IndexColumn{{Name: "name", OperatorClass: "gin_trgm_ops"}},
	}}}
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{migration}))
	var method, operator string
	var valid, applied bool
	require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT am.amname,o.opcname,i.indisvalid AND i.indisready
 FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid JOIN pg_am am ON am.oid=c.relam
 JOIN pg_opclass o ON o.oid=i.indclass[0]
 WHERE i.indexrelid=to_regclass('public.widgets_name_trigram')`).Row().Scan(&method, &operator, &valid); err != nil {
			return err
		}
		return tx.Raw(`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE id=?)`, migration.ID).Scan(&applied).Error
	}))
	require.Equal(t, "gin", method, "the migration must not silently substitute a B-tree for a requested GIN index")
	require.Equal(t, "gin_trgm_ops", operator)
	require.True(t, valid)
	require.True(t, applied)
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{migration}))
}

func TestConcurrentTrigramIndexAdoptsMatchingArtifactBeforeMarker(t *testing.T) {
	db := openMigrated(t)
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_gin_resume_setup", SQL: `CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public; CREATE INDEX widgets_gin_resume ON public.widgets USING gin(name public.gin_trgm_ops)`}}))
	migration := tenantdb.Migration{ID: "test_gin_resume", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "widgets_gin_resume", Table: "widgets", Method: "gin", Columns: []tenantdb.IndexColumn{{Name: "name", OperatorClass: "gin_trgm_ops"}}}}}
	var before, after string
	read := func(out *string) error {
		return db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
			return tx.Raw(`SELECT oid::text FROM pg_class WHERE oid=to_regclass('public.widgets_gin_resume')`).Scan(out).Error
		})
	}
	require.NoError(t, read(&before))
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{migration}))
	require.NoError(t, read(&after))
	require.Equal(t, before, after, "resume adopts an already valid matching GIN index without replacing it")
}

func TestConcurrentTrigramIndexRejectsConflictsWithoutChangingThem(t *testing.T) {
	for _, tc := range []struct{ name, sql string }{
		{"method", `CREATE INDEX widgets_gin_conflict ON widgets(name)`},
		{"expression", `CREATE INDEX widgets_gin_conflict ON widgets USING gin(lower(name) public.gin_trgm_ops)`},
		{"predicate", `CREATE INDEX widgets_gin_conflict ON widgets USING gin(name public.gin_trgm_ops) WHERE name<>'TEST'`},
		{"table", `CREATE INDEX widgets_gin_conflict ON schema_migrations USING gin(id public.gin_trgm_ops)`},
		{"namespace", `CREATE INDEX widgets_gin_conflict ON widgets USING gin(name shadow.gin_trgm_ops)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openMigrated(t)
			setup := `CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public; CREATE SCHEMA shadow; `
			if tc.name == "namespace" {
				setup = `CREATE SCHEMA shadow; CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA shadow; `
			}
			require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_gin_conflict_setup", SQL: setup + tc.sql}}))
			snapshot := func() string {
				var value string
				require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
					return tx.Raw(`SELECT oid::text||':'||pg_get_indexdef(oid) FROM pg_class WHERE oid=to_regclass('public.widgets_gin_conflict')`).Scan(&value).Error
				}))
				return value
			}
			before := snapshot()
			migration := tenantdb.Migration{ID: "test_gin_conflict", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "widgets_gin_conflict", Table: "widgets", Method: "gin", Columns: []tenantdb.IndexColumn{{Name: "name", OperatorClass: "gin_trgm_ops"}}}}}
			require.ErrorIs(t, db.Migrate(t.Context(), []tenantdb.Migration{migration}), tenantdb.ErrMigrationIndexConflict)
			require.Equal(t, before, snapshot())
			var applied bool
			require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
				return tx.Raw(`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE id=?)`, migration.ID).Scan(&applied).Error
			}))
			require.False(t, applied)
		})
	}
}

func TestConcurrentTrigramIndexRejectsUnsupportedMetadataBeforeAnyBatchEffects(t *testing.T) {
	db := openMigrated(t)
	for n, index := range []tenantdb.ConcurrentIndex{
		{Name: "widgets_invalid_method", Table: "widgets", Method: "hash", Columns: []tenantdb.IndexColumn{{Name: "name"}}},
		{Name: "widgets_missing_opclass", Table: "widgets", Method: "gin", Columns: []tenantdb.IndexColumn{{Name: "name"}}},
		{Name: "widgets_invalid_order", Table: "widgets", Method: "gin", Columns: []tenantdb.IndexColumn{{Name: "name", Descending: true, OperatorClass: "gin_trgm_ops"}}},
		{Name: "widgets_invalid_opclass", Table: "widgets", Method: "gin", Columns: []tenantdb.IndexColumn{{Name: "name", OperatorClass: "array_ops"}}},
		{Name: "widgets_wrong_method", Table: "widgets", Method: "btree", Columns: []tenantdb.IndexColumn{{Name: "name", OperatorClass: "gin_trgm_ops"}}},
		{Name: "widgets_qualified_opclass", Table: "widgets", Method: "gin", Columns: []tenantdb.IndexColumn{{Name: "name", OperatorClass: "public.gin_trgm_ops"}}},
	} {
		require.ErrorIs(t, db.Migrate(t.Context(), []tenantdb.Migration{
			{ID: "test_gin_invalid_sentinel", SQL: `CREATE TABLE gin_invalid_sentinel(id integer)`},
			{ID: fmt.Sprintf("test_gin_invalid_%d", n), ConcurrentIndexes: []tenantdb.ConcurrentIndex{index}},
		}), tenantdb.ErrInvalidMigration)
	}
	var touched bool
	require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT to_regclass('public.gin_invalid_sentinel') IS NOT NULL`).Scan(&touched).Error
	}))
	require.False(t, touched)
}
