package pharmacy

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const selectionInputExample = `{"preview_version":1,"expected_version":0,"version_id":"0199e000-0000-7000-8000-000000000008","formulation_version_id":"0199e000-0000-7000-8000-000000000009","reason":"TEST deliberate selection"}`

func TestCatalogueImportSelectionInputAcceptsExactProposedIdentity(t *testing.T) {
	var input CatalogueImportSelectionInput
	require.NoError(t, json.Unmarshal([]byte(selectionInputExample), &input))
	require.EqualValues(t, 1, input.PreviewVersion)
	require.Zero(t, input.ExpectedVersion)
	require.Equal(t, "0199e000-0000-7000-8000-000000000008", input.VersionID.String())
	require.Equal(t, "0199e000-0000-7000-8000-000000000009", input.FormulationVersionID.String())
	require.Equal(t, "TEST deliberate selection", input.Reason)
}

func TestCatalogueImportSelectionInputRejectsAmbiguousOrInvalidIntent(t *testing.T) {
	for name, raw := range map[string]string{
		"missing expected version":   strings.Replace(selectionInputExample, `"expected_version":0,`, "", 1),
		"duplicate reason":           strings.Replace(selectionInputExample, `"reason":`, `"reason":"TEST earlier intent","reason":`, 1),
		"duplicate source version":   strings.Replace(selectionInputExample, `"version_id":`, `"version_id":"0199e000-0000-7000-8000-000000000098","version_id":`, 1),
		"untrusted source object":    strings.Replace(selectionInputExample, `"reason":`, `"source":{"state":"active"},"reason":`, 1),
		"client approval":            strings.Replace(selectionInputExample, `"reason":`, `"state":"approved","reason":`, 1),
		"null source version":        strings.Replace(selectionInputExample, `"0199e000-0000-7000-8000-000000000008"`, "null", 1),
		"zero source version":        strings.Replace(selectionInputExample, "0199e000-0000-7000-8000-000000000008", "00000000-0000-0000-0000-000000000000", 1),
		"negative expected version":  strings.Replace(selectionInputExample, `"expected_version":0`, `"expected_version":-1`, 1),
		"unsafe expected version":    strings.Replace(selectionInputExample, `"expected_version":0`, `"expected_version":9007199254740991`, 1),
		"unselected preview":         strings.Replace(selectionInputExample, `"preview_version":1`, `"preview_version":0`, 1),
		"unsafe preview version":     strings.Replace(selectionInputExample, `"preview_version":1`, `"preview_version":9007199254740992`, 1),
		"blank reason":               strings.Replace(selectionInputExample, "TEST deliberate selection", "     ", 1),
		"short reason":               strings.Replace(selectionInputExample, "TEST deliberate selection", "TEST", 1),
		"short supplementary reason": strings.Replace(selectionInputExample, "TEST deliberate selection", "😀😀😀", 1),
		"short accented reason":      strings.Replace(selectionInputExample, "TEST deliberate selection", "éééé", 1),
		"control reason":             strings.Replace(selectionInputExample, "TEST deliberate selection", `TEST\u0000 reason`, 1),
		"oversized UTF8 reason":      strings.Replace(selectionInputExample, "TEST deliberate selection", strings.Repeat("😀", 76), 1),
		"invalid UTF8":               strings.Replace(selectionInputExample, "TEST deliberate selection", string([]byte{0xff})+" TEST", 1),
		"extra JSON":                 selectionInputExample + ` {"reason":"TEST other"}`,
	} {
		t.Run(name, func(t *testing.T) {
			var input CatalogueImportSelectionInput
			require.Error(t, json.Unmarshal([]byte(raw), &input))
		})
	}
}

func TestCatalogueImportSelectionInputNormalizesOnlySurroundingReasonSpace(t *testing.T) {
	raw := strings.Replace(selectionInputExample, "TEST deliberate selection", "  TEST deliberate selection  ", 1)
	var input CatalogueImportSelectionInput
	require.NoError(t, json.Unmarshal([]byte(raw), &input))
	require.Equal(t, "TEST deliberate selection", input.Reason)
}
