package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/drugmaster" //nolint:depguard // real canonical source publication under test
	"github.com/tesserix/helivanta/internal/modules/pharmacy"   //nolint:depguard // own owner contract under test
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

func publishSelectionSource(t *testing.T, db *tenantdb.DB, status string) {
	t.Helper()
	var database string
	require.NoError(t, db.WithSystem(t.Context(), func(tx *gorm.DB) error { return tx.Raw("SELECT current_database()").Scan(&database).Error }))
	stager, err := tenantdb.OpenRuntime(t.Context(), testinfra.DrugStagerDSN(t, database))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stager.Close()) })
	approver, err := tenantdb.OpenRuntime(t.Context(), testinfra.DrugApproverDSN(t, database))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, approver.Close()) })
	from := "2020-01-01"
	if status != "active" {
		location, err := time.LoadLocation("Asia/Kolkata")
		require.NoError(t, err)
		from = time.Now().In(location).Format(time.DateOnly)
	}
	raw := []byte(fmt.Sprintf(`{"country":"IN","source":{"name":"TEST-source","licence_ref":"TEST-LICENCE","version":%q},"molecules":[{"inn_name":"Testmolecule"}],"formulations":[{"code":"TEST-CAPSULE","valid_from":"2020-01-01","label":"TEST 500 mg capsule","dose_form":"capsule","route":"oral","regulatory_class":"H","ndps":false,"teleconsult_prescribable":true,"ingredients":[{"molecule":"Testmolecule","strength_value":500,"strength_unit":"mg"}]}],"products":[{"code":"TEST-PACK","formulation":"TEST-CAPSULE","valid_from":%q,"brand_name":"TEST Stock","manufacturer":"TEST Manufacturer","pack_size":10,"unit_of_issue":"capsule","gtin":"8901234567890","hsn_code":"30041010","status":%q}]}`, status, from, status))
	id, err := drugmaster.Stage(t.Context(), stager, raw, "TEST-catalogue-author")
	require.NoError(t, err)
	require.NoError(t, drugmaster.Decide(t.Context(), approver, id, raw, "TEST-catalogue-reviewer", true, "TEST independently reviewed source"))
}

type catalogueSelectionScenario struct {
	sourceScenario catalogueSourceScenario
	product        stockproduct.CatalogueProduct
	root, input    string
	row            uuid.UUID
}

func newCatalogueSelectionScenario(t *testing.T) catalogueSelectionScenario {
	t.Helper()
	return newCatalogueSelectionScenarioWithModules(t, drugmaster.New(), pharmacy.New())
}

func newCatalogueSelectionScenarioWithModules(t *testing.T, modules ...platform.Module) catalogueSelectionScenario {
	t.Helper()
	s := newCatalogueSourceScenarioWithResolver(t, nil, modules...)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	publishSelectionSource(t, s.db, "active")
	search := do(s.r, "GET", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/outlets/"+pharmaOutlet+"/catalogue/drugmaster?q=Test", "editor", "")
	require.Equal(t, 200, search.Code, search.Body.String())
	var found stockproduct.CatalogueSearchResult
	require.NoError(t, json.Unmarshal(search.Body.Bytes(), &found))
	require.Len(t, found.Data, 1)
	source := found.Data[0]
	preview := uuid.Must(uuid.NewV7())
	path := s.path + "/previews/" + preview.String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`, s.progress(t)["source_version"])
	created := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	rows := do(s.r, "GET", path+"/rows", "editor", "")
	require.Equal(t, 200, rows.Code, rows.Body.String())
	var page struct {
		Data []pharmacy.CatalogueImportPreviewRow `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rows.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	root := path + "/rows/" + page.Data[0].ID.String() + "/selections"
	input := fmt.Sprintf(`{"preview_version":1,"expected_version":0,"version_id":%q,"formulation_version_id":%q,"reason":"TEST deliberate proposal"}`, source.VersionID, source.FormulationVersionID)
	return catalogueSelectionScenario{sourceScenario: s, product: source, root: root, input: input, row: page.Data[0].ID}
}

func TestCatalogueImportSelectionRetainsProposalAndOriginalAfterSourceWithdrawal(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	s, source, root, input := sc.sourceScenario, sc.product, sc.root, sc.input
	command := uuid.Must(uuid.NewV7())
	before := selectionPharmacyEvents(t, s.db)
	proposed := do(s.r, "PUT", root+"/"+command.String(), "editor", input)
	require.Equal(t, 201, proposed.Code, proposed.Body.String())
	var receipt pharmacy.CatalogueImportSelection
	require.NoError(t, json.Unmarshal(proposed.Body.Bytes(), &receipt))
	require.Equal(t, command, receipt.ID)
	require.Equal(t, "proposed", receipt.State)
	require.EqualValues(t, 1, receipt.Version)
	require.Equal(t, source, receipt.Source)
	require.Equal(t, sc.row, receipt.RowID)
	require.Equal(t, "user-editor", receipt.ActorSubject)
	require.Len(t, receipt.RowSha256, 64)
	require.Len(t, receipt.UploadSha256, 64)
	publishSelectionSource(t, s.db, "recalled")
	for _, method := range []string{"GET", "PUT"} {
		body := ""
		if method == "PUT" {
			body = input
		}
		got := do(s.r, method, root+"/"+command.String(), "editor", body)
		require.Equal(t, 200, got.Code, got.Body.String())
		require.JSONEq(t, proposed.Body.String(), got.Body.String())
	}
	changed := do(s.r, "PUT", root+"/"+command.String(), "editor", strings.Replace(input, "TEST deliberate proposal", "TEST changed proposal", 1))
	require.Equal(t, 409, changed.Code, changed.Body.String())
	newIntent := do(s.r, "PUT", root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", strings.Replace(input, `"expected_version":0`, `"expected_version":1`, 1))
	require.Equal(t, 409, newIntent.Code, newIntent.Body.String())
	head := do(s.r, "GET", root+"/latest", "editor", "")
	require.Equal(t, 200, head.Code, head.Body.String())
	var current pharmacy.CatalogueImportSelectionHead
	require.NoError(t, json.Unmarshal(head.Body.Bytes(), &current))
	require.Equal(t, &receipt, current.Selection)
	history := do(s.r, "GET", root+"?limit=1", "editor", "")
	require.Equal(t, 200, history.Code, history.Body.String())
	var retained struct {
		Data []json.RawMessage `json:"data"`
		Page struct {
			HasMore    bool    `json:"has_more"`
			NextCursor *string `json:"next_cursor"`
		} `json:"page"`
	}
	require.NoError(t, json.Unmarshal(history.Body.Bytes(), &retained))
	require.Len(t, retained.Data, 1)
	require.JSONEq(t, proposed.Body.String(), string(retained.Data[0]))
	require.False(t, retained.Page.HasMore)
	require.Nil(t, retained.Page.NextCursor)
	for _, token := range []string{"reader", "foreign"} {
		denied := do(s.r, "GET", root+"?limit=1", token, "")
		require.Equal(t, 404, denied.Code, denied.Body.String())
		require.NotContains(t, denied.Body.String(), source.BrandName)
	}
	for _, query := range []string{"?limit=21", "?state=proposed"} {
		invalid := do(s.r, "GET", root+query, "editor", "")
		require.Equal(t, 400, invalid.Code, invalid.Body.String())
	}
	require.Equal(t, before, selectionPharmacyEvents(t, s.db), "A proposal publishes no product or stock event")
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var proposals, products int64
		if err := tx.Table("pharmacy_catalogue_import_selections").Count(&proposals).Error; err != nil {
			return err
		}
		if err := tx.Table("pharmacy_catalogue_products").Count(&products).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, proposals)
		require.Zero(t, products, "A proposal cannot create a dispensable product")
		return nil
	}))
}

func TestCatalogueImportSelectionUnicodeReasonHTTPBounds(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	for _, reason := range []string{"😀😀😀", "éééé", strings.Repeat("😀", 76)} {
		body := strings.Replace(sc.input, "TEST deliberate proposal", reason, 1)
		got := do(sc.sourceScenario.r, "PUT", sc.root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", body)
		require.Equal(t, 400, got.Code, got.Body.String())
	}
	for i, reason := range []string{"😀😀😀😀😀", strings.Repeat("é", 150), strings.Repeat("😀", 75)} {
		body := strings.Replace(sc.input, "TEST deliberate proposal", "  "+reason+"  ", 1)
		body = strings.Replace(body, `"expected_version":0`, fmt.Sprintf(`"expected_version":%d`, i), 1)
		got := do(sc.sourceScenario.r, "PUT", sc.root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", body)
		require.Equal(t, 201, got.Code, got.Body.String())
		var receipt pharmacy.CatalogueImportSelection
		require.NoError(t, json.Unmarshal(got.Body.Bytes(), &receipt))
		require.Equal(t, reason, receipt.Input.Reason)
		require.EqualValues(t, i+1, receipt.Version)
	}
}

func selectionPharmacyEvents(t *testing.T, db *tenantdb.DB) []string {
	t.Helper()
	var payloads []string
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		return tx.Table("outbox_events").Where("subject LIKE ?", "pharmacy.%").Order("id").Pluck("payload", &payloads).Error
	}))
	return payloads
}
