package workforce_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/workforce" //nolint:depguard // module under test
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/customercontract"
)

const businessProfilesMigration = "0124_workforce_business_profiles"

// beforeBusinessProfiles is the workforce schema as it was before #1767 stored the current profile apart from intake.
type beforeBusinessProfiles struct{ *workforce.Module }

func (m beforeBusinessProfiles) Migrations() []tenantdb.Migration {
	all := m.Module.Migrations()
	for i, mig := range all {
		if mig.ID == businessProfilesMigration {
			return all[:i]
		}
	}
	panic("migration " + businessProfilesMigration + " is not registered")
}

func testProfile(line1 string) customercontract.OrganizationProfile {
	address := customercontract.BusinessAddress{Line1: line1, City: "Pune", District: "Pune", PostalCode: "411001", StateCode: customercontract.Maharashtra, CountryCode: customercontract.India}
	return customercontract.OrganizationProfile{Contact: customercontract.BusinessContact{Phone: "+919876543210", Email: "office@example.test"}, HeadOffice: address, MainBranch: customercontract.MainBranch{Name: "Test Main Branch", Address: address}}
}

func profileJSON(t *testing.T, p customercontract.OrganizationProfile) string {
	t.Helper()
	raw, err := json.Marshal(p)
	require.NoError(t, err)
	return string(raw)
}

func TestBusinessProfilesMigrationBackfillsIntakeAndGuardsHistory(t *testing.T) {
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{beforeBusinessProfiles{workforce.New()}}})
	ctx := tenantdb.WithActor(t.Context(), "synthetic-profile-fixture")
	withIntake, without, pharmacy := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	intake := profileJSON(t, testProfile("10 Intake Road"))
	require.NoError(t, db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.workforce_subject','synthetic-profile-fixture',true)`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO workforce_hospitals(tenant_id,id,name,onboarding_profile) VALUES(?,?,'TEST Intake Hospital',?::jsonb),(?,?,'TEST Plain Hospital',NULL)`, testutil.TenantA, withIntake, intake, testutil.TenantA, without).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO workforce_hospitals(tenant_id,id,name,establishment_kind,pharmacy_ownership_type) VALUES(?,?,'TEST Pharmacy Employer','pharmacy','independent')`, testutil.TenantA, pharmacy).Error
	}))
	require.NoError(t, db.Migrate(t.Context(), workforce.New().Migrations()[len(beforeBusinessProfiles{workforce.New()}.Migrations()):]))

	exec := func(sql string, args ...any) error {
		return db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.workforce_subject','synthetic-profile-fixture',true)`).Error; err != nil {
				return err
			}
			return tx.Exec(sql, args...).Error
		})
	}
	var rows []struct {
		ID      uuid.UUID
		Version int64
		Profile *string
	}
	require.NoError(t, db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT id,business_profile_version AS version,business_profile::text AS profile FROM workforce_hospitals WHERE id IN (?,?,?) ORDER BY id`, withIntake, without, pharmacy).Scan(&rows).Error
	}))
	require.Len(t, rows, 3)
	for _, row := range rows {
		if row.ID == withIntake {
			require.Equal(t, int64(1), row.Version, "intake becomes the first current version")
			require.NotNil(t, row.Profile)
			require.JSONEq(t, intake, *row.Profile)
		} else {
			require.Zero(t, row.Version)
			require.Nil(t, row.Profile, "no hospital acquires fabricated details")
		}
	}
	var triggersOn int64
	require.NoError(t, db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM pg_trigger WHERE tgrelid='workforce_hospitals'::regclass AND NOT tgisinternal AND tgenabled<>'O'`).Scan(&triggersOn).Error
	}))
	require.Zero(t, triggersOn, "every hospital trigger is back on after the backfill")

	next := profileJSON(t, testProfile("11 Current Road"))
	require.Error(t, exec(`UPDATE workforce_hospitals SET onboarding_profile=?::jsonb WHERE tenant_id=? AND id=?`, profileJSON(t, testProfile("99 Rewritten Road")), testutil.TenantA, withIntake), "signup intake is write-once")
	require.Error(t, exec(`UPDATE workforce_hospitals SET onboarding_profile=?::jsonb WHERE tenant_id=? AND id=?`, intake, testutil.TenantA, without), "intake cannot be added after signup")
	require.NoError(t, exec(`UPDATE workforce_hospitals SET name='TEST Renamed' WHERE tenant_id=? AND id=?`, testutil.TenantA, withIntake), "other hospital edits still work")
	require.Error(t, exec(`UPDATE workforce_hospitals SET business_profile=?::jsonb,business_profile_version=business_profile_version+2 WHERE tenant_id=? AND id=?`, next, testutil.TenantA, withIntake), "a version cannot be skipped")
	require.Error(t, exec(`UPDATE workforce_hospitals SET business_profile=?::jsonb WHERE tenant_id=? AND id=?`, next, testutil.TenantA, withIntake), "a version cannot be reused")
	require.Error(t, exec(`UPDATE workforce_hospitals SET business_profile_version=business_profile_version+1 WHERE tenant_id=? AND id=?`, testutil.TenantA, withIntake), "a version moves only with the profile")
	require.Error(t, exec(`UPDATE workforce_hospitals SET business_profile=NULL,business_profile_version=business_profile_version+1 WHERE tenant_id=? AND id=?`, testutil.TenantA, withIntake), "details are corrected, never cleared")
	require.NoError(t, exec(`UPDATE workforce_hospitals SET business_profile=?::jsonb,business_profile_version=business_profile_version+1 WHERE tenant_id=? AND id=?`, next, testutil.TenantA, withIntake))
	require.Error(t, exec(`UPDATE workforce_hospitals SET business_profile=?::jsonb,business_profile_version=1 WHERE tenant_id=? AND id=?`, intake, testutil.TenantA, pharmacy), "a pharmacy employer row has no hospital profile")
	direct := uuid.Must(uuid.NewV7())
	require.NoError(t, exec(`INSERT INTO workforce_hospitals(tenant_id,id,name,onboarding_profile,business_profile,business_profile_version) VALUES(?,?,'TEST Direct',?::jsonb,?::jsonb,9)`, testutil.TenantA, direct, intake, intake))
	var version int64
	require.NoError(t, db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT business_profile_version FROM workforce_hospitals WHERE id=?`, direct).Scan(&version).Error
	}))
	require.Equal(t, int64(1), version, "no writer chooses the first version")
	// A pod still running the previous initializer writes intake only (rolling deploy, #1767 review M2).
	intakeOnly := uuid.Must(uuid.NewV7())
	require.NoError(t, exec(`INSERT INTO workforce_hospitals(tenant_id,id,name,onboarding_profile) VALUES(?,?,'TEST Intake Only',?::jsonb)`, testutil.TenantA, intakeOnly, intake))
	var current struct {
		Version int64
		Profile *string
	}
	require.NoError(t, db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT business_profile_version AS version,business_profile::text AS profile FROM workforce_hospitals WHERE id=?`, intakeOnly).Scan(&current).Error
	}))
	require.Equal(t, int64(1), current.Version, "intake alone becomes the first current version")
	require.NotNil(t, current.Profile)
	require.JSONEq(t, intake, *current.Profile)
}
