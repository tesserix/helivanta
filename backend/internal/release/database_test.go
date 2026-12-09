package release

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func databasePolicyFixture(t *testing.T) *tenantdb.DB {
	t.Helper()
	appDSN, ownerDSN, _ := testinfra.StartProductionOwnerPostgres(t)
	db, err := tenantdb.Open(appDSN, ownerDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.Migrate(t.Context(), DatabaseMigrations()))
	return db
}

func TestDatabasePolicyPreservesAdmissionAndAuditedOperatorUpdates(t *testing.T) {
	db := databasePolicyFixture(t)
	service, err := FromDatabase(db, "development")
	require.NoError(t, err)
	clock := time.Now().UTC()
	service.now = func() time.Time { return clock }
	require.NoError(t, service.Refresh(t.Context()))
	tenant := uuid.New()
	initial, err := service.Snapshot(t.Context(), tenant, "synthetic-owner")
	require.NoError(t, err)
	for _, capability := range initial.Capabilities {
		require.False(t, capability.Available)
	}
	change := PolicyChange{CommandID: uuid.Must(uuid.NewV7()), ExpectedVersion: 1, Actor: "synthetic-operator", Reason: "Enable tested development account setup", Policy: DatabasePolicy{Values: map[string]bool{"team_accounts": true, "staff_core": true}}}
	var version int64
	apply := func(tx *gorm.DB) error {
		version, err = ChangeDatabasePolicy(t.Context(), tx, "development", change)
		return err
	}
	require.NoError(t, db.WithAdmin(t.Context(), apply))
	require.EqualValues(t, 2, version)
	require.NoError(t, db.WithAdmin(t.Context(), apply), "identical command replay returns its receipt")
	require.EqualValues(t, 2, version)
	require.NoError(t, service.Refresh(t.Context()))
	snapshot, err := service.Snapshot(t.Context(), tenant, "synthetic-owner")
	require.NoError(t, err)
	require.True(t, available(t, snapshot, "team_accounts"))
	require.True(t, available(t, snapshot, "staff_core"))
	require.False(t, available(t, snapshot, "workforce_payroll"))
	change.Reason = "conflicting replay"
	require.ErrorIs(t, db.WithAdmin(t.Context(), apply), ErrPolicyConflict)
	change.CommandID = uuid.Must(uuid.NewV7())
	require.ErrorIs(t, db.WithAdmin(t.Context(), apply), ErrPolicyConflict, "stale versions must not overwrite newer policy")
	change.ExpectedVersion = 2
	change.Policy.Values["team_accounts"] = false
	require.NoError(t, db.WithAdmin(t.Context(), apply))
	require.NoError(t, service.Refresh(t.Context()))
	snapshot, err = service.Snapshot(t.Context(), tenant, "synthetic-owner")
	require.NoError(t, err)
	require.False(t, available(t, snapshot, "staff_core"), "dependency off closes admission")
	clock = clock.Add(SnapshotLifetime)
	refreshed, err := service.Snapshot(t.Context(), tenant, "synthetic-owner")
	require.NoError(t, err, "a resumed Lambda must refresh its database snapshot during the request")
	require.Equal(t, clock.Add(SnapshotLifetime), refreshed.ExpiresAt)
	production, err := FromDatabase(db, "production")
	require.NoError(t, err)
	require.ErrorIs(t, production.Refresh(t.Context()), ErrUnavailable, "missing environment state must not reuse development values")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, service.Refresh(ctx), ErrUnavailable)
}

func TestDatabasePolicyColdRequestNeedsNoBackgroundLoop(t *testing.T) {
	db := databasePolicyFixture(t)
	service, err := FromDatabase(db, "development")
	require.NoError(t, err)
	snapshot, err := service.PublicSnapshot(t.Context())
	require.NoError(t, err)
	require.False(t, snapshot.Onboarding)
	service, err = FromDatabase(db, "development")
	require.NoError(t, err)
	var group sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		group.Go(func() { _, err := service.PublicSnapshot(t.Context()); results <- err })
	}
	group.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err, "concurrent cold readers share the bounded refresh")
	}
}

func TestDatabasePolicyOperatorCannotActivateUnknownOrLockedCapabilities(t *testing.T) {
	db := databasePolicyFixture(t)
	for _, values := range []map[string]bool{{"unknown_capability": true}, {"workforce_payroll": true}} {
		change := PolicyChange{CommandID: uuid.Must(uuid.NewV7()), ExpectedVersion: 1, Actor: "synthetic-operator", Reason: "Test compiled release boundary", Policy: DatabasePolicy{Values: values}}
		require.ErrorIs(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
			_, err := ChangeDatabasePolicy(t.Context(), tx, "development", change)
			return err
		}), ErrInvalidPolicy)
	}
	_, version, err := db.ReadReleasePolicy(t.Context(), "development")
	require.NoError(t, err)
	require.EqualValues(t, 1, version)
}

func TestDatabasePolicyDeniesApplicationWritesAndRetainsAtomicHistory(t *testing.T) {
	db := databasePolicyFixture(t)
	change := PolicyChange{CommandID: uuid.Must(uuid.NewV7()), ExpectedVersion: 1, Actor: "synthetic-operator", Reason: "Test protected policy update", Policy: DatabasePolicy{Values: map[string]bool{"onboarding": true}}}
	require.Error(t, db.WithTenant(t.Context(), uuid.NewString(), func(tx *gorm.DB) error {
		_, err := ChangeDatabasePolicy(t.Context(), tx, "development", change)
		return err
	}))
	for _, sql := range []string{`SELECT * FROM release_policy_changes`, `UPDATE release_policy_state SET document='{"values":{"onboarding":true}}'`, `INSERT INTO release_policy_changes(environment,command_id,expected_version,version,actor,reason,before_document,after_document) VALUES('development',gen_random_uuid(),1,2,'forged','forged','{}','{}')`} {
		require.Error(t, db.WithTenant(t.Context(), uuid.NewString(), func(tx *gorm.DB) error { return tx.Exec(sql).Error }))
	}
	for _, sql := range []string{`UPDATE release_policy_changes SET reason='changed'`, `DELETE FROM release_policy_changes`, `TRUNCATE release_policy_changes`, `DELETE FROM release_policy_state`, `UPDATE release_policy_state SET version=version+1,document='{"values":{"onboarding":true}}'`} {
		require.Error(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error { return tx.Exec(sql).Error }))
	}
	aborted := errors.New("synthetic failure after policy write")
	require.ErrorIs(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
		_, err := ChangeDatabasePolicy(t.Context(), tx, "development", change)
		if err != nil {
			return err
		}
		return aborted
	}), aborted)
	_, version, err := db.ReadReleasePolicy(t.Context(), "development")
	require.NoError(t, err)
	require.EqualValues(t, 1, version)
	require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
		var receipts int
		require.NoError(t, tx.Raw(`SELECT count(*) FROM release_policy_changes`).Scan(&receipts).Error)
		require.Equal(t, 1, receipts)
		_, err := ChangeDatabasePolicy(t.Context(), tx, "development", change)
		return err
	}))
	_, version, err = db.ReadReleasePolicy(t.Context(), "development")
	require.NoError(t, err)
	require.EqualValues(t, 2, version)
	bad, err := db.LintRLS(t.Context())
	require.NoError(t, err)
	require.Empty(t, bad)
}

func TestDatabasePolicyPilotExpiryAndFailureCannotExtendAvailability(t *testing.T) {
	db := databasePolicyFixture(t)
	clock := time.Now().UTC()
	pilot := uuid.New()
	values := make(map[string]bool)
	for _, d := range definitions {
		values[d.Key] = d.Eligible || d.PilotEligible
	}
	change := PolicyChange{CommandID: uuid.Must(uuid.NewV7()), ExpectedVersion: 1, Actor: "synthetic-operator", Reason: "Test bounded synthetic pilot", Policy: DatabasePolicy{Values: values, Pilot: &PilotConfig{TenantIDs: []uuid.UUID{pilot}, ExpiresAt: clock.Add(25 * time.Second)}}}
	require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
		_, err := ChangeDatabasePolicy(t.Context(), tx, "development", change)
		return err
	}))
	service, err := FromDatabase(db, "development")
	require.NoError(t, err)
	service.now = func() time.Time { return clock }
	require.NoError(t, service.Refresh(t.Context()))
	snapshot, err := service.Snapshot(t.Context(), pilot, "synthetic-owner")
	require.NoError(t, err)
	require.True(t, available(t, snapshot, "pharmacy_counter"))
	require.Equal(t, change.Policy.Pilot.ExpiresAt, snapshot.ExpiresAt)
	other, err := service.Snapshot(t.Context(), uuid.New(), "other-owner")
	require.NoError(t, err)
	require.False(t, available(t, other, "pharmacy_counter"))
	clock = change.Policy.Pilot.ExpiresAt
	expired, err := service.Snapshot(t.Context(), pilot, "synthetic-owner")
	require.NoError(t, err)
	require.False(t, available(t, expired, "pharmacy_counter"))
	require.True(t, available(t, expired, "team_accounts"))
	require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error { return tx.Exec(`REVOKE SELECT ON release_policy_state FROM hms_app`).Error }))
	require.ErrorIs(t, service.Refresh(t.Context()), ErrUnavailable)
	clock = clock.Add(SnapshotLifetime)
	_, err = service.Snapshot(t.Context(), pilot, "synthetic-owner")
	require.ErrorIs(t, err, ErrUnavailable)
}

func TestDatabasePolicyConcurrentCommandsHaveOneVersionWinner(t *testing.T) {
	db := databasePolicyFixture(t)
	var group sync.WaitGroup
	errors := make(chan error, 2)
	for range 2 {
		group.Go(func() {
			change := PolicyChange{CommandID: uuid.Must(uuid.NewV7()), ExpectedVersion: 1, Actor: "synthetic-operator", Reason: "Concurrent command test", Policy: DatabasePolicy{Values: map[string]bool{"onboarding": true}}}
			errors <- db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
				_, err := ChangeDatabasePolicy(t.Context(), tx, "development", change)
				return err
			})
		})
	}
	group.Wait()
	close(errors)
	wins, conflicts := 0, 0
	for err := range errors {
		if err == nil {
			wins++
		} else {
			require.ErrorIs(t, err, ErrPolicyConflict)
			conflicts++
		}
	}
	require.Equal(t, 1, wins)
	require.Equal(t, 1, conflicts)
	_, version, err := db.ReadReleasePolicy(t.Context(), "development")
	require.NoError(t, err)
	require.EqualValues(t, 2, version)
}

func TestDatabasePolicyDecoderRejectsAmbiguousOrNonBooleanValues(t *testing.T) {
	for _, raw := range []string{`null`, `{}`, `{"values":null}`, `{"values":{"onboarding":null}}`, `{"values":{"onboarding":"true"}}`, `{"values":{"onboarding":true,"onboarding":false}}`, `{"values":{},"unknown":true}`, `{"values":{},"pilot":{"tenant_ids":[],"expires_at":"2026-12-09T00:00:00Z","unknown":true}}`} {
		_, err := DecodeDatabasePolicy([]byte(raw))
		require.Error(t, err, raw)
	}
	_, err := FromDatabase(nil, "development")
	require.Error(t, err)
	_, err = ChangeDatabasePolicy(t.Context(), &gorm.DB{}, "development", PolicyChange{CommandID: uuid.Must(uuid.NewV7()), ExpectedVersion: 1, Actor: "synthetic-operator", Reason: "Require transactional writes", Policy: DatabasePolicy{Values: map[string]bool{}}})
	require.ErrorIs(t, err, ErrInvalidPolicy)
}
