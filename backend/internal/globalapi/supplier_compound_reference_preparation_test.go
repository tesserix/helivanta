package globalapi

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract"
	"github.com/tesserix/helivanta/pkg/supplierorder"
)

func (f supplierCompoundFixture) assertPublicReferencePreparation(t *testing.T, admin, operator operatingDutyFixture, order supplierorder.SupplierOrder) func() {
	t.Helper()
	seller := order.Terms.Seller
	root := "/v1/supply/stock-owners/" + seller.Product + "/organizations/" + seller.OrganizationID.String() + "/locations/" + seller.LocationID.String()
	connectionID, transmissionID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	connectionPath := root + "/supplier-reference-connections/" + connectionID.String()
	path := root + "/supplier-orders/" + order.ID.String() + "/transmissions/" + transmissionID.String()
	access := root + "/supplier-orders/" + order.ID.String() + "/transmission-preparation-access"
	input := supplycontract.SupplierReferencePreparationInput{Synthetic: true, Intent: supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: order.Version, ConnectionID: connectionID, ExpectedConnectionVersion: 1, Reason: "TEST immutable native preparation intent"}}
	call := func(method, target string, body any, status int) string {
		t.Helper()
		response := f.sourceStaffRequest(t, operator.principal, method, target, body)
		require.Equal(t, status, response.Code, "%s %s: %s", method, target, response.Body.String())
		if status == 204 {
			require.Equal(t, "private, no-store", response.Header().Get("Cache-Control"))
		} else {
			require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		}
		return response.Body.String()
	}
	revoke := func(duty string) {
		t.Helper()
		admin.call("PUT", duty+"/commands/"+uuid.Must(uuid.NewV7()).String(), "owner", iam.OperatingDutyDecisionInput{ExpectedVersion: 3, Decision: "revoke", Reason: "TEST immediate source duty withdrawal"}, 201)
	}
	call("PUT", path, input, 404)
	call("GET", path, nil, 404)
	call("GET", access, nil, 404)
	configurator := f.approveSourceOperatingDuty(t, admin, operator, seller.Product+".supplier_reference_configurator.v1", "TEST separate synthetic configuration duty")
	at := time.Now().UTC().Truncate(time.Microsecond)
	configuration := supplycontract.SupplierReferenceConnectionInput{Synthetic: true, ExpectedVersion: 0, Name: "TEST native supplier reference", Endpoint: "http://127.0.0.1:12345", Status: "active", Reason: "TEST independent source configuration", ValidFrom: at.Add(-time.Minute), ExpiresAt: at.Add(time.Hour)}
	call("PUT", connectionPath, configuration, 201)
	call("PUT", path, input, 404)
	call("GET", access, nil, 404)
	revoke(configurator)
	call("GET", connectionPath, nil, 404)
	sender := f.approveSourceOperatingDuty(t, admin, operator, seller.Product+".supplier_reference_sender.v1", "TEST current exact-source preparation duty")
	require.Empty(t, call("GET", access, nil, 204))
	call("GET", connectionPath, nil, 404)
	call("PUT", connectionPath, configuration, 404)
	created := call("PUT", path, input, 201)
	var receipt supplycontract.SupplierReferencePreparationReceipt
	require.NoError(t, json.Unmarshal([]byte(created), &receipt))
	require.Equal(t, transmissionID, receipt.ID)
	require.True(t, receipt.Synthetic)
	require.Equal(t, order.Version, receipt.SourceOrderVersion)
	require.EqualValues(t, 1, receipt.ConnectionVersion)
	require.Equal(t, order.ID, receipt.Document.OrderID)
	require.Equal(t, connectionID, receipt.Document.ConnectionID)
	require.Equal(t, order.RemoteEpoch, receipt.Document.Revision)
	require.Len(t, receipt.Document.Lines, len(order.Input.Lines))
	for i, line := range order.Input.Lines {
		require.Equal(t, supplycontract.ReferenceSupplierLine{ID: line.ID, SupplierSku: "TEST-" + strings.ToUpper(line.Product.ProductID.String()), Units: strconv.FormatInt(line.QuantityUnits, 10), UnitCode: line.UnitCode}, receipt.Document.Lines[i])
	}
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(created), &fields))
	require.Len(t, fields, 6)
	for _, private := range []string{operator.principal.Subject, operator.input.Identity.StaffID.String(), input.Intent.Reason, "credential_reference", "actor_subject", "actor_staff_id", "intent_sha256", configuration.Endpoint, "acknowledgement", `"status"`} {
		require.NotContains(t, created, private)
	}
	require.JSONEq(t, created, call("PUT", path, input, 200))
	require.JSONEq(t, created, call("GET", path, nil, 200))
	admin.call("GET", path, "owner", nil, 404)
	admin.call("PUT", path, "owner", input, 404)
	require.NotNil(t, f.graphUnavailable)
	f.graphUnavailable.Store(true)
	t.Cleanup(func() { f.graphUnavailable.Store(false) })
	call("GET", path, nil, 503)
	call("PUT", path, input, 503)
	call("GET", access, nil, 503)
	f.graphUnavailable.Store(false)
	require.JSONEq(t, created, call("GET", path, nil, 200))
	changed := input
	changed.Intent.Reason = "TEST different original intent"
	call("PUT", path, changed, 409)
	call("PUT", strings.Replace(path, transmissionID.String(), uuid.Must(uuid.NewV7()).String(), 1), input, 409)
	for _, wrong := range []string{
		strings.Replace(path, seller.LocationID.String(), uuid.Must(uuid.NewV7()).String(), 1),
		strings.Replace(path, order.ID.String(), uuid.Must(uuid.NewV7()).String(), 1),
	} {
		call("GET", wrong, nil, 404)
		call("PUT", wrong, input, 404)
	}
	otherTenant := admin.principal
	otherTenant.TenantID = order.Terms.Buyer.TenantID.String()
	for _, method := range []string{"GET", "PUT"} {
		var body any
		if method == "PUT" {
			body = input
		}
		denied := f.sourceStaffRequest(t, otherTenant, method, path, body)
		require.Equal(t, 404, denied.Code, denied.Body.String())
		require.NotContains(t, denied.Body.String(), transmissionID.String())
	}
	unchanged := call("GET", "/v1/supply/supplier-orders/"+order.ID.String(), nil, 200)
	var current supplierorder.SupplierOrder
	require.NoError(t, json.Unmarshal([]byte(unchanged), &current))
	require.Equal(t, order, current, "storing synthetic intent cannot accept or alter the source order")
	return func() {
		require.JSONEq(t, created, call("PUT", path, input, 200))
		require.JSONEq(t, created, call("GET", path, nil, 200))
		revoke(sender)
		call("GET", access, nil, 404)
		call("PUT", path, input, 404)
		call("GET", path, nil, 404)
		f.approveSourceOperatingDuty(t, admin, operator, seller.Product+".supplier_reference_reader.v1", "TEST separately reviewed historical evidence reader")
		call("GET", access, nil, 404)
		require.JSONEq(t, created, call("GET", path, nil, 200))
		call("PUT", path, input, 404)
		call("GET", connectionPath, nil, 404)
	}
}
