package pharmacy

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/platform/respond"
)

func TestCatalogueTemplateHTTPInput(t *testing.T) {
	const original = `{"expected_version":0,"name":"Synthetic preparation","state":"active","surgery_kit":false,"effective_from":"2026-12-07","reason":"Synthetic acceptance","lines":[{"kind":"product","product_id":"0199e000-0000-7000-8000-000000000001","product_version":1,"quantity_units":2,"unit_of_issue":"piece"}]}`
	for _, tt := range []struct {
		name   string
		from   string
		to     string
		status int
	}{
		{"explicit zero and false", "", "", 200},
		{"generic is not a local branded shortcut", `"kind":"product"`, `"kind":"generic"`, 400},
		{"generic canonical formulation without a local item", `"kind":"product","product_id":"0199e000-0000-7000-8000-000000000001","product_version":1`, `"kind":"generic","formulation_id":"0199e000-0000-7000-8000-000000000002","formulation_version_id":"0199e000-0000-7000-8000-000000000003"`, 200},
		{"mixed identity is refused", `"product_version":1`, `"product_version":1,"formulation_id":"0199e000-0000-7000-8000-000000000002","formulation_version_id":"0199e000-0000-7000-8000-000000000003"`, 400},
		{"generic requires its formulation version", `"kind":"product","product_id":"0199e000-0000-7000-8000-000000000001","product_version":1`, `"kind":"generic","formulation_id":"0199e000-0000-7000-8000-000000000002"`, 400},
		{"missing expected revision", `"expected_version":0,`, "", 400},
		{"missing kit choice", `"surgery_kit":false,`, "", 400},
		{"null kit choice", `"surgery_kit":false`, `"surgery_kit":null`, 400},
		{"zero quantity", `"quantity_units":2`, `"quantity_units":0`, 400},
		{"fractional quantity", `"quantity_units":2`, `"quantity_units":1.5`, 400},
		{"quantity over bound", `"quantity_units":2`, `"quantity_units":1000000001`, 400},
		{"invalid calendar date", "2026-12-07", "2026-02-30", 400},
		{"timestamp instead of date", "2026-12-07", "2026-12-07T00:00:00Z", 400},
		{"wrong identifier version", "0199e000-0000-7000-8000-000000000001", "0199e000-0000-4000-8000-000000000001", 400},
		{"control in name", "Synthetic preparation", `Synthetic\u0000preparation`, 400},
		{"control in reason", "Synthetic acceptance", `Synthetic\u0000acceptance`, 400},
		{"blank name", "Synthetic preparation", "   ", 400},
		{"BOM-only name", "Synthetic preparation", "\ufeff", 400},
		{"BOM-padded name", "Synthetic preparation", "\ufeffSynthetic preparation\ufeff", 200},
		{"NEL is retained", "Synthetic preparation", "\u0085Synthetic preparation\u0085", 200},
		{"Unicode name boundary", "Synthetic preparation", strings.Repeat("😀", 100), 200},
		{"Unicode name too long", "Synthetic preparation", strings.Repeat("😀", 101), 400},
		{"forged authority", `"expected_version":0`, `"approved_by":"forged","expected_version":0`, 400},
		{"implicit pack conversion", `"quantity_units":2`, `"pack_size":10,"quantity_units":2`, 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := original
			if tt.from != "" {
				body = strings.Replace(body, tt.from, tt.to, 1)
			}
			r := gin.New()
			r.PUT("/intent", func(c *gin.Context) {
				var in CatalogueTemplateInput
				if decodeCatalogueWithin(c, &in, 64<<10) {
					respond.OK(c, in)
				}
			})
			w := httptest.NewRecorder()
			request := httptest.NewRequest("PUT", "/intent", bytes.NewBufferString(body))
			request.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, request)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			if tt.status == 200 {
				var result CatalogueTemplateInput
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
				require.Equal(t, int64(0), *result.ExpectedVersion)
				require.False(t, *result.SurgeryKit)
				require.Equal(t, int64(2), result.Lines[0].QuantityUnits)
				require.Equal(t, "piece", result.Lines[0].UnitOfIssue)
				if tt.name == "BOM-padded name" {
					require.Equal(t, "Synthetic preparation", result.Name)
				}
				if tt.name == "NEL is retained" {
					require.Equal(t, "\u0085Synthetic preparation\u0085", result.Name)
				}
			}
		})
	}
}
