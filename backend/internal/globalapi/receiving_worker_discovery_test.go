package globalapi

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const receivingDirectory = "/v1/iam/me/pharmacy-receiving-locations"

type receivingLocationPage struct {
	Data []iam.OperatingDutyLocationChoice `json:"data"`
	Page struct {
		HasMore    bool    `json:"has_more"`
		NextCursor *string `json:"next_cursor"`
	} `json:"page"`
}

func receivingLocations(t *testing.T, f pharmacyReceiverFixture, path, actor string) receivingLocationPage {
	t.Helper()
	var page receivingLocationPage
	require.NoError(t, json.Unmarshal([]byte(f.call("GET", path, actor, nil, 200)), &page))
	return page
}

func TestReceivingWorkerDiscoversOnlyCurrentNamedOutletsWithoutStockEffects(t *testing.T) {
	f := newPharmacyReceiverFixture(t)
	require.Empty(t, receivingLocations(t, f, receivingDirectory, "receiver").Data, "an unapproved duty creates no choice")
	f.activate(t)
	firstDuty := strings.TrimPrefix(f.duty, "/v1/iam/operating-duties/")
	f.duty = "/v1/iam/operating-duties/" + v7()
	f.input.Scope.LocationID = uuid.MustParse(f.sibling)
	f.activate(t)
	secondDuty := strings.TrimPrefix(f.duty, "/v1/iam/operating-duties/")
	// An acknowledged stocktake duty must never become a receiving choice.
	f.duty = "/v1/iam/operating-duties/" + v7()
	f.input.TemplateKey = "pharmacy.stocktake_reader.v1"
	f.activate(t)
	first := receivingLocations(t, f, receivingDirectory+"?limit=1", "receiver")
	require.Len(t, first.Data, 1)
	require.True(t, first.Page.HasMore)
	require.NotNil(t, first.Page.NextCursor)
	require.Equal(t, firstDuty, first.Data[0].DutyID.String())
	require.Equal(t, f.outlet, first.Data[0].LocationID.String())
	for _, actor := range []string{"owner", "foreign"} {
		require.Empty(t, receivingLocations(t, f, receivingDirectory, actor).Data, "ownership is not a duty")
		f.call("GET", receivingDirectory+"?cursor="+url.QueryEscape(*first.Page.NextCursor), actor, nil, 400)
	}
	f.call("GET", "/v1/iam/me/pharmacy-stocktake-locations?cursor="+url.QueryEscape(*first.Page.NextCursor), "receiver", nil, 400)
	second := receivingLocations(t, f, receivingDirectory+"?limit=1&cursor="+url.QueryEscape(*first.Page.NextCursor), "receiver")
	require.Len(t, second.Data, 1)
	require.False(t, second.Page.HasMore)
	require.Nil(t, second.Page.NextCursor)
	require.Equal(t, secondDuty, second.Data[0].DutyID.String())
	require.Equal(t, f.sibling, second.Data[0].LocationID.String())
	require.Equal(t, "TEST TEST-RX-MAIN", first.Data[0].LocationName)
	require.Equal(t, "TEST TEST-RX-SIBLING", second.Data[0].LocationName)
	for _, row := range []iam.OperatingDutyLocationChoice{first.Data[0], second.Data[0]} {
		require.Equal(t, testutil.TenantA, row.OwnerTenantID.String())
		require.Equal(t, f.pharmacy, row.EmployerID.String())
		require.Equal(t, "TEST Independent Pharmacy", row.EmployerName)
		require.Equal(t, "IN", row.CountryCode)
		require.Equal(t, "Asia/Kolkata", row.TimeZone)
		require.Equal(t, "pharmacy.inventory_receiver.v1", row.TemplateKey)
		require.Equal(t, "Outlet receiving and stock history", row.TemplateLabel)
		require.Equal(t, []string{"pharmacy.stock.read", "pharmacy.stock.receive", "drugmaster.stock_reference.read"}, row.AssignedPermissions)
		require.EqualValues(t, 2, row.SnapshotVersion)
		require.EqualValues(t, 1, row.AuthorityEpoch)
	}
	f.ownerOutletTx(t, func(tx *gorm.DB) error {
		var n int64
		if err := tx.Table("pharmacy_stock_movements").Count(&n).Error; err != nil {
			return err
		}
		require.Zero(t, n, "duty setup and discovery do not move stock")
		return nil
	})
	siblingScope := f
	siblingScope.outlet = f.sibling
	siblingScope.ownerOutletTx(t, func(tx *gorm.DB) error {
		var n int64
		if err := tx.Table("pharmacy_stock_movements").Count(&n).Error; err != nil {
			return err
		}
		require.Zero(t, n, "choosing either named outlet has no stock effect")
		return nil
	})
	require.Empty(t, f.audits(t), "directory reads do not execute stock operations")
	require.NoError(t, f.db.WithTenant(tenantdb.WithActor(t.Context(), "user-owner"), testutil.TenantA, func(tx *gorm.DB) error {
		var n int64
		if err := tx.Raw(`SELECT count(*) FROM audit_events WHERE tenant_id=? AND actor_subject='user-receiver' AND action='iam.operating.location_read' AND resource_id IN ?`, testutil.TenantA, []string{firstDuty, secondDuty}).Scan(&n).Error; err != nil {
			return err
		}
		require.EqualValues(t, 2, n, "both named disclosures are audited against the exact duty")
		return nil
	}))
}

func TestReceivingWorkerRechecksCurrentStaffGraphAndRevocation(t *testing.T) {
	f := newPharmacyReceiverFixture(t)
	f.activate(t)
	require.Len(t, receivingLocations(t, f, receivingDirectory, "receiver").Data, 1)
	f.checks.down.Store(true)
	denied := f.call("GET", receivingDirectory, "receiver", nil, 503)
	require.NotContains(t, denied, "TEST Independent Pharmacy")
	f.checks.down.Store(false)
	require.Len(t, receivingLocations(t, f, receivingDirectory, "receiver").Data, 1)
	f.call("PUT", f.duty+"/commands/"+v7(), "owner", iam.OperatingDutyDecisionInput{ExpectedVersion: 3, Decision: "revoke", Reason: "TEST end receiving assignment"}, 201)
	require.Empty(t, receivingLocations(t, f, receivingDirectory, "receiver").Data)
	f.duty = "/v1/iam/operating-duties/" + v7()
	f.activate(t)
	staff := "/v1/workforce/pharmacies/" + f.pharmacy + "/staff/" + f.staff + "?directory_context=v1"
	f.call("PUT", staff, "owner", map[string]any{"employee_code": "TEST-PH-RX", "display_name": "TEST Changed Receiver", "job_category": "pharmacist", "employment_status": "active", "expected_version": 1, "directory_context_version": "v1"}, 200)
	require.Empty(t, receivingLocations(t, f, receivingDirectory, "receiver").Data, "an old Staff basis cannot disclose the outlet")
}

func TestReceivingWorkerRequiresExactAccountAndBoundedQuery(t *testing.T) {
	f := newPharmacyReceiverFixture(t)
	f.activate(t)
	for _, headers := range []map[string][]string{
		{},
		{"X-Helivanta-Expected-Tenant": {testutil.TenantB}, "X-Helivanta-Expected-Subject": {"user-receiver"}},
		{"X-Helivanta-Expected-Tenant": {testutil.TenantA}, "X-Helivanta-Expected-Subject": {"user-owner"}},
		{"X-Helivanta-Expected-Tenant": {testutil.TenantA, testutil.TenantA}, "X-Helivanta-Expected-Subject": {"user-receiver"}},
		{"X-Helivanta-Expected-Tenant": {testutil.TenantA}, "X-Helivanta-Expected-Subject": {"user-receiver", "user-receiver"}},
	} {
		request := httptest.NewRequest("GET", receivingDirectory, nil)
		request.Header.Set("Authorization", "Bearer receiver")
		for key, values := range headers {
			for _, value := range values {
				request.Header.Add(key, value)
			}
		}
		response := httptest.NewRecorder()
		f.handler.ServeHTTP(response, request)
		require.Equal(t, 409, response.Code)
		require.NotContains(t, response.Body.String(), "TEST Independent Pharmacy")
	}
	for _, query := range []string{"?limit=21", "?limit=1&limit=2", "?outlet=" + f.outlet, "?subject=user-owner", "?", "?cursor="} {
		f.call("GET", receivingDirectory+query, "receiver", nil, 400)
	}
}

func TestReceivingWorkerWithholdsNamesWhenAuditFailsOrCredentialsEnd(t *testing.T) {
	f := newPharmacyReceiverFixture(t)
	f.activate(t)
	require.NoError(t, f.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_receiving_location_audit", SQL: `CREATE FUNCTION test_receiving_location_audit()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action='iam.operating.location_read'THEN RAISE EXCEPTION 'TEST audit unavailable';END IF;RETURN NEW;END$$;CREATE TRIGGER test_receiving_location_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_receiving_location_audit();`}}))
	denied := f.call("GET", receivingDirectory, "receiver", nil, 503)
	require.NotContains(t, denied, "TEST Independent Pharmacy")
	require.NotContains(t, denied, "TEST TEST-RX-MAIN")
	require.NoError(t, f.db.WithSystem(f.ctx, func(tx *gorm.DB) error {
		return iam.NewRevocationChecker(f.db).RevokeTx(tx, "user-receiver", time.Now().UTC().Truncate(time.Microsecond), "sign_out", "user-receiver")
	}))
	require.Contains(t, f.call("GET", receivingDirectory, "receiver", nil, 401), "credentials_revoked")
}
