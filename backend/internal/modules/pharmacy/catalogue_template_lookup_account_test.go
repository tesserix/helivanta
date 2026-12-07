package pharmacy_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/testutil"
)

func TestCatalogueTemplateLookupsHonorExpectedAccountForLocalAndPublishedSources(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	product := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST account-bound source")).Code)
	for _, tenant := range []string{"", testutil.TenantA} {
		for _, expected := range [][]string{{"user-reader"}, {""}, {"user-editor", "user-reader"}, {"user-editor,user-reader"}, {"user-editor "}} {
			for _, endpoint := range []struct{ method, path, body string }{
				{"GET", productPath(product), ""},
				{"GET", "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/drugmaster?q=TEST", ""},
				{"PUT", productPath(product), productBody(1, "TEST refused source edit")},
			} {
				request := httptest.NewRequest(endpoint.method, endpoint.path, strings.NewReader(endpoint.body))
				request.Header.Set("Authorization", "Bearer editor")
				request.Header.Set("Content-Type", "application/json")
				if tenant != "" {
					request.Header.Set("X-Helivanta-Expected-Tenant", tenant)
				}
				for _, value := range expected {
					request.Header.Add("X-Helivanta-Expected-Subject", value)
				}
				response := httptest.NewRecorder()
				r.ServeHTTP(response, request)
				require.Equal(t, 409, response.Code, response.Body.String())
				require.Contains(t, response.Body.String(), `"error":"session_changed"`)
				require.NotContains(t, response.Body.String(), "TEST account-bound source")
			}
		}
	}
	current := do(r, "GET", productPath(product), "editor", "")
	require.Equal(t, 200, current.Code, current.Body.String())
	require.Contains(t, current.Body.String(), "TEST account-bound source")
	require.NotContains(t, current.Body.String(), "TEST refused source edit")
	request := httptest.NewRequest("GET", productPath(product), nil)
	request.Header.Set("Authorization", "Bearer editor")
	request.Header.Set("X-Helivanta-Expected-Tenant", testutil.TenantA)
	request.Header.Set("X-Helivanta-Expected-Subject", "user-editor")
	response := httptest.NewRecorder()
	r.ServeHTTP(response, request)
	require.Equal(t, 200, response.Code, response.Body.String())
}
