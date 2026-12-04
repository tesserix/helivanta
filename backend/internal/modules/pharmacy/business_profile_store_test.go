package pharmacy_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // module under test
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/customercontract"
)

const businessProfilesMigration = "0078_pharmacy_business_profiles"

// beforeBusinessProfiles is the pharmacy schema as it was before #1767 stored the current profile apart from intake.
type beforeBusinessProfiles struct{ *pharmacy.Module }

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

func TestPharmacyBusinessProfilesMigrationBackfillsIntakeAndGuardsHistory(t *testing.T) {
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{beforeBusinessProfiles{pharmacy.New()}}})
	ctx := tenantdb.WithActor(t.Context(), "synthetic-profile-fixture")
	withIntake, without := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	intake := profileJSON(t, testProfile("10 Intake Road"))
	exec := func(sql string, args ...any) error {
		return db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error { return tx.Exec(sql, args...).Error })
	}
	require.NoError(t, exec(`INSERT INTO pharmacy_organizations(id,tenant_id,code,name,ownership_type,onboarding_profile) VALUES(?,?,'TEST-INTAKE','TEST Intake Pharmacy','independent',?::jsonb),(?,?,'TEST-PLAIN','TEST Plain Pharmacy','independent',NULL)`, withIntake, testutil.TenantA, intake, without, testutil.TenantA))
	require.NoError(t, db.Migrate(t.Context(), pharmacy.New().Migrations()[len(beforeBusinessProfiles{pharmacy.New()}.Migrations()):]))

	var rows []struct {
		PharmacyID uuid.UUID
		Version    int64
		Profile    string
	}
	require.NoError(t, db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT pharmacy_id,version,profile::text AS profile FROM pharmacy_business_profiles`).Scan(&rows).Error
	}))
	require.Len(t, rows, 1, "only the pharmacy with intake gets a current profile")
	require.Equal(t, withIntake, rows[0].PharmacyID)
	require.Equal(t, int64(1), rows[0].Version)
	require.JSONEq(t, intake, rows[0].Profile)

	require.Error(t, exec(`UPDATE pharmacy_organizations SET onboarding_profile=?::jsonb WHERE tenant_id=? AND id=?`, profileJSON(t, testProfile("99 Rewritten Road")), testutil.TenantA, withIntake), "signup intake is write-once")
	require.Error(t, exec(`UPDATE pharmacy_business_profiles SET version=version+2 WHERE tenant_id=? AND pharmacy_id=?`, testutil.TenantA, withIntake), "a version cannot be skipped")
	require.Error(t, exec(`UPDATE pharmacy_business_profiles SET version=version WHERE tenant_id=? AND pharmacy_id=?`, testutil.TenantA, withIntake), "a version cannot be reused")
	require.NoError(t, exec(`UPDATE pharmacy_business_profiles SET profile=?::jsonb,version=version+1 WHERE tenant_id=? AND pharmacy_id=?`, profileJSON(t, testProfile("11 Current Road")), testutil.TenantA, withIntake))
	require.Error(t, exec(`DELETE FROM pharmacy_business_profiles WHERE tenant_id=? AND pharmacy_id=?`, testutil.TenantA, withIntake), "current profiles are never deleted")
	require.Error(t, exec(`INSERT INTO pharmacy_business_profiles(tenant_id,pharmacy_id,profile,version) VALUES(?,?,?::jsonb,2)`, testutil.TenantA, without, intake), "a first profile is version 1")
	require.NoError(t, exec(`INSERT INTO pharmacy_business_profiles(tenant_id,pharmacy_id,profile,version) VALUES(?,?,?::jsonb,1)`, testutil.TenantA, without, intake))
	// A pod still running the previous initializer writes intake only (rolling deploy, #1767 review M2).
	intakeOnly := uuid.Must(uuid.NewV7())
	require.NoError(t, exec(`INSERT INTO pharmacy_organizations(id,tenant_id,code,name,ownership_type,onboarding_profile) VALUES(?,?,'TEST-INTAKE-ONLY','TEST Intake Only','independent',?::jsonb)`, intakeOnly, testutil.TenantA, intake))
	var created struct {
		Version int64
		Profile string
	}
	require.NoError(t, db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT version,profile::text AS profile FROM pharmacy_business_profiles WHERE pharmacy_id=?`, intakeOnly).Scan(&created).Error
	}))
	require.Equal(t, int64(1), created.Version, "intake alone becomes the first current version")
	require.JSONEq(t, intake, created.Profile)
	var foreign int64
	require.NoError(t, db.WithTenant(ctx, testutil.TenantB, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM pharmacy_business_profiles`).Scan(&foreign).Error
	}))
	require.Zero(t, foreign, "another tenant sees no profiles")
}
