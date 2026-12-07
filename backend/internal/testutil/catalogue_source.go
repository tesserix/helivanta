package testutil

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/drugmaster"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// CatalogueSourceModule wires the real published medicine owner into integration fixtures.
func CatalogueSourceModule() platform.Module { return drugmaster.New() }

// PublishCatalogueSource independently stages and approves a synthetic fixture release.
func PublishCatalogueSource(t *testing.T, db *tenantdb.DB, status string) {
	t.Helper()
	var database string
	require.NoError(t, db.WithSystem(t.Context(), func(tx *gorm.DB) error { return tx.Raw("SELECT current_database()").Scan(&database).Error }))
	stager, err := tenantdb.OpenRuntime(t.Context(), testinfra.DrugStagerDSN(t, database))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stager.Close()) })
	approver, err := tenantdb.OpenRuntime(t.Context(), testinfra.DrugApproverDSN(t, database))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, approver.Close()) })
	from := "2020-01-01"
	if status != "active" {
		location, err := time.LoadLocation("Asia/Kolkata")
		require.NoError(t, err)
		from = time.Now().In(location).Format(time.DateOnly)
	}
	raw := []byte(fmt.Sprintf(`{"country":"IN","source":{"name":"TEST-source","licence_ref":"TEST-LICENCE","version":%q},"molecules":[{"inn_name":"Testmolecule"}],"formulations":[{"code":"TEST-CAPSULE","valid_from":"2020-01-01","label":"TEST 500 mg capsule","dose_form":"capsule","route":"oral","regulatory_class":"H","ndps":false,"teleconsult_prescribable":true,"ingredients":[{"molecule":"Testmolecule","strength_value":500,"strength_unit":"mg"}]}],"products":[{"code":"TEST-PACK","formulation":"TEST-CAPSULE","valid_from":%q,"brand_name":"TEST Stock","manufacturer":"TEST Manufacturer","pack_size":10,"unit_of_issue":"capsule","gtin":"8901234567890","hsn_code":"30041010","status":%q}]}`, status, from, status))
	id, err := drugmaster.Stage(t.Context(), stager, raw, "TEST-catalogue-author")
	require.NoError(t, err)
	require.NoError(t, drugmaster.Decide(t.Context(), approver, id, raw, "TEST-catalogue-reviewer", true, "TEST independently reviewed source"))
}
