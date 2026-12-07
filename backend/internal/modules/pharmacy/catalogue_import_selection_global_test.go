package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/globalapi"
	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // own owner contract under test
	"github.com/tesserix/helivanta/internal/testutil"
)

func TestCatalogueImportSelectionThroughGlobalAPIRecoversOriginalAndPaginatesPrivateHistory(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	s := sc.sourceScenario
	server := httptest.NewServer(s.r)
	t.Cleanup(server.Close)
	gateway, err := globalapi.New(globalapi.Config{Development: true, Timeout: 5 * time.Second, Upstreams: map[string]string{"pharmacy": server.URL}})
	require.NoError(t, err)
	call := func(method, path, actor, body string, want int, headers ...http.Header) string {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+actor)
		request.Header.Set("Content-Type", "application/json")
		for _, set := range headers {
			for key, values := range set {
				for _, value := range values {
					request.Header.Add(key, value)
				}
			}
		}
		response := httptest.NewRecorder()
		gateway.ServeHTTP(response, request)
		require.Equal(t, want, response.Code, response.Body.String())
		return response.Body.String()
	}
	path := sc.root + "/" + uuid.Must(uuid.NewV7()).String()
	candidates := strings.TrimSuffix(sc.root, "/selections") + "/candidates?q=Test"
	var search struct {
		Data []json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", candidates, "editor", "", 200)), &search))
	require.Len(t, search.Data, 1)
	require.Contains(t, string(search.Data[0]), sc.product.VersionID.String())
	call("GET", candidates+"&q=Other", "editor", "", 400)
	call("GET", candidates, "editor", "", 409, http.Header{"X-Helivanta-Expected-Subject": {"user-other"}})
	for _, actor := range []string{"reader", "sibling", "foreign"} {
		call("GET", candidates, actor, "", 404)
	}
	for _, headers := range []http.Header{
		{"X-Helivanta-Expected-Tenant": {testutil.TenantB}},
		{"X-Helivanta-Expected-Subject": {"user-other"}},
		{"X-Helivanta-Expected-Subject": {""}},
		{"X-Helivanta-Expected-Subject": {"user-editor", "user-editor"}},
	} {
		call("PUT", path, "editor", sc.input, 409, headers)
	}
	call("GET", path, "editor", "", 404)
	account := http.Header{"X-Helivanta-Expected-Tenant": {testutil.TenantA}, "X-Helivanta-Expected-Subject": {"user-editor"}}
	before := selectionPharmacyEvents(t, s.db)
	first := call("PUT", path, "editor", sc.input, 201, account)
	require.JSONEq(t, first, call("GET", path, "editor", "", 200, account))
	require.JSONEq(t, first, call("PUT", path, "editor", sc.input, 200, account))
	for _, actor := range []string{"reader", "sibling", "foreign"} {
		call("GET", path, actor, "", 404)
		call("GET", sc.root+"/latest", actor, "", 404)
		call("GET", sc.root+"?limit=2", actor, "", 404)
	}
	for revision := 1; revision < 3; revision++ {
		input := strings.Replace(sc.input, `"expected_version":0`, fmt.Sprintf(`"expected_version":%d`, revision), 1)
		call("PUT", sc.root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", input, 201, account)
	}
	var page struct {
		Data []pharmacy.CatalogueImportSelection `json:"data"`
		Page struct {
			HasMore    bool    `json:"has_more"`
			NextCursor *string `json:"next_cursor"`
		} `json:"page"`
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", sc.root+"?limit=2", "editor", "", 200, account)), &page))
	require.Len(t, page.Data, 2)
	require.EqualValues(t, 3, page.Data[0].Version)
	require.EqualValues(t, 2, page.Data[1].Version)
	require.True(t, page.Page.HasMore)
	require.NotNil(t, page.Page.NextCursor)
	cursor := *page.Page.NextCursor
	require.NoError(t, json.Unmarshal([]byte(call("GET", sc.root+"?limit=2&cursor="+url.QueryEscape(cursor), "editor", "", 200, account)), &page))
	require.Len(t, page.Data, 1)
	require.EqualValues(t, 1, page.Data[0].Version)
	require.False(t, page.Page.HasMore)
	require.Nil(t, page.Page.NextCursor)
	call("GET", path, "editor", "", 409, http.Header{"X-Helivanta-Expected-Subject": {"user-other"}})
	call("GET", sc.root+"?limit=2&cursor=invalid", "editor", "", 400, account)
	testutil.PublishCatalogueSource(t, s.db, "recalled")
	require.JSONEq(t, first, call("PUT", path, "editor", sc.input, 200, account))
	input := strings.Replace(sc.input, `"expected_version":0`, `"expected_version":3`, 1)
	call("PUT", sc.root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", input, 409, account)
	require.Equal(t, before, selectionPharmacyEvents(t, s.db), "Routed proposals have no catalogue or stock event effect")
}
