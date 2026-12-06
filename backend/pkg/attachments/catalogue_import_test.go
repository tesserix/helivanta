package attachments

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func catalogueSourceScope() ObjectScope {
	return ObjectScope{TenantID: uuid.New(), OwnerKind: "pharmacy_outlet", OwnerID: uuid.New(), RecordKind: "catalogue_import", RecordID: uuid.New(), FileID: uuid.New(), Version: 1, UploadedAt: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
}

func TestCatalogueImportKeysBindTenantOutletAndBatch(t *testing.T) {
	scope := catalogueSourceScope()
	key, err := ObjectKey(scope)
	if err != nil {
		t.Fatal(err)
	}
	expected := "t/" + scope.TenantID.String() + "/o/pharmacy_outlet/" + scope.OwnerID.String() + "/k/catalogue_import/r/" + scope.RecordID.String() + "/d/2026/12/06/f/" + scope.FileID.String() + "/v/1"
	if key != expected {
		t.Fatalf("key=%s want=%s", key, expected)
	}
	for _, change := range []func(*ObjectScope){
		func(s *ObjectScope) { s.TenantID = uuid.New() },
		func(s *ObjectScope) { s.OwnerID = uuid.New() },
		func(s *ObjectScope) { s.RecordID = uuid.New() },
		func(s *ObjectScope) { s.FileID = uuid.New() },
		func(s *ObjectScope) { s.Version++ },
		func(s *ObjectScope) { s.RecordKind = "licence" },
		func(s *ObjectScope) { s.RecordKind = "" },
	} {
		changed := scope
		change(&changed)
		other, err := ObjectKey(changed)
		if err != nil || other == key {
			t.Fatalf("private source aliased another record: %v", err)
		}
	}
	licence := scope
	licence.RecordKind = "licence"
	prior, err := ObjectKey(licence)
	if err != nil || !strings.Contains(prior, "/k/licence/r/") {
		t.Fatal("licence namespace changed")
	}
}

func TestCatalogueImportKeysRejectUnsupportedOwnersAndUntrustedRecordKinds(t *testing.T) {
	scope := catalogueSourceScope()
	for _, owner := range []string{"organisation", "practitioner", "patient", "staff", "hospital", "PHARMACY_OUTLET", "pharmacy_outlet/other"} {
		changed := scope
		changed.OwnerKind = owner
		if owner == "patient" || owner == "staff" {
			changed.HospitalID = uuid.New()
		}
		if _, err := ObjectKey(changed); err == nil {
			t.Fatalf("unsupported source owner accepted: %s", owner)
		}
	}
	for _, kind := range []string{"catalogue_import/../licence", "catalogue-import", "drug_catalogue", "Catalogue_import"} {
		changed := scope
		changed.RecordKind = kind
		if _, err := ObjectKey(changed); err == nil {
			t.Fatalf("untrusted source namespace accepted: %s", kind)
		}
	}
}
