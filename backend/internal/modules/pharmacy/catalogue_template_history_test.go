package pharmacy_test

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCatalogueTemplateHistoryRetainsReceiptsAndBindsEveryPageToCurrentScope(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	grantCatalogue(t, r, "user-reader", "reader")
	product := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST history item")).Code)
	id := uuid.Must(uuid.NewV7()).String()
	history := catalogueTemplatePath(id) + "/revisions"
	original := do(r, "PUT", history+"/"+uuid.Must(uuid.NewV7()).String(), "editor", catalogueTemplateBody(product, 0))
	require.Equal(t, 200, original.Code, original.Body.String())
	retiredBody := strings.Replace(catalogueTemplateBody(product, 1), `"state":"active"`, `"state":"retired"`, 1)
	retired := do(r, "PUT", history+"/"+uuid.Must(uuid.NewV7()).String(), "editor", retiredBody)
	require.Equal(t, 200, retired.Code, retired.Body.String())
	other := catalogueTemplatePath(uuid.Must(uuid.NewV7()).String()) + "/revisions"
	require.Equal(t, 200, do(r, "PUT", other+"/"+uuid.Must(uuid.NewV7()).String(), "editor", catalogueTemplateBody(product, 0)).Code)
	withdraw := strings.Replace(productBody(1, "TEST history item"), `"status":"active"`, `"status":"withdrawn"`, 1)
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", withdraw).Code)
	first := do(r, "GET", history+"?limit=1", "reader", "")
	require.Equal(t, 200, first.Code, first.Body.String())
	var page struct {
		Data []json.RawMessage `json:"data"`
		Page struct {
			Next *string `json:"next_cursor"`
			More bool    `json:"has_more"`
		} `json:"page"`
	}
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.JSONEq(t, retired.Body.String(), string(page.Data[0]))
	require.True(t, page.Page.More)
	require.NotNil(t, page.Page.Next)
	cursor := url.QueryEscape(*page.Page.Next)
	second := do(r, "GET", history+"?limit=1&cursor="+cursor, "reader", "")
	require.Equal(t, 200, second.Code, second.Body.String())
	require.NoError(t, json.Unmarshal(second.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.JSONEq(t, original.Body.String(), string(page.Data[0]))
	require.False(t, page.Page.More)
	require.Nil(t, page.Page.Next)
	for _, changed := range []struct{ path, token string }{
		{other + "?limit=1&cursor=" + cursor, "reader"},
		{history + "?limit=1&cursor=" + cursor, "editor"},
		{strings.Replace(history, pharmaOutlet, uuid.Must(uuid.NewV7()).String(), 1) + "?limit=1&cursor=" + cursor, "reader"},
	} {
		res := do(r, "GET", changed.path, changed.token, "")
		require.Equal(t, 400, res.Code, res.Body.String())
	}
	for token, status := range map[string]int{"foreign": 404, "sibling": 404, "denied": 403, "unknown": 401} {
		res := do(r, "GET", history, token, "")
		require.Equal(t, status, res.Code, res.Body.String())
		require.NotContains(t, res.Body.String(), "TEST reusable")
	}
	require.Equal(t, 400, do(r, "GET", history+"?limit=11", "reader", "").Code)
	require.Equal(t, 404, do(r, "GET", catalogueTemplatePath(uuid.Must(uuid.NewV7()).String())+"/revisions", "reader", "").Code)
	revoke := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/access/user-reader"
	require.Equal(t, 200, do(r, "DELETE", revoke, "editor", "").Code)
	require.Equal(t, 404, do(r, "GET", history+"?limit=1&cursor="+cursor, "reader", "").Code, "a valid cursor is not retained read authority")
}

func TestCatalogueTemplateHistoryRejectsChangedAccountBeforeReadsOrWrites(t *testing.T) {
	r, db := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	grantCatalogue(t, r, "user-reader", "reader")
	product := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, do(r, "PUT", productPath(product), "editor", productBody(0, "TEST account-bound template")).Code)
	id, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	history := catalogueTemplatePath(id) + "/revisions"
	original := history + "/" + command
	require.Equal(t, 200, do(r, "PUT", original, "editor", catalogueTemplateBody(product, 0)).Code)
	for _, expected := range [][]string{{"user-reader"}, {""}, {"user-editor", "user-reader"}, {"user-editor,user-reader"}} {
		for _, endpoint := range []struct{ method, path, body string }{
			{"GET", original, ""}, {"GET", original + "/sources", ""}, {"GET", history, ""}, {"GET", templateCollection(), ""}, {"PUT", history + "/" + uuid.Must(uuid.NewV7()).String(), catalogueTemplateBody(product, 1)},
		} {
			request := httptest.NewRequest(endpoint.method, endpoint.path, strings.NewReader(endpoint.body))
			request.Header.Set("Authorization", "Bearer editor")
			request.Header.Set("Content-Type", "application/json")
			for _, value := range expected {
				request.Header.Add("X-Helivanta-Expected-Subject", value)
			}
			response := httptest.NewRecorder()
			r.ServeHTTP(response, request)
			require.Equal(t, 409, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), `"error":"session_changed"`)
			require.NotContains(t, response.Body.String(), "TEST reusable")
		}
	}
	request := httptest.NewRequest("GET", original, nil)
	request.Header.Set("Authorization", "Bearer reader")
	request.Header.Set("X-Helivanta-Expected-Subject", "user-reader")
	response := httptest.NewRecorder()
	r.ServeHTTP(response, request)
	require.Equal(t, 200, response.Code, response.Body.String())
	var count int64
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		return tx.Table("pharmacy_catalogue_template_revisions").Where("template_id=?", id).Count(&count).Error
	}))
	require.EqualValues(t, 1, count, "changed-account commands never create a second revision")
}
