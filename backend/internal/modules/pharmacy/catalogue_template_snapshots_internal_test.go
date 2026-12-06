package pharmacy

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/pkg/stockproduct"
)

func TestCatalogueTemplateSnapshotKeepsOnlyRetainedProductDisplayFacts(t *testing.T) {
	outlet, product := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	version := int64(4)
	line := CatalogueTemplateLineInput{Kind: "product", ProductID: &product, ProductVersion: &version, QuantityUnits: 2, UnitOfIssue: "capsule"}
	source := catalogueProduct{ID: product, OutletID: outlet, Version: version, ProductFields: ProductFields{SKU: "TEST-ITEM", BrandName: "TEST original item", DosageForm: "capsule", Route: "oral", UnitOfIssue: "capsule", Manufacturer: "PRIVATE manufacturer", MRPMinor: 99999, Ingredients: []ingredient{{Name: "TEST compound", Strength: "1.250", Unit: "mg"}}}}
	raw, err := json.Marshal(source)
	require.NoError(t, err)
	item, err := catalogueTemplateSourceItem(line, raw, outlet)
	require.NoError(t, err)
	require.Equal(t, line, item.Requirement)
	require.Equal(t, "TEST original item", item.Label)
	require.Equal(t, "TEST-ITEM", *item.LocalCode)
	require.Equal(t, "TEST compound 1.250 mg", item.Composition)
	encoded, err := json.Marshal(item)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "PRIVATE")
	require.NotContains(t, string(encoded), "mrp_minor")
	source.Version++
	raw, err = json.Marshal(source)
	require.NoError(t, err)
	_, err = catalogueTemplateSourceItem(line, raw, outlet)
	require.ErrorIs(t, err, errCatalogueTemplateUnavailable)
	_, err = catalogueTemplateSourceItem(line, json.RawMessage(`{`), outlet)
	require.ErrorIs(t, err, errCatalogueTemplateUnavailable)
}
func TestCatalogueTemplateSnapshotKeepsGenericStrengthAndDenominatorWithoutChoosingABrand(t *testing.T) {
	formulation, version, outlet := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	perValue, perUnit := "5", "mL"
	line := CatalogueTemplateLineInput{Kind: "generic", FormulationID: &formulation, FormulationVersionID: &version, QuantityUnits: 2, UnitOfIssue: "bottle"}
	source := stockproduct.CatalogueFormulation{FormulationID: formulation, VersionID: version, Label: "TEST generic formulation", DoseForm: "solution", Route: "oral", Ingredients: []stockproduct.CatalogueIngredient{{InnName: "TEST compound", StrengthValue: "1.250", StrengthUnit: "mg", PerValue: &perValue, PerUnit: &perUnit}}}
	raw, err := json.Marshal(source)
	require.NoError(t, err)
	item, err := catalogueTemplateSourceItem(line, raw, outlet)
	require.NoError(t, err)
	require.Equal(t, line, item.Requirement)
	require.Nil(t, item.LocalCode)
	require.Equal(t, "TEST generic formulation", item.Label)
	require.Equal(t, "TEST compound 1.250 mg per 5 mL", item.Composition)
	require.Equal(t, "bottle", item.Requirement.UnitOfIssue, "issue units are retained; a dose form is not a unit conversion")
	source.Ingredients[0].PerUnit = nil
	raw, err = json.Marshal(source)
	require.NoError(t, err)
	_, err = catalogueTemplateSourceItem(line, raw, outlet)
	require.ErrorIs(t, err, errCatalogueTemplateUnavailable)
}
