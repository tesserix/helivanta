package pharmacy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRegistryWriteErrorsDescribeTheRegistration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, resource := range []string{"pharmacy", "outlet"} {
		t.Run(resource, func(t *testing.T) {
			for _, tc := range []struct {
				name          string
				err           error
				status        int
				code, message string
			}{
				{"duplicate code", &pgconn.PgError{Code: "23505"}, 409, "conflict", resource + " code or registration reference already exists"},
				{"wrapped duplicate", fmt.Errorf("registration: %w", &pgconn.PgError{Code: "23505"}), 409, "conflict", resource + " code or registration reference already exists"},
				{"changed command", errStockIdentity, 409, "conflict", resource + " registration already exists with different details"},
				{"foreign parent", &pgconn.PgError{Code: "23503"}, 404, "not_found", "pharmacy resource not found"},
				{"hidden resource", gorm.ErrRecordNotFound, 404, "not_found", "pharmacy resource not found"},
				{"authorization unavailable", errPharmacyAccessUnavailable, 503, "authorization_unavailable", "pharmacy access is temporarily unavailable"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					w := httptest.NewRecorder()
					r := gin.New()
					r.PUT("/registration", func(c *gin.Context) { registryWriteError(c, tc.err, resource) })
					r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/registration", nil))
					require.Equal(t, tc.status, w.Code, w.Body.String())
					require.JSONEq(t, fmt.Sprintf(`{"error":%q,"message":%q}`, tc.code, tc.message), w.Body.String())
				})
			}
		})
	}
}
