package pharmacy_test

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // external test importing its own module
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestConsumptionEvidenceDistinguishesNoRecordedSalesFromMissingProduct(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	product, _, _ := stockFixture(t, r)
	date := time.Now().In(time.FixedZone("IST", 19800)).Format(time.DateOnly)
	path := outletPath("/catalogue/reorder-products/" + product + "/consumption?from=" + date + "&through=" + date)
	response := do(r, "GET", path, "editor", "")
	require.Equal(t, 200, response.Code, response.Body.String())
	var body struct {
		Product struct {
			ID string `json:"id"`
		} `json:"product"`
		SaleUnits     string `json:"sale_units"`
		Returns       string `json:"customer_return_units"`
		Dispatch      string `json:"supplier_dispatch_units"`
		MovementCount int64  `json:"movement_count"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, product, body.Product.ID)
	require.Equal(t, "0", body.SaleUnits)
	require.Equal(t, "0", body.Returns)
	require.Equal(t, "0", body.Dispatch)
	require.Zero(t, body.MovementCount)
	missing := outletPath("/catalogue/reorder-products/" + uuid.Must(uuid.NewV7()).String() + "/consumption?from=" + date + "&through=" + date)
	require.Equal(t, 404, do(r, "GET", missing, "editor", "").Code)
}

func TestConsumptionEvidenceKeepsSalesAndQuarantinedReturnsSeparate(t *testing.T) {
	w := newSaleWorld(t, true)
	product := w.product(t, "TEST-CONSUMPTION", "none")
	w.shelve(t, product, "2028-06-30", 12500, 20)
	sale := w.soldSale(t, product, 3, 3750)
	code, _, raw := w.returnUnits(t, returnBody(sale, 1, w.quarantine, 1250))
	require.Equal(t, 201, code, raw)
	date := time.Now().In(time.FixedZone("IST", 19800)).Format(time.DateOnly)
	path := outletPath("/catalogue/reorder-products/" + product + "/consumption?from=" + date + "&through=" + date)
	response := do(w.r, "GET", path, "stocker", "")
	require.Equal(t, 200, response.Code, response.Body.String())
	var body pharmacy.ConsumptionEvidence
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, "3", body.SaleUnits)
	require.Equal(t, "1", body.CustomerReturnUnits)
	require.Equal(t, "0", body.SupplierDispatchUnits)
	require.Equal(t, int64(2), body.MovementCount)
	require.Equal(t, product, body.Product.ID.String())
	require.Equal(t, "capsule", body.Product.UnitOfIssue)
	require.Equal(t, date, body.LocalDate)
	require.Equal(t, body.ObservedAt, body.WindowEndAt, "today is an explicitly partial window")
	require.NotContains(t, response.Body.String(), "TEST Ravi")
	require.NotContains(t, response.Body.String(), "invoice_number")
	start, err := time.Parse(time.RFC3339Nano, body.WindowStartAt)
	require.NoError(t, err)
	end, err := time.Parse(time.RFC3339Nano, body.WindowEndAt)
	require.NoError(t, err)
	require.NoError(t, w.db.WithTenant(tenantdb.WithActor(t.Context(), "user-stocker"), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.pharmacy_subject','user-stocker',true),set_config('app.pharmacy_outlet',?,true),set_config('app.pharmacy_id',?,true)", pharmaOutlet, pharmaOrganization).Error; err != nil {
			return err
		}
		var raw []byte
		if err := tx.Raw("EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+pharmacy.ConsumptionTotalsSQL, sql.Named("tenant", testutil.TenantA), sql.Named("outlet", pharmaOutlet), sql.Named("product", product), sql.Named("start", start), sql.Named("end", end)).Row().Scan(&raw); err != nil {
			return err
		}
		var plan []map[string]any
		if err := json.Unmarshal(raw, &plan); err != nil {
			return err
		}
		require.Len(t, plan, 1)
		t.Logf("Actual owner-query small-fixture PostgreSQL plan: %s", raw)
		return nil
	}))
	previous := time.Now().In(time.FixedZone("IST", 19800)).AddDate(0, 0, -1).Format(time.DateOnly)
	response = do(w.r, "GET", outletPath("/catalogue/reorder-products/"+product+"/consumption?from="+previous+"&through="+previous), "stocker", "")
	require.Equal(t, 200, response.Code, response.Body.String())
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, "0", body.SaleUnits)
	require.Equal(t, "0", body.CustomerReturnUnits)
}

func TestConsumptionEvidenceDeniesInvalidWindowsScopeAndAuditFailure(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	product, _, _ := stockFixture(t, r)
	root := outletPath("/catalogue/reorder-products/" + product + "/consumption")
	date := time.Now().In(time.FixedZone("IST", 19800)).Format(time.DateOnly)
	valid := root + "?from=" + date + "&through=" + date
	for _, actor := range []string{"foreign", "sibling"} {
		require.Equal(t, 404, do(r, "GET", valid, actor, "").Code, actor)
	}
	require.Equal(t, 403, do(r, "GET", valid, "denied", "").Code)
	for _, query := range []string{"", "?from=" + date, "?from=2026-02-30&through=" + date, "?from=2026-01-02&through=2026-01-01", "?from=2026-01-01&through=2026-04-01", "?from=9999-01-01&through=9999-01-01", "?from=" + date + "&through=" + date + "&from=" + date, "?from=" + date + "&through=" + date + "&tenant_id=ignored"} {
		require.Equal(t, 400, do(r, "GET", root+query, "editor", "").Code, query)
	}
	pharmacy.SetReadRecordFault(t)
	response := do(r, "GET", valid, "editor", "")
	require.Equal(t, 503, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), "consumption_evidence_unavailable")
	require.NotContains(t, response.Body.String(), "sale_units")
}
