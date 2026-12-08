package supply_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply"                         //nolint:depguard // Own module owner API acceptance.
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical command and receipt.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestSupplierReferencePreparationAPIPreservesIntentWithoutDispatchOrAcceptance(t *testing.T) {
	for _, product := range []string{"supply", "pharmacy"} {
		t.Run(product, func(t *testing.T) { testReferencePreparationAPI(t, product) })
	}
}

func testReferencePreparationAPI(t *testing.T, product string) {
	t.Helper()
	source, scope, _ := supply.TestReferenceProductOrderAt(t, product, time.Now().UTC().Add(-time.Minute))
	tenant := source.OwnerTenantID.String()
	foreign := uuid.NewString()
	organization, location := source.Terms.Seller.OrganizationID, source.Terms.Seller.LocationID
	staff, link, duty := uuid.New(), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	kind := "supplier"
	if product == "pharmacy" {
		kind = "pharmacy"
	}
	down, revoked, credentialRevoked, wrongGrant := false, false, false, false
	engine, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Tokens: map[string]string{"sender": tenant, "other": tenant, "reader": tenant, "configurator": tenant, "foreign": foreign}, Modules: []platform.Module{supply.New()}, OperatingAuthorizer: func(db *tenantdb.DB) authz.OperatingScopeAuthorizer {
		return referenceRowAuthority(func(ctx context.Context, request authz.OperatingScopeRequest, action func(context.Context, authz.OperatingScopeGrant) error) error {
			if credentialRevoked {
				return authz.ErrScopedCredentialRevoked
			}
			if down {
				return authz.ErrScopedAuthorizationUnavailable
			}
			if revoked || request.Principal.TenantID != tenant || request.EmployerKind != kind || request.EmployerID != organization || request.LocationID != location {
				return authz.ErrScopedCommandDenied
			}
			allowed := false
			switch request.Principal.Subject {
			case "user-sender", "user-other":
				allowed = request.Permission == supply.PermSupplierTransmissionPrepare || request.Permission == supply.PermSupplierTransmissionRead
			case "user-reader":
				allowed = request.Permission == supply.PermSupplierTransmissionRead
			case "user-configurator":
				allowed = request.Permission == supply.PermSupplierConnectionConfigure || request.Permission == supply.PermSupplierConnectionRead
			}
			if !allowed {
				return authz.ErrScopedCommandDenied
			}
			return db.WithGuardedTenantCommand(ctx, tenant, time.Now().Add(5*time.Second), func(*gorm.DB) error { return nil }, func(current context.Context) error {
				currentScope := authz.OperatingLocationScope{TenantID: tenant, EmployerKind: kind, EmployerID: organization, LocationID: location}
				if wrongGrant {
					currentScope.LocationID = uuid.Must(uuid.NewV7())
				}
				return action(current, authz.OperatingScopeGrant{Scope: currentScope, Permission: request.Permission, DutyID: duty, SnapshotVersion: 2, AuthorityEpoch: 1, Identity: authz.IndependentStaffReference{StaffID: staff, LinkID: link, StaffVersion: 1, LinkVersion: 2}})
			})
		})
	}})
	actor := supplierorder.Actor{Subject: "user-sender", StaffID: staff}
	ctx := tenantdb.WithActor(t.Context(), actor.Subject)
	frame := map[string]string{"app.supply_order_mode": "seller_write", "app.supply_order_product": product, "app.supply_order_organization": organization.String(), "app.supply_order_location": location.String(), "app.supply_order_actor_staff": staff.String(), "app.supplier_exchange_mode": "transmission_read"}
	require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			relationship, err := suppliertrade.PrepareRelationship(source.Input.RelationshipID, source.Terms, actor.Subject, source.CreatedAt.Add(-time.Second))
			if err != nil {
				return err
			}
			input := suppliertrade.SupplierRelationshipInput{Terms: relationship.Terms, Reason: "TEST preparation owner fixture"}
			if err := supply.TestSaveTradeRelationship(tx, relationship, &input, actor.Subject, nil); err != nil {
				return err
			}
			return supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: source}, actor.Subject, &actor.StaffID, nil)
		})
	}))
	prefix := "/v1/supply/stock-owners/" + product + "/organizations/" + organization.String() + "/locations/" + location.String()
	command := uuid.Must(uuid.NewV7())
	root := prefix + "/supplier-orders/" + source.ID.String() + "/transmissions/" + command.String()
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
		expected := tenant
		if token == "foreign" {
			expected = foreign
		}
		request.Header.Set("X-Helivanta-Expected-Tenant", expected)
		request.Header.Set("X-Helivanta-Expected-Subject", "user-"+token)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		require.Equal(t, status, response.Code, response.Body.String())
		return response
	}
	connection, replacement, disabledID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	access := prefix + "/supplier-orders/" + source.ID.String() + "/transmission-preparation-access"
	require.Empty(t, call(http.MethodGet, access, "sender", nil, 204).Body.String())
	for _, token := range []string{"reader", "configurator", "foreign"} {
		call(http.MethodGet, access, token, nil, 404)
	}
	call(http.MethodGet, access+"?unknown=private", "sender", nil, 400)
	call(http.MethodGet, strings.Replace(access, location.String(), uuid.Must(uuid.NewV7()).String(), 1), "sender", nil, 404)
	call(http.MethodGet, strings.Replace(access, source.ID.String(), uuid.Must(uuid.NewV7()).String(), 1), "sender", nil, 404)
	connectionPath := func(id uuid.UUID) string { return prefix + "/supplier-reference-connections/" + id.String() }
	at := time.Now().UTC().Truncate(time.Microsecond)
	configuration := supplycontract.SupplierReferenceConnectionInput{Synthetic: true, ExpectedVersion: 0, Name: "TEST preparation connection", Endpoint: "http://127.0.0.1:12345", Status: "active", Reason: "TEST private connection reason", ValidFrom: at.Add(-time.Minute), ExpiresAt: at.Add(time.Hour)}
	for _, id := range []uuid.UUID{connection, replacement} {
		call(http.MethodPut, connectionPath(id), "configurator", configuration, 201)
	}
	disabled := configuration
	disabled.Status = "disabled"
	call(http.MethodPut, connectionPath(disabledID), "configurator", disabled, 201)
	input := supplycontract.SupplierReferencePreparationInput{Synthetic: true, Intent: supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: connection, ExpectedConnectionVersion: 1, Reason: "TEST private preparation reason"}}
	read := func(response *httptest.ResponseRecorder) supplycontract.SupplierReferencePreparationReceipt {
		t.Helper()
		require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		var value supplycontract.SupplierReferencePreparationReceipt
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &value))
		require.Equal(t, command, value.ID)
		require.Equal(t, source.ID, value.Document.OrderID)
		require.Equal(t, source.RemoteEpoch, value.Document.Revision)
		require.Equal(t, input.Intent.ConnectionID, value.Document.ConnectionID)
		require.True(t, value.Synthetic)
		for _, private := range []string{input.Intent.Reason, configuration.Reason, configuration.Endpoint, "user-sender", staff.String(), "credential_reference", "actor_subject", "actor_staff_id", "intent_sha256", "connection_sha256", "acknowledgement", "status"} {
			require.NotContains(t, response.Body.String(), private)
		}
		return value
	}
	call(http.MethodGet, root, "reader", nil, 404)
	call(http.MethodPut, root, "reader", input, 404)
	call(http.MethodPut, root, "configurator", input, 404)
	call(http.MethodGet, root, "configurator", nil, 404)
	for _, changed := range []supplycontract.SupplierReferencePreparationInput{
		{Synthetic: true, Intent: supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version + 1, ConnectionID: connection, ExpectedConnectionVersion: 1, Reason: input.Intent.Reason}},
		{Synthetic: true, Intent: supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: connection, ExpectedConnectionVersion: 2, Reason: input.Intent.Reason}},
		{Synthetic: true, Intent: supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: disabledID, ExpectedConnectionVersion: 1, Reason: input.Intent.Reason}},
	} {
		call(http.MethodPut, root, "sender", changed, 409)
	}
	unknown := input
	unknown.Intent.ConnectionID = uuid.Must(uuid.NewV7())
	call(http.MethodPut, root, "sender", unknown, 404)
	original := read(call(http.MethodPut, root, "sender", input, 201))
	require.Equal(t, original, read(call(http.MethodPut, root, "sender", input, 200)))
	require.Equal(t, original, read(call(http.MethodGet, root, "reader", nil, 200)))
	changed := input
	changed.Intent.Reason = "TEST changed replay"
	call(http.MethodPut, root, "sender", changed, 409)
	call(http.MethodPut, root, "other", input, 409)
	nextCommand := strings.TrimSuffix(root, command.String()) + uuid.Must(uuid.NewV7()).String()
	call(http.MethodPut, nextCommand, "sender", input, 409)
	changed = input
	changed.Intent.ConnectionID = replacement
	call(http.MethodPut, nextCommand, "sender", changed, 409)
	call(http.MethodGet, root, "foreign", nil, 404)
	call(http.MethodGet, strings.Replace(root, location.String(), uuid.Must(uuid.NewV7()).String(), 1), "reader", nil, 404)
	call(http.MethodGet, strings.Replace(root, source.ID.String(), uuid.Must(uuid.NewV7()).String(), 1), "reader", nil, 404)
	call(http.MethodGet, root+"?unknown=private", "reader", nil, 400)
	request := httptest.NewRequest(http.MethodGet, root, nil)
	request.Header.Set("Authorization", "Bearer sender")
	request.Header.Set("X-Helivanta-Expected-Tenant", tenant)
	request.Header.Set("X-Helivanta-Expected-Subject", "different-account")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	require.Equal(t, 409, response.Code)
	require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			current, err := supply.TestLoadPurchaseOrder(tx, tenant, source.ID)
			require.NoError(t, err)
			require.Equal(t, source, current.Order, "preparation must not accept or change the source order")
			var count int64
			require.NoError(t, tx.Table("supply_supplier_reference_transmissions").Where("tenant_id=? AND order_id=?", tenant, source.ID).Count(&count).Error)
			require.Equal(t, int64(1), count)
			return nil
		})
	}))
	disabled = configuration
	disabled.ExpectedVersion, disabled.Status = 1, "disabled"
	call(http.MethodPut, connectionPath(connection), "configurator", disabled, 201)
	require.Equal(t, original, read(call(http.MethodPut, root, "sender", input, 200)))
	require.Equal(t, original, read(call(http.MethodGet, root, "reader", nil, 200)))
	require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			accepted, _, err := supplierorder.Decide(source, supplierorder.SupplierOrderDecisionInput{ExpectedVersion: source.Version, Decision: "approve", Reason: "TEST separately authorized fixture acceptance"}, actor, time.Now().UTC())
			if err != nil {
				return err
			}
			return supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: accepted}, actor.Subject, &actor.StaffID, nil)
		})
	}))
	require.Equal(t, original, read(call(http.MethodPut, root, "sender", input, 200)))
	require.Equal(t, original, read(call(http.MethodGet, root, "reader", nil, 200)))
	for _, flag := range []*bool{&down, &wrongGrant} {
		*flag = true
		call(http.MethodGet, access, "sender", nil, 503)
		failed := call(http.MethodGet, root, "reader", nil, 503)
		require.NotContains(t, failed.Body.String(), "document")
		*flag = false
	}
	revoked = true
	call(http.MethodGet, access, "sender", nil, 404)
	call(http.MethodGet, root, "reader", nil, 404)
	call(http.MethodPut, root, "sender", input, 404)
	revoked = false
	credentialRevoked = true
	call(http.MethodGet, access, "sender", nil, 401)
	call(http.MethodGet, root, "reader", nil, 401)
	credentialRevoked = false
	newOrder, newScope, _ := supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
	require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			return supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: newOrder}, actor.Subject, &actor.StaffID, nil)
		})
	}))
	newID := uuid.Must(uuid.NewV7())
	newRoot := prefix + "/supplier-orders/" + newOrder.ID.String() + "/transmissions/" + newID.String()
	newInput := input
	newInput.Intent.ConnectionID = replacement
	newInput.Intent.ExpectedOrderVersion = newOrder.Version
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_preparation_write_audit_refusal", SQL: `ALTER TABLE audit_events ADD CONSTRAINT test_preparation_write_audit_refusal CHECK(action<>'supplier_reference_transmission_prepared') NOT VALID`}}))
	call(http.MethodPut, newRoot, "sender", newInput, 503)
	call(http.MethodGet, newRoot, "reader", nil, 404)
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_preparation_restore_write_audit", SQL: `ALTER TABLE audit_events DROP CONSTRAINT test_preparation_write_audit_refusal`}, {ID: "test_preparation_read_audit_refusal", SQL: `ALTER TABLE audit_events ADD CONSTRAINT test_preparation_read_audit_refusal CHECK(action<>'supplier_reference_transmission_read') NOT VALID`}}))
	failed := call(http.MethodGet, root, "reader", nil, 503)
	require.NotContains(t, failed.Body.String(), "document")
	call(http.MethodPut, newRoot, "sender", newInput, 503)
	call(http.MethodGet, newRoot, "reader", nil, 404)
	require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			_, err := supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, newScope, newID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			retained, err := supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, command)
			require.NoError(t, err)
			require.Equal(t, input.Intent, retained.Input)
			return nil
		})
	}))
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_preparation_access_audit_refusal", SQL: `ALTER TABLE audit_events ADD CONSTRAINT test_preparation_access_audit_refusal CHECK(action<>'supplier_reference_preparation_access_read') NOT VALID`}}))
	call(http.MethodGet, access, "sender", nil, 503)
}
