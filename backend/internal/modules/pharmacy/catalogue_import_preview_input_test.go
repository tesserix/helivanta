package pharmacy_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	pharmacy "github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // own module public input and receipt models under test
)

func TestCatalogueImportPreviewInputRequiresAnUnambiguousVersionedMapping(t *testing.T) {
	valid := `{"source_version":4,"expected_preview_version":0,"sheet_name":"Source α","columns":[{"header":"Code","field":"local_code"}]}`
	var decoded pharmacy.CatalogueImportPreviewInput
	require.NoError(t, json.Unmarshal([]byte(valid), &decoded))
	require.Equal(t, int64(4), decoded.SourceVersion)
	require.Equal(t, int64(0), decoded.ExpectedPreviewVersion)
	require.Equal(t, "Source α", decoded.SheetName)
	require.Equal(t, []pharmacy.CatalogueImportColumnBinding{{Header: "Code", Field: "local_code"}}, decoded.Columns)
	for name, input := range map[string]string{
		"duplicate source":              strings.Replace(valid, `"source_version":4`, `"source_version":3,"source_version":4`, 1),
		"missing expected version":      strings.Replace(valid, `"expected_preview_version":0,`, ``, 1),
		"null expected version":         strings.Replace(valid, `"expected_preview_version":0`, `"expected_preview_version":null`, 1),
		"unknown field":                 strings.Replace(valid, `"sheet_name"`, `"approved":true,"sheet_name"`, 1),
		"duplicate header property":     strings.Replace(valid, `"header":"Code"`, `"header":"Other","header":"Code"`, 1),
		"unknown binding property":      strings.Replace(valid, `"header":"Code"`, `"header":"Code","trusted":true`, 1),
		"missing local code binding":    strings.Replace(valid, `"field":"local_code"`, `"field":"brand_name"`, 1),
		"negative source version":       strings.Replace(valid, `"source_version":4`, `"source_version":-1`, 1),
		"fractional source version":     strings.Replace(valid, `"source_version":4`, `"source_version":1.5`, 1),
		"unrepresentable next revision": strings.Replace(valid, `"expected_preview_version":0`, `"expected_preview_version":9007199254740991`, 1),
		"control in header":             strings.Replace(valid, `"header":"Code"`, `"header":"Code\n"`, 1),
		"body too large":                strings.Replace(valid, `"sheet_name":"Source α"`, `"sheet_name":"`+strings.Repeat("x", 65536)+`"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			var inputValue pharmacy.CatalogueImportPreviewInput
			require.Error(t, json.Unmarshal([]byte(input), &inputValue))
		})
	}
}
