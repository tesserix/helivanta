package iam_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/iam" //nolint:depguard // External test exercises its own append-only migration.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// 0050_iam_operating_governance's guard loop ran over the tables that existed
// then; iam_security_keys (0057) is created later, so it must attach the
// guard itself and re-pin the operating-governance fingerprint to count it.
func TestSecurityKeyRegistryIsGuarded(t *testing.T) {
	_, db, _, ctx := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{iam.New(nil)}})

	var guards int64
	require.NoError(t, db.WithSystem(ctx, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM pg_trigger WHERE tgrelid='iam_security_keys'::regclass AND tgname='iam_operating_native_global_mutation_guard' AND NOT tgisinternal AND tgenabled IN('O','A')`).Scan(&guards).Error
	}))
	require.Equal(t, int64(1), guards)

	var intact struct{ Assignment, Operating, Selection, Support bool }
	integrity := `SELECT iam_assignment_governance_integrity() assignment,iam_operating_governance_integrity() operating,iam_staff_selection_integrity() selection,iam_operating_governance_support() support`
	require.NoError(t, db.WithSystem(ctx, func(tx *gorm.DB) error { return tx.Raw(integrity).Scan(&intact).Error }))
	require.Equal(t, struct{ Assignment, Operating, Selection, Support bool }{true, true, true, true}, intact,
		"adding the guard must leave every governance fingerprint intact")

	// The guard's effect, not just its presence: a native duty source may not
	// write a security key.
	err := db.WithSystem(ctx, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.iam_operating_native_authority','test-source',true)`).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO iam_security_keys(subject,key_id,rp_id) VALUES('user-a','key-1','helivanta.test')`).Error
	})
	require.ErrorContains(t, err, "native duty source cannot mutate global identity")
	require.NoError(t, db.WithSystem(ctx, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO iam_security_keys(subject,key_id,rp_id) VALUES('user-a','key-1','helivanta.test')`).Error
	}), "without that authority the sign-in path still writes")

	// The re-pinned fingerprint counts the new trigger: removing it is detected.
	// DDL through Migrate (the schema owner's pool): WithAdmin is archtest-banned.
	require.NoError(t, db.Migrate(ctx, []tenantdb.Migration{{
		ID: "test_drop_security_key_guard", SQL: `DROP TRIGGER iam_operating_native_global_mutation_guard ON iam_security_keys`,
	}}))
	require.NoError(t, db.WithSystem(ctx, func(tx *gorm.DB) error { return tx.Raw(integrity).Scan(&intact).Error }))
	require.False(t, intact.Operating, "operating governance integrity must notice the guard's removal")
}

const practitionerAuditPolicy = `DO $role$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='helivanta_practitioner_evidence_worker') THEN CREATE ROLE helivanta_practitioner_evidence_worker NOLOGIN; END IF;
END $role$;
CREATE POLICY practitioner_worker_audit_bound ON audit_events AS RESTRICTIVE FOR INSERT TO helivanta_practitioner_evidence_worker
 WITH CHECK(actor_subject='service:practitioner-evidence-worker');`

func selectionSealed(ctx context.Context, t *testing.T, db *tenantdb.DB) bool {
	t.Helper()
	var sealed bool
	require.NoError(t, db.WithSystem(ctx, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT iam_staff_selection_integrity()`).Scan(&sealed).Error
	}))
	return sealed
}

// An older database receives the practitioner audit policy after the staff-selection
// seal was captured; 0057 must re-seal exactly that difference and nothing else.
func TestStaffSelectionRecaptureAcceptsOnlyThePractitionerAuditPolicy(t *testing.T) {
	_, db, _, ctx := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{iam.New(nil)}})
	recapture, err := os.ReadFile("staff_selection_audit_recapture.sql")
	require.NoError(t, err)

	require.NoError(t, db.Migrate(ctx, []tenantdb.Migration{{ID: "test_add_practitioner_audit_policy", SQL: practitionerAuditPolicy}}))
	require.False(t, selectionSealed(ctx, t, db), "a policy added after the capture must break the seal")

	require.NoError(t, db.Migrate(ctx, []tenantdb.Migration{{ID: "test_staff_selection_recapture", SQL: string(recapture)}}))
	require.True(t, selectionSealed(ctx, t, db), "the recapture must restore the seal")

	var policies int64
	require.NoError(t, db.WithSystem(ctx, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM pg_policy WHERE polrelid='audit_events'::regclass AND polname='practitioner_worker_audit_bound' AND NOT polpermissive AND polcmd='a'`).Scan(&policies).Error
	}))
	require.Equal(t, int64(1), policies, "the practitioner policy must survive unchanged")

	require.NoError(t, db.Migrate(ctx, []tenantdb.Migration{{ID: "test_staff_selection_recapture_again", SQL: string(recapture)}}), "a sealed database is a no-op")
}

func TestStaffSelectionRecaptureRefusesOtherDrift(t *testing.T) {
	_, db, _, ctx := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{iam.New(nil)}})
	recapture, err := os.ReadFile("staff_selection_audit_recapture.sql")
	require.NoError(t, err)

	require.NoError(t, db.Migrate(ctx, []tenantdb.Migration{{ID: "test_add_practitioner_audit_policy", SQL: practitionerAuditPolicy}}))
	require.NoError(t, db.Migrate(ctx, []tenantdb.Migration{{
		ID: "test_add_unreviewed_audit_policy", SQL: `CREATE POLICY unreviewed_audit_bound ON audit_events AS RESTRICTIVE FOR INSERT TO PUBLIC WITH CHECK(true)`,
	}}))

	err = db.Migrate(ctx, []tenantdb.Migration{{ID: "test_staff_selection_recapture", SQL: string(recapture)}})
	require.ErrorContains(t, err, "Staff selection authority changed beyond the practitioner audit policy")
	require.False(t, selectionSealed(ctx, t, db), "unreviewed drift must keep failing the seal")
}
