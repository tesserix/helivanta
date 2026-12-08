package pharmacy

import (
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/pkg/stockproduct"
)

func validationMatchingFixture(t *testing.T, changes map[string]string) catalogueValidationWork {
	t.Helper()
	values := map[string]string{"local_code": "TEST-01", "gtin": "8901234567890", "brand_name": "TEST Stock", "manufacturer": "TEST manufacturer", "generic_name": "TEST molecule", "dosage_form": "capsule", "strength": "500 mg", "pack_size": "10", "unit_of_issue": "capsule"}
	for key, value := range changes {
		values[key] = value
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	raw := CatalogueImportPreviewRow{ID: uuid.Must(uuid.NewV7()), SourceRow: 2}
	bindings := make([]CatalogueImportColumnBinding, 0, len(keys))
	for _, key := range keys {
		raw.Fields = append(raw.Fields, CatalogueImportMappedCell{Field: key, Kind: "text", Text: values[key]})
		bindings = append(bindings, CatalogueImportColumnBinding{Header: key, Field: key})
	}
	work, err := prepareValidationWork(raw, strings.Repeat("b", 64), strings.Repeat("a", 64), bindings)
	require.NoError(t, err)
	return work
}

func validationMatchingSource() stockproduct.CatalogueProduct {
	barcode := "8901234567890"
	return stockproduct.CatalogueProduct{VersionID: uuid.Must(uuid.NewV7()), BrandName: "TEST Stock", Manufacturer: "TEST manufacturer", DoseForm: "capsule", PackSize: 10, UnitOfIssue: "capsule", Gtin: &barcode, RegulatoryClass: "H", Ingredients: []stockproduct.CatalogueIngredient{{InnName: "TEST molecule", StrengthValue: "500", StrengthUnit: "mg"}}}
}

func TestCatalogueImportValidationMatchingRequiresStructuredManufacturerAndIngredientEvidence(t *testing.T) {
	source := validationMatchingSource()
	for _, example := range []struct {
		name, field, value string
	}{
		{"missing manufacturer", "manufacturer", ""},
		{"different manufacturer", "manufacturer", "OTHER manufacturer"},
		{"missing ingredient", "generic_name", ""},
	} {
		t.Run(example.name, func(t *testing.T) {
			work := validationMatchingFixture(t, map[string]string{"gtin": "", example.field: example.value})
			row := resolveValidationWork(work, &stockproduct.CatalogueSearchResult{Data: []stockproduct.CatalogueProduct{source}, Matching: "similar"}, nil)
			require.Equal(t, "review_required", row.Status)
			require.Nil(t, row.Source)
		})
	}
	work := validationMatchingFixture(t, map[string]string{"manufacturer": "OTHER manufacturer"})
	row := resolveValidationWork(work, &stockproduct.CatalogueSearchResult{Data: []stockproduct.CatalogueProduct{source}, Matching: "gtin"}, nil)
	require.Equal(t, "review_required", row.Status, "GTIN must not discard conflicting manufacturer evidence")
	require.Nil(t, row.Source)

	work = validationMatchingFixture(t, map[string]string{"gtin": "", "manufacturer": "  test MANUFACTURER  "})
	row = resolveValidationWork(work, &stockproduct.CatalogueSearchResult{Data: []stockproduct.CatalogueProduct{source}, Matching: "similar"}, nil)
	require.Equal(t, "matched", row.Status, "case and surrounding whitespace do not change the explicit manufacturer")

	work = validationMatchingFixture(t, map[string]string{"manufacturer": "", "generic_name": ""})
	row = resolveValidationWork(work, &stockproduct.CatalogueSearchResult{Data: []stockproduct.CatalogueProduct{source}, Matching: "gtin"}, nil)
	require.Equal(t, "matched", row.Status, "a unique GTIN retains the existing optional structured-evidence rules")
}

func TestCatalogueImportValidationMatchingChecksProvidedManufacturerOnExplicitProposals(t *testing.T) {
	source := validationMatchingSource()
	for _, example := range []struct{ manufacturer, status string }{
		{"OTHER manufacturer", "review_required"},
		{"", "matched"},
	} {
		work := validationMatchingFixture(t, map[string]string{"gtin": "", "manufacturer": example.manufacturer, "generic_name": ""})
		work.proposal = &CatalogueImportSelection{ID: uuid.Must(uuid.NewV7()), Version: 1, Source: source, Input: CatalogueImportSelectionInput{VersionID: source.VersionID}}
		row := resolveValidationWork(work, nil, &source)
		require.Equal(t, example.status, row.Status)
		if example.status != "matched" {
			require.Nil(t, row.Source, "an explicit proposal cannot discard manufacturer contradictions")
		}
	}
}

func TestCatalogueImportValidationMatchingRefusesConflictsAndImplicitUnitConversions(t *testing.T) {
	source := validationMatchingSource()
	for name, change := range map[string]map[string]string{"pack": {"pack_size": "20"}, "unit": {"unit_of_issue": "tablet"}, "strength exponent": {"strength": "5e2 mg"}, "unit case": {"strength": "500 MG"}, "unreviewed scaling": {"strength": "0.5 g"}, "generic": {"generic_name": "different TEST molecule"}, "schedule": {"declared_schedule": "OTC"}} {
		t.Run(name, func(t *testing.T) {
			work := validationMatchingFixture(t, change)
			row := resolveValidationWork(work, &stockproduct.CatalogueSearchResult{Data: []stockproduct.CatalogueProduct{source}, Matching: "gtin"}, nil)
			require.Equal(t, "review_required", row.Status)
			require.Nil(t, row.Source)
		})
	}
	valid := validationMatchingFixture(t, nil)
	matched := resolveValidationWork(valid, &stockproduct.CatalogueSearchResult{Data: []stockproduct.CatalogueProduct{source}, Matching: "gtin"}, nil)
	require.Equal(t, "matched", matched.Status)
	require.Equal(t, "gtin", matched.MatchMethod)
	invalid := validationMatchingFixture(t, map[string]string{"gtin": "8901234567891"})
	require.Equal(t, "invalid", invalid.row.Status)
	require.Nil(t, invalid.query)
	require.Contains(t, invalid.row.Concerns, CatalogueImportRowConcern{Field: "gtin", Code: "invalid_gtin"})
}

func TestCatalogueImportValidationMatchingRequiresCompleteUniqueStructuredEvidence(t *testing.T) {
	source := validationMatchingSource()
	work := validationMatchingFixture(t, map[string]string{"gtin": ""})
	require.NotNil(t, work.query)
	result := stockproduct.CatalogueSearchResult{Data: []stockproduct.CatalogueProduct{source}, Matching: "similar"}
	require.Equal(t, "matched", resolveValidationWork(work, &result, nil).Status)
	result.Truncated = true
	require.Equal(t, "review_required", resolveValidationWork(work, &result, nil).Status)
	result.Truncated = false
	other := source
	other.VersionID = uuid.Must(uuid.NewV7())
	result.Data = append(result.Data, other)
	require.Equal(t, "review_required", resolveValidationWork(work, &result, nil).Status)
	result.Data = []stockproduct.CatalogueProduct{source}
	for _, field := range []string{"brand_name", "dosage_form", "strength", "pack_size", "unit_of_issue"} {
		incomplete := validationMatchingFixture(t, map[string]string{"gtin": "", field: ""})
		require.Equal(t, "review_required", resolveValidationWork(incomplete, &result, nil).Status, field)
	}
	result.Data[0].BrandName = "TEST Stok"
	require.Equal(t, "review_required", resolveValidationWork(work, &result, nil).Status, "Fuzzy similarity is only candidate evidence")
	nonDrug := validationMatchingFixture(t, map[string]string{"item_class": "non_drug"})
	require.Nil(t, nonDrug.query)
	require.Equal(t, "review_required", nonDrug.row.Status)
}

func TestCatalogueImportValidationMatchingPreservesExactConcentrationIdentity(t *testing.T) {
	denominator, denominatorUnit := "5.00", "mL"
	source := validationMatchingSource()
	source.DoseForm, source.UnitOfIssue, source.PackSize = "solution", "mL", 100
	source.Ingredients[0].PerValue, source.Ingredients[0].PerUnit = &denominator, &denominatorUnit
	for _, example := range []struct {
		name, strength string
		matched        bool
	}{
		{"exact", "500 mg / 5 mL", true},
		{"decimal representation", "500.000 mg / 5.0 mL", true},
		{"slash spacing", "500 mg/5 mL", true},
		{"different denominator", "500 mg / 10 mL", false},
		{"ratio equivalence is not identity", "100 mg / 1 mL", false},
		{"numerator scaling", "0.5 g / 5 mL", false},
		{"denominator scaling", "500 mg / 0.005 L", false},
		{"unit case", "500 mg / 5 ml", false},
		{"missing denominator", "500 mg", false},
		{"implicit denominator", "500 mg / mL", false},
		{"zero denominator", "500 mg / 0 mL", false},
		{"denominator exponent", "500 mg / 5e0 mL", false},
		{"multiple denominators", "500 mg / 5 mL / 1 dose", false},
	} {
		t.Run(example.name, func(t *testing.T) {
			work := validationMatchingFixture(t, map[string]string{"strength": example.strength, "dosage_form": "solution", "unit_of_issue": "mL", "pack_size": "100"})
			row := resolveValidationWork(work, &stockproduct.CatalogueSearchResult{Data: []stockproduct.CatalogueProduct{source}, Matching: "gtin"}, nil)
			if example.matched {
				require.Equal(t, "matched", row.Status)
				require.NotNil(t, row.Source)
				require.Equal(t, source.VersionID, row.Source.VersionID)
				require.Equal(t, source.Ingredients, row.Source.Ingredients)
			} else {
				require.Equal(t, "review_required", row.Status)
				require.Nil(t, row.Source)
				require.Contains(t, row.Concerns, CatalogueImportRowConcern{Field: "", Code: "identity_requires_review"})
			}
		})
	}
}
