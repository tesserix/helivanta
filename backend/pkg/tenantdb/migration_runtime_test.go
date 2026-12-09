package tenantdb

import (
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testinfra"
)

func TestMigrationConfigsBoundPoolsAndRefuseWrongAuthority(t *testing.T) {
	app, owner, system := testinfra.StartProductionOwnerPostgres(t)
	appConfig, err := pgx.ParseConfig(app)
	require.NoError(t, err)
	ownerConfig, err := pgx.ParseConfig(owner)
	require.NoError(t, err)
	db, err := OpenMigrationConfigs(t.Context(), appConfig, ownerConfig)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	appPool, err := db.app.DB()
	require.NoError(t, err)
	ownerPool, err := db.admin.DB()
	require.NoError(t, err)
	require.Equal(t, 1, appPool.Stats().MaxOpenConnections)
	require.Equal(t, 2, ownerPool.Stats().MaxOpenConnections)
	require.Nil(t, db.system, "migration must not acquire cross-tenant worker credentials")
	count, err := db.MigrationRelationCount(t.Context())
	require.NoError(t, err)
	require.Zero(t, count)
	for _, bad := range []struct{ app, owner string }{{owner, owner}, {app, app}, {system, owner}, {app, system}} {
		a, err := pgx.ParseConfig(bad.app)
		require.NoError(t, err)
		o, err := pgx.ParseConfig(bad.owner)
		require.NoError(t, err)
		_, err = OpenMigrationConfigs(t.Context(), a, o)
		require.Error(t, err)
		require.NotContains(t, err.Error(), bad.owner)
	}
	_, err = OpenMigrationConfigs(t.Context(), nil, ownerConfig)
	require.Error(t, err)
}
