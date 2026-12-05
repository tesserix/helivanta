package drugmaster_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/drugmaster" //nolint:depguard // own module under test
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"gorm.io/gorm"
)

func TestOutletCatalogueSearchReturnsPublishedPacksAndExactComposition(t *testing.T) {
	s := newStack(t)
	s.publish(t, amoxicillin("outlet-search", "2020-01-01", "H", "active"))
	source, ok := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	require.True(t, ok)
	for _, query := range []string{"Testmox", "Amoxicillin", "8901234567890"} {
		page, err := source.SearchCatalogue(t.Context(), stockproduct.CatalogueSearch{Q: query})
		rows := page.Data
		require.NoError(t, err)
		require.Len(t, rows, 1, query)
		require.Equal(t, "30041010", rows[0].HsnCode)
		require.Equal(t, "H", rows[0].RegulatoryClass)
		require.Equal(t, "500", rows[0].Ingredients[0].StrengthValue)
		require.Equal(t, "outlet-search", rows[0].SourceVersion)
		called := false
		require.NoError(t, source.WithCatalogueProduct(t.Context(), rows[0].VersionID, func(_ context.Context, product stockproduct.CatalogueProduct) error {
			called = true
			require.Equal(t, rows[0], product)
			return nil
		}))
		require.True(t, called)
	}
	_, err := source.SearchCatalogue(t.Context(), stockproduct.CatalogueSearch{Q: "a"})
	require.Error(t, err)
	require.ErrorIs(t, source.WithCatalogueProduct(t.Context(), uuid.Nil, func(context.Context, stockproduct.CatalogueProduct) error {
		t.Fatal("invalid product reached consumer")
		return nil
	}), stockproduct.ErrIneligible)
}

func TestScheduledReleaseReplayDoesNotCreateOrReopenReleases(t *testing.T) {
	s := newStack(t)
	file := raw(t, amoxicillin("scheduled-replay", "2020-01-01", "H", "active"))
	first, err := drugmaster.StageOnce(t.Context(), s.stager, file, "TEST scheduler")
	require.NoError(t, err)
	second, err := drugmaster.StageOnce(t.Context(), s.stager, file, "TEST scheduler")
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.NoError(t, drugmaster.Decide(t.Context(), s.approver, first, nil, "TEST reviewer", false, "TEST source rejected"))
	third, err := drugmaster.StageOnce(t.Context(), s.stager, file, "TEST scheduler")
	require.NoError(t, err)
	require.Equal(t, first, third)
	var status string
	require.NoError(t, s.approver.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT status FROM drugmaster_releases WHERE id=?`, first).Scan(&status).Error
	}))
	require.Equal(t, "rejected", status)
}

func TestOutletCatalogueKeepsConcentrationForEveryPackOfOneFormulation(t *testing.T) {
	s := newStack(t)
	file := amoxicillin("concentration-packs", "2020-01-01", "H", "active")
	five := json.Number("5")
	unit := "mL"
	file.Formulations[0].Ingredients[0].PerValue = &five
	file.Formulations[0].Ingredients[0].PerUnit = &unit
	second := file.Products[0]
	second.Code = "TEST-SECOND-PACK"
	second.GTIN = nil
	second.PackSize = 20
	file.Products = append(file.Products, second)
	s.publish(t, file)
	source := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	page, err := source.SearchCatalogue(t.Context(), stockproduct.CatalogueSearch{Q: "Testmox"})
	rows := page.Data
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for _, row := range rows {
		require.Len(t, row.Ingredients, 1)
		require.Equal(t, "500", row.Ingredients[0].StrengthValue)
		require.Equal(t, "5", *row.Ingredients[0].PerValue)
		require.Equal(t, "mL", *row.Ingredients[0].PerUnit)
	}
}

func TestOutletCatalogueFiltersCurrentCompositionWithoutMixingIngredients(t *testing.T) {
	s := newStack(t)
	file := amoxicillin("filtered-combination", "2020-01-01", "H", "active")
	value := func(s string) *string { return &s }
	number := func(s string) *json.Number { n := json.Number(s); return &n }
	file.Molecules = append(file.Molecules, drugmaster.MoleculeIn{INNName: "TEST second ingredient"})
	file.Formulations[0].DoseForm = "solution"
	file.Formulations[0].Label = "TEST exact combination solution"
	file.Formulations[0].Ingredients[0].StrengthValue = "125.5"
	file.Formulations[0].Ingredients[0].PerValue = number("5")
	file.Formulations[0].Ingredients[0].PerUnit = value("mL")
	file.Formulations[0].Ingredients = append(file.Formulations[0].Ingredients, drugmaster.IngredientIn{
		Molecule: "TEST second ingredient", StrengthValue: "0.25", StrengthUnit: "mg", PerValue: number("1"), PerUnit: value("mL"),
	})
	file.Products[0].PackSize, file.Products[0].UnitOfIssue = 100, "mL"
	s.publish(t, file)
	source := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	for _, tc := range []struct {
		name string
		in   stockproduct.CatalogueSearch
		want int
	}{
		{"exact concentration", stockproduct.CatalogueSearch{Q: "Testmox", Form: value("solution"), StrengthValue: value("125.500000"), StrengthUnit: value("mg"), PerValue: value("5.0"), PerUnit: value("mL")}, 1},
		{"matching ingredient", stockproduct.CatalogueSearch{Q: "Amoxicillin", StrengthValue: value("125.5"), StrengthUnit: value("mg"), PerValue: value("5"), PerUnit: value("mL")}, 1},
		{"another ingredient cannot supply the strength", stockproduct.CatalogueSearch{Q: "Amoxicillin", StrengthValue: value("0.25"), StrengthUnit: value("mg"), PerValue: value("1"), PerUnit: value("mL")}, 0},
		{"denominator stays with its numerator", stockproduct.CatalogueSearch{Q: "Testmox", StrengthValue: value("125.5"), StrengthUnit: value("mg"), PerValue: value("1"), PerUnit: value("mL")}, 0},
		{"plain strength is not concentration", stockproduct.CatalogueSearch{Q: "Testmox", StrengthValue: value("125.5"), StrengthUnit: value("mg")}, 0},
		{"second ingredient", stockproduct.CatalogueSearch{Q: "TEST second", StrengthValue: value("0.25"), StrengthUnit: value("mg"), PerValue: value("1"), PerUnit: value("mL")}, 1},
		{"different form", stockproduct.CatalogueSearch{Q: "Testmox", Form: value("capsule")}, 0},
		{"GTIN obeys form", stockproduct.CatalogueSearch{Q: "8901234567890", Form: value("capsule")}, 0},
		{"GTIN exact concentration", stockproduct.CatalogueSearch{Q: "8901234567890", Form: value("solution"), StrengthValue: value("125.5"), StrengthUnit: value("mg"), PerValue: value("5"), PerUnit: value("mL")}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, err := source.SearchCatalogue(t.Context(), tc.in)
			rows := page.Data
			require.NoError(t, err)
			require.Len(t, rows, tc.want)
		})
	}
	file.Source.Version = "filtered-current-composition"
	file.Formulations[0].ValidFrom = todayIST(t)
	file.Formulations[0].Ingredients[0].StrengthValue = "250"
	s.publish(t, file)
	in := stockproduct.CatalogueSearch{Q: "Amoxicillin", StrengthValue: value("125.5"), StrengthUnit: value("mg"), PerValue: value("5"), PerUnit: value("mL")}
	page, err := source.SearchCatalogue(t.Context(), in)
	rows := page.Data
	require.NoError(t, err)
	require.Empty(t, rows, "a historical ingredient strength must not match a current pack")
	in.StrengthValue = value("250")
	page, err = source.SearchCatalogue(t.Context(), in)
	rows = page.Data
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "250", rows[0].Ingredients[0].StrengthValue)
}

func TestOutletCatalogueRejectsIncompleteOrUnsupportedFilters(t *testing.T) {
	s := newStack(t)
	source := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	value := func(s string) *string { return &s }
	for _, in := range []stockproduct.CatalogueSearch{
		{Q: "Test", Form: value("unsupported")},
		{Q: "Test", Matching: value("unsupported")},
		{Q: "12a", Matching: value("similar")},
		{Q: "ab", Matching: value("similar")},
		{Q: "8901234567891", Matching: value("similar")},
		{Q: "Test", StrengthValue: value("500")},
		{Q: "Test", StrengthUnit: value("mg")},
		{Q: "Test", StrengthValue: value("0"), StrengthUnit: value("mg")},
		{Q: "Test", StrengthValue: value("-1"), StrengthUnit: value("mg")},
		{Q: "Test", StrengthValue: value("1e2"), StrengthUnit: value("mg")},
		{Q: "Test", StrengthValue: value("100000000"), StrengthUnit: value("mg")},
		{Q: "Test", StrengthValue: value("1.0000001"), StrengthUnit: value("mg")},
		{Q: "Test", StrengthValue: value("500"), StrengthUnit: value("MG")},
		{Q: "Test", PerValue: value("5"), PerUnit: value("mL")},
		{Q: "Test", StrengthValue: value("500"), StrengthUnit: value("mg"), PerValue: value("5")},
		{Q: "Test", StrengthValue: value("500"), StrengthUnit: value("mg"), PerUnit: value("mL")},
		{Q: "Test", StrengthValue: value("500"), StrengthUnit: value("mg"), PerValue: value("0"), PerUnit: value("mL")},
		{Q: "Test", StrengthValue: value("500"), StrengthUnit: value("mg"), PerValue: value("5"), PerUnit: value("ml")},
	} {
		_, err := source.SearchCatalogue(t.Context(), in)
		require.ErrorIs(t, err, stockproduct.ErrInvalidSearch, "invalid filters must be rejected")
	}
}

func TestOutletCatalogueFiltersBeforeTheResultBound(t *testing.T) {
	s := newStack(t)
	file := amoxicillin("filtered-result-bound", "2020-01-01", "H", "active")
	solution := file.Formulations[0]
	solution.Code, solution.Label, solution.DoseForm = "TEST-FILTER-SOLUTION", "TEST filtered solution", "solution"
	solution.Ingredients = append([]drugmaster.IngredientIn(nil), solution.Ingredients...)
	per, unit := json.Number("5"), "mL"
	solution.Ingredients[0].PerValue, solution.Ingredients[0].PerUnit = &per, &unit
	file.Formulations = append(file.Formulations, solution)
	base := file.Products[0]
	file.Products = nil
	for i := 1; i <= 21; i++ {
		product := base
		product.Code = fmt.Sprintf("TEST-FILTER-%02d", i)
		product.BrandName = fmt.Sprintf("TEST Filter %02d", i)
		product.GTIN = nil
		if i == 21 {
			product.Formulation = solution.Code
			product.PackSize, product.UnitOfIssue = 100, "mL"
		}
		file.Products = append(file.Products, product)
	}
	s.publish(t, file)
	source := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	page, err := source.SearchCatalogue(t.Context(), stockproduct.CatalogueSearch{Q: "TEST Filter"})
	rows := page.Data
	require.NoError(t, err)
	require.Len(t, rows, 20)
	for _, row := range rows {
		require.NotEqual(t, "TEST Filter 21", row.BrandName)
	}
	form, strength, strengthUnit, denominator := "solution", "500", "mg", "5"
	for _, in := range []stockproduct.CatalogueSearch{
		{Q: "TEST Filter", Form: &form},
		{Q: "TEST Filter", StrengthValue: &strength, StrengthUnit: &strengthUnit, PerValue: &denominator, PerUnit: &unit},
	} {
		page, err = source.SearchCatalogue(t.Context(), in)
		rows = page.Data
		require.NoError(t, err)
		require.Len(t, rows, 1, "a matching pack beyond the unfiltered 20 must remain discoverable")
		require.Equal(t, "TEST Filter 21", rows[0].BrandName)
	}
}

func TestOutletCatalogueSimilarSearchKeepsPrefixPrecedenceAndReportsBound(t *testing.T) {
	s := newStack(t)
	file := amoxicillin("similar-result-bound", "2020-01-01", "H", "active")
	base := file.Products[0]
	file.Products[0].BrandName = "Testmox extended TEST pack"
	for n := 1; n <= 21; n++ {
		product := base
		product.Code = fmt.Sprintf("TEST-SIMILAR-%02d", n)
		product.BrandName = "Testmx"
		product.Manufacturer = fmt.Sprintf("TEST maker %02d", n)
		product.GTIN = nil
		file.Products = append(file.Products, product)
	}
	s.publish(t, file)
	source := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	similar := "similar"
	in := stockproduct.CatalogueSearch{Q: "Testmox", Matching: &similar}
	page, err := source.SearchCatalogue(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, "similar", page.Matching)
	require.True(t, page.Truncated)
	require.Len(t, page.Data, 20)
	require.Equal(t, "Testmox extended TEST pack", page.Data[0].BrandName, "prefix candidates precede a closer spelling score")
	require.Equal(t, "Testmx", page.Data[1].BrandName)
	require.Equal(t, "TEST maker 01", page.Data[1].Manufacturer)
	repeated, err := source.SearchCatalogue(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, page, repeated, "bounded ambiguous names have a stable order")
	in.Q = "8901234567890"
	exact, err := source.SearchCatalogue(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, "gtin", exact.Matching)
	require.False(t, exact.Truncated)
	require.Len(t, exact.Data, 1, "GTIN never admits spelling neighbours")
}

func TestOutletCatalogueSimilarSearchUsesCurrentNamesAndTheSameIngredientStrength(t *testing.T) {
	s := newStack(t)
	file := amoxicillin("similar-current", "2020-01-01", "H", "active")
	file.Molecules = append(file.Molecules, drugmaster.MoleculeIn{INNName: "TEST different molecule"})
	file.Formulations[0].Ingredients = append(file.Formulations[0].Ingredients, drugmaster.IngredientIn{Molecule: "TEST different molecule", StrengthValue: "250", StrengthUnit: "mg"})
	s.publish(t, file)
	source := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	value := func(s string) *string { return &s }
	in := stockproduct.CatalogueSearch{Q: "Amoxcillin", Matching: value("similar"), StrengthValue: value("500"), StrengthUnit: value("mg")}
	page, err := source.SearchCatalogue(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	in.StrengthValue = value("250")
	page, err = source.SearchCatalogue(t.Context(), in)
	require.NoError(t, err)
	require.Empty(t, page.Data, "another ingredient cannot donate its strength to a similar name")
	file.Source.Version = "similar-renamed-current"
	file.Products[0].ValidFrom = todayIST(t)
	file.Products[0].BrandName = "TEST unrelated current pack"
	s.publish(t, file)
	in = stockproduct.CatalogueSearch{Q: "Testmx", Matching: value("similar")}
	page, err = source.SearchCatalogue(t.Context(), in)
	require.NoError(t, err)
	require.Empty(t, page.Data, "a historical brand must not nominate a current pack with an unrelated name")
}

func TestOutletCatalogueSimilarThresholdIsRestoredOnPooledSuccessAndFailure(t *testing.T) {
	s := newStack(t)
	s.publish(t, amoxicillin("similar-settings", "2020-01-01", "H", "active"))
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		pool, err := tx.DB()
		if err != nil {
			return err
		}
		pool.SetMaxOpenConns(1)
		pool.SetMaxIdleConns(1)
		if err := tx.Exec(`SELECT public.similarity('TEST','TEST')`).Error; err != nil {
			return err
		}
		return tx.Exec(`SELECT set_config('pg_trgm.similarity_threshold','0.7',false)`).Error
	}))
	settings := func() (int, string) {
		var pid int
		var threshold string
		require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
			return tx.Raw(`SELECT pg_backend_pid(),current_setting('pg_trgm.similarity_threshold')`).Row().Scan(&pid, &threshold)
		}))
		return pid, threshold
	}
	pid, before := settings()
	require.Equal(t, "0.7", before)
	source := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	mode := "similar"
	in := stockproduct.CatalogueSearch{Q: "Testmx", Matching: &mode}
	page, err := source.SearchCatalogue(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, page.Data, 1, "the read must use its 0.4 threshold rather than inherit the session's 0.7")
	afterPID, after := settings()
	require.Equal(t, pid, afterPID, "inspect the same actual pooled session")
	require.Equal(t, before, after)
	var database string
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT current_database()`).Scan(&database).Error
	}))
	testinfra.RevokeDrugCatalogueRead(t, database)
	var canRead bool
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT has_table_privilege('hms_app','public.drugmaster_product_versions','SELECT')`).Scan(&canRead).Error
	}))
	require.False(t, canRead, "the fixture must actually remove the reader's table privilege before testing a failed read")
	_, err = source.SearchCatalogue(t.Context(), in)
	require.ErrorIs(t, err, stockproduct.ErrUnavailable, "a matching infrastructure failure must not be an empty successful search")
	afterPID, after = settings()
	require.Equal(t, pid, afterPID)
	require.Equal(t, before, after, "a failed read also rolls its local setting back")
}
