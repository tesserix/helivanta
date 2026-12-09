package tenantdb_test

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestRequestConfigRetainsDialSettingsAndOneConnectionWithoutPrivilegedPools(t *testing.T) {
	app, owner, system := testutil.StartPostgres(t)
	config, err := pgx.ParseConfig(app)
	require.NoError(t, err)
	config.RuntimeParams["application_name"] = "synthetic-request-runtime"
	var dials atomic.Int32
	config.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		dials.Add(1)
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	runtime, err := tenantdb.OpenRequestConfig(t.Context(), config)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, runtime.Close()) })
	require.Positive(t, dials.Load())
	tenant := uuid.NewString()
	require.NoError(t, runtime.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
		var settings struct{ Tenant, Application string }
		require.NoError(t, tx.Raw(`SELECT current_setting('app.tenant_id') AS tenant,
		 current_setting('application_name') AS application`).Scan(&settings).Error)
		require.Equal(t, tenant, settings.Tenant)
		require.Equal(t, "synthetic-request-runtime", settings.Application)
		pool, err := tx.DB()
		require.NoError(t, err)
		require.Equal(t, 1, pool.Stats().MaxOpenConnections)
		return nil
	}))
	require.Error(t, runtime.WithAdmin(t.Context(), func(*gorm.DB) error { t.Fatal("owner pool exposed"); return nil }))
	require.Error(t, runtime.WithAllTenants(t.Context(), func(*gorm.DB) error { t.Fatal("cross-tenant pool exposed"); return nil }))
	for _, dsn := range []string{owner, system} {
		privileged, err := pgx.ParseConfig(dsn)
		require.NoError(t, err)
		_, err = tenantdb.OpenRequestConfig(t.Context(), privileged)
		require.Error(t, err)
	}
	// The caller's config remains reusable, including a separately verified dial/TLS path.
	require.Equal(t, "synthetic-request-runtime", config.RuntimeParams["application_name"])
}

func TestRequestConfigBoundsOccupiedPoolAndRedactsConnectionErrors(t *testing.T) {
	app, _, _ := testutil.StartPostgres(t)
	config, err := pgx.ParseConfig(app)
	require.NoError(t, err)
	runtime, err := tenantdb.OpenRequestConfig(t.Context(), config)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, runtime.Close()) })
	require.NoError(t, runtime.WithTenant(t.Context(), uuid.NewString(), func(*gorm.DB) error {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		err := runtime.WithTenant(ctx, uuid.NewString(), func(*gorm.DB) error { t.Fatal("occupied pool admitted another transaction"); return nil })
		require.ErrorIs(t, err, context.Canceled)
		return nil
	}))
	config.Password = "synthetic-password-must-not-appear"
	config.DialFunc = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("synthetic-password-must-not-appear")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err = tenantdb.OpenRequestConfig(ctx, config)
	require.EqualError(t, err, "tenantdb: bounded request database unavailable")
	_, err = tenantdb.OpenRequestConfig(t.Context(), nil)
	require.EqualError(t, err, "tenantdb: bounded request database unavailable")
}

func TestRuntimePoolRejectsSchemaAndWholeTenantAuthority(t *testing.T) {
	app, owner, system := testutil.StartPostgres(t)
	runtime, err := tenantdb.OpenRuntime(t.Context(), app)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, runtime.Close()) })
	require.NoError(t, runtime.WithTenant(t.Context(), uuid.NewString(), func(tx *gorm.DB) error {
		var tenant string
		require.NoError(t, tx.Raw(`SELECT current_setting('app.tenant_id')`).Scan(&tenant).Error)
		require.NotEmpty(t, tenant)
		return nil
	}))
	for _, dsn := range []string{owner, system} {
		_, err := tenantdb.OpenRuntime(t.Context(), dsn)
		require.Error(t, err, "a runtime-only pool must reject owner, inherited DDL and bypass identities")
	}
	require.Error(t, runtime.Migrate(t.Context(), testMigrations))
	require.Error(t, runtime.WithAdmin(t.Context(), func(*gorm.DB) error { t.Fatal("admin pool was exposed"); return nil }))
	require.Error(t, runtime.WithAllTenants(t.Context(), func(*gorm.DB) error { t.Fatal("system pool was exposed"); return nil }))
	_, err = runtime.LintRLS(t.Context())
	require.Error(t, err)
}
