package pharmacy_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/modules/pharmacy"                           //nolint:depguard // external test importing its own owner
	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract" //nolint:depguard // own data-only contract
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/events"
)

func TestCatalogueImportConsumerRefusesUnacceptedAndUnscopedWork(t *testing.T) {
	input := pharmacycontract.CatalogueSourceScanInput{TenantID: testutil.TenantA, OutletID: pharmaOutlet, BatchID: uuid.Must(uuid.NewV7()).String(), FileID: uuid.Must(uuid.NewV7()).String(), ScanAttempt: 1}
	data, err := json.Marshal(pharmacycontract.CatalogueSourceScanRequestedData{OutletID: input.OutletID, BatchID: input.BatchID, FileID: input.FileID, ScanAttempt: input.ScanAttempt})
	require.NoError(t, err)
	event := events.Event{Type: pharmacycontract.SubjectCatalogueSourceScanRequested, Version: 1, TenantID: input.TenantID, Data: data}
	consumer := pharmacy.CatalogueSourceScanConsumer(nil)
	require.NoError(t, consumer.Handle(t.Context(), nil, event))
	require.Error(t, consumer.AfterCommit(t.Context(), event), "no workflow receipt means no acknowledgement")
	for _, change := range []func(*events.Event){
		func(e *events.Event) { e.Version = 2 },
		func(e *events.Event) { e.DestinationTenantID = testutil.TenantB },
		func(e *events.Event) { e.Data = append(append([]byte{}, data...), []byte(` {}`)...) },
		func(e *events.Event) {
			e.Data = json.RawMessage(`{"outlet_id":"PRIVATE","batch_id":"PRIVATE","file_id":"PRIVATE","scan_attempt":1}`)
		},
		func(e *events.Event) {
			var body map[string]any
			require.NoError(t, json.Unmarshal(data, &body))
			body["filename"] = "PRIVATE"
			e.Data, _ = json.Marshal(body)
		},
	} {
		bad := event
		change(&bad)
		require.Error(t, consumer.Handle(t.Context(), nil, bad))
	}
	original, err := pharmacy.CatalogueSourceWorkflowID(input)
	require.NoError(t, err)
	for _, change := range []func(*pharmacycontract.CatalogueSourceScanInput){
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.TenantID = testutil.TenantB },
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.OutletID = uuid.Must(uuid.NewV7()).String() },
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.BatchID = uuid.Must(uuid.NewV7()).String() },
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.FileID = uuid.Must(uuid.NewV7()).String() },
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.ScanAttempt = 2 },
	} {
		changed := input
		change(&changed)
		key, err := pharmacy.CatalogueSourceWorkflowID(changed)
		require.NoError(t, err)
		require.NotEqual(t, original, key)
	}
}
