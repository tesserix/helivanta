package iam_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/bootstrap"
	"github.com/tesserix/helivanta/internal/modules/iam" //nolint:depguard // external test importing its own module
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

func databaseAuthorizationFixture(t *testing.T) (*tenantdb.DB, *tenantdb.DB, *iam.CurrentAuthorization) {
	t.Helper()
	app, owner, system := testutil.StartPostgres(t)
	setup, err := tenantdb.OpenWithSystem(app, owner, system)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, setup.Close()) })
	migrations := append(bootstrap.PlatformMigrations(), iam.New(nil).Migrations()...)
	require.NoError(t, setup.Migrate(t.Context(), migrations))
	require.NoError(t, setup.Migrate(t.Context(), []tenantdb.Migration{iam.DatabaseAuthorizationMigration()}))
	config, err := pgx.ParseConfig(app)
	require.NoError(t, err)
	runtime, err := tenantdb.OpenRequestConfig(t.Context(), config)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, runtime.Close()) })
	registry := platform.NewRegistry()
	require.NoError(t, registry.Register(iam.New(nil)))
	authority, err := iam.NewDatabaseAuthorization(runtime, registry)
	require.NoError(t, err)
	return setup, runtime, authority
}

func TestDatabaseAuthorizationUsesCurrentMembershipWithoutGraphOrPrivilegedRuntime(t *testing.T) {
	setup, _, authority := databaseAuthorizationFixture(t)
	ctx := tenantdb.WithActor(t.Context(), "synthetic-database-owner")
	for _, tenant := range []string{testutil.TenantA, testutil.TenantB} {
		require.NoError(t, setup.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
			return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'synthetic-database-admin','tenant_admin')`, tenant).Error
		}))
	}
	allowed, err := authority.Resolve(ctx, "synthetic-database-admin", testutil.TenantA)
	require.NoError(t, err)
	require.True(t, allowed.Has(iam.PermMemberManage))
	require.NoError(t, setup.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Exec(`DELETE FROM iam_members WHERE subject='synthetic-database-admin'`).Error
	}))
	allowed, err = authority.Resolve(ctx, "synthetic-database-admin", testutil.TenantA)
	require.NoError(t, err)
	require.Empty(t, allowed)
	member, err := authority.IsMember(ctx, "synthetic-database-admin", testutil.TenantA)
	require.NoError(t, err)
	require.False(t, member)
	allowed, err = authority.Resolve(ctx, "synthetic-database-admin", testutil.TenantB)
	require.NoError(t, err)
	require.True(t, allowed.Has(iam.PermMemberManage))
	allowed, err = authority.Resolve(ctx, "synthetic-database-stranger", testutil.TenantB)
	require.NoError(t, err)
	require.Empty(t, allowed)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = authority.Resolve(cancelled, "synthetic-database-admin", testutil.TenantB)
	require.Error(t, err)
}

func TestDatabaseRoleDiscoveryIsSubjectScopedReadOnlyAndDoesNotLeakTransactionScope(t *testing.T) {
	setup, runtime, authority := databaseAuthorizationFixture(t)
	for _, tenant := range []string{testutil.TenantA, testutil.TenantB} {
		require.NoError(t, setup.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
			return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES
			 (?,'synthetic-discovery-subject','staff_member'),(?,'synthetic-other-subject','tenant_admin')`, tenant, tenant).Error
		}))
	}
	roles, err := authority.ListRoles(t.Context(), "synthetic-discovery-subject")
	require.NoError(t, err)
	require.Equal(t, []authz.RoleBinding{{TenantID: testutil.TenantA, Role: authz.RoleStaffMember}, {TenantID: testutil.TenantB, Role: authz.RoleStaffMember}}, roles)
	roles, err = authority.ListRoles(t.Context(), "synthetic-unknown-subject")
	require.NoError(t, err)
	require.Empty(t, roles)
	_, err = authority.ListRoles(t.Context(), "invalid#subject")
	require.Error(t, err)
	for _, scoped := range []bool{true, false} {
		require.NoError(t, runtime.WithSystem(t.Context(), func(tx *gorm.DB) error {
			if scoped {
				require.NoError(t, tx.Exec(`SELECT set_config('app.iam_discovery_subject',?,true)`, "synthetic-discovery-subject").Error)
			}
			var subjects []string
			require.NoError(t, tx.Table("iam_members").Pluck("subject", &subjects).Error)
			if scoped {
				require.Equal(t, []string{"synthetic-discovery-subject", "synthetic-discovery-subject"}, subjects)
				deleted := tx.Exec(`DELETE FROM iam_members WHERE subject='synthetic-discovery-subject'`)
				require.NoError(t, deleted.Error)
				require.Zero(t, deleted.RowsAffected, "discovery SELECT must not confer write authority")
			} else {
				require.Empty(t, subjects, "subject discovery context must not survive transaction completion")
			}
			return nil
		}))
	}
	roles, err = authority.ListRoles(t.Context(), "synthetic-discovery-subject")
	require.NoError(t, err)
	require.Len(t, roles, 2)
}

func TestDatabaseDiscoveryPolicyLintRejectsAnyBroaderPredicateRoleOrCommand(t *testing.T) {
	for name, mutation := range map[string]string{
		"predicate": `ALTER POLICY iam_subject_role_discovery ON iam_members USING(true)`,
		"missing_predicate": `DROP POLICY iam_subject_role_discovery ON iam_members;
		 CREATE POLICY iam_subject_role_discovery ON iam_members FOR SELECT TO hms_app`,
		"role": `ALTER POLICY iam_subject_role_discovery ON iam_members TO PUBLIC`,
		"writes": `DROP POLICY iam_subject_role_discovery ON iam_members;
		 CREATE POLICY iam_subject_role_discovery ON iam_members TO hms_app
		 USING(subject=nullif(current_setting('app.iam_discovery_subject',true),'')) WITH CHECK(true)`,
	} {
		t.Run(name, func(t *testing.T) {
			setup, _, _ := databaseAuthorizationFixture(t)
			bad, err := setup.LintRLS(t.Context())
			require.NoError(t, err)
			require.Empty(t, bad, "only the exact, subject-bound SELECT policy is accepted")
			require.NoError(t, setup.WithAdmin(t.Context(), func(tx *gorm.DB) error { return tx.Exec(mutation).Error }))
			bad, err = setup.LintRLS(t.Context())
			require.NoError(t, err)
			require.Contains(t, bad, "iam_members: expected exactly one permissive policy, found a different count")
		})
	}
}

func TestDatabaseRoleDiscoveryRejectsOverflowAndCancellation(t *testing.T) {
	setup, _, authority := databaseAuthorizationFixture(t)
	for range 101 {
		tenant := uuid.NewString()
		require.NoError(t, setup.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
			return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'synthetic-overflow-subject','staff_member')`, tenant).Error
		}))
	}
	roles, err := authority.ListRoles(t.Context(), "synthetic-overflow-subject")
	require.Error(t, err)
	require.Empty(t, roles, "overflow must not return partial authority")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	roles, err = authority.ListRoles(ctx, "synthetic-overflow-subject")
	require.Error(t, err)
	require.Empty(t, roles)
}
