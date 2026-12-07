package supply_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply" //nolint:depguard // Own module public route registration.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
)

func TestSupplierReferenceChoiceRoutesAuthenticateBeforeQueryOrStorage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := platform.NewRouter(engine.Group("/v1"), &authz.Client{}).WithCursorSealer(testutil.CursorSealer(t))
	supply.New().Routes(router, platform.Deps{})
	root := "/v1/supply/stock-owners/supply/organizations/019a55c0-1111-7111-8111-111111111112/locations/019a55c0-1111-7111-8111-111111111113/supplier-reference-connections"
	for _, query := range []string{"", "?cursor=invalid", "?limit=bad"} {
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, root+query, nil))
		require.Equal(t, http.StatusUnauthorized, response.Code, response.Body.String())
	}
}

func TestSupplierReferenceConfigurationRoutesAuthenticateBeforeBodyOrStorage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := platform.NewRouter(engine.Group("/v1"), &authz.Client{}).WithCursorSealer(testutil.CursorSealer(t))
	supply.New().Routes(router, platform.Deps{})
	root := "/v1/supply/stock-owners/supply/organizations/019a55c0-1111-7111-8111-111111111112/locations/019a55c0-1111-7111-8111-111111111113/supplier-reference-connections/019a55c0-1111-7111-8111-111111111114"
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(method, root, strings.NewReader("malformed")))
		require.Equal(t, http.StatusUnauthorized, response.Code, response.Body.String())
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, root+"/revisions/1", nil))
	require.Equal(t, http.StatusUnauthorized, response.Code, response.Body.String())
}

func TestSupplierReferenceConfigurationIndexAuthenticatesBeforeQueryOrStorage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := platform.NewRouter(engine.Group("/v1"), &authz.Client{}).WithCursorSealer(testutil.CursorSealer(t))
	supply.New().Routes(router, platform.Deps{})
	root := "/v1/supply/stock-owners/supply/organizations/019a55c0-1111-7111-8111-111111111112/locations/019a55c0-1111-7111-8111-111111111113/supplier-reference-configurations"
	for _, query := range []string{"", "?limit=bad", "?cursor=bad"} {
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, root+query, nil))
		require.Equal(t, 401, response.Code, response.Body.String())
	}
}

func TestSupplierReferenceWorkplaceAuthenticatesBeforeQueryOrSourceRead(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := platform.NewRouter(engine.Group("/v1"), &authz.Client{}).WithCursorSealer(testutil.CursorSealer(t))
	supply.New().Routes(router, platform.Deps{})
	path := "/v1/supply/stock-owners/supply/organizations/019a55c0-1111-7111-8111-111111111112/locations/019a55c0-1111-7111-8111-111111111113/supplier-reference-workplace"
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path+"?unknown=value", nil))
	require.Equal(t, 401, response.Code, response.Body.String())
}
