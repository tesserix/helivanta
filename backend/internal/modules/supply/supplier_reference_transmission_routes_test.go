package supply_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply" //nolint:depguard // Own module route contract.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
)

func TestSupplierReferencePreparationRoutesAuthenticateBeforeBodyQueryOrStorage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := platform.NewRouter(engine.Group("/v1"), &authz.Client{}).WithCursorSealer(testutil.CursorSealer(t))
	supply.New().Routes(router, platform.Deps{})
	path := "/v1/supply/stock-owners/supply/organizations/019a55c0-1111-7111-8111-111111111112/locations/019a55c0-1111-7111-8111-111111111113/supplier-orders/019a55c0-1111-7111-8111-111111111114/transmissions/019a55c0-1111-7111-8111-111111111115"
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, query := range []string{"", "?unknown=private"} {
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, httptest.NewRequest(method, path+query, strings.NewReader("malformed private body")))
			require.Equal(t, 401, response.Code, response.Body.String())
			require.NotContains(t, response.Body.String(), "private")
		}
	}
	access := strings.Split(path, "/transmissions/")[0] + "/transmission-preparation-access"
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, access+"?unknown=private", nil))
	require.Equal(t, 401, response.Code, response.Body.String())
}
