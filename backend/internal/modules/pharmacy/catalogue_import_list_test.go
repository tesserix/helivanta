package pharmacy_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func catalogueImportCollection() string {
	return "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/imports"
}

type catalogueHistoryPage struct {
	Data []map[string]any `json:"data"`
	Page struct {
		HasMore    bool    `json:"has_more"`
		NextCursor *string `json:"next_cursor"`
	} `json:"page"`
}

func TestCatalogueImportSourceHistoryIsBoundedCurrentAndCursorScoped(t *testing.T) {
	r, db, _ := catalogueImportSourceHarness(t)
	collection := catalogueImportCollection()
	empty := do(r, "GET", collection, "reader", "")
	require.Equal(t, 200, empty.Code, empty.Body.String())
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(empty.Body.Bytes(), &raw))
	require.JSONEq(t, `[]`, string(raw["data"]))
	var before catalogueHistoryPage
	require.NoError(t, json.Unmarshal(empty.Body.Bytes(), &before))
	require.False(t, before.Page.HasMore)
	require.Nil(t, before.Page.NextCursor)
	var ids []string
	changed := ""
	var changedVersion any
	for i := 0; i < 3; i++ {
		path, _, _, _ := createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
		id := path[strings.LastIndex(path, "/")+1:]
		ids = append(ids, id)
		if i == 1 {
			admitted := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
			require.Equal(t, 202, admitted.Code, admitted.Body.String())
			var progress map[string]any
			require.NoError(t, json.Unmarshal(admitted.Body.Bytes(), &progress))
			changedVersion = progress["source_version"]
			require.Greater(t, changedVersion.(float64), float64(1))
			changed = id
		}
	}
	next := ""
	var seen []string
	var firstCursor string
	for pageNumber := 0; pageNumber < 2; pageNumber++ {
		response := do(r, "GET", collection+"?limit=2"+next, "reader", "")
		require.Equal(t, 200, response.Code, response.Body.String())
		var page catalogueHistoryPage
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &page))
		require.LessOrEqual(t, len(page.Data), 2)
		require.NotEmpty(t, page.Data)
		for _, source := range page.Data {
			id, ok := source["id"].(string)
			require.True(t, ok)
			require.NotContains(t, seen, id)
			require.Equal(t, pharmaOutlet, source["outlet_id"])
			if id == changed {
				require.Equal(t, "scan_pending", source["source_status"])
				require.Equal(t, changedVersion, source["source_version"])
			} else {
				require.Equal(t, "upload_pending", source["source_status"])
			}
			seen = append(seen, id)
		}
		require.NotContains(t, response.Body.String(), "storage.googleapis.com")
		if pageNumber == 0 {
			require.True(t, page.Page.HasMore)
			require.NotNil(t, page.Page.NextCursor)
			firstCursor = *page.Page.NextCursor
			next = "&cursor=" + url.QueryEscape(firstCursor)
		} else {
			require.False(t, page.Page.HasMore)
			require.Nil(t, page.Page.NextCursor)
		}
	}
	require.ElementsMatch(t, ids, seen)
	require.Equal(t, 400, do(r, "GET", collection+"?limit=2&cursor="+url.QueryEscape(firstCursor), "editor", "").Code)
	require.Equal(t, 400, do(r, "GET", strings.Replace(collection, pharmaOutlet, uuid.Must(uuid.NewV7()).String(), 1)+"?limit=2&cursor="+url.QueryEscape(firstCursor), "reader", "").Code)
	for _, query := range []string{"?cursor=not-a-cursor", "?limit=101", "?status=available"} {
		require.Equal(t, 400, do(r, "GET", collection+query, "reader", "").Code)
	}
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		for _, id := range ids {
			var count int64
			if err := tx.Table("audit_events").Where("actor_subject=? AND action=? AND resource_type=? AND resource_id=?", "user-reader", "catalogue_import_source_read", "pharmacy_catalogue_import_batches", id).Count(&count).Error; err != nil {
				return err
			}
			require.GreaterOrEqual(t, count, int64(1))
		}
		return nil
	}))
}

func TestCatalogueImportSourceHistoryRequiresCurrentActorAndExactOutlet(t *testing.T) {
	r, _, _ := catalogueImportSourceHarness(t)
	createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
	collection := catalogueImportCollection()
	for token, status := range map[string]int{"reader": 200, "sibling": 404, "foreign": 404, "denied": 403, "unknown": 401} {
		response := do(r, "GET", collection, token, "")
		require.Equal(t, status, response.Code, response.Body.String())
		if status != 200 {
			require.NotContains(t, response.Body.String(), "TEST catalogue.csv")
		}
	}
	for _, path := range []string{
		strings.Replace(collection, pharmaOutlet, uuid.Must(uuid.NewV7()).String(), 1),
		strings.Replace(collection, pharmaOrganization, uuid.Must(uuid.NewV7()).String(), 1),
	} {
		require.Equal(t, 404, do(r, "GET", path, "reader", "").Code)
	}
	removed := do(r, "DELETE", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/outlets/"+pharmaOutlet+"/access/user-reader", "editor", "")
	require.Equal(t, 200, removed.Code, removed.Body.String())
	require.Equal(t, 404, do(r, "GET", collection, "reader", "").Code)
	grantCatalogue(t, r, "user-reader", "reader")
	require.Equal(t, 200, do(r, "GET", collection, "reader", "").Code)
}

func TestCatalogueImportSourceHistoryRefusesUnavailableIAMAndAudit(t *testing.T) {
	t.Run("current IAM", func(t *testing.T) {
		authority := &catalogueUploadAuthority{}
		r, _, _ := catalogueImportSourceHarnessWithResolver(t, authority)
		createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
		authority.unavailable.Store(true)
		response := do(r, "GET", catalogueImportCollection(), "reader", "")
		require.Equal(t, 503, response.Code, response.Body.String())
		require.NotContains(t, response.Body.String(), "TEST catalogue.csv")
	})
	t.Run("read audit", func(t *testing.T) {
		r, db, _ := catalogueImportSourceHarness(t)
		createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
		require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_catalogue_source_list_audit_failure", SQL: `CREATE FUNCTION test_catalogue_source_list_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.resource_type='pharmacy_catalogue_import_batches'THEN RAISE EXCEPTION 'TEST private history audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_catalogue_source_list_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_catalogue_source_list_audit_failure();`}}))
		response := do(r, "GET", catalogueImportCollection(), "reader", "")
		require.Equal(t, 503, response.Code, response.Body.String())
		require.NotContains(t, response.Body.String(), "TEST catalogue.csv")
		require.NotContains(t, response.Body.String(), "TEST private history audit failure")
	})
}
