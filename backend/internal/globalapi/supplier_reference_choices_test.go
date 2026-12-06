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
