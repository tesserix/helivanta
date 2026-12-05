package pharmacy_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestRevokedRetailLicenceCannotAuthorizeStatusQuoteOrSale(t *testing.T) {
	w := newSaleWorld(t, true)
	product := w.product(t, "TEST-REVOKED-LICENCE", "none")
	w.shelve(t, product, "2028-06-30", 13000, 10)
	quote := fmt.Sprintf(`{"lines":[{"product_id":%q,"quantity_units":1}]}`, product)
	require.Equal(t, http.StatusOK, do(w.r, "POST", salePath("/quote"), "pharmacist", quote).Code)

	// Arrange a retained revocation under the owning outlet's real database guards.
	require.NoError(t, w.db.WithTenant(tenantdb.WithActor(t.Context(), "user-pharmacist"), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.pharmacy_subject','user-pharmacist',true),set_config('app.pharmacy_outlet',?,true),set_config('app.pharmacy_id',?,true)`, pharmaOutlet, pharmaOrganization).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO pharmacy_licence_revocations(tenant_id,outlet_id,licence_id,id,actor_subject,reason,revoked_at)
		 SELECT tenant_id,outlet_id,id,?,'user-pharmacist','TEST revoked authority','2026-11-01T00:00:00Z'
		 FROM pharmacy_outlet_licences WHERE tenant_id=? AND outlet_id=?`, uuid.Must(uuid.NewV7()), testutil.TenantA, pharmaOutlet).Error
	}))

	status := do(w.r, "GET", licencePath("/licence-status"), "pharmacist", "")
	require.Equal(t, http.StatusOK, status.Code, status.Body.String())
	require.Contains(t, status.Body.String(), `"in_force":false`)
	denied := do(w.r, "POST", salePath("/quote"), "pharmacist", quote)
	require.Equal(t, http.StatusConflict, denied.Code, denied.Body.String())
	code, _, body := w.sell(t, cashSale(product, 1, 1300, 1300))
	require.Equal(t, http.StatusConflict, code, body)
	units, _ := w.available(t, product)
	require.EqualValues(t, 10, units, "refused sale preserves stock")

	w.licence(t)
	status = do(w.r, "GET", licencePath("/licence-status"), "pharmacist", "")
	require.Equal(t, http.StatusOK, status.Code, status.Body.String())
	require.Contains(t, status.Body.String(), `"in_force":true`, "a separately reviewed eligible licence still qualifies")
	code, _, body = w.sell(t, cashSale(product, 1, 1300, 1300))
	require.Equal(t, http.StatusCreated, code, body)
}

func TestRetailLicenceCheckHoldsTheRevocationSourceLock(t *testing.T) {
	w := newSaleWorld(t, true)
	check := func(tx *gorm.DB) error {
		return tx.Exec(`SELECT set_config('app.pharmacy_subject','user-pharmacist',true),set_config('app.pharmacy_outlet',?,true),set_config('app.pharmacy_id',?,true)`, pharmaOutlet, pharmaOrganization).Error
	}
	var licence struct{ ID uuid.UUID }
	require.NoError(t, w.db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		if err := check(tx); err != nil {
			return err
		}
		if err := tx.Table("pharmacy_outlet_licences").Select("id").Where("tenant_id=? AND outlet_id=?", testutil.TenantA, pharmaOutlet).Take(&licence).Error; err != nil {
			return err
		}
		var eligible bool
		if err := tx.Raw(`SELECT pharmacy_outlet_retail_licence_in_force(?,?,?::date)`, testutil.TenantA, pharmaOutlet, "2026-11-01").Scan(&eligible).Error; err != nil {
			return err
		}
		require.True(t, eligible)
		return w.db.WithTenant(t.Context(), testutil.TenantA, func(other *gorm.DB) error {
			var acquired bool
			if err := other.Raw(`SELECT pg_try_advisory_xact_lock(hashtextextended(?,0))`, testutil.TenantA+":pharmacy-licence:"+pharmaOutlet+":"+licence.ID.String()).Scan(&acquired).Error; err != nil {
				return err
			}
			require.False(t, acquired, "revocation cannot overtake an already admitted licence check")
			return nil
		})
	}))
}
