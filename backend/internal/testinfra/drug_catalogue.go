package testinfra

import (
	"regexp"
	"testing"
)

// RevokeDrugCatalogueRead injects a reader outage in an isolated harness database.
func RevokeDrugCatalogueRead(t *testing.T, database string) {
	t.Helper()
	drugCatalogueFixtureSQL(t, database, `REVOKE SELECT ON public.drugmaster_product_versions FROM hms_app`)
}

// AnalyzeDrugCatalogue refreshes statistics after loading a large harness fixture.
func AnalyzeDrugCatalogue(t *testing.T, database string) {
	t.Helper()
	drugCatalogueFixtureSQL(t, database, `ANALYZE drugmaster_releases; ANALYZE drugmaster_molecules; ANALYZE drugmaster_formulations; ANALYZE drugmaster_formulation_versions; ANALYZE drugmaster_formulation_ingredients; ANALYZE drugmaster_products; ANALYZE drugmaster_product_versions; ANALYZE drugmaster_published_product_search; ANALYZE drugmaster_published_molecule_search`)
}

func drugCatalogueFixtureSQL(t *testing.T, database, statement string) {
	t.Helper()
	if !regexp.MustCompile(`^hms_test_[0-9]+$`).MatchString(database) {
		t.Fatal("catalogue fixture requires an isolated harness database")
	}
	if err := runSQL(t.Context(), database, statement); err != nil {
		t.Fatal(err)
	}
}
