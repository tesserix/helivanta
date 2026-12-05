package tenantdb_test

import (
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
