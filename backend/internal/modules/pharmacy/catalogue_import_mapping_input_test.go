package pharmacy_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	pharmacy "github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // owning module input under test
)

func TestCatalogueImportMappingInputIsStrictAndContainsNoFileValues(t *testing.T) {
	body := `{"expected_version":0,"name":"  TEST mapping  ","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"},{"header":"__proto__.private","field":"brand_name"}],"reason":"  TEST reviewed exact mapping  "}`
	var input pharmacy.CatalogueImportMappingInput
	require.NoError(t, json.Unmarshal([]byte(body), &input))
	require.Equal(t, "TEST mapping", input.Name)
	require.Equal(t, "TEST reviewed exact mapping", input.Reason)
	require.Equal(t, "__proto__.private", input.Columns[1].Header)
	workbook := strings.Replace(body, "text/csv", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", 1)
	require.NoError(t, json.Unmarshal([]byte(workbook), &input))
	for name, invalid := range map[string]string{
		"array":              "[]",
		"unknown actor":      strings.Replace(body, `"expected_version":0`, `"expected_version":0,"actor_subject":"TEST supplied"`, 1),
		"file values":        strings.Replace(body, `"expected_version":0`, `"expected_version":0,"raw_rows":["TEST private values"]`, 1),
		"missing expected":   strings.Replace(body, `"expected_version":0,`, "", 1),
		"null expected":      strings.Replace(body, `"expected_version":0`, `"expected_version":null`, 1),
		"fractional version": strings.Replace(body, `"expected_version":0`, `"expected_version":0.5`, 1),
		"negative version":   strings.Replace(body, `"expected_version":0`, `"expected_version":-1`, 1),
		"overflow version":   strings.Replace(body, `"expected_version":0`, `"expected_version":9007199254740991`, 1),
		"duplicate property": strings.Replace(body, `"expected_version":0`, `"expected_version":0,"expected_version":0`, 1),
		"unknown state":      strings.Replace(body, `"state":"active"`, `"state":"approved"`, 1),
		"unknown format":     strings.Replace(body, "text/csv", "application/pdf", 1),
		"empty name":         strings.Replace(body, "  TEST mapping  ", " ", 1),
		"name too long":      strings.Replace(body, "  TEST mapping  ", strings.Repeat("x", 101), 1),
		"reason too short":   strings.Replace(body, "  TEST reviewed exact mapping  ", "four", 1),
		"reason control":     strings.Replace(body, "  TEST reviewed exact mapping  ", `TEST\u0000reason`, 1),
		"null columns":       strings.Replace(body, `[{"header":"Code","field":"local_code"},{"header":"__proto__.private","field":"brand_name"}]`, `null`, 1),
		"no local code":      strings.Replace(body, `"local_code"`, `"generic_name"`, 1),
		"duplicate field":    strings.Replace(body, `"brand_name"`, `"local_code"`, 1),
		"duplicate header":   strings.Replace(body, `"__proto__.private"`, `"Code"`, 1),
		"unknown field":      strings.Replace(body, `"brand_name"`, `"supplied_master_id"`, 1),
		"binding property":   strings.Replace(body, `"header":"Code"`, `"header":"Code","source_value":"TEST private"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			var value pharmacy.CatalogueImportMappingInput
			require.Error(t, json.Unmarshal([]byte(invalid), &value))
		})
	}
}
