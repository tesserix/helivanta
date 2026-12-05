package globalapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/internal/modules/workspace"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

func TestLicenceRevocationReplayRequiresAnAuditedReceipt(t *testing.T) {
	s := newLicenceRevocationFixture(t)
	f, commandPath, input := s.operating, s.commandPath, s.input
	original := f.call("PUT", commandPath, "owner", input, 201)
	require.JSONEq(t, original, f.call("GET", commandPath, "owner", nil, 200))
	require.NoError(t, f.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_licence_revocation_receipt_audit_failure", SQL: `CREATE FUNCTION test_licence_revocation_receipt_audit_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.resource_type='pharmacy_licence_revocations' AND NEW.action='licence_revocation_read' THEN RAISE EXCEPTION 'TEST private receipt audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER test_licence_revocation_receipt_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_licence_revocation_receipt_audit_failure();`}}))
	for _, method := range []string{"GET", "PUT"} {
		var body any
		if method == "PUT" {
			body = input
		}
		denied := f.call(method, commandPath, "owner", body, 503)
		require.NotContains(t, denied, input.Reason)
		require.NotContains(t, denied, "private receipt audit unavailable")
	}
	require.NoError(t, f.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_licence_revocation_receipt_audit_restore", SQL: `DROP TRIGGER test_licence_revocation_receipt_audit_failure ON audit_events;`}}))
	require.JSONEq(t, original, f.call("PUT", commandPath, "owner", input, 200))
	require.JSONEq(t, original, f.call("GET", commandPath, "owner", nil, 200))
	s.requireRetainedRows(t, 1)
}

type licenceRevocationFixture struct {
	operating                            operatingDutyFixture
	organization, outlet                 uuid.UUID
	outletPath, licencePath, commandPath string
	input                                suppliertrade.PharmacyLicenceRevocationInput
}

func newLicenceRevocationFixture(t *testing.T) licenceRevocationFixture {
	t.Helper()
	f := newOperatingDutyFixtureWithOwners(t, nil, pharmacy.New(), workspace.New())
	organization, outlet, licence, command := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	root := "/v1/pharmacy/pharmacies/" + organization.String()
	path := root + "/outlets/" + outlet.String()
	f.call("PUT", root, "owner", map[string]any{"code": "TEST-REVOCATION", "name": "TEST Retail Revocation", "ownership_type": "independent"}, 200)
	f.call("PUT", path, "owner", map[string]any{"code": "TEST-REVOCATION", "name": "TEST Retail Premise", "country_code": "IN", "timezone": "Asia/Kolkata"}, 200)
	f.call("PUT", path+"/access/user-owner", "owner", map[string]any{"level": "editor"}, 200)
	licencePath := path + "/licences/" + licence.String()
	f.call("PUT", licencePath, "owner", map[string]any{"licence_kind": "retail", "form_label": "TEST synthetic form", "licence_number": "TEST-REVOCATION", "issuing_authority": "TEST evidence only", "valid_from": "2026-01-01", "valid_until": "2030-12-31", "pharmacist_name": "TEST Unverified Professional", "pharmacist_registration": "TEST-NOT-A-PROFESSIONAL-SOURCE"}, 201)

	return licenceRevocationFixture{operating: f, organization: organization, outlet: outlet, outletPath: path, licencePath: licencePath, commandPath: licencePath + "/revocations/" + command.String(), input: suppliertrade.PharmacyLicenceRevocationInput{Reason: "TEST retained withdrawal evidence"}}
}

func (s licenceRevocationFixture) requireRetainedRows(t *testing.T, expected int64) {
	t.Helper()
	require.NoError(t, s.operating.db.WithTenant(tenantdb.WithActor(t.Context(), "user-owner"), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.pharmacy_subject','user-owner',true),set_config('app.pharmacy_outlet',?,true),set_config('app.pharmacy_id',?,true)`, s.outlet, s.organization).Error; err != nil {
			return err
		}
		var n int64
		if err := tx.Table("pharmacy_licence_revocations").Where("tenant_id=? AND outlet_id=?", testutil.TenantA, s.outlet).Count(&n).Error; err != nil {
			return err
		}
		require.Equal(t, expected, n)
		if err := tx.Table("audit_events").Where("tenant_id=? AND resource_type='pharmacy_licence_revocations' AND action='insert'", testutil.TenantA).Count(&n).Error; err != nil {
			return err
		}
		require.Equal(t, expected, n, "each retained revocation has exactly one insertion audit")
		return nil
	}))
}

func TestLicenceRevocationAuditFailureRollsBackAndRecoversTheOriginalCommand(t *testing.T) {
	s := newLicenceRevocationFixture(t)
	f := s.operating
	require.NoError(t, f.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_licence_revocation_write_audit_failure", SQL: `CREATE FUNCTION test_licence_revocation_write_audit_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.resource_type='pharmacy_licence_revocations' AND NEW.action='insert' THEN RAISE EXCEPTION 'TEST private revocation audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER test_licence_revocation_write_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_licence_revocation_write_audit_failure();`}}))
	denied := f.call("PUT", s.commandPath, "owner", s.input, 503)
	require.NotContains(t, denied, s.input.Reason)
	require.NotContains(t, denied, "private revocation audit unavailable")
	s.requireRetainedRows(t, 0)
	f.call("GET", s.commandPath, "owner", nil, 404)
	require.NoError(t, f.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_licence_revocation_write_audit_restore", SQL: `DROP TRIGGER test_licence_revocation_write_audit_failure ON audit_events;`}}))
	original := f.call("PUT", s.commandPath, "owner", s.input, 201)
	require.JSONEq(t, original, f.call("GET", s.commandPath, "owner", nil, 200))
	require.JSONEq(t, original, f.call("PUT", s.commandPath, "owner", s.input, 200))
	s.requireRetainedRows(t, 1)
}

func TestLicenceRevocationReceiptRechecksActorScopeAndCredential(t *testing.T) {
	s := newLicenceRevocationFixture(t)
	f := s.operating
	original := f.call("PUT", s.commandPath, "owner", s.input, 201)
	f.call("PUT", s.commandPath, "owner", suppliertrade.PharmacyLicenceRevocationInput{Reason: "TEST changed intent"}, 409)
	f.call("POST", "/v1/iam/members", "owner", map[string]any{"subject": "user-reviewer", "role_key": "pharmacy_owner"}, 202)
	f.call("PUT", s.outletPath+"/access/user-reviewer", "owner", map[string]any{"level": "editor"}, 200)
	reviewer := f.principal
	reviewer.Subject = "user-reviewer"
	require.Eventually(t, func() bool {
		return iam.NewSourceAdministrationGuard(f.db, f.graph).WithSourceAdministration(t.Context(), reviewer, pharmacy.PermLicenceReview, func(context.Context) error { return nil }) == nil
	}, 20*time.Second, 100*time.Millisecond)
	for _, actor := range []string{"reviewer", "receiver", "foreign"} {
		status := 403
		if actor == "reviewer" {
			status = 404
		}
		hidden := f.call("GET", s.commandPath, actor, nil, status)
		require.NotContains(t, hidden, s.input.Reason)
	}
	f.call("PUT", s.commandPath, "reviewer", s.input, 409)
	second := uuid.Must(uuid.NewV7()).String()
	other := strings.Replace(s.outletPath, s.outlet.String(), second, 1)
	f.call("PUT", other, "owner", map[string]any{"code": "TEST-OTHER", "name": "TEST Other Retail Premise", "country_code": "IN", "timezone": "Asia/Kolkata"}, 200)
	f.call("PUT", other+"/access/user-owner", "owner", map[string]any{"level": "editor"}, 200)
	for _, method := range []string{"GET", "PUT"} {
		var input any
		if method == "PUT" {
			input = s.input
		}
		denied := f.call(method, strings.Replace(s.commandPath, s.outlet.String(), second, 1), "owner", input, 404)
		require.NotContains(t, denied, s.input.Reason)
	}
	for _, method := range []string{"GET", "PUT"} {
		req := httptest.NewRequest(method, s.commandPath, strings.NewReader(`{"reason":"TEST retained withdrawal evidence"}`))
		req.Header.Set("Authorization", "Bearer owner")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Helivanta-Expected-Tenant", testutil.TenantA)
		req.Header.Set("X-Helivanta-Expected-Subject", "user-reviewer")
		response := httptest.NewRecorder()
		f.handler.ServeHTTP(response, req)
		require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), "session_changed")
		require.NotContains(t, response.Body.String(), s.input.Reason)
	}

	for _, expected := range [][]string{{""}, {"user-owner", "user-owner"}, {"user-owner", "user-reviewer"}} {
		for _, method := range []string{"GET", "PUT"} {
			req := httptest.NewRequest(method, s.commandPath, strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer owner")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Helivanta-Expected-Tenant", testutil.TenantA)
			for _, subject := range expected {
				req.Header.Add("X-Helivanta-Expected-Subject", subject)
			}
			response := httptest.NewRecorder()
			f.handler.ServeHTTP(response, req)
			require.Equal(t, 409, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), "session_changed")
			require.NotContains(t, response.Body.String(), s.input.Reason)
		}
	}
	legacy := httptest.NewRequest("GET", s.commandPath, nil)
	legacy.Header.Set("Authorization", "Bearer owner")
	legacyResponse := httptest.NewRecorder()
	f.handler.ServeHTTP(legacyResponse, legacy)
	require.Equal(t, 200, legacyResponse.Code, legacyResponse.Body.String())
	require.JSONEq(t, original, legacyResponse.Body.String())
	require.JSONEq(t, original, f.call("GET", s.commandPath, "owner", nil, 200))
	require.NoError(t, f.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return iam.NewRevocationChecker(f.db).RevokeTx(tx, "user-owner", time.Now().UTC(), "sign_out", "user-owner")
	}))
	for _, method := range []string{"GET", "PUT"} {
		var input any
		if method == "PUT" {
			input = s.input
		}
		denied := f.call(method, s.commandPath, "owner", input, 401)
		require.Contains(t, denied, "session_changed")
		require.NotContains(t, denied, s.input.Reason)
	}
	s.requireRetainedRows(t, 1)
}
