package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // module under test
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/customercontract"
)

func profileUpdate(t *testing.T, p customercontract.OrganizationProfile, expected int64) string {
	t.Helper()
	return fmt.Sprintf(`{"profile":%s,"expectedVersion":%d}`, profileJSON(t, p), expected)
}

func viewOf(t *testing.T, body []byte) customercontract.BusinessProfileView {
	t.Helper()
	var view customercontract.BusinessProfileView
	require.NoError(t, json.Unmarshal(body, &view), string(body))
	require.NoError(t, view.Validate())
	return view
}

func newProfileHarness(t *testing.T) (*gin.Engine, *tenantdb.DB) {
	t.Helper()
	r, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{pharmacy.New()}, Tokens: map[string]string{"admin": testutil.TenantA, "foreign": testutil.TenantB, "denied": testutil.TenantA, "reader": testutil.TenantA}, Perms: map[string][]authz.Permission{"admin": {pharmacy.PermAccessManage, pharmacy.PermCatalogueRead}, "foreign": {pharmacy.PermAccessManage, pharmacy.PermCatalogueRead}, "reader": {pharmacy.PermCatalogueRead}}})
	return r, db
}

func managedPharmacy(t *testing.T, r *gin.Engine) (string, string) {
	t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	root := "/v1/pharmacy/pharmacies/" + id
	code := "TEST-" + strings.ToUpper(strings.ReplaceAll(id, "-", ""))[:20]
	res := testutil.Do(r, "PUT", root, "admin", `{"code":"`+code+`","name":"TEST Pharmacy","ownership_type":"independent"}`)
	require.Equal(t, 200, res.Code, res.Body.String())
	return id, root
}

func pharmacyProfileAudits(t *testing.T, db *tenantdb.DB, id string) []string {
	t.Helper()
	var rows []string
	require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "synthetic-profile-reader"), testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT array_to_string(changed_fields,',') FROM audit_events WHERE resource_type='pharmacy_organization' AND resource_id=? AND action='business_profile_updated' ORDER BY occurred_at,id`, id).Scan(&rows).Error
	}))
	return rows
}

func TestPharmacyBusinessProfileReadIsManagerAndTenantScoped(t *testing.T) {
	r, _ := newProfileHarness(t)
	_, root := managedPharmacy(t, r)
	result := testutil.Do(r, "GET", root+"/business-profile", "admin", "")
	require.Equal(t, 200, result.Code, result.Body.String())
	require.JSONEq(t, `{"profile":null,"version":0}`, result.Body.String())
	profile := testProfile("10 Headquarters Road")
	profile.MainBranch.Address.Line1 = "20 Branch Road"
	require.Equal(t, 200, testutil.Do(r, "PUT", root+"/business-profile", "admin", profileUpdate(t, profile, 0)).Code)
	view := viewOf(t, testutil.Do(r, "GET", root+"/business-profile", "admin", "").Body.Bytes())
	require.Equal(t, profile, *view.Profile)
	require.Equal(t, int64(1), view.Version)
	require.Equal(t, 404, testutil.Do(r, "GET", root+"/business-profile", "foreign", "").Code)
	require.Equal(t, 403, testutil.Do(r, "GET", root+"/business-profile", "denied", "").Code)
}

func TestPharmacyBusinessProfileSaveIsVersionGuardedAndAudited(t *testing.T) {
	r, db := newProfileHarness(t)
	id, root := managedPharmacy(t, r)
	path := root + "/business-profile"
	first := testProfile("10 Headquarters Road")
	saved := testutil.Do(r, "PUT", path, "admin", profileUpdate(t, first, 0))
	require.Equal(t, 200, saved.Code, saved.Body.String())
	require.Equal(t, int64(1), viewOf(t, saved.Body.Bytes()).Version)
	require.Equal(t, []string{"contact.phone,contact.email,headOffice,mainBranch.name,mainBranch.address"}, pharmacyProfileAudits(t, db, id))
	for _, expected := range []int64{0, 1} {
		replay := testutil.Do(r, "PUT", path, "admin", profileUpdate(t, first, expected))
		require.Equal(t, 200, replay.Code, replay.Body.String())
		require.Equal(t, int64(1), viewOf(t, replay.Body.Bytes()).Version)
	}
	require.Len(t, pharmacyProfileAudits(t, db, id), 1, "a save that changes nothing records nothing")
	second := first
	second.HeadOffice.City = "Nagpur"
	second.HeadOffice.District = "Nagpur"
	require.Equal(t, 200, testutil.Do(r, "PUT", path, "admin", profileUpdate(t, second, 1)).Code)
	require.Equal(t, "headOffice", pharmacyProfileAudits(t, db, id)[1])
	stale := second
	stale.Contact.Email = "stale@example.test"
	require.Equal(t, http.StatusConflict, testutil.Do(r, "PUT", path, "admin", profileUpdate(t, stale, 1)).Code)
	require.Equal(t, http.StatusConflict, testutil.Do(r, "PUT", path, "admin", profileUpdate(t, stale, 0)).Code)
	current := viewOf(t, testutil.Do(r, "GET", path, "admin", "").Body.Bytes())
	require.Equal(t, second, *current.Profile, "a stale save never overwrites newer details")
	require.Equal(t, int64(2), current.Version)
	var outlets int64
	require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "synthetic-profile-reader"), testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM pharmacy_outlets WHERE tenant_id=? AND pharmacy_id=?`, testutil.TenantA, id).Scan(&outlets).Error
	}))
	require.Zero(t, outlets, "saving details never creates an outlet")
}

func TestPharmacyBusinessProfileSaveRefusesInvalidAndOutOfScopeRequests(t *testing.T) {
	r, _ := newProfileHarness(t)
	_, root := managedPharmacy(t, r)
	path := root + "/business-profile"
	good := testProfile("10 Headquarters Road")
	bad := good
	bad.HeadOffice.PostalCode = "41100"
	require.Equal(t, 400, testutil.Do(r, "PUT", path, "admin", profileUpdate(t, bad, 0)).Code)
	require.Equal(t, 400, testutil.Do(r, "PUT", path, "admin", strings.Replace(profileUpdate(t, good, 0), `"expectedVersion"`, `"extra":1,"expectedVersion"`, 1)).Code)
	require.Equal(t, 403, testutil.Do(r, "PUT", path, "reader", profileUpdate(t, good, 0)).Code)
	require.Equal(t, 404, testutil.Do(r, "PUT", path, "foreign", profileUpdate(t, good, 0)).Code)
	require.Equal(t, 404, testutil.Do(r, "PUT", "/v1/pharmacy/pharmacies/"+uuid.Must(uuid.NewV7()).String()+"/business-profile", "admin", profileUpdate(t, good, 0)).Code)
	req := httptest.NewRequest("PUT", path, strings.NewReader(profileUpdate(t, good, 0)))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Helivanta-Expected-Tenant", testutil.TenantB)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), "session_changed")
}

func TestPharmacyBusinessProfileConcurrentSavesAdmitOne(t *testing.T) {
	r, _ := newProfileHarness(t)
	_, root := managedPharmacy(t, r)
	path := root + "/business-profile"
	codes := make([]int, 6)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = testutil.Do(r, "PUT", path, "admin", profileUpdate(t, testProfile(fmt.Sprintf("%d Racing Road", i+1)), 0)).Code
		}()
	}
	wg.Wait()
	ok := 0
	for _, code := range codes {
		require.Contains(t, []int{200, 409}, code)
		if code == 200 {
			ok++
		}
	}
	require.Equal(t, 1, ok, "exactly one concurrent first save wins: %v", codes)
}

func TestPharmacyListReportsProfileCompleteness(t *testing.T) {
	r, _ := newProfileHarness(t)
	id, root := managedPharmacy(t, r)
	complete := func() *bool {
		res := testutil.Do(r, "GET", "/v1/pharmacy/pharmacies", "admin", "")
		require.Equal(t, 200, res.Code, res.Body.String())
		var page struct {
			Data []struct {
				ID                      string `json:"id"`
				BusinessProfileComplete *bool  `json:"business_profile_complete"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &page))
		for _, row := range page.Data {
			if row.ID == id {
				return row.BusinessProfileComplete
			}
		}
		t.Fatal("pharmacy missing from list")
		return nil
	}
	require.NotNil(t, complete())
	require.False(t, *complete())
	require.Equal(t, 200, testutil.Do(r, "PUT", root+"/business-profile", "admin", profileUpdate(t, testProfile("10 Headquarters Road"), 0)).Code)
	require.True(t, *complete())
}

// The dashboard prompt pages through the pharmacies with no details on the server (#1767 review I2).
func TestPharmacyListFiltersMissingProfilesAcrossPages(t *testing.T) {
	r, _ := newProfileHarness(t)
	var missing []string
	for range 3 {
		id, _ := managedPharmacy(t, r)
		missing = append(missing, id)
	}
	_, complete := managedPharmacy(t, r)
	require.Equal(t, 200, testutil.Do(r, "PUT", complete+"/business-profile", "admin", profileUpdate(t, testProfile("10 Headquarters Road"), 0)).Code)
	type page struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Page struct {
			HasMore    bool    `json:"has_more"`
			NextCursor *string `json:"next_cursor"`
		} `json:"page"`
	}
	var seen []string
	path := "/v1/pharmacy/pharmacies?business_profile=missing&limit=2"
	for pages := 0; ; pages++ {
		require.Less(t, pages, 3)
		res := testutil.Do(r, "GET", path, "admin", "")
		require.Equal(t, 200, res.Code, res.Body.String())
		var got page
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &got))
		for _, row := range got.Data {
			seen = append(seen, row.ID)
		}
		if !got.Page.HasMore {
			break
		}
		require.Equal(t, 400, testutil.Do(r, "GET", "/v1/pharmacy/pharmacies?limit=2&cursor="+*got.Page.NextCursor, "admin", "").Code, "a filtered cursor is bound to its filter")
		path = "/v1/pharmacy/pharmacies?business_profile=missing&limit=2&cursor=" + *got.Page.NextCursor
	}
	require.ElementsMatch(t, missing, seen)
	require.Equal(t, 400, testutil.Do(r, "GET", "/v1/pharmacy/pharmacies?business_profile=present", "admin", "").Code)
	// A reader without registry management sees no candidates to complete.
	res := testutil.Do(r, "GET", "/v1/pharmacy/pharmacies?business_profile=missing", "reader", "")
	require.Equal(t, 200, res.Code, res.Body.String())
	var none page
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &none))
	require.Empty(t, none.Data)
}
