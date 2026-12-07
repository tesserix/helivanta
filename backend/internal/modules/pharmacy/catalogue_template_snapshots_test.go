package pharmacy_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // module under test
)

func TestCatalogueTemplateSnapshotUsesOriginalItemDescriptionAfterLaterWithdrawal(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	grantCatalogue(t, r, "user-reader", "reader")
	product, id, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST original description")).Code)
	revision := catalogueTemplatePath(id) + "/revisions/" + command
	require.Equal(t, 200, do(r, "PUT", revision, "editor", catalogueTemplateBody(product, 0)).Code)
	withdrawn := strings.Replace(productBody(1, "TEST later description"), `"status":"active"`, `"status":"withdrawn"`, 1)
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", withdrawn).Code)
	got := do(r, "GET", revision+"/sources", "reader", "")
	require.Equal(t, 200, got.Code, got.Body.String())
	var snapshot pharmacy.CatalogueTemplateSnapshot
	require.NoError(t, json.Unmarshal(got.Body.Bytes(), &snapshot))
	require.Equal(t, command, snapshot.RevisionID.String())
	require.Equal(t, id, snapshot.TemplateID.String())
	require.Equal(t, pharmaOutlet, snapshot.OutletID.String())
	require.Len(t, snapshot.Items, 1)
	require.Equal(t, "TEST original description", snapshot.Items[0].Label)
	require.EqualValues(t, 1, *snapshot.Items[0].Requirement.ProductVersion)
	require.NotContains(t, got.Body.String(), "TEST later description")
	require.NotContains(t, got.Body.String(), "mrp_minor")
	for token, status := range map[string]int{"foreign": 404, "sibling": 404, "denied": 403, "unknown": 401} {
		refused := do(r, "GET", revision+"/sources", token, "")
		require.Equal(t, status, refused.Code, refused.Body.String())
		require.NotContains(t, refused.Body.String(), "TEST original description")
	}
	require.Equal(t, 200, do(r, "DELETE", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/outlets/"+pharmaOutlet+"/access/user-reader", "editor", "").Code)
	require.Equal(t, 404, do(r, "GET", revision+"/sources", "reader", "").Code)
}
