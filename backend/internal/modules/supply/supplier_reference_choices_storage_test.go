package supply_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply"                         //nolint:depguard // Own module HTTP contract test.
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical projections.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

// Controlled current authority isolates owner HTTP, projection, RLS and read audit behavior.
func TestSupplierReferenceChoiceAPIHasBoundedPrivateAuditedPages(t *testing.T) {
	for _, product := range []string{"supply", "pharmacy"} {
		t.Run(product, func(t *testing.T) { testSupplierReferenceChoicePages(t, product) })
	}
}

func testSupplierReferenceChoicePages(t *testing.T, product string) {
	t.Helper()
	source, scope, _ := supply.TestReferenceSourceOrderAt(t, time.Now().UTC().Add(-time.Minute))
	organization, location := source.Terms.Seller.OrganizationID, source.Terms.Seller.LocationID
	scope = supply.TestIndependentReferenceConnectionScope(scope, product)
	employerKind := "supplier"
	if product == "pharmacy" {
		employerKind = "pharmacy"
	}
	staff, link, duty := uuid.New(), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	down := false
	engine, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Tokens: map[string]string{"reader": testutil.TenantA, "other": testutil.TenantA, "denied": testutil.TenantA, "foreign": testutil.TenantB}, Modules: []platform.Module{supply.New()}, OperatingAuthorizer: func(db *tenantdb.DB) authz.OperatingScopeAuthorizer {
		return referenceRowAuthority(func(ctx context.Context, request authz.OperatingScopeRequest, action func(context.Context, authz.OperatingScopeGrant) error) error {
			if down {
				return authz.ErrScopedAuthorizationUnavailable
			}
			if request.Principal.TenantID != testutil.TenantA || request.EmployerKind != employerKind || request.EmployerID != organization || request.LocationID != location || request.Principal.Subject == "user-denied" {
				return authz.ErrScopedCommandDenied
			}
			require.Equal(t, supply.PermSupplierConnectionSelect, request.Permission)
			return db.WithGuardedTenantCommand(ctx, testutil.TenantA, time.Now().Add(5*time.Second), func(*gorm.DB) error { return nil }, func(current context.Context) error {
				return action(current, authz.OperatingScopeGrant{Scope: authz.OperatingLocationScope{TenantID: testutil.TenantA, EmployerKind: employerKind, EmployerID: organization, LocationID: location}, Permission: request.Permission, DutyID: duty, SnapshotVersion: 2, AuthorityEpoch: 1, Identity: authz.IndependentStaffReference{StaffID: staff, LinkID: link, StaffVersion: 1, LinkVersion: 2}})
			})
		})
	}})
	actor := supplierorder.Actor{Subject: "user-reader", StaffID: staff}
	frame := map[string]string{"app.supply_order_mode": "reference_connection", "app.supply_order_product": product, "app.supply_order_organization": organization.String(), "app.supply_order_location": location.String(), "app.supply_order_actor_staff": staff.String(), "app.supplier_exchange_mode": "connection_write"}
	configure := func(id uuid.UUID, expected int64, status string, validFrom time.Time) supply.TestReferenceConnection {
		t.Helper()
		var result supply.TestReferenceConnection
		require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), actor.Subject), testutil.TenantA, func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				if err := tx.Raw(`SELECT clock_timestamp()`).Scan(&at).Error; err != nil {
					return err
				}
				if validFrom.IsZero() {
					validFrom = at.Add(-time.Minute)
				}
				var err error
				result, _, err = supply.TestWriteReferenceConnection(tx, uuid.MustParse(testutil.TenantA), scope, id, expected, actor, supply.TestReferenceConnectionInput{Name: "TEST reference connection", Endpoint: "http://127.0.0.1:12345", CredentialReference: "synthetic-test/" + testutil.TenantA + "/" + id.String(), Status: status, Reason: "TEST private configuration rationale", ValidFrom: validFrom, ExpiresAt: validFrom.Add(2 * time.Hour)}, at)
				return err
			})
		}))
		return result
	}
	first := configure(uuid.Must(uuid.NewV7()), 0, "active", time.Time{})
	second := configure(uuid.Must(uuid.NewV7()), 0, "active", time.Time{})
	disabled := configure(uuid.Must(uuid.NewV7()), 0, "active", time.Time{})
	configure(disabled.ID, 1, "disabled", disabled.ValidFrom)
	future := configure(uuid.Must(uuid.NewV7()), 0, "active", time.Time{})
	configure(future.ID, 1, "active", time.Now().Add(time.Hour))
	root := "/v1/supply/stock-owners/" + product + "/organizations/" + organization.String() + "/locations/" + location.String() + "/supplier-reference-connections"
	call := func(path, token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer "+token)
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
	type page struct {
		Data []supplycontract.SupplierReferenceConnectionChoice `json:"data"`
		Page struct {
			NextCursor *string `json:"next_cursor"`
			HasMore    bool    `json:"has_more"`
		} `json:"page"`
	}
	t.Run("only latest effective choices and opaque continuation", func(t *testing.T) {
		response := call(root+"?limit=1", "reader", 200)
		require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		var selected page
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &selected))
		require.Len(t, selected.Data, 1)
		require.Equal(t, second.ID, selected.Data[0].ID)
		require.True(t, selected.Page.HasMore)
		require.NotNil(t, selected.Page.NextCursor)
		next := call(root+"?limit=1&cursor="+url.QueryEscape(*selected.Page.NextCursor), "reader", 200)
		var continued page
		require.NoError(t, json.Unmarshal(next.Body.Bytes(), &continued))
		require.Len(t, continued.Data, 1)
		require.Equal(t, first.ID, continued.Data[0].ID)
		require.False(t, continued.Page.HasMore)
		require.Nil(t, continued.Page.NextCursor)
		for _, private := range []string{first.Endpoint, first.CredentialReference, first.Reason, actor.Subject, actor.StaffID.String(), disabled.ID.String(), "endpoint", "credential_reference", "configuration_sha256", "actor_subject"} {
			require.NotContains(t, response.Body.String(), private)
			require.NotContains(t, next.Body.String(), private)
		}
		call(root+"?cursor="+url.QueryEscape(*selected.Page.NextCursor), "other", 400)
		altered := "/v1/supply/stock-owners/" + product + "/organizations/" + organization.String() + "/locations/" + uuid.Must(uuid.NewV7()).String() + "/supplier-reference-connections"
		call(altered+"?cursor="+url.QueryEscape(*selected.Page.NextCursor), "reader", 400)
	})
	t.Run("current source and dependency denial", func(t *testing.T) {
		call(root, "denied", 404)
		call(root, "foreign", 404)
		wrong := "/v1/supply/stock-owners/" + product + "/organizations/" + uuid.Must(uuid.NewV7()).String() + "/locations/" + location.String() + "/supplier-reference-connections"
		call(wrong, "reader", 404)
		down = true
		t.Cleanup(func() { down = false })
		response := call(root, "reader", 503)
		down = false
		require.NotContains(t, response.Body.String(), first.ID.String())
	})
	t.Run("account context cannot replace verified identity", func(t *testing.T) {
		for _, headers := range []map[string]string{
			{"X-Helivanta-Expected-Tenant": testutil.TenantB, "X-Helivanta-Expected-Subject": "user-reader"},
			{"X-Helivanta-Expected-Tenant": testutil.TenantA, "X-Helivanta-Expected-Subject": "user-other"},
			{},
		} {
			request := httptest.NewRequest(http.MethodGet, root, nil)
			request.Header.Set("Authorization", "Bearer reader")
			for key, value := range headers {
				request.Header.Set(key, value)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			require.Equal(t, 409, response.Code, response.Body.String())
			require.NotContains(t, response.Body.String(), first.ID.String())
		}
	})
	t.Run("bounded and strict queries", func(t *testing.T) {
		for _, query := range []string{"?limit=51", "?limit=0", "?unknown=value", "?limit=1&limit=2", "?cursor=invalid"} {
			call(root+query, "reader", 400)
		}
	})
	t.Run("audit commits before disclosure", func(t *testing.T) {
		call(root, "reader", 200)
		require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), actor.Subject), testutil.TenantA, func(tx *gorm.DB) error {
			var count int64
			err := tx.Table("audit_events").Where("action='supplier_reference_connection_choices_read' AND resource_id=? AND actor_subject=?", location, actor.Subject).Count(&count).Error
			require.Positive(t, count)
			return err
		}))
		require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_reference_choices_audit_refusal", SQL: `ALTER TABLE audit_events ADD CONSTRAINT test_reference_choices_audit_refusal CHECK(action<>'supplier_reference_connection_choices_read') NOT VALID`}}))
		response := call(root, "reader", 503)
		require.NotContains(t, response.Body.String(), first.ID.String())
		require.NotContains(t, response.Body.String(), "has_more")
	})
}
