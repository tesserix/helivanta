package awsschema

import (
	"context"
	"crypto/rand"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/awsdevdb"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestRetainedPostgres17CheckpointCompletesCanonicalSchemaWithoutReset(t *testing.T) {
	container, err := postgres.Run(t.Context(), "postgres:17.9-alpine", postgres.WithDatabase("postgres"), postgres.WithUsername("bootstrap"), postgres.WithPassword(rand.Text()), postgres.BasicWaitStrategies())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, container.Terminate(context.Background())) })
	dsn, err := container.ConnectionString(t.Context(), "sslmode=disable")
	require.NoError(t, err)
	admin, err := pgx.Connect(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close(context.Background())) })
	ownerPassword, appPassword := rand.Text()+rand.Text(), rand.Text()+rand.Text()
	passwords, err := awsdevdb.NewPasswords(ownerPassword, appPassword, rand.Text()+rand.Text())
	require.NoError(t, err)
	require.NoError(t, awsdevdb.Initialize(t.Context(), admin, passwords))
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	u.Path = "/" + awsdevdb.Database
	u.User = url.UserPassword("helivanta", ownerPassword)
	owner, err := pgx.ParseConfig(u.String())
	require.NoError(t, err)
	u.User = url.UserPassword("hms_app", appPassword)
	app, err := pgx.ParseConfig(u.String())
	require.NoError(t, err)
	db, err := tenantdb.OpenMigrationConfigs(t.Context(), app, owner)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	migrations, _, manifest, err := canonical()
	require.NoError(t, err)
	require.NoError(t, db.Migrate(t.Context(), migrations[:retainedMigrations]))
	count, err := db.MigrationRelationCount(t.Context())
	require.NoError(t, err)
	require.Equal(t, retainedRelations, count, "the local prefix must reproduce the captured AWS catalog")
	_, err = ApplyInitial(t.Context(), db, manifest.SHA256)
	require.ErrorContains(t, err, "empty database")
	readApp, readOwner := app.Copy(), owner.Copy()
	readApp.RuntimeParams["default_transaction_read_only"] = "on"
	readOwner.RuntimeParams["default_transaction_read_only"] = "on"
	readOnly, err := tenantdb.OpenMigrationConfigs(t.Context(), readApp, readOwner)
	require.NoError(t, err)
	_, err = ResumeAfterTimeout(t.Context(), readOnly, manifest.SHA256, retainedLedgerSHA256)
	require.Error(t, err, "server-enforced read-only sessions must refuse continuation DDL")
	count, err = readOnly.MigrationRelationCount(t.Context())
	require.NoError(t, err)
	require.Equal(t, retainedRelations, count)
	require.NoError(t, readOnly.Close())
	result, err := ResumeAfterTimeout(t.Context(), db, manifest.SHA256, retainedLedgerSHA256)
	require.NoError(t, err)
	require.True(t, result.Applied)
	require.True(t, result.RLSVerified)
	require.True(t, result.DirectedProvenanceVerified)
	require.Greater(t, result.UserRelations, retainedRelations)
	_, err = ResumeAfterTimeout(t.Context(), db, manifest.SHA256, retainedLedgerSHA256)
	require.Error(t, err, "continuation is restricted to the exact retained checkpoint")
}
