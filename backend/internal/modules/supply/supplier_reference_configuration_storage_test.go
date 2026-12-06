package supply_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply"                         //nolint:depguard // Own module API acceptance.
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical configuration contract.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestSupplierReferenceConfigurationAPIKeepsPrivateHistoryAndDutySeparation(t *testing.T) {
	for _, product := range []string{"supply", "pharmacy"} {
		t.Run(product, func(t *testing.T) { testReferenceConfigurationAPI(t, product) })
	}
}

func testReferenceConfigurationAPI(t *testing.T, product string) {
	t.Helper()
	organization, location, id := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	staff, link, duty := uuid.New(), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	kind := "supplier"
	if product == "pharmacy" {
		kind = "pharmacy"
	}
	down := false
	labelsDown, labelsForeign := false, false
	labels := referenceWorkplaceSource(func(_ context.Context, scope authz.OperatingLocationScope) (authz.OperatingLocationReference, error) {
		if labelsDown {
			return authz.OperatingLocationReference{}, authz.ErrScopedAuthorizationUnavailable
		}
		if labelsForeign {
			scope.LocationID = uuid.Must(uuid.NewV7())
		}
		return authz.OperatingLocationReference{Scope: scope, EmployerVersion: 1, LocationVersion: 1, Country: "IN", EmployerName: "TEST Named Employer", LocationName: "TEST Named Workplace", LocationCode: "TEST-LOC", TimeZone: "Asia/Kolkata"}, nil
	})
	engine, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Tokens: map[string]string{"configurator": testutil.TenantA, "other": testutil.TenantA, "reader": testutil.TenantA, "sender": testutil.TenantA, "foreign": testutil.TenantB}, Modules: []platform.Module{referenceWorkplaceModule{Module: supply.New(), source: labels}}, OperatingAuthorizer: func(db *tenantdb.DB) authz.OperatingScopeAuthorizer {
		return referenceRowAuthority(func(ctx context.Context, request authz.OperatingScopeRequest, action func(context.Context, authz.OperatingScopeGrant) error) error {
			if down {
				return authz.ErrScopedAuthorizationUnavailable
			}
			if request.Principal.TenantID != testutil.TenantA || request.EmployerKind != kind || request.EmployerID != organization || request.LocationID != location {
				return authz.ErrScopedCommandDenied
			}
			if request.Principal.Subject != "user-configurator" && request.Principal.Subject != "user-other" && request.Permission != supply.PermSupplierConnectionSelect {
				return authz.ErrScopedCommandDenied
			}
			return db.WithGuardedTenantCommand(ctx, testutil.TenantA, time.Now().Add(5*time.Second), func(*gorm.DB) error { return nil }, func(current context.Context) error {
				return action(current, authz.OperatingScopeGrant{Scope: authz.OperatingLocationScope{TenantID: testutil.TenantA, EmployerKind: kind, EmployerID: organization, LocationID: location}, Permission: request.Permission, DutyID: duty, SnapshotVersion: 2, AuthorityEpoch: 1, Identity: authz.IndependentStaffReference{StaffID: staff, LinkID: link, StaffVersion: 1, LinkVersion: 2}})
			})
		})
	}})
	collection := "/v1/supply/stock-owners/" + product + "/organizations/" + organization.String() + "/locations/" + location.String() + "/supplier-reference-connections"
	root := collection + "/" + id.String()
	workplace := strings.Replace(collection, "supplier-reference-connections", "supplier-reference-workplace", 1)
	call := func(method, path, token string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		var raw []byte
		if body != nil {
			var err error
			raw, err = json.Marshal(body)
			require.NoError(t, err)
		}
		request := httptest.NewRequest(method, path, bytes.NewReader(raw))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		tenant := testutil.TenantA
		if token == "foreign" {
			tenant = testutil.TenantB
		}
		request.Header.Set("X-Helivanta-Expected-Tenant", tenant)
		request.Header.Set("X-Helivanta-Expected-Subject", "user-"+token)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		require.Equal(t, status, response.Code, response.Body.String())
		return response
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	input := supplycontract.SupplierReferenceConnectionInput{Synthetic: true, ExpectedVersion: 0, Name: "TEST private configuration", Endpoint: "http://127.0.0.1:12345", Status: "active", Reason: "TEST separately reviewed operator configuration", ValidFrom: at.Add(-time.Minute), ExpiresAt: at.Add(time.Hour)}
	read := func(response *httptest.ResponseRecorder) supplycontract.SupplierReferenceConnectionConfiguration {
		t.Helper()
		require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		var value supplycontract.SupplierReferenceConnectionConfiguration
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &value))
		require.Equal(t, id, value.ID)
		require.True(t, value.Synthetic)
		require.Equal(t, input.Endpoint, value.Endpoint)
		for _, private := range []string{"credential_reference", "synthetic-test/", "actor_subject", "actor_staff_id", "configuration_sha256", input.Reason, "user-configurator", staff.String()} {
			require.NotContains(t, response.Body.String(), private)
		}
		return value
	}
	for _, actor := range []string{"configurator", "reader", "sender"} {
		response := call(http.MethodGet, workplace, actor, nil, 200)
		require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		var context supplycontract.SupplierReferenceWorkplace
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &context))
		require.Equal(t, organization, context.SourceOrganizationID)
		require.Equal(t, location, context.SourceLocationID)
		require.Equal(t, "TEST Named Employer", context.OrganizationName)
		require.Equal(t, "TEST Named Workplace", context.LocationName)
		require.Equal(t, "Asia/Kolkata", context.TimeZone)
		require.False(t, context.ObservedAt.IsZero())
		require.NotContains(t, response.Body.String(), "actor_subject")
		require.NotContains(t, response.Body.String(), "staff_id")
	}
	call(http.MethodGet, workplace, "foreign", nil, 404)
	call(http.MethodGet, workplace+"?unknown=x", "reader", nil, 400)
	labelsDown = true
	require.NotContains(t, call(http.MethodGet, workplace, "reader", nil, 503).Body.String(), "TEST Named Workplace")
	labelsDown = false
	labelsForeign = true
	require.NotContains(t, call(http.MethodGet, workplace, "reader", nil, 503).Body.String(), "TEST Named Workplace")
	labelsForeign = false
	original := read(call(http.MethodPut, root, "configurator", input, 201))
	require.Equal(t, int64(1), original.Version)
	require.Equal(t, "active", original.Status)
	require.Equal(t, original, read(call(http.MethodGet, root, "configurator", nil, 200)))
	require.Equal(t, original, read(call(http.MethodGet, root+"/revisions/1", "configurator", nil, 200)))
	require.Equal(t, original, read(call(http.MethodPut, root, "configurator", input, 200)))
	changed := input
	changed.Endpoint = "http://127.0.0.1:12346"
	call(http.MethodPut, root, "configurator", changed, 409)
	call(http.MethodPut, root, "other", input, 409)
	disabled := input
	disabled.ExpectedVersion = 1
	disabled.Status = "disabled"
	latest := read(call(http.MethodPut, root, "configurator", disabled, 201))
	require.Equal(t, int64(2), latest.Version)
	require.Equal(t, "disabled", latest.Status)
	require.Equal(t, original, read(call(http.MethodPut, root, "configurator", input, 200)))
	require.Equal(t, latest, read(call(http.MethodGet, root, "configurator", nil, 200)))
	choices := call(http.MethodGet, collection, "reader", nil, 200)
	require.JSONEq(t, `{"data":[],"page":{"has_more":false,"next_cursor":null}}`, choices.Body.String())
	index := strings.Replace(collection, "supplier-reference-connections", "supplier-reference-configurations", 1)
	futureID, expiredID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	future := input
	future.Name = "TEST future configuration"
	future.ValidFrom = at.Add(time.Hour)
	future.ExpiresAt = at.Add(2 * time.Hour)
	call(http.MethodPut, collection+"/"+futureID.String(), "configurator", future, 201)
	expired := input
	expired.Name = "TEST expired disabled configuration"
	expired.Status = "disabled"
	expired.ValidFrom = at.Add(-2 * time.Hour)
	expired.ExpiresAt = at.Add(-time.Hour)
	call(http.MethodPut, collection+"/"+expiredID.String(), "configurator", expired, 201)
	type privatePage struct {
		Data []supplycontract.SupplierReferenceConnectionConfiguration `json:"data"`
		Page struct {
			HasMore    bool    `json:"has_more"`
			NextCursor *string `json:"next_cursor"`
		} `json:"page"`
	}
	path := index + "?limit=1"
	for offset, want := range []uuid.UUID{expiredID, futureID, id} {
		response := call(http.MethodGet, path, "configurator", nil, 200)
		require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		var page privatePage
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &page))
		require.Len(t, page.Data, 1)
		require.Equal(t, want, page.Data[0].ID)
		require.Equal(t, input.Endpoint, page.Data[0].Endpoint)
		for _, private := range []string{"credential_reference", "synthetic-test/", "actor_subject", "actor_staff_id", "configuration_sha256", input.Reason, "user-configurator", staff.String()} {
			require.NotContains(t, response.Body.String(), private)
		}
		require.Equal(t, offset < 2, page.Page.HasMore)
		if offset < 2 {
			require.NotNil(t, page.Page.NextCursor)
			if offset == 0 {
				call(http.MethodGet, index+"?limit=1&cursor="+url.QueryEscape(*page.Page.NextCursor), "other", nil, 400)
				wrong := strings.Replace(index, location.String(), uuid.Must(uuid.NewV7()).String(), 1)
				call(http.MethodGet, wrong, "configurator", nil, 404)
				call(http.MethodGet, wrong+"?cursor="+url.QueryEscape(*page.Page.NextCursor), "configurator", nil, 400)
			}
			path = index + "?limit=1&cursor=" + url.QueryEscape(*page.Page.NextCursor)
		} else {
			require.Nil(t, page.Page.NextCursor)
			require.Equal(t, int64(2), page.Data[0].Version)
			require.Equal(t, "disabled", page.Data[0].Status)
		}
	}
	for _, query := range []string{"?limit=51", "?limit=0", "?unknown=x", "?limit=1&limit=2", "?cursor=bad"} {
		call(http.MethodGet, index+query, "configurator", nil, 400)
	}
	require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "user-configurator"), testutil.TenantA, func(tx *gorm.DB) error {
		var count int64
		err := tx.Table("audit_events").Where("action='supplier_reference_configurations_read' AND resource_id=? AND actor_subject=?", location, "user-configurator").Count(&count).Error
		require.Positive(t, count)
		return err
	}))
	for _, actor := range []string{"reader", "sender", "foreign"} {
		call(http.MethodGet, root, actor, nil, 404)
		call(http.MethodGet, index, actor, nil, 404)
		call(http.MethodGet, root+"/revisions/1", actor, nil, 404)
		call(http.MethodPut, root, actor, input, 404)
	}
	call(http.MethodGet, collection+"/"+uuid.Must(uuid.NewV7()).String(), "configurator", nil, 404)
	for _, revision := range []string{"0", "01", "-1", "9007199254740992", "x"} {
		call(http.MethodGet, root+"/revisions/"+revision, "configurator", nil, 404)
	}
	call(http.MethodGet, root+"?unknown=value", "configurator", nil, 400)
	encoded, err := json.Marshal(input)
	require.NoError(t, err)
	for _, missing := range []bool{true, false} {
		var fields map[string]any
		require.NoError(t, json.Unmarshal(encoded, &fields))
		if missing {
			delete(fields, "expected_version")
		} else {
			fields["expected_version"] = nil
		}
		call(http.MethodPut, root, "configurator", fields, 400)
	}
	malformed := map[string]any{"synthetic": true, "expected_version": 0, "credential_reference": "synthetic-test/foreign"}
	call(http.MethodPut, root, "configurator", malformed, 400)
	down = true
	call(http.MethodGet, workplace, "reader", nil, 503)
	call(http.MethodGet, index, "configurator", nil, 503)
	failed := call(http.MethodGet, root, "configurator", nil, 503)
	require.NotContains(t, failed.Body.String(), input.Endpoint)
	down = false
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_reference_configuration_write_audit_refusal", SQL: `ALTER TABLE audit_events ADD CONSTRAINT test_reference_configuration_write_audit_refusal CHECK(action<>'supplier_reference_connection_configured') NOT VALID`}}))
	next := input
	next.ExpectedVersion = 2
	call(http.MethodPut, root, "configurator", next, 503)
	require.Equal(t, latest, read(call(http.MethodGet, root, "configurator", nil, 200)))
	call(http.MethodGet, root+"/revisions/3", "configurator", nil, 404)
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_reference_configuration_read_audit_refusal", SQL: `ALTER TABLE audit_events ADD CONSTRAINT test_reference_configuration_read_audit_refusal CHECK(action<>'supplier_reference_connection_read') NOT VALID`}}))
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		var body any
		if method == http.MethodPut {
			body = input
		}
		failed = call(method, root, "configurator", body, 503)
		require.NotContains(t, failed.Body.String(), input.Endpoint)
		require.NotContains(t, failed.Body.String(), "credential_reference")
	}
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_reference_configuration_index_audit_refusal", SQL: `ALTER TABLE audit_events ADD CONSTRAINT test_reference_configuration_index_audit_refusal CHECK(action<>'supplier_reference_configurations_read') NOT VALID`}}))
	failed = call(http.MethodGet, index, "configurator", nil, 503)
	require.NotContains(t, failed.Body.String(), input.Endpoint)
	require.NotContains(t, failed.Body.String(), "has_more")

	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_reference_workplace_audit_refusal", SQL: `ALTER TABLE audit_events ADD CONSTRAINT test_reference_workplace_audit_refusal CHECK(action<>'supplier_reference_workplace_read') NOT VALID`}}))
	failed = call(http.MethodGet, workplace, "reader", nil, 503)
	require.NotContains(t, failed.Body.String(), "TEST Named Workplace")
	require.NotContains(t, failed.Body.String(), "TEST Named Employer")

}
