package pharmacy

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/platform/respond"
)

func TestCatalogueImportHTTPInput(t *testing.T) {
	const original = `{"file_id":"0199e000-0000-7000-8000-000000000021","filename":"TEST catalogue.csv","content_type":"text/csv","size":38,"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`
	for _, tt := range []struct {
		name, from, to string
		status         int
	}{
		{"bounded CSV", "", "", 200},
		{"workbook", "text/csv", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", 200},
		{"maximum bytes", `"size":38`, `"size":5242880`, 200},
		{"filename boundary", "TEST catalogue.csv", strings.Repeat("💊", 180), 200},
		{"trim canonical name", "TEST catalogue.csv", `\ufeff TEST catalogue.csv \ufeff`, 200},
		{"oversize", "38", "5242881", 400},
		{"fractional size", "38", "1.5", 400},
		{"missing size", `"size":38,`, "", 400},
		{"null size", `"size":38`, `"size":null`, 400},
		{"wrong file version", "0199e000-0000-7000-8000-000000000021", "0199e000-0000-4000-8000-000000000021", 400},
		{"URN identifier", "0199e000-0000-7000-8000-000000000021", "urn:uuid:0199e000-0000-7000-8000-000000000021", 400},
		{"long name", "TEST catalogue.csv", strings.Repeat("💊", 181), 400},
		{"blank name", "TEST catalogue.csv", "   ", 400},
		{"control name", "TEST catalogue.csv", `TEST\u0000.csv`, 400},
		{"C1 control name", "TEST catalogue.csv", `TEST\u0085.csv`, 400},
		{"path name", "TEST catalogue.csv", "../TEST.csv", 400},
		{"backslash name", "TEST catalogue.csv", `TEST\\catalogue.csv`, 400},
		{"unsupported MIME", "text/csv", "image/png", 400},
		{"MIME parameters", "text/csv", "text/csv; charset=utf-8", 400},
		{"uppercase hash", strings.Repeat("a", 64), strings.Repeat("A", 64), 400},
		{"forged actor", `"size":38`, `"size":38,"actor_subject":"another-owner"`, 400},
		{"forged verdict", `"size":38`, `"size":38,"source_status":"available"`, 400},
		{"duplicate key", `"size":38`, `"size":38,"size":38`, 400},
		{"escaped duplicate key", `"size":38`, `"size":38,"\u0073ize":38`, 400},
		{"bad UTF-8", "TEST catalogue.csv", string([]byte{0xff}), 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := original
			if tt.from != "" {
				body = strings.Replace(body, tt.from, tt.to, 1)
			}
			r := gin.New()
			r.PUT("/intent", func(c *gin.Context) {
				var input CatalogueImportSourceInput
				if decodeCatalogueWithin(c, &input, 4096) {
					respond.OK(c, input)
				}
			})
			got := httptest.NewRecorder()
			request := httptest.NewRequest("PUT", "/intent", bytes.NewBufferString(body))
			request.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(got, request)
			require.Equal(t, tt.status, got.Code, got.Body.String())
		})
	}
}
