package globalapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authz"
)

func TestCatalogueImportSourceIntentThroughGlobalAPI(t *testing.T) {
	cloud := testinfra.NewGCSProtocol(t)
	files, err := attachments.NewGCS(cloud.Client, cloud.Quarantine, cloud.Released)
	require.NoError(t, err)
	permissions := []authz.Permission{pharmacy.PermCatalogueRead, pharmacy.PermCatalogueWrite, pharmacy.PermAccessManage}
	owner, _, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{
		Tokens:  map[string]string{"editor": testutil.TenantA, "reader": testutil.TenantA, "foreign": testutil.TenantB},
		Perms:   map[string][]authz.Permission{"editor": permissions, "reader": permissions, "foreign": permissions},
		Modules: []platform.Module{pharmacy.New()}, Documents: files, PharmacyEvidenceEnabled: true,
	})
	server := httptest.NewServer(owner)
	t.Cleanup(server.Close)
	gateway, err := New(Config{Development: true, Timeout: 5 * time.Second, Upstreams: map[string]string{"pharmacy": server.URL}})
	require.NoError(t, err)
	call := func(method, path, token, body string, want int, headers ...http.Header) string {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		for _, set := range headers {
			for key, values := range set {
				for _, value := range values {
					request.Header.Add(key, value)
				}
			}
		}
		got := httptest.NewRecorder()
		gateway.ServeHTTP(got, request)
		require.Equal(t, want, got.Code, got.Body.String())
		return got.Body.String()
	}
	pharmacyID, outletID := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	root := "/v1/pharmacy/pharmacies/" + pharmacyID
	call("PUT", root, "editor", `{"code":"TEST-IMPORT","name":"TEST Independent Pharmacy","ownership_type":"independent"}`, 200)
	root += "/outlets/" + outletID
	call("PUT", root, "editor", `{"code":"TEST-MAIN","name":"TEST Import Outlet","country_code":"IN","timezone":"Asia/Kolkata"}`, 200)
	call("PUT", root+"/access/user-editor", "editor", `{"level":"editor"}`, 200)
	call("PUT", root+"/access/user-reader", "editor", `{"level":"reader"}`, 200)
	collection := root + "/catalogue/imports"
	var page struct {
		Data []json.RawMessage `json:"data"`
		Page struct {
			NextCursor *string `json:"next_cursor"`
			HasMore    bool    `json:"has_more"`
		} `json:"page"`
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", collection+"?limit=1", "reader", "", 200)), &page))
	require.Empty(t, page.Data)
	require.False(t, page.Page.HasMore)
	require.Nil(t, page.Page.NextCursor)
	path := collection + "/" + uuid.Must(uuid.NewV7()).String()
	body := fmt.Sprintf(`{"file_id":%q,"filename":"TEST private catalogue.csv","content_type":"text/csv","size":38,"sha256":%q}`, uuid.Must(uuid.NewV7()).String(), strings.Repeat("a", 64))
	for _, headers := range []http.Header{
		{"X-Helivanta-Expected-Tenant": {testutil.TenantB}},
		{"X-Helivanta-Expected-Subject": {"another-owner"}},
		{"X-Helivanta-Expected-Subject": {""}},
		{"X-Helivanta-Expected-Subject": {"user-editor", "user-editor"}},
	} {
		call("PUT", path, "editor", body, 409, headers)
	}
	call("GET", path, "editor", "", 404)
	call("PUT", path, "reader", body, 404)
	call("PUT", path, "foreign", body, 404)
	account := http.Header{"X-Helivanta-Expected-Tenant": {testutil.TenantA}, "X-Helivanta-Expected-Subject": {"user-editor"}}
	created := call("PUT", path, "editor", body, 201, account)
	require.JSONEq(t, created, call("PUT", path, "editor", body, 200, account))
	require.JSONEq(t, created, call("GET", path, "reader", "", 200))
	require.NoError(t, json.Unmarshal([]byte(call("GET", collection+"?limit=1", "reader", "", 200)), &page))
	require.Len(t, page.Data, 1)
	require.JSONEq(t, created, string(page.Data[0]))
	require.False(t, page.Page.HasMore)
	require.Nil(t, page.Page.NextCursor)
	call("GET", collection, "foreign", "", 404)
	call("GET", collection, "editor", "", 409, http.Header{"X-Helivanta-Expected-Subject": {"another-owner"}})
	call("GET", collection+"?limit=101", "reader", "", 400)
	call("GET", collection+"?status=available", "reader", "", 400)
	call("GET", path, "foreign", "", 404)
	call("GET", path, "editor", "", 409, http.Header{"X-Helivanta-Expected-Subject": {"another-owner"}})
	call("PUT", path, "editor", strings.Replace(body, "TEST private catalogue.csv", "TEST changed.csv", 1), 409, account)
}
