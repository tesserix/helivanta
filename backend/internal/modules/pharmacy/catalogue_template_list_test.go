package pharmacy_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // module under test
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type templateCollectionPage struct {
	Data []json.RawMessage `json:"data"`
	Page struct {
		More bool    `json:"has_more"`
		Next *string `json:"next_cursor"`
	} `json:"page"`
}

func templateCollection() string { return strings.TrimSuffix(catalogueTemplatePath(""), "/") }

func TestCatalogueTemplateListKeepsCreationOrderWhileReturningLatestReceipts(t *testing.T) {
	r, db := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	grantCatalogue(t, r, "user-reader", "reader")
	empty := do(r, "GET", templateCollection(), "reader", "")
	require.Equal(t, 200, empty.Code, empty.Body.String())
	var page templateCollectionPage
	require.NoError(t, json.Unmarshal(empty.Body.Bytes(), &page))
	require.Empty(t, page.Data)
	require.False(t, page.Page.More)
	product := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST discoverable item")).Code)
	first, second := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	for _, id := range []string{first, second} {
		created := do(r, "PUT", catalogueTemplatePath(id)+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", catalogueTemplateBody(product, 0))
		require.Equal(t, 200, created.Code, created.Body.String())
	}
	response := do(r, "GET", templateCollection()+"?limit=1", "reader", "")
	require.Equal(t, 200, response.Code, response.Body.String())
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.Contains(t, string(page.Data[0]), second)
	require.True(t, page.Page.More)
	require.NotNil(t, page.Page.Next)
	cursor := url.QueryEscape(*page.Page.Next)
	revised := do(r, "PUT", catalogueTemplatePath(first)+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", catalogueTemplateBody(product, 1))
	require.Equal(t, 200, revised.Code, revised.Body.String())
	continued := do(r, "GET", templateCollection()+"?limit=1&cursor="+cursor, "reader", "")
	require.Equal(t, 200, continued.Code, continued.Body.String())
	require.NoError(t, json.Unmarshal(continued.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.JSONEq(t, revised.Body.String(), string(page.Data[0]))
	require.False(t, page.Page.More)
	require.Nil(t, page.Page.Next)
	require.Equal(t, 400, do(r, "GET", templateCollection()+"?limit=11", "reader", "").Code)
	require.Equal(t, 400, do(r, "GET", templateCollection()+"?limit=1&cursor="+cursor, "editor", "").Code)
	for token, status := range map[string]int{"foreign": 404, "sibling": 404, "denied": 403, "unknown": 401} {
		denied := do(r, "GET", templateCollection(), token, "")
		require.Equal(t, status, denied.Code, denied.Body.String())
		require.NotContains(t, denied.Body.String(), "TEST reusable")
	}
	require.Error(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE pharmacy_catalogue_template_heads SET version=1 WHERE id=?`, first).Error
	}))
	require.Error(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		return tx.Exec(`DELETE FROM pharmacy_catalogue_template_heads WHERE id=?`, first).Error
	}))
	require.Equal(t, 200, do(r, "DELETE", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/outlets/"+pharmaOutlet+"/access/user-reader", "editor", "").Code)
	require.Equal(t, 404, do(r, "GET", templateCollection()+"?limit=1&cursor="+cursor, "reader", "").Code)
}

const templateHeadsMigration = "0083_pharmacy_catalogue_template_heads"

type pharmacyBeforeTemplateHeads struct{ *pharmacy.Module }

func (m pharmacyBeforeTemplateHeads) Migrations() []tenantdb.Migration {
	all := m.Module.Migrations()
	for i, migration := range all {
		if migration.ID == templateHeadsMigration {
			return all[:i]
		}
	}
	panic("template head migration missing")
}
func TestCatalogueTemplateListUpgradeRetainsExistingHistoryAndDropsBackfillAuthority(t *testing.T) {
	module := pharmacy.New()
	prior := pharmacyBeforeTemplateHeads{module}
	r, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{
		ProductionOwner: true, Modules: []platform.Module{prior},
		Tokens: map[string]string{"editor": testutil.TenantA, "reader": testutil.TenantA},
		Perms:  map[string][]authz.Permission{"editor": {"pharmacy.catalogue.read", "pharmacy.catalogue.write", "pharmacy.access.manage"}, "reader": {"pharmacy.catalogue.read"}},
	})
	seedPharmacyOutlet(t, r)
	grantCatalogue(t, r, "user-editor", "editor")
	grantCatalogue(t, r, "user-reader", "reader")
	product, id := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST upgrade item")).Code)
	for version := 0; version < 2; version++ {
		saved := do(r, "PUT", catalogueTemplatePath(id)+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", catalogueTemplateBody(product, version))
		require.Equal(t, 200, saved.Code, saved.Body.String())
	}

	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		var rows int64
		if err := tx.Table("pharmacy_catalogue_template_revisions").Where("template_id=?", id).Count(&rows).Error; err != nil {
			return err
		}
		require.EqualValues(t, 2, rows, "the upgrade fixture contains retained history before backfill")
		return nil
	}))
	require.NoError(t, db.Migrate(t.Context(), module.Migrations()[len(prior.Migrations()):]))
	require.NoError(t, db.Migrate(t.Context(), module.Migrations()[len(prior.Migrations()):]), "reapplying the migration is idempotent")
	listed := do(r, "GET", templateCollection(), "reader", "")
	require.Equal(t, 200, listed.Code, listed.Body.String())
	var page templateCollectionPage
	require.NoError(t, json.Unmarshal(listed.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.Contains(t, string(page.Data[0]), `"version":2`)
	saved := do(r, "PUT", catalogueTemplatePath(id)+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", catalogueTemplateBody(product, 2))
	require.Equal(t, 200, saved.Code, saved.Body.String(), "an old writer's plain history insert still maintains the projection after upgrade")
	var backfillPolicies int64
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM pg_policies WHERE schemaname=current_schema() AND policyname='template_heads_backfill'`).Scan(&backfillPolicies).Error
	}))
	require.Zero(t, backfillPolicies, "no migration-only policy survives commit")
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		var secured bool
		if err := tx.Raw(`SELECT bool_and(relrowsecurity AND relforcerowsecurity) FROM pg_class WHERE oid IN('pharmacy_catalogue_template_revisions'::regclass,'pharmacy_catalogue_template_heads'::regclass)`).Scan(&secured).Error; err != nil {
			return err
		}
		require.True(t, secured, "both runtime tables retain forced RLS after migration")
		var invisible int64
		if err := tx.Table("pharmacy_catalogue_template_heads").Count(&invisible).Error; err != nil {
			return err
		}
		require.Zero(t, invisible, "the app role without a verified outlet subject cannot see backfilled rows")
		return nil
	}))

}

func TestCatalogueTemplateListProjectionFailureRollsBackReceiptAuditAndRetry(t *testing.T) {
	r, db := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	product, id, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST atomic projection")).Code)
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_template_projection_failure", SQL: `CREATE FUNCTION test_template_projection_failure() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'synthetic projection unavailable';END$$;CREATE TRIGGER test_template_projection_failure BEFORE INSERT ON pharmacy_catalogue_template_heads FOR EACH ROW EXECUTE FUNCTION test_template_projection_failure();`}}))
	path := catalogueTemplatePath(id) + "/revisions/" + command
	refused := do(r, "PUT", path, "editor", catalogueTemplateBody(product, 0))
	require.Equal(t, 500, refused.Code, refused.Body.String())
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		for _, query := range []string{`SELECT count(*) FROM pharmacy_catalogue_template_revisions WHERE id=?`, `SELECT count(*) FROM audit_events WHERE resource_type='pharmacy_catalogue_template_revisions' AND resource_id=?`} {
			var count int64
			if err := tx.Raw(query, command).Scan(&count).Error; err != nil {
				return err
			}
			require.Zero(t, count)
		}
		return nil
	}))
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_template_projection_recovered", SQL: `DROP TRIGGER test_template_projection_failure ON pharmacy_catalogue_template_heads;DROP FUNCTION test_template_projection_failure();`}}))
	recovered := do(r, "PUT", path, "editor", catalogueTemplateBody(product, 0))
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, recovered.Body.String(), do(r, "PUT", path, "editor", catalogueTemplateBody(product, 0)).Body.String())
	listed := do(r, "GET", templateCollection(), "editor", "")
	require.Equal(t, 200, listed.Code, listed.Body.String())
	var page templateCollectionPage
	require.NoError(t, json.Unmarshal(listed.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.JSONEq(t, recovered.Body.String(), string(page.Data[0]))
}

func TestCatalogueTemplateListUpgradeRejectsSourcePolicyDrift(t *testing.T) {
	module := pharmacy.New()
	prior := pharmacyBeforeTemplateHeads{module}
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{ProductionOwner: true, Modules: []platform.Module{prior}})
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_template_projection_prior_policy_drift", SQL: `ALTER POLICY operating_choice_purpose ON pharmacy_catalogue_template_revisions USING(true)WITH CHECK(true);`}}))
	require.ErrorContains(t, db.Migrate(t.Context(), module.Migrations()[len(prior.Migrations()):]), "existing pharmacy operating/hospital authority metadata changed")
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		var exists bool
		if err := tx.Raw(`SELECT to_regclass('pharmacy_catalogue_template_heads')IS NOT NULL`).Scan(&exists).Error; err != nil {
			return err
		}
		require.False(t, exists, "a refused predecessor cannot create or grant the new projection")
		return nil
	}))
}
