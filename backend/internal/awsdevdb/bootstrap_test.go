package awsdevdb

import (
	"context"
	"crypto/rand"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/awsschema"
	"github.com/tesserix/helivanta/internal/release"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestFreshBootstrapPreservesForeignDataAndSeparatesAuthority(t *testing.T) {
	container, err := postgres.Run(t.Context(), "postgres:17.9-alpine", postgres.WithDatabase("postgres"), postgres.WithUsername("bootstrap"), postgres.WithPassword(rand.Text()), postgres.BasicWaitStrategies())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, container.Terminate(context.Background())) })
	dsn, err := container.ConnectionString(t.Context(), "sslmode=disable")
	require.NoError(t, err)
	admin, err := pgx.Connect(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close(context.Background())) })
	_, err = admin.Exec(t.Context(), `CREATE ROLE foreign_product LOGIN PASSWORD 'synthetic-foreign'; CREATE TABLE foreign_owned(id int); INSERT INTO foreign_owned VALUES(73)`)
	require.NoError(t, err)
	passwords, err := NewPasswords(rand.Text()+rand.Text(), rand.Text()+rand.Text(), rand.Text()+rand.Text())
	require.NoError(t, err)
	plan, err := Inspect(t.Context(), admin)
	require.NoError(t, err)
	require.True(t, plan.Fresh)
	_, err = admin.Exec(t.Context(), `CREATE DATABASE foreign_development OWNER foreign_product`)
	require.NoError(t, err)
	require.Error(t, Initialize(t.Context(), admin, passwords), "new product logins must not be created while another product allows PUBLIC CONNECT")
	_, err = admin.Exec(t.Context(), `REVOKE ALL ON DATABASE foreign_development FROM PUBLIC`)
	require.NoError(t, err)
	_, err = admin.Exec(t.Context(), `CREATE ROLE helivanta_system NOLOGIN`)
	require.NoError(t, err)
	require.Error(t, Initialize(t.Context(), admin, passwords), "reserved-role collisions must stop before other roles are created")
	var untouched int
	require.NoError(t, admin.QueryRow(t.Context(), `SELECT count(*) FROM pg_roles WHERE rolname='hms_app'`).Scan(&untouched))
	require.Zero(t, untouched)
	_, err = admin.Exec(t.Context(), `DROP ROLE helivanta_system`)
	require.NoError(t, err)
	other, err := pgx.Connect(t.Context(), dsn)
	require.NoError(t, err)
	_, err = other.Exec(t.Context(), `SELECT pg_advisory_lock(1212501065,1)`)
	require.NoError(t, err)
	require.Error(t, Initialize(t.Context(), admin, passwords), "concurrent initialization must not run")
	require.NoError(t, other.Close(t.Context()))
	require.NoError(t, ProbeRoles(t.Context(), admin))
	plan, err = Inspect(t.Context(), admin)
	require.NoError(t, err)
	require.True(t, plan.Fresh, "role capability probing must leave no persistent roles")
	require.NoError(t, Initialize(t.Context(), admin, passwords))
	var databaseLimit int
	require.NoError(t, admin.QueryRow(t.Context(), `SELECT datconnlimit FROM pg_database WHERE datname=$1`, Database).Scan(&databaseLimit))
	require.Equal(t, 8, databaseLimit, "the database must enforce the full shared-development connection budget")
	var preserved int
	require.NoError(t, admin.QueryRow(t.Context(), `SELECT id FROM foreign_owned`).Scan(&preserved))
	require.Equal(t, 73, preserved)
	var connected bool
	require.NoError(t, admin.QueryRow(t.Context(), `SELECT has_database_privilege('foreign_product',$1,'CONNECT')`, Database).Scan(&connected))
	require.False(t, connected)
	connect := func(role, password string) (*pgx.Conn, error) {
		cfg := admin.Config().Copy()
		cfg.Database, cfg.User, cfg.Password = Database, role, password
		return pgx.ConnectConfig(t.Context(), cfg)
	}
	foreign, err := connect("foreign_product", "synthetic-foreign")
	if foreign != nil {
		require.NoError(t, foreign.Close(t.Context()))
	}
	require.Error(t, err, "a foreign role must be denied at the actual connection boundary")
	owner, err := connect("helivanta", passwords.owner)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close(context.Background())) })
	wrong, err := connect("helivanta", strings.Repeat("synthetic-wrong", 4))
	if wrong != nil {
		require.NoError(t, wrong.Close(t.Context()))
	}
	require.Error(t, err, "the SCRAM verifier must enforce the actual generated password")
	publisher, err := connect("helivanta_outbox_dispatcher", passwords.outbox)
	require.NoError(t, err)
	require.NoError(t, publisher.Close(t.Context()))
	_, err = owner.Exec(t.Context(), `CREATE TABLE probe(tenant_id text NOT NULL); ALTER TABLE probe ENABLE ROW LEVEL SECURITY; ALTER TABLE probe FORCE ROW LEVEL SECURITY; CREATE POLICY scoped ON probe USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true))`)
	require.NoError(t, err)
	app, err := connect("hms_app", passwords.app)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, app.Close(context.Background())) })
	foreignConfig := app.Config().Copy()
	foreignConfig.Database = "foreign_development"
	foreignTarget, err := pgx.ConnectConfig(t.Context(), foreignConfig)
	if foreignTarget != nil {
		require.NoError(t, foreignTarget.Close(t.Context()))
	}
	require.Error(t, err, "the new app credential must not connect to another product's database")
	_, err = app.Exec(t.Context(), `SET app.tenant_id='synthetic-a'; INSERT INTO probe VALUES('synthetic-a')`)
	require.NoError(t, err)
	_, err = app.Exec(t.Context(), `SET app.tenant_id='synthetic-b'; INSERT INTO probe VALUES('synthetic-b')`)
	require.NoError(t, err)
	var count int
	require.NoError(t, app.QueryRow(t.Context(), `SELECT count(*) FROM probe`).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, owner.QueryRow(t.Context(), `SELECT count(*) FROM probe`).Scan(&count))
	require.Zero(t, count, "FORCE RLS must bind the real production-named owner")
	_, err = app.Exec(t.Context(), `CREATE TABLE forbidden(id int)`)
	require.Error(t, err)
	for _, role := range []string{"helivanta_system", "helivanta_document_worker", "helivanta_privacy_worker"} {
		var login bool
		require.NoError(t, admin.QueryRow(t.Context(), `SELECT rolcanlogin FROM pg_roles WHERE rolname=$1`, role).Scan(&login))
		require.False(t, login, "undeployed worker identities must have no login")
	}
	var loginBudget int
	require.NoError(t, admin.QueryRow(t.Context(), `SELECT sum(rolconnlimit) FROM pg_roles WHERE rolname=ANY($1) AND rolcanlogin`, RoleNames()).Scan(&loginBudget))
	require.Equal(t, 5, loginBudget)
	var inherited bool
	require.NoError(t, admin.QueryRow(t.Context(), `SELECT pg_has_role('hms_app','helivanta','MEMBER')`).Scan(&inherited))
	require.False(t, inherited)
	require.NoError(t, admin.QueryRow(t.Context(), `SELECT count(*) FROM pg_auth_members m JOIN pg_roles r ON r.oid=m.roleid WHERE r.rolname='helivanta'`).Scan(&untouched))
	require.Zero(t, untouched, "temporary migration-owner membership must be removed")
	_, err = owner.Exec(t.Context(), `DROP TABLE probe`)
	require.NoError(t, err, "remove only the synthetic isolation fixture before linting canonical module schemas")
	urlDSN, err := url.Parse(dsn)
	require.NoError(t, err)
	urlDSN.Path = "/" + Database
	urlDSN.User = url.UserPassword("helivanta", passwords.owner)
	ownerDSN := urlDSN.String()
	urlDSN.User = url.UserPassword("hms_app", passwords.app)
	appConfig, err := pgx.ParseConfig(urlDSN.String())
	require.NoError(t, err)
	ownerConfig, err := pgx.ParseConfig(ownerDSN)
	require.NoError(t, err)
	require.NoError(t, app.Close(t.Context()))
	require.NoError(t, owner.Close(t.Context()))
	_, err = admin.Exec(t.Context(), `GRANT helivanta_system TO hms_app`)
	require.NoError(t, err)
	unsafe, err := tenantdb.OpenMigrationConfigs(t.Context(), appConfig, ownerConfig)
	if unsafe != nil {
		require.NoError(t, unsafe.Close())
	}
	require.Error(t, err, "inherited cross-tenant authority must not enter migration app connections")
	_, err = admin.Exec(t.Context(), `REVOKE helivanta_system FROM hms_app`)
	require.NoError(t, err)
	manifest, err := awsschema.Describe()
	require.NoError(t, err)
	readApp, readOwner := appConfig.Copy(), ownerConfig.Copy()
	readApp.RuntimeParams["default_transaction_read_only"] = "on"
	readOwner.RuntimeParams["default_transaction_read_only"] = "on"
	readOnly, err := tenantdb.OpenMigrationConfigs(t.Context(), readApp, readOwner)
	require.NoError(t, err)
	_, err = awsschema.ApplyInitial(t.Context(), readOnly, manifest.SHA256)
	require.Error(t, err, "the plan's server-enforced read-only sessions must refuse DDL")
	count, err = readOnly.MigrationRelationCount(t.Context())
	require.NoError(t, err)
	require.Zero(t, count)
	require.NoError(t, readOnly.Close())
	store, err := tenantdb.OpenMigrationConfigs(t.Context(), appConfig, ownerConfig)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	result, err := awsschema.ApplyInitial(t.Context(), store, manifest.SHA256)
	require.NoError(t, err, "the reviewed canonical order must apply as the production-named owner on PostgreSQL17.9")
	require.True(t, result.Applied)
	require.True(t, result.RLSVerified)
	require.True(t, result.DirectedProvenanceVerified)
	require.Positive(t, result.UserRelations)
	_, err = awsschema.ApplyInitial(t.Context(), store, manifest.SHA256)
	require.Error(t, err, "a repeated initial schema must not adopt an existing database")
	require.NoError(t, store.Migrate(t.Context(), release.DatabaseMigrations()), "the separate product release metadata schema must work on the initialized PostgreSQL17.9 target")
	policy, version, err := store.ReadReleasePolicy(t.Context(), "development")
	require.NoError(t, err)
	require.EqualValues(t, 1, version)
	require.JSONEq(t, `{"values":{}}`, string(policy))
	bad, err := store.LintRLS(t.Context())
	require.NoError(t, err)
	require.Empty(t, bad)
	authorityPlan, err := awsschema.DescribeDatabaseAuthorization()
	require.NoError(t, err)
	authorityState, err := awsschema.InspectDatabaseAuthorization(t.Context(), store)
	require.NoError(t, err)
	require.False(t, authorityState.Installed)
	require.Equal(t, 409, authorityState.LedgerEntries)
	_, err = awsschema.ApplyDatabaseAuthorization(t.Context(), store, "incorrect-approval")
	require.Error(t, err)
	authorityResult, err := awsschema.ApplyDatabaseAuthorization(t.Context(), store, authorityPlan.SchemaSHA256)
	require.NoError(t, err)
	require.True(t, authorityResult.Applied)
	require.Equal(t, 543, authorityResult.UserRelations)
	authorityState, err = awsschema.InspectDatabaseAuthorization(t.Context(), store)
	require.NoError(t, err)
	require.True(t, authorityState.Installed)
	require.True(t, authorityState.PolicyPresent)
	require.True(t, authorityState.IndexReady)
	require.True(t, authorityState.ForcedRLS)
	require.Equal(t, 410, authorityState.LedgerEntries)
	_, err = awsschema.ApplyDatabaseAuthorization(t.Context(), store, authorityPlan.SchemaSHA256)
	require.Error(t, err, "completed authorization migration must not be replayed")

	plan, err = Inspect(t.Context(), admin)
	require.NoError(t, err)
	require.False(t, plan.Fresh)
	require.Error(t, Initialize(t.Context(), admin, passwords), "a repeated initializer must never adopt/reset existing data or credentials")
}
