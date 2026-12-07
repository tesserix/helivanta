package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogueImportValidationRetainsPreparedManifestAndOriginalReplay(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	preview := uuid.Must(uuid.NewV7()).String()
	previewPath := s.path + "/previews/" + preview
	mapping := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`, s.progress(t)["source_version"])
	require.Equal(t, 201, do(s.r, "PUT", previewPath, "editor", mapping).Code)
	validation := uuid.Must(uuid.NewV7()).String()
	path := previewPath + "/validations/" + validation
	input := `{"preview_version":1,"expected_version":0}`
	created := do(s.r, "PUT", path, "editor", input)
	require.Equal(t, 201, created.Code, created.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.Equal(t, validation, receipt["id"])
	require.Equal(t, preview, receipt["preview_id"])
	require.Equal(t, s.input.BatchID, receipt["batch_id"])
	require.Equal(t, "user-editor", receipt["actor_subject"])
	require.Equal(t, "prepared", receipt["state"])
	require.Equal(t, float64(1), receipt["row_count"])
	require.Equal(t, float64(1), receipt["version"])
	require.Equal(t, float64(0), receipt["processed_row_count"])
	require.Equal(t, float64(0), receipt["matched_row_count"])
	require.Equal(t, float64(0), receipt["review_row_count"])
	require.Equal(t, float64(0), receipt["rejected_row_count"])
	require.Regexp(t, `^[a-f0-9]{64}$`, receipt["preview_sha256"])
	require.Regexp(t, `^[a-f0-9]{64}$`, receipt["upload_sha256"])
	require.NotEmpty(t, receipt["created_at"])
	replay := do(s.r, "PUT", path, "editor", input)
	require.Equal(t, 200, replay.Code, replay.Body.String())
	require.JSONEq(t, created.Body.String(), replay.Body.String())
	recovered := do(s.r, "GET", path, "editor", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, created.Body.String(), recovered.Body.String())
	for _, token := range []string{"reader", "sibling", "foreign"} {
		got := do(s.r, "GET", path, token, "")
		require.Equal(t, 404, got.Code, got.Body.String())
		require.NotContains(t, got.Body.String(), validation)
	}
	changed := do(s.r, "PUT", path, "editor", `{"preview_version":1,"expected_version":1}`)
	require.Equal(t, 409, changed.Code, changed.Body.String())
}
