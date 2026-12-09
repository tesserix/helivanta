package tenantdb_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestOutboxRuntimeHasOnePoolAndOnlyPublicationAuthority(t *testing.T) {
	app, owner, system := testutil.StartPostgres(t)
	db, err := tenantdb.Open(app, owner)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.Migrate(t.Context(), append(tenantdb.Migrations(), events.Migrations()...)))
	_, err = tenantdb.OpenOutboxDispatcher(t.Context(), system)
	require.Error(t, err, "the legacy system role has deletion/ledger access and must not run the publisher")
	require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
		return tx.Exec(`REVOKE DELETE ON outbox_events FROM helivanta_system;
		 REVOKE ALL ON processed_events FROM helivanta_system`).Error
	}))

	for range 2 {
		tenant := uuid.NewString()
		require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
			return events.Enqueue(tx, "helivanta.out.iam.synthetic.v1", events.Event{
				ID: uuid.NewString(), TenantID: tenant, Type: "Synthetic", Version: 1, Data: json.RawMessage(`{}`),
			})
		}))
	}
	runtime, err := tenantdb.OpenOutboxDispatcher(t.Context(), system)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, runtime.Close()) })
	require.NoError(t, runtime.WithAllTenants(t.Context(), func(tx *gorm.DB) error {
		var count int64
		require.NoError(t, tx.Raw(`SELECT count(*) FROM outbox_events`).Scan(&count).Error)
		require.EqualValues(t, 2, count, "the dispatcher must see both tenants without an HTTP tenant scope")
		return tx.Exec(`UPDATE outbox_events SET publish_attempt_at=now()`).Error
	}))
	for _, query := range []string{
		`DELETE FROM outbox_events`,
		`SELECT * FROM processed_events`,
		`CREATE TABLE must_not_exist(id int)`,
	} {
		require.Error(t, runtime.WithAllTenants(t.Context(), func(tx *gorm.DB) error { return tx.Exec(query).Error }))
	}
	_, hasSchema := any(runtime).(interface {
		WithAdmin(context.Context, func(*gorm.DB) error) error
	})
	require.False(t, hasSchema, "the dispatcher capability must not expose schema-owner access")
	for _, dsn := range []string{app, owner, "not a credential-bearing DSN"} {
		_, err := tenantdb.OpenOutboxDispatcher(t.Context(), dsn)
		require.Error(t, err)
		require.NotContains(t, err.Error(), dsn)
	}
	for _, widened := range []struct{ grant, revoke string }{
		{`GRANT REFERENCES(id) ON outbox_events TO helivanta_system`, `REVOKE REFERENCES(id) ON outbox_events FROM helivanta_system`},
		{`GRANT DELETE ON outbox_events TO helivanta_system`, `REVOKE DELETE ON outbox_events FROM helivanta_system`},
		{`GRANT SELECT ON processed_events TO helivanta_system`, `REVOKE SELECT ON processed_events FROM helivanta_system`},
		{`GRANT CREATE ON SCHEMA public TO helivanta_system`, `REVOKE CREATE ON SCHEMA public FROM helivanta_system`},
		{`CREATE SCHEMA outside_public; CREATE TABLE outside_public.probe(id int);
		 GRANT USAGE ON SCHEMA outside_public TO helivanta_system; GRANT SELECT ON outside_public.probe TO helivanta_system`,
			`REVOKE SELECT ON outside_public.probe FROM helivanta_system`},
		{`CREATE SCHEMA pgx_private; CREATE TABLE pgx_private.probe(id int);
		 GRANT USAGE ON SCHEMA pgx_private TO helivanta_system; GRANT SELECT ON pgx_private.probe TO helivanta_system`,
			`REVOKE SELECT ON pgx_private.probe FROM helivanta_system`},
	} {
		require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error { return tx.Exec(widened.grant).Error }))
		unsafe, err := tenantdb.OpenOutboxDispatcher(t.Context(), system)
		if unsafe != nil {
			require.NoError(t, unsafe.Close())
		}
		require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error { return tx.Exec(widened.revoke).Error }))
		require.Error(t, err, "a widened publisher role must fail closed")
	}
}
