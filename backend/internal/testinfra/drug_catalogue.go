package testinfra

import (
	"regexp"
	"testing"
)

// RevokeDrugCatalogueRead injects a reader outage in an isolated harness database.
func RevokeDrugCatalogueRead(t *testing.T, database string) {
	t.Helper()
	if !regexp.MustCompile(`^hms_test_[0-9]+$`).MatchString(database) {
		t.Fatal("catalogue fault injection requires an isolated harness database")
	}
	if err := runSQL(t.Context(), database, `REVOKE SELECT ON public.drugmaster_product_versions FROM hms_app`); err != nil {
		t.Fatal(err)
	}
}
