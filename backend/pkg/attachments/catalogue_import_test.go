package attachments

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestCatalogueImportKeysBindTenantOutletAndBatch(t *testing.T) {
	tenant, outlet, batch, evidence := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	scope := ObjectScope{TenantID: tenant, OwnerKind: "pharmacy_outlet", OwnerID: outlet, RecordKind: "catalogue_import", RecordID: batch}
	for _, stage := range []Stage{StageQuarantine, StageRelease} {
		key, err := ObjectKey(scope, stage, evidence, "source.csv")
		if err != nil {
			t.Fatal(err)
		}
		expected := "t/" + tenant.String() + "/o/pharmacy_outlet/" + outlet.String() + "/k/catalogue_import/" + batch.String() + "/s/" + string(stage) + "/" + evidence.String() + "/source.csv"
		if key != expected {
			t.Fatalf("key=%s want=%s", key, expected)
		}
		if !MatchesScope(key, scope, stage) || MatchesScope(key, ObjectScope{TenantID: uuid.New(), OwnerKind: scope.OwnerKind, OwnerID: outlet, RecordKind: scope.RecordKind, RecordID: batch}, stage) {
			t.Fatal("source scope did not bind tenant")
		}
		for _, changed := range []ObjectScope{
			{TenantID: tenant, OwnerKind: scope.OwnerKind, OwnerID: uuid.New(), RecordKind: scope.RecordKind, RecordID: batch},
			{TenantID: tenant, OwnerKind: scope.OwnerKind, OwnerID: outlet, RecordKind: scope.RecordKind, RecordID: uuid.New()},
			{TenantID: tenant, OwnerKind: scope.OwnerKind, OwnerID: outlet, RecordKind: "licence", RecordID: batch},
		} {
			if MatchesScope(key, changed, stage) {
				t.Fatal("source crossed outlet, batch or record-kind boundary")
			}
		}
	}
	licence := scope
	licence.RecordKind = "licence"
	key, err := ObjectKey(licence, StageQuarantine, evidence, "file")
	if err != nil || !strings.Contains(key, "/k/licence/") || MatchesScope(key, scope, StageQuarantine) {
		t.Fatal("licence namespace changed or mixed with import sources")
	}
}

func TestCatalogueImportKeysRejectHospitalOwnerAndUntrustedRecordKinds(t *testing.T) {
	scope := ObjectScope{TenantID: uuid.New(), OwnerKind: "pharmacy_outlet", OwnerID: uuid.New(), RecordKind: "catalogue_import", RecordID: uuid.New()}
	for _, owner := range []string{"hospital", "employee", "tenant", "PHARMACY_OUTLET", "pharmacy_outlet/other"} {
		changed := scope
		changed.OwnerKind = owner
		if _, err := ObjectKey(changed, StageQuarantine, uuid.New(), "source.xlsx"); err == nil {
			t.Fatalf("unsupported source owner accepted: %s", owner)
		}
	}
	for _, kind := range []string{"catalogue_import/../licence", "catalogue-import", "drug_catalogue", "", "Catalogue_import"} {
		changed := scope
		changed.RecordKind = kind
		if _, err := ObjectKey(changed, StageQuarantine, uuid.New(), "source.xlsx"); err == nil {
			t.Fatalf("untrusted source namespace accepted: %s", kind)
		}
	}
}
