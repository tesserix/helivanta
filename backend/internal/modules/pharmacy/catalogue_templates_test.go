package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testutil"
	"gorm.io/gorm"
)

func catalogueTemplatePath(id string) string {
	return "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/templates/" + id
}

func catalogueTemplateBody(product string, version int) string {
	return fmt.Sprintf(`{"expected_version":%d,"name":"TEST reusable inventory requirements","state":"active","surgery_kit":true,"effective_from":"2099-01-01","reason":"TEST configuration history","lines":[{"kind":"product","product_id":%q,"product_version":1,"quantity_units":2,"unit_of_issue":"capsule"}]}`, version, product)
}

func TestCatalogueTemplateRevisionRecoversOriginalAfterProductChange(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	product := uuid.Must(uuid.NewV7()).String()
	w := do(r, "PUT", productPath(product), "editor", productBody(0, "TEST template source item"))
	require.Equal(t, 200, w.Code, w.Body.String())
	id, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	path := catalogueTemplatePath(id) + "/revisions/" + command
	body := catalogueTemplateBody(product, 0)
	created := do(r, "PUT", path, "editor", body)
	require.Equal(t, 200, created.Code, created.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.Equal(t, id, receipt["template_id"])
	require.Equal(t, command, receipt["id"])
	require.Equal(t, float64(1), receipt["version"])
	require.Equal(t, "user-editor", receipt["actor_subject"])
	require.Equal(t, true, receipt["surgery_kit"])
	withdraw := strings.Replace(productBody(1, "TEST template source item"), `"status":"active"`, `"status":"withdrawn"`, 1)
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", withdraw).Code)
	for _, method := range []string{"GET", "PUT"} {
		request := ""
		if method == "PUT" {
			request = body
		}
		recovered := do(r, method, path, "editor", request)
		require.Equal(t, 200, recovered.Code, recovered.Body.String())
		require.JSONEq(t, created.Body.String(), recovered.Body.String())
	}
	conflict := do(r, "PUT", catalogueTemplatePath(id)+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", catalogueTemplateBody(product, 1))
	require.Equal(t, 409, conflict.Code, conflict.Body.String())
}

func TestCatalogueTemplateRevisionScopeAndCommandConflicts(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	grantCatalogue(t, r, "user-reader", "reader")
	product := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST scoped template item")).Code)
	id, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	path := catalogueTemplatePath(id) + "/revisions/" + command
	body := catalogueTemplateBody(product, 0)
	created := do(r, "PUT", path, "editor", body)
	require.Equal(t, 200, created.Code, created.Body.String())
	for token, status := range map[string]int{"reader": 200, "sibling": 404, "foreign": 404, "denied": 403, "unknown": 401} {
		read := do(r, "GET", path, token, "")
		require.Equal(t, status, read.Code, read.Body.String())
	}
	for _, token := range []string{"reader", "sibling", "foreign"} {
		require.Equal(t, 404, do(r, "PUT", path, token, body).Code)
	}
	require.Equal(t, 404, do(r, "GET", strings.Replace(path, pharmaOutlet, "0199e000-0000-7000-8000-000000000002", 1), "editor", "").Code)
	changed := strings.Replace(body, "TEST configuration history", "TEST changed command content", 1)
	require.Equal(t, 409, do(r, "PUT", path, "editor", changed).Code)
	require.Equal(t, 409, do(r, "PUT", catalogueTemplatePath(id)+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", body).Code)
	grantCatalogue(t, r, "user-sibling", "editor")
	require.Equal(t, 409, do(r, "PUT", path, "sibling", body).Code, "matching content cannot transfer the original actor's command")
}

func TestCatalogueTemplateConcurrentIdenticalCommandHasOneRevision(t *testing.T) {
	r, db := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	product := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST concurrent template item")).Code)
	id, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	path := catalogueTemplatePath(id) + "/revisions/" + command
	body := catalogueTemplateBody(product, 0)
	start := make(chan struct{})
	codes := make(chan int, 4)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes <- do(r, "PUT", path, "editor", body).Code
		}()
	}
	close(start)
	wg.Wait()
	close(codes)
	for code := range codes {
		require.Equal(t, http.StatusOK, code)
	}
	var revisions int
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM pharmacy_catalogue_template_revisions WHERE tenant_id=? AND outlet_id=? AND template_id=?`, testutil.TenantA, pharmaOutlet, id).Scan(&revisions).Error
	}))
	require.Equal(t, 1, revisions)
}

func TestCatalogueTemplateGenericSourceUnavailableDoesNotBecomeLocalSuccess(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	id, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	body := fmt.Sprintf(`{"expected_version":0,"name":"TEST generic requirements","state":"active","surgery_kit":false,"effective_from":"2099-01-01","reason":"TEST unavailable canonical source","lines":[{"kind":"generic","formulation_id":%q,"formulation_version_id":%q,"quantity_units":2,"unit_of_issue":"capsule"}]}`, uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String())
	w := do(r, "PUT", catalogueTemplatePath(id)+"/revisions/"+command, "editor", body)
	require.Equal(t, 503, w.Code, w.Body.String())
}
