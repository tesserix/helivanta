package globalapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
)

func TestSupplierReferenceChoiceAPIUsesReviewedOperatingDuty(t *testing.T) {
	fixture := newOperatingDutyFixture(t)
	input := fixture.input
	input.TemplateKey = "supply.supplier_reference_reader.v1"
	input.Reason = "TEST synthetic supplier connection reader"
	root := "/v1/supply/stock-owners/supply/organizations/" + input.Scope.EmployerID.String() + "/locations/" + input.Scope.LocationID.String() + "/supplier-reference-connections"
	call := fixture.call
	call("GET", root, "receiver", nil, 404)
	call("PUT", fixture.duty, "owner", input, 201)
	call("PUT", fixture.duty+"/commands/"+uuid.Must(uuid.NewV7()).String(), "reviewer", iam.OperatingDutyDecisionInput{ExpectedVersion: 1, Decision: "approve", Reason: "TEST separately reviewed source selection duty"}, 201)
	call("GET", root, "receiver", nil, 404)
	fixture.projection.enabled.Store(true)
	require.Eventually(t, func() bool {
		return strings.Contains(call("GET", fixture.duty, "owner", nil, 200), `"status":"active"`)
	}, 20*time.Second, 100*time.Millisecond)
	var response struct {
		Data []json.RawMessage `json:"data"`
		Page struct {
			HasMore    bool    `json:"has_more"`
			NextCursor *string `json:"next_cursor"`
		} `json:"page"`
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", root, "receiver", nil, 200)), &response))
	require.NotNil(t, response.Data)
	require.Empty(t, response.Data)
	require.False(t, response.Page.HasMore)
	require.Nil(t, response.Page.NextCursor)
	call("GET", root, "owner", nil, 404)
	call("GET", root, "foreign", nil, 404)
	wrong := "/v1/supply/stock-owners/supply/organizations/" + input.Scope.EmployerID.String() + "/locations/" + uuid.Must(uuid.NewV7()).String() + "/supplier-reference-connections"
	call("GET", wrong, "receiver", nil, 404)
	fixture.checks.down.Store(true)
	t.Cleanup(func() { fixture.checks.down.Store(false) })
	call("GET", root, "receiver", nil, 503)
	fixture.checks.down.Store(false)
	call("PUT", fixture.duty+"/commands/"+uuid.Must(uuid.NewV7()).String(), "owner", iam.OperatingDutyDecisionInput{ExpectedVersion: 3, Decision: "revoke", Reason: "TEST withdraw synthetic selection access"}, 201)
	call("GET", root, "receiver", nil, 404)
}

func TestSupplierReferenceConfigurationAPIUsesSeparateCurrentDuty(t *testing.T) {
	fixture := newOperatingDutyFixture(t)
	call := fixture.call
	input := fixture.input
	input.TemplateKey = "supply.supplier_reference_configurator.v1"
	input.Reason = "TEST independent private configuration duty"
	fixture.projection.enabled.Store(true)
	activate := func(path string, input iam.OperatingDutyInput) {
		t.Helper()
		call("PUT", path, "owner", input, 201)
		call("PUT", path+"/commands/"+uuid.Must(uuid.NewV7()).String(), "reviewer", iam.OperatingDutyDecisionInput{ExpectedVersion: 1, Decision: "approve", Reason: "TEST independent configuration review"}, 201)
		require.Eventually(t, func() bool { return strings.Contains(call("GET", path, "owner", nil, 200), `"status":"active"`) }, 20*time.Second, 100*time.Millisecond)
	}
	activate(fixture.duty, input)
	collection := "/v1/supply/stock-owners/supply/organizations/" + input.Scope.EmployerID.String() + "/locations/" + input.Scope.LocationID.String() + "/supplier-reference-connections"
	root := collection + "/" + uuid.Must(uuid.NewV7()).String()
	index := strings.Replace(collection, "supplier-reference-connections", "supplier-reference-configurations", 1)
	workplace := strings.Replace(collection, "supplier-reference-connections", "supplier-reference-workplace", 1)
	at := time.Now().UTC().Truncate(time.Microsecond)
	command := map[string]any{"synthetic": true, "expected_version": 0, "name": "TEST native duty configuration", "endpoint": "http://127.0.0.1:12345", "status": "active", "reason": "TEST separate current configurator", "valid_from": at.Add(-time.Minute), "expires_at": at.Add(time.Hour)}
	created := call("PUT", root, "receiver", command, 201)
	require.Contains(t, created, `"endpoint":"http://127.0.0.1:12345"`)
	require.NotContains(t, created, "credential_reference")
	call("GET", root, "receiver", nil, 200)
	named := call("GET", workplace, "receiver", nil, 200)
	require.Contains(t, named, `"organization_name":"TEST Duty Supplier"`)
	require.Contains(t, named, `"location_name":"TEST Duty Warehouse"`)
	require.NotContains(t, named, "staff_id")
	require.Contains(t, call("GET", index, "receiver", nil, 200), `"endpoint":"http://127.0.0.1:12345"`)
	call("GET", root, "owner", nil, 404)
	call("GET", root, "foreign", nil, 404)
	fixture.checks.down.Store(true)
	t.Cleanup(func() { fixture.checks.down.Store(false) })
	call("GET", root, "receiver", nil, 503)
	call("GET", index, "receiver", nil, 503)
	call("GET", workplace, "receiver", nil, 503)
	call("PUT", root, "receiver", command, 503)
	fixture.checks.down.Store(false)
	call("PUT", fixture.duty+"/commands/"+uuid.Must(uuid.NewV7()).String(), "owner", iam.OperatingDutyDecisionInput{ExpectedVersion: 3, Decision: "revoke", Reason: "TEST revoke configuration authority"}, 201)
	call("GET", root, "receiver", nil, 404)
	call("GET", index, "receiver", nil, 404)
	call("PUT", root, "receiver", command, 404)
	call("GET", workplace, "receiver", nil, 404)
	reader := input
	reader.TemplateKey = "supply.supplier_reference_reader.v1"
	reader.Reason = "TEST reader has choices without private configuration"
	activate("/v1/iam/operating-duties/"+uuid.Must(uuid.NewV7()).String(), reader)
	require.Contains(t, call("GET", workplace, "receiver", nil, 200), `"location_name":"TEST Duty Warehouse"`)
	choices := call("GET", collection, "receiver", nil, 200)
	require.Contains(t, choices, `"name":"TEST native duty configuration"`)
	require.NotContains(t, choices, "endpoint")
	call("GET", root, "receiver", nil, 404)
	call("GET", index, "receiver", nil, 404)
	call("GET", root+"/revisions/1", "receiver", nil, 404)
	call("PUT", root, "receiver", command, 404)
}
