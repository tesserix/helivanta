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
	"github.com/tesserix/helivanta/internal/modules/drugmaster"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestOutletMedicineImportThroughGlobalAPIPinsIdentityAndRejectsStaleOrUnauthorizedCommands(t *testing.T) {
	perms := []authz.Permission{pharmacy.PermCatalogueRead, pharmacy.PermCatalogueWrite, pharmacy.PermAccessManage}
	owner, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{
		Tokens:  map[string]string{"editor": testutil.TenantA, "reader": testutil.TenantA, "foreign": testutil.TenantB},
		Perms:   map[string][]authz.Permission{"editor": perms, "reader": perms, "foreign": perms},
		Modules: []platform.Module{drugmaster.New(), pharmacy.New()},
	})
	server := httptest.NewServer(owner)
	t.Cleanup(server.Close)
	gateway, err := New(Config{Development: true, Timeout: 5 * time.Second, Upstreams: map[string]string{"pharmacy": server.URL}})
	require.NoError(t, err)
	call := func(method, path, token, body string, want int, headers ...http.Header) string {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		for _, set := range headers {
			for key, values := range set {
				for _, value := range values {
					r.Header.Add(key, value)
				}
			}
		}
		w := httptest.NewRecorder()
		gateway.ServeHTTP(w, r)
		require.Equal(t, want, w.Code, w.Body.String())
		return w.Body.String()
	}
	organization, outlet, product := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	root := "/v1/pharmacy/pharmacies/" + organization.String()
	call("PUT", root, "editor", `{"code":"TEST-MASTER","name":"TEST Independent Pharmacy","ownership_type":"independent"}`, 200)
	root += "/outlets/" + outlet.String()
	call("PUT", root, "editor", `{"code":"TEST-MAIN","name":"TEST Main Outlet","country_code":"IN","timezone":"Asia/Kolkata"}`, 200)
	call("PUT", root+"/access/user-editor", "editor", `{"level":"editor"}`, 200)
	call("PUT", root+"/access/user-reader", "editor", `{"level":"reader"}`, 200)
	search := root + "/catalogue/drugmaster?q=Test"
	call("GET", search, "foreign", "", 404)
	var empty struct {
		Data []stockproduct.CatalogueProduct
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", search, "editor", "", 200)), &empty))
	require.Empty(t, empty.Data)
	publishStockProduct(t, db, "active")
	var found struct {
		Data []stockproduct.CatalogueProduct
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", search, "editor", "", 200)), &found))
	require.Len(t, found.Data, 1)
	source := found.Data[0]
	var similar stockproduct.CatalogueSearchResult
	misspelled := root + "/catalogue/drugmaster?q=TEST%20Stok"
	require.NoError(t, json.Unmarshal([]byte(call("GET", misspelled, "editor", "", 200)), &similar))
	require.Empty(t, similar.Data, "ordinary prefix search must not silently become fuzzy")
	require.NoError(t, json.Unmarshal([]byte(call("GET", misspelled+"&matching=similar&form=capsule&strength_value=500&strength_unit=mg", "editor", "", 200)), &similar))
	require.Equal(t, found.Data, similar.Data, "explicit similar-name candidates retain the same published medicine identity")
	require.Equal(t, "similar", similar.Matching)
	require.False(t, similar.Truncated)
	var filtered struct {
		Data []stockproduct.CatalogueProduct
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", search+"&form=capsule&strength_value=500.0&strength_unit=mg", "editor", "", 200)), &filtered))
	require.Equal(t, found.Data, filtered.Data, "exact form and strength filters preserve the current source versions")
	call("GET", search+"&form=capsule&strength_value=500&strength_unit=mg", "foreign", "", 404)
	for _, suffix := range []string{"&form=tablet", "&strength_value=250&strength_unit=mg"} {
		require.NoError(t, json.Unmarshal([]byte(call("GET", search+suffix, "editor", "", 200)), &filtered))
		require.Empty(t, filtered.Data, "valid filters with no matching current pack stay empty")
	}
	for _, suffix := range []string{"&form=", "&form=capsule&form=tablet", "&unknown=value", "&strength_value=500", "&strength_unit=mg", "&per_value=5&per_unit=mL", "&strength_value=500&strength_unit=mg&per_value=5"} {
		call("GET", search+suffix, "editor", "", 400)
	}
	command := fmt.Sprintf(`{"version_id":%q,"formulation_version_id":%q,"currency":"INR","mrp_minor":12500,"sku":"TEST.MOX-500"}`, source.VersionID, source.FormulationVersionID)
	for _, tc := range []struct {
		name    string
		headers http.Header
	}{
		{"wrong-subject", http.Header{"X-Helivanta-Expected-Subject": {"user-other"}}},
		{"empty-subject", http.Header{"X-Helivanta-Expected-Subject": {""}}},
		{"repeated-subject", http.Header{"X-Helivanta-Expected-Subject": {"user-editor", "user-editor"}}},
		{"wrong-tenant", http.Header{"X-Helivanta-Expected-Tenant": {testutil.TenantB}}},
		{"repeated-tenant", http.Header{"X-Helivanta-Expected-Tenant": {testutil.TenantA, testutil.TenantA}}},
	} {
		t.Run("adoption-expectation-"+tc.name, func(t *testing.T) {
			caseRoot := "/v1/pharmacy/pharmacies/" + organization.String() + "/outlets/" + uuid.Must(uuid.NewV7()).String()
			call("PUT", caseRoot, "editor", fmt.Sprintf(`{"code":%q,"name":"TEST Actor Outlet","country_code":"IN","timezone":"Asia/Kolkata"}`, strings.ToUpper("TEST-"+tc.name)), 200)
			call("PUT", caseRoot+"/access/user-editor", "editor", `{"level":"editor"}`, 200)
			casePath := caseRoot + "/catalogue/products/" + uuid.Must(uuid.NewV7()).String()
			r := httptest.NewRequest(http.MethodPut, casePath+"/from-drugmaster", strings.NewReader(command))
			r.Header.Set("Authorization", "Bearer editor")
			r.Header.Set("Content-Type", "application/json")
			for key, values := range tc.headers {
				for _, value := range values {
					r.Header.Add(key, value)
				}
			}
			w := httptest.NewRecorder()
			gateway.ServeHTTP(w, r)
			require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"session_changed"`)
			call("GET", casePath, "editor", "", 404)
			var products struct {
				Data []map[string]any
			}
			require.NoError(t, json.Unmarshal([]byte(call("GET", caseRoot+"/catalogue/products?limit=25", "editor", "", 200)), &products))
			require.Empty(t, products.Data, "refused actor expectations must not adopt an outlet product")
		})
	}
	path := root + "/catalogue/products/" + product.String()
	call("PUT", path+"/from-drugmaster", "reader", command, 404)
	call("PUT", path+"/from-drugmaster", "foreign", command, 404)
	call("PUT", path+"/from-drugmaster", "reader", command, 404, http.Header{"X-Helivanta-Expected-Tenant": {testutil.TenantA}, "X-Helivanta-Expected-Subject": {"user-reader"}})
	call("PUT", path+"/from-drugmaster", "foreign", command, 404, http.Header{"X-Helivanta-Expected-Tenant": {testutil.TenantB}, "X-Helivanta-Expected-Subject": {"user-foreign"}})
	call("PUT", path+"/from-drugmaster", "editor", fmt.Sprintf(`{"version_id":%q,"currency":"INR","mrp_minor":12500}`, source.VersionID), 400)
	first := call("PUT", path+"/from-drugmaster", "editor", command, 200, http.Header{"X-Helivanta-Expected-Tenant": {testutil.TenantA}, "X-Helivanta-Expected-Subject": {"user-editor"}})
	require.NotNil(t, source.Gtin)
	barcode := root + "/catalogue/barcodes/" + *source.Gtin
	require.JSONEq(t, first, call("GET", barcode, "editor", "", 200))
	call("GET", barcode, "foreign", "", 404)
	require.JSONEq(t, first, call("PUT", path+"/from-drugmaster", "editor", command, 200))
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(first), &result))
	require.Equal(t, "TEST.MOX-500", result["sku"], "adoption preserves the outlet's chosen local item code atomically with the exact medicine identity")
	require.JSONEq(t, first, call("PUT", path+"/from-drugmaster", "editor", strings.Replace(command, "TEST.MOX-500", " test.mox-500 ", 1), 200), "normalization recovers the same immutable receipt")
	for _, invalid := range []string{"", " ", "-BAD", "BAD:CODE", strings.Repeat("A", 41), "药"} {
		bad := strings.Replace(command, `"sku":"TEST.MOX-500"`, fmt.Sprintf(`"sku":%q`, invalid), 1)
		call("PUT", root+"/catalogue/products/"+uuid.Must(uuid.NewV7()).String()+"/from-drugmaster", "editor", bad, 400)
	}
	var afterInvalid struct {
		Data []json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", root+"/catalogue/products", "editor", "", 200)), &afterInvalid))
	require.Len(t, afterInvalid.Data, 1, "invalid local codes have no catalogue effect")

	call("PUT", path+"/from-drugmaster", "editor", strings.Replace(command, "TEST.MOX-500", "TEST.OTHER", 1), 409)
	call("PUT", path+"/from-drugmaster", "editor", strings.Replace(command, `,"sku":"TEST.MOX-500"`, "", 1), 409)

	link := result["drug_master"].(map[string]any)
	require.Equal(t, source.VersionID.String(), link["version_id"])
	require.Equal(t, source.FormulationVersionID.String(), link["formulation_version_id"])
	require.Equal(t, "30041010", link["hsn_code"])
	require.Equal(t, "H", link["regulatory_class"])
	call("PUT", root+"/catalogue/products/"+uuid.Must(uuid.NewV7()).String()+"/from-drugmaster", "editor", command, 409)
	// Canonical identity stays pinned while commercial edits remain possible.
	for _, key := range []string{"id", "outlet_id", "version", "regulatory_status", "created_at", "updated_at", "tax", "drug_master"} {
		delete(result, key)
	}
	result["expected_version"] = 1
	result["mrp_minor"] = 13000
	body, err := json.Marshal(result)
	require.NoError(t, err)
	call("PUT", path, "editor", string(body), 200)
	result["expected_version"] = 2
	result["brand_name"] = "TEST altered identity"
	body, err = json.Marshal(result)
	require.NoError(t, err)
	call("PUT", path, "editor", string(body), 409)
	call("PUT", path+"/from-drugmaster", "editor", strings.TrimSuffix(command, "}")+`,"brand_name":"injected"}`, 400)
	// A newly published pack version can be added without rewriting the old
	// product's composition/pack evidence or reusing its local SKU.
	var database string
	require.NoError(t, db.WithSystem(t.Context(), func(tx *gorm.DB) error { return tx.Raw(`SELECT current_database()`).Scan(&database).Error }))
	stager, err := tenantdb.OpenRuntime(t.Context(), testinfra.DrugStagerDSN(t, database))
	require.NoError(t, err)
	defer func() { require.NoError(t, stager.Close()) }()
	approver, err := tenantdb.OpenRuntime(t.Context(), testinfra.DrugApproverDSN(t, database))
	require.NoError(t, err)
	defer func() { require.NoError(t, approver.Close()) }()
	location, err := time.LoadLocation("Asia/Kolkata")
	require.NoError(t, err)
	update := []byte(fmt.Sprintf(`{"country":"IN","source":{"name":"TEST-source","licence_ref":"TEST-LICENCE","version":"TEST-pack-v2"},"products":[{"code":"TEST-PACK","formulation":"TEST-CAPSULE","valid_from":%q,"brand_name":"TEST Stock","manufacturer":"TEST Manufacturer","pack_size":20,"unit_of_issue":"capsule","gtin":"8901234567890","hsn_code":"30041010","status":"active"}]}`, time.Now().In(location).Format(time.DateOnly)))
	release, err := drugmaster.Stage(t.Context(), stager, update, "TEST-catalogue-author")
	require.NoError(t, err)
	require.NoError(t, drugmaster.Decide(t.Context(), approver, release, update, "TEST-catalogue-reviewer", true, "TEST revised pack independently reviewed"))
	require.NoError(t, json.Unmarshal([]byte(call("GET", search, "editor", "", 200)), &found))
	require.Len(t, found.Data, 1)
	require.NotEqual(t, source.VersionID, found.Data[0].VersionID)
	nextID := uuid.Must(uuid.NewV7())
	nextPath := root + "/catalogue/products/" + nextID.String() + "/from-drugmaster"
	nextCommand := fmt.Sprintf(`{"version_id":%q,"formulation_version_id":%q,"currency":"INR","mrp_minor":25000,"sku":null}`, found.Data[0].VersionID, found.Data[0].FormulationVersionID)
	duplicate := strings.Replace(nextCommand, `"sku":null`, `"sku":"TEST.MOX-500"`, 1)
	call("PUT", nextPath, "editor", duplicate, 409)
	revised := call("PUT", nextPath, "editor", nextCommand, 200)
	require.Contains(t, revised, `"sku":"DM-`+strings.ToUpper(nextID.String())+`"`, "null retains the existing automatic code")
	require.JSONEq(t, revised, call("PUT", nextPath, "editor", strings.Replace(nextCommand, `,"sku":null`, "", 1), 200), "omitted and null automatic codes are the same command")
	require.JSONEq(t, revised, call("GET", barcode, "editor", "", 200), "barcode lookup follows the current published pack version")
	require.Contains(t, revised, `"pack_size":20`)
	require.Contains(t, call("GET", path, "editor", "", 200), `"pack_size":10`)
	// A formulation-only update leaves the product version unchanged. A
	// selection made before it must fail, rather than substituting new facts.
	selected := found.Data[0]
	changedForm := []byte(fmt.Sprintf(`{"country":"IN","source":{"name":"TEST-source","licence_ref":"TEST-LICENCE","version":"TEST-formulation-v3"},"formulations":[{"code":"TEST-CAPSULE","valid_from":%q,"label":"TEST 500mg capsule","dose_form":"capsule","route":"oral","regulatory_class":"H1","ndps":false,"teleconsult_prescribable":false,"ingredients":[{"molecule":"Testmolecule","strength_value":500,"strength_unit":"mg"}]}]}`, time.Now().In(location).Format(time.DateOnly)))
	changed, err := drugmaster.Stage(t.Context(), stager, changedForm, "TEST-catalogue-author")
	require.NoError(t, err)
	require.NoError(t, drugmaster.Decide(t.Context(), approver, changed, changedForm, "TEST-catalogue-reviewer", true, "TEST formulation independently reviewed"))
	require.NoError(t, json.Unmarshal([]byte(call("GET", search, "editor", "", 200)), &found))
	require.Len(t, found.Data, 1)
	require.Equal(t, selected.VersionID, found.Data[0].VersionID)
	require.NotEqual(t, selected.FormulationVersionID, found.Data[0].FormulationVersionID)
	call("PUT", root+"/catalogue/products/"+uuid.Must(uuid.NewV7()).String()+"/from-drugmaster", "editor", nextCommand, 409)
	formCommand := fmt.Sprintf(`{"version_id":%q,"formulation_version_id":%q,"currency":"INR","mrp_minor":25000}`, found.Data[0].VersionID, found.Data[0].FormulationVersionID)
	updatedForm := call("PUT", root+"/catalogue/products/"+uuid.Must(uuid.NewV7()).String()+"/from-drugmaster", "editor", formCommand, 200)
	require.JSONEq(t, updatedForm, call("GET", barcode, "editor", "", 200), "the same pack version resolves only the current formulation reference")
	require.Contains(t, updatedForm, `"regulatory_class":"H1"`)
	publishStockProduct(t, db, "recalled")
	require.JSONEq(t, first, call("PUT", path+"/from-drugmaster", "editor", command, 200), "uncertain import replays original receipt even after commercial edits and recall")
	call("PUT", root+"/catalogue/products/"+uuid.Must(uuid.NewV7()).String()+"/from-drugmaster", "editor", command, 409)
	require.NoError(t, json.Unmarshal([]byte(call("GET", search, "editor", "", 200)), &empty))
	require.Empty(t, empty.Data)
	retained := call("GET", path, "editor", "", 200)
	require.Contains(t, retained, source.VersionID.String(), "source refresh must not rewrite historical identity")
}
