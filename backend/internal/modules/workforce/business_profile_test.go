package workforce_test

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

	"github.com/tesserix/helivanta/internal/modules/workforce" //nolint:depguard // module under test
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

type profileAudit struct {
	Action        string
	ChangedFields string
}

func hospitalProfileAudits(t *testing.T, db *tenantdb.DB, id string) []profileAudit {
	t.Helper()
	var rows []profileAudit
	require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "synthetic-profile-reader"), testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT action,array_to_string(changed_fields,',') AS changed_fields FROM audit_events WHERE resource_type='workforce_hospital' AND resource_id=? AND action='business_profile_updated' ORDER BY occurred_at,id`, id).Scan(&rows).Error
	}))
	return rows
}

func newProfileHarness(t *testing.T) (*gin.Engine, *tenantdb.DB) {
	t.Helper()
	r, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{workforce.New()}, Tokens: map[string]string{"admin": testutil.TenantA, "reader": testutil.TenantA, "foreign": testutil.TenantB, "denied": testutil.TenantA}, Perms: map[string][]authz.Permission{"admin": {workforce.PermHospitalManage}, "reader": {workforce.PermHospitalManage}, "foreign": {workforce.PermHospitalManage}}})
	return r, db
}

func managedHospital(t *testing.T, r *gin.Engine) (string, string) {
	t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	root := "/v1/workforce/hospitals/" + id
	require.Equal(t, 200, testutil.Do(r, "PUT", root, "admin", `{"name":"TEST Hospital"}`).Code)
	require.Equal(t, 200, testutil.Do(r, "PUT", root+"/access/user-admin", "admin", `{"level":"manager"}`).Code)
	return id, root
}

func TestHospitalBusinessProfileReadIsManagerAndHospitalScoped(t *testing.T) {
	r, _ := newProfileHarness(t)
	_, root := managedHospital(t, r)
	result := testutil.Do(r, "GET", root+"/business-profile", "admin", "")
	require.Equal(t, 200, result.Code, result.Body.String())
	require.JSONEq(t, `{"profile":null,"version":0}`, result.Body.String(), "historic hospitals must not acquire fabricated contacts")
	profile := testProfile("10 Headquarters Road")
	profile.MainBranch.Address.Line1 = "20 Branch Road"
	require.Equal(t, 200, testutil.Do(r, "PUT", root+"/business-profile", "admin", profileUpdate(t, profile, 0)).Code)
	result = testutil.Do(r, "GET", root+"/business-profile", "admin", "")
	require.Equal(t, 200, result.Code, result.Body.String())
	view := viewOf(t, result.Body.Bytes())
	require.Equal(t, profile, *view.Profile)
	require.Equal(t, int64(1), view.Version)
	require.Equal(t, 404, testutil.Do(r, "GET", root+"/business-profile", "foreign", "").Code)
	require.Equal(t, 403, testutil.Do(r, "GET", root+"/business-profile", "denied", "").Code)
}

func TestHospitalBusinessProfileSaveIsVersionGuardedAndAudited(t *testing.T) {
	r, db := newProfileHarness(t)
	id, root := managedHospital(t, r)
	path := root + "/business-profile"
	first := testProfile("10 Headquarters Road")

	saved := testutil.Do(r, "PUT", path, "admin", profileUpdate(t, first, 0))
	require.Equal(t, 200, saved.Code, saved.Body.String())
	view := viewOf(t, saved.Body.Bytes())
	require.Equal(t, int64(1), view.Version)
	require.Equal(t, first, *view.Profile)
	require.Equal(t, []profileAudit{{"business_profile_updated", "contact.phone,contact.email,headOffice,mainBranch.name,mainBranch.address"}}, hospitalProfileAudits(t, db, id))

	// An ambiguous timeout's retry of the committed first save, and a save of unchanged details, change nothing.
	for _, expected := range []int64{0, 1} {
		replay := testutil.Do(r, "PUT", path, "admin", profileUpdate(t, first, expected))
		require.Equal(t, 200, replay.Code, replay.Body.String())
		require.Equal(t, int64(1), viewOf(t, replay.Body.Bytes()).Version)
	}
	require.Len(t, hospitalProfileAudits(t, db, id), 1, "a save that changes nothing records nothing")

	second := first
	second.Contact.Phone = "+919812345678"
	second.MainBranch.Name = "Test Renamed Branch"
	updated := testutil.Do(r, "PUT", path, "admin", profileUpdate(t, second, 1))
	require.Equal(t, 200, updated.Code, updated.Body.String())
	require.Equal(t, int64(2), viewOf(t, updated.Body.Bytes()).Version)
	audits := hospitalProfileAudits(t, db, id)
	require.Len(t, audits, 2)
	require.Equal(t, "contact.phone,mainBranch.name", audits[1].ChangedFields)

	stale := second
	stale.Contact.Email = "stale@example.test"
	conflict := testutil.Do(r, "PUT", path, "admin", profileUpdate(t, stale, 1))
	require.Equal(t, http.StatusConflict, conflict.Code, conflict.Body.String())
	current := viewOf(t, testutil.Do(r, "GET", path, "admin", "").Body.Bytes())
	require.Equal(t, second, *current.Profile, "a stale save never overwrites newer details")
	require.Equal(t, int64(2), current.Version)
	require.Equal(t, http.StatusConflict, testutil.Do(r, "PUT", path, "admin", profileUpdate(t, stale, 0)).Code, "a first-save attempt cannot replace saved details")

	var stored int64
	require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "synthetic-profile-reader"), testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM audit_events WHERE resource_id=? AND (changed_fields::text LIKE '%+91%' OR changed_fields::text LIKE '%@%' OR changed_fields::text LIKE '%Road%')`, id).Scan(&stored).Error
	}))
	require.Zero(t, stored, "audit rows carry field names, never values")
}

func TestHospitalBusinessProfileSaveRefusesInvalidAndOutOfScopeRequests(t *testing.T) {
	r, db := newProfileHarness(t)
	_, root := managedHospital(t, r)
	path := root + "/business-profile"
	good := testProfile("10 Headquarters Road")
	bad := good
	bad.Contact.Phone = "9876543210"
	require.Equal(t, 400, testutil.Do(r, "PUT", path, "admin", profileUpdate(t, bad, 0)).Code)
	require.Equal(t, 400, testutil.Do(r, "PUT", path, "admin", profileUpdate(t, good, -1)).Code)
	require.Equal(t, 400, testutil.Do(r, "PUT", path, "admin", strings.Replace(profileUpdate(t, good, 0), `"expectedVersion"`, `"extra":1,"expectedVersion"`, 1)).Code)
	odisha := good
	odisha.HeadOffice.StateCode = customercontract.Odisha
	require.Equal(t, 200, testutil.Do(r, "PUT", path, "admin", profileUpdate(t, odisha, 0)).Code, "any supported head-office state is accepted after signup")
	require.Equal(t, 403, testutil.Do(r, "PUT", path, "denied", profileUpdate(t, good, 1)).Code)
	require.Equal(t, 404, testutil.Do(r, "PUT", path, "foreign", profileUpdate(t, good, 1)).Code)
	require.Equal(t, 404, testutil.Do(r, "PUT", path, "reader", profileUpdate(t, good, 1)).Code, "a manager permission without this hospital's manager access is out of scope")
	require.Equal(t, 404, testutil.Do(r, "PUT", "/v1/workforce/hospitals/"+uuid.Must(uuid.NewV7()).String()+"/business-profile", "admin", profileUpdate(t, good, 0)).Code)

	req := httptest.NewRequest("PUT", path, strings.NewReader(profileUpdate(t, good, 1)))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Helivanta-Expected-Tenant", testutil.TenantB)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), "session_changed")

	pharmacy := uuid.Must(uuid.NewV7())
	require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "synthetic-profile-fixture"), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.workforce_subject','synthetic-profile-fixture',true)`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO workforce_hospitals(tenant_id,id,name,establishment_kind,pharmacy_ownership_type) VALUES(?,?,'TEST Pharmacy Employer','pharmacy','independent')`, testutil.TenantA, pharmacy).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO workforce_hospital_access(tenant_id,hospital_id,subject,level) VALUES(?,?,'user-admin','manager')`, testutil.TenantA, pharmacy).Error
	}))
	require.Equal(t, 404, testutil.Do(r, "PUT", "/v1/workforce/hospitals/"+pharmacy.String()+"/business-profile", "admin", profileUpdate(t, good, 0)).Code, "a pharmacy employer row is not a hospital")
}

func TestHospitalBusinessProfileConcurrentSavesAdmitOne(t *testing.T) {
	r, _ := newProfileHarness(t)
	_, root := managedHospital(t, r)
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
	require.Equal(t, int64(1), viewOf(t, testutil.Do(r, "GET", path, "admin", "").Body.Bytes()).Version)
}

func TestHospitalListReportsProfileCompleteness(t *testing.T) {
	r, _ := newProfileHarness(t)
	id, root := managedHospital(t, r)
	complete := func() bool {
		res := testutil.Do(r, "GET", "/v1/workforce/hospitals", "admin", "")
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
				require.NotNil(t, row.BusinessProfileComplete)
				return *row.BusinessProfileComplete
			}
		}
		t.Fatal("hospital missing from list")
		return false
	}
	require.False(t, complete())
	require.Equal(t, 200, testutil.Do(r, "PUT", root+"/business-profile", "admin", profileUpdate(t, testProfile("10 Headquarters Road"), 0)).Code)
	require.True(t, complete())
}

type hospitalPage struct {
	Data []struct {
		ID          string `json:"id"`
		AccessLevel string `json:"access_level"`
	} `json:"data"`
	Page struct {
		HasMore    bool    `json:"has_more"`
		NextCursor *string `json:"next_cursor"`
	} `json:"page"`
}

// The dashboard prompt asks the server for every hospital the viewer manages that has
// no details, page by page, instead of filtering one page in the browser (#1767 review I2).
func TestHospitalListFiltersMissingProfilesAcrossPages(t *testing.T) {
	r, _ := newProfileHarness(t)
	var missing []string
	for range 3 {
		id, _ := managedHospital(t, r)
		missing = append(missing, id)
	}
	_, complete := managedHospital(t, r)
	require.Equal(t, 200, testutil.Do(r, "PUT", complete+"/business-profile", "admin", profileUpdate(t, testProfile("10 Headquarters Road"), 0)).Code)
	readOnly, _ := managedHospital(t, r)
	require.Equal(t, 200, testutil.Do(r, "PUT", "/v1/workforce/hospitals/"+readOnly+"/access/user-admin", "admin", `{"level":"reader"}`).Code)

	var seen []string
	path := "/v1/workforce/hospitals?business_profile=missing&limit=2"
	for pages := 0; ; pages++ {
		require.Less(t, pages, 3)
		res := testutil.Do(r, "GET", path, "admin", "")
		require.Equal(t, 200, res.Code, res.Body.String())
		var page hospitalPage
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &page))
		for _, row := range page.Data {
			require.Equal(t, "manager", row.AccessLevel)
			seen = append(seen, row.ID)
		}
		if !page.Page.HasMore {
			break
		}
		require.Equal(t, 400, testutil.Do(r, "GET", "/v1/workforce/hospitals?limit=2&cursor="+*page.Page.NextCursor, "admin", "").Code, "a filtered cursor is bound to its filter")
		path = "/v1/workforce/hospitals?business_profile=missing&limit=2&cursor=" + *page.Page.NextCursor
	}
	require.ElementsMatch(t, missing, seen, "only managed hospitals without details, across pages")
	require.Equal(t, 400, testutil.Do(r, "GET", "/v1/workforce/hospitals?business_profile=present", "admin", "").Code)
	unfiltered := testutil.Do(r, "GET", "/v1/workforce/hospitals", "admin", "")
	require.Equal(t, 200, unfiltered.Code)
	var all hospitalPage
	require.NoError(t, json.Unmarshal(unfiltered.Body.Bytes(), &all))
	require.Len(t, all.Data, 5, "the unfiltered list is unchanged")
}
