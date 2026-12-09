package tenantdb

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testinfra"
)

func TestCheckpointContinuationRejectsDriftAndPreservesCommittedMigrations(t *testing.T) {
	app, owner, _ := testinfra.StartProductionOwnerPostgres(t)
	db, err := Open(app, owner)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	first := Migration{ID: "checkpoint_first", SQL: `CREATE TABLE checkpoint_first(id int)`}
	remaining := []Migration{{ID: "checkpoint_last", SQL: `CREATE TABLE checkpoint_last(id int)`}}
	require.NoError(t, db.Migrate(t.Context(), []Migration{first}))
	var before time.Time
	require.NoError(t, db.admin.Raw(`SELECT applied_at FROM schema_migrations WHERE id=?`, first.ID).Scan(&before).Error)
	for _, bad := range []struct {
		ids       []string
		relations int
	}{{[]string{"unknown"}, 2}, {[]string{first.ID}, 3}, {[]string{first.ID, first.ID}, 2}, {nil, 2}} {
		require.Error(t, db.MigrateFromCheckpoint(t.Context(), remaining, bad.ids, bad.relations))
		var exists bool
		require.NoError(t, db.admin.Raw(`SELECT to_regclass('public.checkpoint_last') IS NOT NULL`).Scan(&exists).Error)
		require.False(t, exists, "checkpoint drift must refuse all remaining DDL")
	}
	require.NoError(t, db.admin.Exec(`INSERT INTO checkpoint_first VALUES(1),(1)`).Error)
	require.Error(t, db.admin.Exec(`CREATE UNIQUE INDEX CONCURRENTLY checkpoint_invalid ON checkpoint_first(id)`).Error)
	require.Error(t, db.MigrateFromCheckpoint(t.Context(), remaining, []string{first.ID}, 2), "an invalid index artifact requires its own reviewed repair")
	require.NoError(t, db.admin.Exec(`DROP INDEX checkpoint_invalid`).Error)
	require.NoError(t, db.MigrateFromCheckpoint(t.Context(), remaining, []string{first.ID}, 2))
	var after time.Time
	require.NoError(t, db.admin.Raw(`SELECT applied_at FROM schema_migrations WHERE id=?`, first.ID).Scan(&after).Error)
	require.Equal(t, before, after, "committed ledger entries must remain untouched")
	var count int
	require.NoError(t, db.admin.Raw(`SELECT count(*) FROM schema_migrations`).Scan(&count).Error)
	require.Equal(t, 2, count)
	require.Error(t, db.MigrateFromCheckpoint(t.Context(), remaining, []string{first.ID}, 2), "a completed or changed checkpoint must not be adopted")
}
