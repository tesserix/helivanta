package pharmacy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authn"
)

func TestWardIndentCommandBodiesReachAuthorization(t *testing.T) {
	for _, chunked := range []bool{false, true} {
		t.Run(map[bool]string{false: "content length", true: "chunked"}[chunked], func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set("authn.principal", authn.Principal{TenantID: "0199e000-0000-4000-8000-000000000001", Subject: "TEST-requester"})
			})
			router.PUT("/v1/pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/ward-indents/:indent", (&catalogueHandlers{}).putWardIndent)
			body := `{"occupancy_id":"0199e000-0000-7000-8000-000000000005","lines":[{"product_id":"0199e000-0000-7000-8000-000000000006","requested_units":2}]}`
			req := httptest.NewRequest(http.MethodPut, wardIndentBase+"/outlets/0199e000-0000-7000-8000-000000000003/ward-indents/0199e000-0000-7000-8000-000000000004", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			if chunked {
				req.ContentLength = -1
				req.TransferEncoding = []string{"chunked"}
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			require.Equal(t, http.StatusServiceUnavailable, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), "authorization_unavailable", "valid commands reach the fail-closed authority boundary")
		})
	}
}

const wardIndentBase = "/v1/pharmacy/hospitals/0199e000-0000-4000-8000-000000000001/departments/0199e000-0000-7000-8000-000000000002"

func TestWardIndentRoutesRequireAuthentication(t *testing.T) {
	router := gin.New()
	wardIndentRoutes(platform.NewRouter(router.Group("/v1/pharmacy"), stockHoldRegistrationOnly{}), &catalogueHandlers{})
	outlet := "/outlets/0199e000-0000-7000-8000-000000000003"
	indent := outlet + "/ward-indents/0199e000-0000-7000-8000-000000000004"
	for method, paths := range map[string][]string{
		http.MethodGet: {"/ward-indent-outlet-choices", outlet + "/ward-indent-products", outlet + "/ward-indent-occupant?bed_code=B1", outlet + "/ward-indents", indent},
		http.MethodPut: {indent, indent + "/cancellation"},
	} {
		for _, path := range paths {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, wardIndentBase+path, nil))
			require.Equal(t, 401, response.Code, method+" "+path)
			require.NotContains(t, response.Body.String(), "data")
		}
	}
}

func TestWardIndentLocationCodeShape(t *testing.T) {
	for _, ok := range []string{"B1", "ICU-04", "A"} {
		require.True(t, wardIndentLocation.MatchString(ok), ok)
	}
	for _, bad := range []string{"", "b1", "-B1", "B 1", "B1;DROP", "ABCDEFGHIJKLMNOPQRSTU"} {
		require.False(t, wardIndentLocation.MatchString(bad), bad)
	}
}

func TestWardIndentNameRejectsUntrimmedOrOversized(t *testing.T) {
	require.True(t, wardIndentName("City Hospital"))
	require.False(t, wardIndentName(" City Hospital"))
	require.False(t, wardIndentName(""))
	long := make([]byte, 201)
	for i := range long {
		long[i] = 'a'
	}
	require.False(t, wardIndentName(string(long)))
}

func TestWardIndentOccupantAcceptsRoomAndBed(t *testing.T) {
	for _, query := range []string{"room_code=SYN-R&bed_code=SYN-B", "bed_code=SYN-B", "room_code=SYN-R", "room_code=" + strings.Repeat("R", 20) + "&bed_code=" + strings.Repeat("B", 20)} {
		t.Run(query, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set("authn.principal", authn.Principal{TenantID: "0199e000-0000-4000-8000-000000000001", Subject: "TEST-requester"})
			})
			router.GET("/v1/pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/ward-indent-occupant", (&catalogueHandlers{}).getWardIndentOccupant)
			req := httptest.NewRequest(http.MethodGet, wardIndentBase+"/outlets/0199e000-0000-7000-8000-000000000003/ward-indent-occupant?"+query, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			require.Equal(t, http.StatusServiceUnavailable, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), "authorization_unavailable", "valid location selectors reach the authority boundary")
		})
	}
}
