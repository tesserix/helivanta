package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogueImportPreviewLatestRecoversCurrentRevision(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	path := s.path + "/previews/latest"
	before := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, before.Code, before.Body.String())
	require.JSONEq(t, fmt.Sprintf(`{"batch_id":%q,"outlet_id":%q,"preview":null}`, s.input.BatchID, s.input.OutletID), before.Body.String())
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	var first string
	for version := 1; version <= 2; version++ {
		id := uuid.Must(uuid.NewV7()).String()
		body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":%d,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, s.progress(t)["source_version"], version-1)
		created := do(s.r, "PUT", s.path+"/previews/"+id, "editor", body)
		require.Equal(t, 201, created.Code, created.Body.String())
		current := do(s.r, "GET", path, "reader", "")
		require.Equal(t, 200, current.Code, current.Body.String())
		var latest map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(current.Body.Bytes(), &latest))
		require.JSONEq(t, created.Body.String(), string(latest["preview"]))
		require.JSONEq(t, fmt.Sprintf(`%q`, s.input.BatchID), string(latest["batch_id"]))
		require.NotContains(t, current.Body.String(), "TEST private item")
		require.NotContains(t, current.Body.String(), "storage.googleapis.com")
		if version == 1 {
			first = id
		}
	}
	old := do(s.r, "GET", s.path+"/previews/"+first, "reader", "")
	require.Equal(t, 200, old.Code)
	var original map[string]any
	require.NoError(t, json.Unmarshal(old.Body.Bytes(), &original))
	require.Equal(t, float64(1), original["preview_version"])
	for _, actor := range []string{"outsider", "foreign"} {
		denied := do(s.r, "GET", path, actor, "")
		require.Equal(t, 404, denied.Code, denied.Body.String())
	}
	invalid := do(s.r, "GET", path+"?actor_subject=editor", "reader", "")
	require.Equal(t, 400, invalid.Code, invalid.Body.String())
}
