package globalapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	medicorecontract "github.com/tesserix/helivanta/internal/modules/medicore/contract"
	patientmastercontract "github.com/tesserix/helivanta/internal/modules/patientmaster/contract"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func assertWardIndentRequesterHTTP(t *testing.T, db *tenantdb.DB, call func(*testing.T, string, string, string, any, int) map[string]any, hospital, department, owner, reader, requester string) wardIndentHTTPFixture {
	t.Helper()
	pharmacyID, outlet, product := v7(), v7(), v7()
	pharmacyBase := "/v1/pharmacy/pharmacies/" + pharmacyID
	call(t, "PUT", pharmacyBase, owner, map[string]any{"code": "SYN-WARD-INDENT", "name": "Synthetic ward pharmacy", "ownership_type": "hospital_owned"}, 200)
	base := pharmacyBase + "/outlets/" + outlet
	call(t, "PUT", base, owner, map[string]any{"code": "SYN-WARD", "name": "Synthetic ward outlet", "country_code": "IN", "timezone": "Asia/Kolkata"}, 200)
	call(t, "PUT", base+"/access/"+owner, owner, map[string]any{"level": "editor"}, 200)
	call(t, "PUT", base+"/catalogue/products/"+product, owner, json.RawMessage(receiverProduct), 200)
	root := "/v1/pharmacy/hospitals/" + hospital + "/departments/" + department
	choices := root + "/ward-indent-outlet-choices?limit=20"
	call(t, "GET", choices, owner, nil, 404)
	call(t, "GET", choices, requester, nil, 200)

	deliver := func(name, typ string, data any) {
		t.Helper()
		for _, consumer := range pharmacy.New().Consumers(platform.Deps{}) {
			if consumer.Name != name {
				continue
			}
			raw, err := json.Marshal(data)
			require.NoError(t, err)
			require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "system:"+name), testutil.TenantA, func(tx *gorm.DB) error {
				return consumer.Handle(t.Context(), tx, events.Event{Type: typ, Version: 1, TenantID: testutil.TenantA, Data: raw})
			}))
			return
		}
		t.Fatalf("missing pharmacy consumer %s", name)
	}
	affiliation, round := v7(), v7()
	call(t, "PUT", pharmacyBase+"/hospital-affiliations/"+affiliation, owner, map[string]any{"hospital_id": hospital, "relationship": "owner"}, 200)
	call(t, "PUT", pharmacyBase+"/hospital-affiliations/"+affiliation+"/verification-requests/"+round, owner, map[string]any{}, 200)
	deliver("pharmacy-affiliation-decision", "helivanta.in.patientmaster.pharmacy_affiliation_decided.v1", patientmastercontract.PharmacyAffiliationDecidedData{RequestID: round, AffiliationID: affiliation, HospitalID: hospital, DecisionID: v7(), Outcome: "accepted", DecidedAt: time.Now().UTC().Format(time.RFC3339Nano)})
	rows := call(t, "GET", choices, requester, nil, 200)["data"].([]any)
	found := false
	for _, raw := range rows {
		if raw.(map[string]any)["id"] == outlet {
			found = true
		}
	}
	require.True(t, found, "verified outlet appears without an outlet grant to the requester")
	target := root + "/outlets/" + outlet
	call(t, "GET", target+"/ward-indent-products?limit=50", reader, nil, 200)
	occupancy, admission, patient := uuid.NewString(), uuid.NewString(), uuid.NewString()
	deliver("pharmacy-patient-registered", patientmastercontract.TypePatientRegistered, patientmastercontract.PatientRegisteredData{PatientID: patient, HospitalID: hospital})
	deliver("pharmacy-bed-occupancy-started", "BedOccupancyStarted", medicorecontract.BedOccupancyStartedData{OccupancyID: occupancy, AdmissionID: admission, PatientID: patient, HospitalID: hospital, WardID: uuid.NewString(), RoomID: uuid.NewString(), BedID: uuid.NewString(), WardCode: "SYN-W", RoomCode: "SYN-R", BedCode: "SYN-B", StartedAt: time.Now().UTC().Format(time.RFC3339Nano)})
	call(t, "GET", target+"/ward-indent-occupant?room_code=SYN-R&bed_code=SYN-B", requester, nil, 200)
	call(t, "GET", target+"/ward-indent-occupant?bed_code=EMPTY", requester, nil, 404)
	path := target + "/ward-indents/" + v7()
	input := map[string]any{"occupancy_id": occupancy, "lines": []map[string]any{{"product_id": product, "requested_units": 4}}}
	call(t, "PUT", path, reader, input, 404)
	call(t, "PUT", path, owner, input, 404)
	call(t, "PUT", strings.Replace(path, department, v7(), 1), requester, input, 404)
	created := call(t, "PUT", path, requester, input, 200)
	require.Equal(t, "open", created["status"])
	require.Equal(t, created, call(t, "PUT", path, requester, input, 200))
	changed := map[string]any{"occupancy_id": occupancy, "lines": []map[string]any{{"product_id": product, "requested_units": 5}}}
	call(t, "PUT", path, requester, changed, 409)
	require.Equal(t, created, call(t, "GET", path, reader, nil, 200))
	call(t, "GET", strings.Replace(path, department, v7(), 1), reader, nil, 404)
	require.NotEmpty(t, call(t, "GET", target+"/ward-indents?limit=50", reader, nil, 200)["data"])
	cancelled := call(t, "PUT", path+"/cancellation", requester, map[string]any{}, 200)
	require.Equal(t, "cancelled", cancelled["status"])
	require.Equal(t, cancelled, call(t, "PUT", path+"/cancellation", requester, map[string]any{}, 200))
	call(t, "PUT", path+"/cancellation", requester, map[string]any{"unexpected": true}, 400)
	duplicate := map[string]any{"occupancy_id": occupancy, "lines": []map[string]any{{"product_id": product, "requested_units": 1}, {"product_id": product, "requested_units": 1}}}
	call(t, "PUT", target+"/ward-indents/"+v7(), requester, duplicate, 400)
	return wardIndentHTTPFixture{pharmacy: pharmacyID, outlet: outlet, product: product, hospital: hospital, department: department}
}
