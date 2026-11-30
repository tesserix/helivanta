package workforce_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/workforce" //nolint:depguard // module under test
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// A governance source takes the shared topology lock, then FOR SHARE on the hospital
// row. A profile save must follow the same order (topology before row), or the two
// deadlock (#1767 review I1).
func TestHospitalBusinessProfileSaveFollowsTopologyBeforeRowLockOrder(t *testing.T) {
	r, db := newProfileHarness(t)
	id, root := managedHospital(t, r)
	held := make(chan struct{})
	release := make(chan struct{})
	sourceErr := make(chan error, 1)
	go func() {
		sourceErr <- db.WithTenant(tenantdb.WithActor(context.Background(), "synthetic-governance-source"), testutil.TenantA, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT workforce_lock_governance_topology(false)`).Error; err != nil {
				return err
			}
			close(held)
			<-release
			var row struct{ ID string }
			return tx.Raw(`SELECT id::text FROM workforce_hospitals WHERE tenant_id=? AND id=? FOR SHARE`, testutil.TenantA, id).Scan(&row).Error
		})
	}()
	<-held
	saved := make(chan int, 1)
	go func() {
		saved <- testutil.Do(r, "PUT", root+"/business-profile", "admin", profileUpdate(t, testProfile("10 Headquarters Road"), 0)).Code
	}()
	// Let the save reach its first lock while the source holds the topology.
	time.Sleep(500 * time.Millisecond)
	close(release)
	require.NoError(t, <-sourceErr, "the governance source must not deadlock with a profile save")
	require.Equal(t, 200, <-saved)
}

// The real governance guard and concurrent saves complete without a deadlock.
func TestHospitalBusinessProfileSavesRaceGovernanceTopology(t *testing.T) {
	module := workforce.New()
	r, db := newProfileHarness(t)
	id, root := managedHospital(t, r)
	hospital := mustUUID(t, id)
	guard := platform.GovernanceTopology([]platform.Module{module}, db)
	ctx := tenantdb.WithActor(t.Context(), "synthetic-governance-owner")
	scope := authz.GovernanceEstablishmentScope{TenantID: testutil.TenantA, Kind: "hospital", ID: &hospital}
	done := make(chan error, 20)
	codes := make(chan int, 10)
	for i := 0; i < 10; i++ {
		go func() {
			done <- db.WithGuardedTenantCommand(ctx, testutil.TenantA, time.Now().Add(time.Minute), func(*gorm.DB) error { return nil }, func(commandCtx context.Context) error {
				return guard.WithGovernanceTopology(commandCtx, scope, func(context.Context, authz.GovernanceTopologyReference) error {
					time.Sleep(20 * time.Millisecond)
					return nil
				})
			})
		}()
		go func() {
			codes <- testutil.Do(r, "PUT", root+"/business-profile", "admin", profileUpdate(t, testProfile("10 Headquarters Road"), 0)).Code
		}()
	}
	for i := 0; i < 10; i++ {
		require.NoError(t, <-done)
		require.Contains(t, []int{200, 409}, <-codes)
	}
}

func mustUUID(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(raw)
	require.NoError(t, err)
	return id
}
